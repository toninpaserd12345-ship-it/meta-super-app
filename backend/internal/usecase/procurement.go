package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrProcurement = errors.New("invalid purchase, supplier, SKU, quantity or amount")
var ErrPurchaseCreateConflict = errors.New("purchase request already used with different evidence")

func (u *Inventory) Suppliers(ctx context.Context, account string) ([]db.Supplier, error) {
	var rows []db.Supplier
	err := u.db.WithContext(ctx).Where("account_id=?", account).Order("name,id").Find(&rows).Error
	return rows, err
}

func (u *Inventory) SaveSupplier(ctx context.Context, account, id string, in db.Supplier, archive bool) (db.Supplier, error) {
	if id != "" {
		if _, err := uuid.Parse(id); err != nil {
			return db.Supplier{}, ErrProcurement
		}
	}
	row := db.Supplier{ID: uuid.NewString(), AccountID: account, Name: strings.TrimSpace(in.Name), Phone: strings.TrimSpace(in.Phone), Note: strings.TrimSpace(in.Note)}
	if !archive && (row.Name == "" || len(row.Name) > 240 || len(row.Phone) > 80 || len(row.Note) > 2000) {
		return row, ErrProcurement
	}
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if id == "" {
			return tx.Create(&row).Error
		}
		var prior db.Supplier
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", account, id).Take(&prior).Error; err != nil {
			return err
		}
		if archive {
			prior.Archived = true
		} else {
			prior.Name, prior.Phone, prior.Note, prior.Archived = row.Name, row.Phone, row.Note, in.Archived
		}
		row = prior
		return tx.Save(&row).Error
	})
	return row, err
}

func (u *Inventory) Purchases(ctx context.Context, account string) ([]db.Purchase, error) {
	var rows []db.Purchase
	scope, err := requestWarehouseScope(ctx, u.db, account, false)
	if err != nil {
		return nil, err
	}
	err = scope.Apply(u.db.WithContext(ctx), "", "warehouse_id").Order("created_at DESC,id").Limit(100).Preload("Items").Find(&rows).Error
	return rows, err
}

func (u *Inventory) Purchase(ctx context.Context, account, id string) (db.Purchase, error) {
	var row db.Purchase
	if _, err := uuid.Parse(id); err != nil {
		return row, ErrProcurement
	}
	scope, err := requestWarehouseScope(ctx, u.db, account, false)
	if err != nil {
		return row, err
	}
	err = scope.Apply(u.db.WithContext(ctx), "", "warehouse_id").Where("id=?", id).Preload("Items").Preload("Events", func(tx *gorm.DB) *gorm.DB { return tx.Order("created_at,id") }).Take(&row).Error
	return row, err
}

// Amounts use integer minor units. Allocate by quantity with cumulative rounding.
func allocatePurchase(items []db.PurchaseItem, freight, duty, discount int64) (int64, error) {
	if len(items) == 0 || len(items) > 100 || freight < 0 || freight > 1e12 || duty < 0 || duty > 1e12 || discount < 0 || discount > 1e12 {
		return 0, ErrProcurement
	}
	var units int64
	for _, item := range items {
		if item.Quantity <= 0 || item.Quantity > 10000 || item.UnitCost < 0 || item.UnitCost > 1e9 {
			return 0, ErrProcurement
		}
		units += item.Quantity
	}
	var cumulative, total int64
	for i := range items {
		item := &items[i]
		allocation := func(amount int64) int64 { return amount*(cumulative+item.Quantity)/units - amount*cumulative/units }
		item.LandedTotal = item.UnitCost*item.Quantity + allocation(freight+duty) - allocation(discount)
		if item.LandedTotal < 0 {
			return 0, ErrProcurement
		}
		total += item.LandedTotal
		cumulative += item.Quantity
	}
	return total, nil
}

func validPurchaseSKU(p db.ProductModel, color, size string) error {
	catalog, _, err := catalogCounts(p)
	if err != nil {
		return ErrProcurement
	}
	key := skuKey(color, size)
	if len(catalog) == 0 && key == skuKey("", "") {
		return nil
	}
	if _, ok := catalog[key]; !ok {
		return ErrProcurement
	}
	return nil
}

func (u *Inventory) CreatePurchase(ctx context.Context, account, actor string, in db.Purchase) (db.Purchase, error) {
	row := db.Purchase{ID: uuid.NewString(), AccountID: account, ActorID: actor, SupplierID: in.SupplierID, WarehouseID: in.WarehouseID, Currency: strings.ToUpper(strings.TrimSpace(in.Currency)), Status: "ordered", Freight: in.Freight, Duty: in.Duty, Discount: in.Discount}
	row.Reference, row.Document = strings.TrimSpace(in.Reference), strings.TrimSpace(in.Document)
	row.PurchaseDate, row.DueDate = strings.TrimSpace(in.PurchaseDate), strings.TrimSpace(in.DueDate)
	if len(row.Reference) > 250 || len(row.Document) > 1000 || !validPurchaseDates(row.PurchaseDate, row.DueDate) {
		return row, ErrProcurement
	}

	if _, err := uuid.Parse(row.SupplierID); err != nil {
		return row, ErrProcurement
	}
	if _, err := uuid.Parse(row.WarehouseID); err != nil {
		return row, ErrProcurement
	}
	if len(row.Currency) != 3 || strings.Trim(row.Currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return row, ErrProcurement
	}
	if len(in.Items) > 100 {
		return row, ErrProcurement
	}
	for _, item := range in.Items {
		if _, err := uuid.Parse(item.ProductID); err != nil {
			return row, ErrProcurement
		}
		row.Items = append(row.Items, db.PurchaseItem{ID: uuid.NewString(), PurchaseID: row.ID, ProductID: item.ProductID, Color: strings.TrimSpace(item.Color), Size: strings.TrimSpace(item.Size), Quantity: item.Quantity, UnitCost: item.UnitCost})
	}
	total, err := allocatePurchase(row.Items, row.Freight, row.Duty, row.Discount)
	if err != nil {
		return row, err
	}
	row.Total = total
	// Optional key preserves older clients and prevents an uncertain network
	// retry from creating a duplicate purchase/payable.
	if in.CreateRequestKey != nil {
		key := strings.TrimSpace(*in.CreateRequestKey)
		if _, e := uuid.Parse(key); e != nil {
			return row, ErrProcurement
		}
		row.CreateRequestKey = &key
		type line struct {
			ProductID, Color, Size string
			Quantity, UnitCost     int64
		}
		lines := make([]line, 0, len(row.Items))
		for _, i := range row.Items {
			lines = append(lines, line{i.ProductID, i.Color, i.Size, i.Quantity, i.UnitCost})
		}
		raw, _ := json.Marshal([]any{row.SupplierID, row.WarehouseID, row.Currency, row.Reference, row.Document, row.PurchaseDate, row.DueDate, row.Freight, row.Duty, row.Discount, lines})
		sum := sha256.Sum256(raw)
		row.CreateFingerprint = hex.EncodeToString(sum[:])
	}
	err = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireRequestWarehouses(ctx, tx, account, row.WarehouseID); err != nil {
			return err
		}
		if row.CreateRequestKey != nil {
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "purchase:create:"+account+":"+*row.CreateRequestKey).Error; e != nil {
				return e
			}
			var existing db.Purchase
			e := tx.Where("account_id=? AND create_request_key=?", account, *row.CreateRequestKey).Preload("Items").Preload("Events").Take(&existing).Error
			if e == nil {
				if existing.CreateFingerprint != row.CreateFingerprint || existing.ActorID != actor {
					return ErrPurchaseCreateConflict
				}
				row = existing
				return nil
			}
			if !errors.Is(e, gorm.ErrRecordNotFound) {
				return e
			}
		}
		if err := tx.Where("account_id=? AND id=? AND archived=false", account, row.SupplierID).Take(&db.Supplier{}).Error; err != nil {
			return err
		}
		if err := tx.Where("account_id=? AND id=? AND is_active=true", account, row.WarehouseID).Take(&db.WarehouseModel{}).Error; err != nil {
			return err
		}
		for _, item := range row.Items {
			var product db.ProductModel
			if err := tx.Where("account_id=? AND id=?", account, item.ProductID).Take(&product).Error; err != nil {
				return err
			}
			if err := validPurchaseSKU(product, item.Color, item.Size); err != nil {
				return err
			}
		}
		return tx.Create(&row).Error
	})
	return row, err
}

type PurchaseAction struct {
	RequestKey  string `json:"requestKey"`
	ItemID      string `json:"itemId"`
	Quantity    int64  `json:"quantity"`
	Amount      int64  `json:"amount"`
	Reference   string `json:"reference"`
	AmountMinor int64  `json:"amountMinor"`
	Method      string `json:"method"`
	Date        string `json:"date"`
	Confirmed   bool   `json:"confirmed"`
}

func (u *Inventory) ApplyPurchase(ctx context.Context, account, actor, id, kind string, in PurchaseAction) (db.Purchase, error) {
	in.RequestKey = strings.TrimSpace(in.RequestKey)
	in.Reference = strings.TrimSpace(in.Reference)
	in.Date = strings.TrimSpace(in.Date)
	_, idErr := uuid.Parse(id)
	if idErr != nil || in.RequestKey == "" || len(in.RequestKey) > 100 || len(in.Reference) > 250 {
		return db.Purchase{}, ErrProcurement
	}
	var paidAt time.Time
	if kind == "receipt" || kind == "return" {
		if _, err := uuid.Parse(in.ItemID); err != nil || in.Quantity <= 0 || in.Quantity > 10000 || in.Amount < 0 || (kind == "receipt" && in.Amount != 0) || (kind == "return" && in.Reference == "") {
			return db.Purchase{}, ErrProcurement
		}
	} else {
		if kind != "payment" {
			return db.Purchase{}, ErrProcurement
		}
		var err error
		paidAt, err = validatePurchasePayment(account, actor, in, time.Now())
		if err != nil {
			return db.Purchase{}, err
		}
	}
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope, scopeErr := requestWarehouseScope(ctx, tx, account, true)
		if scopeErr != nil {
			return scopeErr
		}
		if kind == "payment" {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "money-event:"+account).Error; err != nil {
				return err
			}
		}
		var row db.Purchase
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", account, id).Take(&row).Error; err != nil {
			return err
		}
		if err := scope.Require(row.WarehouseID); err != nil {
			return err
		}
		var prior db.PurchaseEvent
		err := tx.Where("purchase_id=? AND request_key=?", id, in.RequestKey).Take(&prior).Error
		if err == nil {
			if prior.Kind != kind || prior.ItemID != in.ItemID || prior.Quantity != in.Quantity || prior.Reference != in.Reference || (kind == "payment" && !samePurchasePayment(prior, in)) || (kind == "return" && prior.Credit != in.Amount) {
				return ErrProcurement
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		event := db.PurchaseEvent{ID: uuid.NewString(), PurchaseID: id, Kind: kind, RequestKey: in.RequestKey, ItemID: in.ItemID, Quantity: in.Quantity, Amount: in.Amount, Reference: in.Reference, ActorID: actor}
		if kind == "payment" {
			if monetaryScale(row.Currency) == 0 {
				return ErrMoneyEvidence
			}
			if in.AmountMinor > row.Total-row.Paid-row.SupplierCredit {
				return ErrMoneyConflict
			}
			if err := openCashDate(tx, account, in.Date); err != nil {
				return err
			}
			var duplicates int64
			if err := tx.Model(&db.MoneyEvent{}).Where("account_id=? AND reference=?", account, in.Reference).Count(&duplicates).Error; err != nil {
				return err
			}
			if duplicates > 0 {
				return ErrMoneyConflict
			}
			ledger := db.MoneyEvent{ID: uuid.NewString(), AccountID: account, CreatorID: actor, Kind: "expense", Category: "purchase_payment", Method: in.Method, Currency: row.Currency, AmountMinor: in.AmountMinor, OccurredAt: paidAt, Reference: in.Reference, Note: "Purchase " + row.ID, Fingerprint: "purchase-payment:" + event.ID}
			if err := tx.Create(&ledger).Error; err != nil {
				return err
			}
			event.Amount, event.MoneyEventID, event.PaymentMethod, event.PaymentDate = in.AmountMinor, &ledger.ID, in.Method, in.Date
			if err := tx.Model(&row).Update("paid", row.Paid+in.AmountMinor).Error; err != nil {
				return err
			}
		} else {
			var item db.PurchaseItem
			if err := tx.Where("purchase_id=? AND id=?", id, in.ItemID).Take(&item).Error; err != nil {
				return err
			}

			if kind == "return" {
				if in.Quantity > item.Received-item.Returned {
					return ErrProcurement
				}
				returnBasis := item
				returnBasis.Received = item.Returned
				event.Amount = receiptCost(returnBasis, in.Quantity)
				event.Credit = in.Amount
				if event.Credit > event.Amount || event.Credit > row.Total-row.Paid-row.SupplierCredit {
					return ErrProcurement
				}
				if err := movePurchaseStock(tx, row, item, event, -event.Quantity); err != nil {
					return err
				}
				if err := tx.Model(&item).Update("returned", item.Returned+event.Quantity).Error; err != nil {
					return err
				}
				if err := tx.Model(&row).Updates(map[string]any{"received_cost": row.ReceivedCost - event.Amount, "supplier_credit": row.SupplierCredit + event.Credit}).Error; err != nil {
					return err
				}
				return tx.Create(&event).Error
			}
			if in.Quantity > item.Quantity-item.Received {
				return ErrProcurement
			}
			event.Amount = receiptCost(item, in.Quantity)
			if err := movePurchaseStock(tx, row, item, event, event.Quantity); err != nil {
				return err
			}
			// Cumulative rounding ensures all partial receipts sum exactly to the landed line total.
			if err := tx.Model(&item).Update("received", item.Received+in.Quantity).Error; err != nil {
				return err
			}
			var remaining int64
			if err := tx.Model(&db.PurchaseItem{}).Where("purchase_id=? AND received<quantity", id).Count(&remaining).Error; err != nil {
				return err
			}
			status := "partial"
			if remaining == 0 {
				status = "received"
			}
			if err := tx.Model(&row).Updates(map[string]any{"status": status, "received_cost": row.ReceivedCost + event.Amount}).Error; err != nil {
				return err
			}
		}
		return tx.Create(&event).Error
	})
	if err != nil {
		return db.Purchase{}, err
	}
	return u.Purchase(ctx, account, id)
}

func receiptCost(item db.PurchaseItem, quantity int64) int64 {
	return item.LandedTotal*(item.Received+quantity)/item.Quantity - item.LandedTotal*item.Received/item.Quantity
}

func movePurchaseStock(tx *gorm.DB, order db.Purchase, item db.PurchaseItem, event db.PurchaseEvent, delta int64) error {
	var product db.ProductModel
	var warehouse db.WarehouseModel
	if err := tx.Where("account_id=? AND id=? AND is_active=true", order.AccountID, order.WarehouseID).Take(&warehouse).Error; err != nil {
		return err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", order.AccountID, item.ProductID).Take(&product).Error; err != nil {
		return err
	}
	if err := validPurchaseSKU(product, item.Color, item.Size); err != nil {
		return err
	}
	var stock db.WarehouseStockModel
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND product_id=? AND warehouse_id=?", order.AccountID, item.ProductID, order.WarehouseID).Take(&stock).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		stock = db.WarehouseStockModel{ID: uuid.NewString(), AccountID: order.AccountID, ProductID: item.ProductID, WarehouseID: order.WarehouseID}
		if err := tx.Create(&stock).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	// Materialize legacy allocations before updating the catalog counts.
	catalog, _, err := catalogCounts(product)
	if err != nil {
		return err
	}
	if len(catalog) > 0 {
		var locations []db.WarehouseStockModel
		if err := tx.Where("account_id=? AND product_id=? AND (sku_stock IS NULL OR sku_stock = '')", order.AccountID, item.ProductID).Find(&locations).Error; err != nil {
			return err
		}
		for _, location := range locations {
			values, err := locationSKU(tx, product, location, catalog)
			if err != nil {
				return err
			}
			raw, err := json.Marshal(values)
			if err != nil {
				return err
			}
			location.SKUStock = string(raw)
			if err := tx.Model(&location).Update("sku_stock", location.SKUStock).Error; err != nil {
				return err
			}
			if location.ID == stock.ID {
				stock = location
			}
		}
	}
	if stock.Quantity+delta < 0 {
		return ErrProcurement
	}
	prior, err := purchaseSKUQuantity(tx, product, stock, item.Color, item.Size)
	if err != nil {
		return err
	}
	sku, err := moveLocationSKU(tx, product, stock, item.Color, item.Size, delta)
	if err != nil {
		return err
	}
	if err := tx.Model(&stock).Updates(map[string]any{"quantity": stock.Quantity + delta, "sku_stock": sku}).Error; err != nil {
		return err
	}
	if _, err := adjustVariant(tx, product, item.Color, item.Size, int(delta)); err != nil {
		return err
	}
	if err := tx.Model(&product).Where("quantity IS NOT NULL").Update("quantity", gorm.Expr("quantity+?", delta)).Error; err != nil {
		return err
	}
	reason := "purchase_received"
	if delta < 0 {
		reason = "purchase_returned"
	}
	if err := updatePurchaseCost(tx, order, item, event, prior, delta); err != nil {
		return err
	}
	return movement(tx, order.AccountID, item.ProductID, order.WarehouseID, event.ActorID, event.ID, reason, order.ID, skuKey(item.Color, item.Size), delta, stock.Quantity+delta)
}

func validPurchaseDates(date, due string) bool {
	for _, value := range []string{date, due} {
		if value != "" {
			if _, err := time.Parse(time.DateOnly, value); err != nil {
				return false
			}
		}
	}
	return date == "" || due == "" || due >= date
}

type SupplierPayable struct {
	SupplierID  string  `json:"supplierId"`
	Currency    string  `json:"currency"`
	Total       int64   `json:"total"`
	Paid        int64   `json:"paid"`
	Credit      int64   `json:"credit"`
	Outstanding int64   `json:"outstanding"`
	NextDueDate *string `json:"nextDueDate"`
}

func (u *Inventory) SupplierPayables(ctx context.Context, account string) ([]SupplierPayable, error) {
	var rows []SupplierPayable
	err := u.db.WithContext(ctx).Model(&db.Purchase{}).Where("account_id=?", account).
		Select("supplier_id, currency, SUM(total) AS total, SUM(paid) AS paid, SUM(COALESCE(supplier_credit,0)) AS credit, SUM(total-paid-COALESCE(supplier_credit,0)) AS outstanding, MIN(CASE WHEN total-paid-COALESCE(supplier_credit,0)>0 THEN NULLIF(due_date,'') END) AS next_due_date").
		Group("supplier_id,currency").Order("supplier_id,currency").Scan(&rows).Error
	return rows, err
}

func purchaseSKUQuantity(tx *gorm.DB, p db.ProductModel, stock db.WarehouseStockModel, color, size string) (int64, error) {
	catalog, _, err := catalogCounts(p)
	if err != nil {
		return 0, err
	}
	if len(catalog) == 0 {
		return stock.Quantity, nil
	}
	values, err := locationSKU(tx, p, stock, catalog)
	if err != nil {
		return 0, err
	}
	q, ok := values[skuKey(color, size)]
	if !ok {
		return 0, ErrProcurement
	}
	return q, nil
}

func purchaseCostQuery(tx *gorm.DB, account, warehouse, product, sku string) *gorm.DB {
	return tx.Where("account_id=? AND warehouse_id=? AND product_id=? AND sku=?", account, warehouse, product, sku)
}

func proratedCost(total, quantity, balance int64) int64 {
	var n big.Int
	n.Mul(big.NewInt(total), big.NewInt(quantity))
	return n.Quo(&n, big.NewInt(balance)).Int64()
}

func updatePurchaseCost(tx *gorm.DB, order db.Purchase, item db.PurchaseItem, event db.PurchaseEvent, prior, delta int64) error {
	key := skuKey(item.Color, item.Size)
	state := db.PurchaseSKUCost{AccountID: order.AccountID, WarehouseID: order.WarehouseID, ProductID: item.ProductID, SKU: key}
	err := purchaseCostQuery(tx, state.AccountID, state.WarehouseID, state.ProductID, key).Take(&state).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	next, err := nextPurchaseCost(state, prior, delta, event.Amount, order.Currency)
	if err != nil {
		return err
	}
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&next).Error
}

func nextPurchaseCost(state db.PurchaseSKUCost, prior, delta, amount int64, currency string) (db.PurchaseSKUCost, error) {
	if prior < 0 || prior+delta < 0 || amount < 0 {
		return state, ErrProcurement
	}
	if prior == 0 {
		state.Complete = true
		state.CostMinor = 0
		state.Currency = currency
	} else if !state.Complete || state.Quantity != prior || state.Currency != currency {
		state.Complete = false
		state.CostMinor = 0
	}
	state.Quantity = prior + delta
	if state.Complete {
		if delta > 0 {
			if amount > math.MaxInt64-state.CostMinor {
				return state, ErrProcurement
			}
			state.CostMinor += amount
		} else if delta < 0 {
			state.CostMinor -= proratedCost(state.CostMinor, -delta, prior)
		}
	}
	return state, nil
}

// ConsumePurchaseSKUCost is called inside the sale transaction after locking
// the product and before deducting stock. Pass the pre-deduction models. A nil
// amount means cost evidence is incomplete or is in a different currency.
func ConsumePurchaseSKUCost(tx *gorm.DB, product db.ProductModel, stock db.WarehouseStockModel, color, size, currency string, quantity int64) (amountMinor *int64, err error) {
	if quantity <= 0 || stock.AccountID != product.AccountID || stock.ProductID != product.ID {
		return nil, ErrProcurement
	}
	key := skuKey(color, size)
	var cost db.PurchaseSKUCost
	query := purchaseCostQuery(tx, stock.AccountID, stock.WarehouseID, stock.ProductID, key)
	if err := query.Take(&cost).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	prior, err := purchaseSKUQuantity(tx, product, stock, color, size)
	if err != nil || quantity > prior {
		return nil, ErrProcurement
	}
	if prior != cost.Quantity || !cost.Complete {
		return nil, purchaseCostQuery(tx, stock.AccountID, stock.WarehouseID, stock.ProductID, key).Model(&db.PurchaseSKUCost{}).Updates(map[string]any{"quantity": prior - quantity, "complete": false, "cost_minor": 0}).Error
	}
	amount := proratedCost(cost.CostMinor, quantity, prior)
	err = purchaseCostQuery(tx, stock.AccountID, stock.WarehouseID, stock.ProductID, key).Model(&db.PurchaseSKUCost{}).Updates(map[string]any{"quantity": prior - quantity, "cost_minor": cost.CostMinor - amount}).Error
	if err != nil || currency != cost.Currency {
		return nil, err
	}
	return &amount, nil
}

// RestorePurchaseSKUCost must run inside the stock transaction, after locking
// the product and before changing warehouse stock. previouslyRestored counts
// only units from this order item already physically returned to sellable stock.
// The caller owns return/cancellation idempotency and tenant-scoped item loading.
func RestorePurchaseSKUCost(tx *gorm.DB, product db.ProductModel, stock db.WarehouseStockModel, item db.OrderItemModel, currency string, previouslyRestored, quantity int64) error {
	if stock.AccountID != product.AccountID || stock.ProductID != product.ID || item.ProductID != product.ID ||
		previouslyRestored < 0 || quantity <= 0 || previouslyRestored > int64(item.Quantity) || quantity > int64(item.Quantity)-previouslyRestored {
		return ErrProcurement
	}
	prior, err := purchaseSKUQuantity(tx, product, stock, item.Color, item.Size)
	if err != nil {
		return err
	}
	key := skuKey(item.Color, item.Size)
	state := db.PurchaseSKUCost{AccountID: stock.AccountID, WarehouseID: stock.WarehouseID, ProductID: stock.ProductID, SKU: key}
	err = purchaseCostQuery(tx, state.AccountID, state.WarehouseID, state.ProductID, key).Take(&state).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	currency = strings.ToUpper(strings.TrimSpace(currency))
	amount, known := restoredSaleCost(item, currency, previouslyRestored, quantity)
	next, err := nextRestoredSKUCost(state, prior, quantity, amount, currency, known)
	if err != nil {
		return err
	}
	return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&next).Error
}

func restoredSaleCost(item db.OrderItemModel, currency string, previouslyRestored, quantity int64) (int64, bool) {
	scale := monetaryScale(currency)
	scaled := item.TotalCost * float64(scale)
	rounded := math.Round(scaled)
	if item.CostSource != "weighted_purchase" || scale <= 0 || math.IsNaN(scaled) ||
		scaled < 0 || scaled >= 1<<45 || math.Abs(rounded-scaled) > 0.015625 {
		return 0, false
	}
	total := int64(rounded)
	return proratedCost(total, previouslyRestored+quantity, int64(item.Quantity)) -
		proratedCost(total, previouslyRestored, int64(item.Quantity)), true
}

func nextRestoredSKUCost(state db.PurchaseSKUCost, prior, quantity, amount int64, currency string, known bool) (db.PurchaseSKUCost, error) {
	if prior < 0 || quantity <= 0 || quantity > math.MaxInt64-prior {
		return state, ErrProcurement
	}
	if known {
		return nextPurchaseCost(state, prior, quantity, amount, currency)
	}
	state.Quantity = prior + quantity
	state.CostMinor = 0
	state.Complete = false
	return state, nil
}

// InvalidatePurchaseSKUCosts invalidates every tracked SKU for the given product
// at one warehouse. Call in the stock transaction under the product row lock.
// For a transfer without preserved cost provenance, call for both warehouses.
func InvalidatePurchaseSKUCosts(tx *gorm.DB, accountID, warehouseID, productID string) error {
	if accountID == "" || warehouseID == "" || productID == "" {
		return ErrProcurement
	}
	return tx.Model(&db.PurchaseSKUCost{}).
		Where("account_id=? AND warehouse_id=? AND product_id=?", accountID, warehouseID, productID).
		Updates(map[string]any{"complete": false, "cost_minor": 0}).Error
}

func validatePurchasePayment(account, actor string, in PurchaseAction, now time.Time) (time.Time, error) {
	if account == "" || actor == "" || !in.Confirmed || in.Reference == "" || len(in.Reference) > 120 || in.AmountMinor <= 0 || in.AmountMinor > 1e13 ||
		in.Amount != 0 || in.ItemID != "" || in.Quantity != 0 || (in.Method != "cash" && in.Method != "transfer") {
		return time.Time{}, ErrMoneyEvidence
	}
	zone := time.FixedZone("ICT", 7*3600)
	day, err := time.ParseInLocation(time.DateOnly, in.Date, zone)
	if err != nil || day.After(now.In(zone)) {
		return time.Time{}, ErrMoneyEvidence
	}
	return day, nil
}

func samePurchasePayment(prior db.PurchaseEvent, in PurchaseAction) bool {
	return prior.MoneyEventID != nil && prior.Amount == in.AmountMinor && prior.PaymentMethod == in.Method && prior.PaymentDate == in.Date
}
