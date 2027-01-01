package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/json"

	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Orders struct {
	db        *gorm.DB
	leads     *Leads
	stream    *ChatStream
	inventory *Inventory
	push      *OrderPush
}

func NewOrders(db *gorm.DB, leads *Leads, stream *ChatStream, inventory *Inventory) *Orders {
	return &Orders{
		db:        db,
		leads:     leads,
		stream:    stream,
		inventory: inventory,
	}
}

func (u *Orders) WithOrderPush(push *OrderPush) *Orders { u.push = push; return u }

type CreateOrderItemInput struct {
	ProductID string  `json:"productId"`
	Color     string  `json:"color"`
	Size      string  `json:"size"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unitPrice"`
}

type CreateOrderInput struct {
	ReservationID          string `json:"reservationId,omitempty"`
	RememberDestination    bool   `json:"rememberDestination,omitempty"`
	ShippingOriginBranchID string `json:"shippingOriginBranchId,omitempty"`
	RememberOrigin         bool   `json:"rememberOrigin,omitempty"`
	CarrierCategoryID      string `json:"carrierCategoryId"`
	BranchID               string `json:"branchId"`
	CreatorID              string `json:"-"`
	invite                 *database.CheckoutInvite
	Key                    string `json:"requestKey"`
	Confirmed              bool   `json:"confirmed"`
	AutoSendConfirmation   bool   `json:"autoSendConfirmation,omitempty"`
	POS                    bool   `json:"pos"`

	WarehouseID       string                 `json:"warehouseId"`
	CustomerName      string                 `json:"customerName"`
	CustomerPhone     string                 `json:"customerPhone"`
	CustomerAddress   string                 `json:"customerAddress"`
	SenderID          string                 `json:"senderId"`
	PageID            string                 `json:"pageId"`
	LeadID            string                 `json:"leadId"`
	AdID              string                 `json:"adId"`
	CampaignID        string                 `json:"campaignId"`
	Currency          string                 `json:"currency"`
	Discount          float64                `json:"discount"`
	CashReceived      *float64               `json:"cashReceived,omitempty"`
	PaymentReference  string                 `json:"paymentReference,omitempty"`
	ShippingFee       float64                `json:"shippingFee"`
	PackagingCost     *float64               `json:"packagingCost,omitempty"`
	StoreShippingCost *float64               `json:"storeShippingCost,omitempty"`
	PaymentStatus     string                 `json:"paymentStatus"`
	PaymentMethod     string                 `json:"paymentMethod"`
	FulfillmentStatus string                 `json:"fulfillmentStatus"`
	DeliveryCourier   string                 `json:"deliveryCourier"`
	DeliveryTracking  string                 `json:"deliveryTracking"`
	Notes             string                 `json:"notes"`
	Items             []CreateOrderItemInput `json:"items"`
}

var draftPhone = regexp.MustCompile(`^\+856[0-9]{7,12}$`)

type UpdateOrderStatusInput struct {
	ActorID           string                  `json:"-"`
	RememberOrigin    bool                    `json:"rememberOrigin,omitempty"`
	ShipmentDraft     *database.ShipmentDraft `json:"shipmentDraft"`
	CarrierCategoryID *string                 `json:"carrierCategoryId"`
	BranchID          *string                 `json:"branchId"`
	ActualShipping    *float64                `json:"actualShipping"`
	Fees              *float64                `json:"fees"`
	LabelURL          *string                 `json:"labelUrl"`

	PaymentStatus     *string  `json:"paymentStatus"`
	PaymentMethod     *string  `json:"paymentMethod"`
	FulfillmentStatus *string  `json:"fulfillmentStatus"`
	DeliveryCourier   *string  `json:"deliveryCourier"`
	DeliveryTracking  *string  `json:"deliveryTracking"`
	Notes             *string  `json:"notes"`
	ReturnFee         *float64 `json:"returnFee"`
	CODTransferStatus *string  `json:"codTransferStatus"`
}

func (u *Orders) ListOrders(ctx context.Context, accountID string, status string) ([]database.OrderModel, error) {
	scope, err := requestWarehouseScope(ctx, u.db, accountID, false)
	if err != nil {
		return nil, err
	}
	q := scope.Apply(u.db.WithContext(ctx), "", "warehouse_id").Preload("Warehouse").Preload("Items")

	if status != "" && status != "all" {
		q = q.Where("fulfillment_status = ? OR payment_status = ?", status, status)
	}

	var list []database.OrderModel
	err = q.Order("created_at desc").Find(&list).Error
	if err == nil {
		err = attachCarrierFollowups(u.db.WithContext(ctx), accountID, list, time.Now())
	}
	return list, err
}

func (u *Orders) GetOrder(ctx context.Context, accountID, id string) (*database.OrderModel, error) {
	var order database.OrderModel
	scope, err := requestWarehouseScope(ctx, u.db, accountID, false)
	if err != nil {
		return nil, err
	}
	err = scope.Apply(u.db.WithContext(ctx), "", "warehouse_id").Preload("Warehouse").Preload("Items").
		Where("(id = ? OR order_number = ?)", id, id).
		First(&order).Error
	if err != nil {
		return nil, err
	}
	return &order, nil
}

var ErrOrderOutcomeUnknown = errors.New("order outcome unconfirmed; retry the same request")

func (u *Orders) CreateOrder(ctx context.Context, accountID string, in CreateOrderInput) (*database.OrderModel, error) {
	if strings.TrimSpace(in.DeliveryCourier) == "Anousith Express" && anousithSubscriber(in.CustomerPhone) == "" {
		return nil, errors.New("invalid Lao recipient phone")
	}
	if !in.POS && (in.Key != "" || in.SenderID != "") && !usableContactPhone(in.CustomerPhone) {
		return nil, errors.New("invalid recipient phone")
	}
	if len(in.Items) == 0 {
		return nil, errors.New("order must contain at least one product")
	}

	// 1. Resolve source warehouse
	warehouseID := in.WarehouseID
	if warehouseID == "" {
		scope, err := requestWarehouseScope(ctx, u.db, accountID, false)
		if err != nil {
			return nil, err
		}
		if scope.Restricted {
			return nil, ErrWarehouseScopeDenied
		}
		defWH, err := u.inventory.EnsureDefaultWarehouse(ctx, accountID)
		if err != nil {
			return nil, fmt.Errorf("resolve default warehouse: %w", err)
		}
		warehouseID = defWH.ID
	}

	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if currency == "" {
		currency = "LAK"
	}

	payStatus := strings.TrimSpace(in.PaymentStatus)
	if payStatus == "" {
		payStatus = "unpaid"
	}

	fulStatus := strings.TrimSpace(in.FulfillmentStatus)
	if fulStatus == "" {
		fulStatus = "confirmed"
	}
	if !in.POS && in.DeliveryCourier == "Anousith Express" && fulStatus != "pending" && fulStatus != "confirmed" {
		return nil, errors.New("carrier must confirm physical shipping status")
	}

	orderID := uuid.NewString()

	orderNumber := "ORD-" + time.Now().Format("20060102") + "-" + strings.ToUpper(orderID[:13])
	quick := !in.POS && (in.SenderID != "" || in.invite != nil)
	manualStrict := !in.POS && !quick && in.Key != ""
	strict := quick || in.POS || manualStrict
	var key *string
	var fingerprint, replay, verified, adAccount, adSet, campaign string
	costKnown := true
	token := uuid.NewString()
	if quick {
		if _, err := uuid.Parse(in.Key); err != nil || !in.Confirmed || (len(in.Items) > 30 || in.invite != nil && len(in.Items) != 1) || in.SenderID == "" || in.PageID == "" || strings.TrimSpace(in.CustomerName) == "" || strings.TrimSpace(in.CustomerPhone) == "" || (strings.TrimSpace(in.CustomerAddress) == "" && !(in.DeliveryCourier == "Anousith Express" && in.BranchID != "")) || in.ShippingFee < 0 || in.Discount != 0 || in.PackagingCost != nil || in.StoreShippingCost != nil || fulStatus != "confirmed" || !(in.PaymentMethod == "cod" && payStatus == "unpaid" || in.PaymentMethod == "transfer" && payStatus == "paid" || in.DeliveryCourier == "Store Pickup" && in.PaymentMethod == "cash" && payStatus == "unpaid") {
			return nil, errors.New("invalid quick order")
		}
	}
	if in.DeliveryCourier == "Anousith Express" && strings.TrimSpace(in.DeliveryTracking) != "" {
		return nil, errors.New("Anousith tracking must be verified after order creation")
	}
	if !in.POS && in.DeliveryCourier == "Store Pickup" && (strings.EqualFold(in.PaymentMethod, "cod") || in.ShippingFee != 0 || in.BranchID != "" || in.CarrierCategoryID != "" || in.DeliveryTracking != "") {
		return nil, errors.New("pickup requires no carrier, COD or shipping fee")
	}
	if in.RememberDestination && (!quick || in.invite != nil || in.BranchID == "" || in.DeliveryCourier != "Anousith Express") {
		return nil, errors.New("destination default requires a verified customer and carrier branch")
	}
	if (in.ShippingOriginBranchID != "" || in.RememberOrigin) && (in.POS || in.invite != nil || in.DeliveryCourier != "Anousith Express" || in.ShippingOriginBranchID == "") {
		return nil, errors.New("origin requires a valid carrier branch")
	}
	if in.POS {
		in.PaymentReference = strings.TrimSpace(in.PaymentReference)
		if in.PaymentMethod == "transfer" && (in.PaymentReference == "" || len(in.PaymentReference) > 120) || in.PaymentMethod == "cash" && in.CashReceived == nil || monetaryScale(currency) == 0 {
			return nil, errors.New("POS payment evidence required")
		}
		if _, err := uuid.Parse(in.Key); err != nil || !in.Confirmed || len(in.Items) > 30 || in.WarehouseID == "" || in.SenderID != "" || in.PageID != "" || in.LeadID != "" || in.AdID != "" || in.CampaignID != "" || in.Discount < 0 || in.ShippingFee != 0 || in.PackagingCost != nil || in.StoreShippingCost != nil || in.DeliveryCourier != "Store Pickup" || in.DeliveryTracking != "" || in.BranchID != "" || in.CarrierCategoryID != "" || fulStatus != "delivered" || payStatus != "paid" || !(in.PaymentMethod == "cash" || in.PaymentMethod == "transfer") {
			return nil, errors.New("invalid POS checkout")
		}
		if strings.TrimSpace(in.CustomerPhone) != "" && !usableContactPhone(in.CustomerPhone) {
			return nil, errors.New("invalid customer phone")
		}
		if strings.TrimSpace(in.CustomerName) == "" {
			in.CustomerName = "Walk-in"
		}
	}
	if manualStrict {
		if (payStatus != "paid" && payStatus != "unpaid") || (strings.EqualFold(in.PaymentMethod, "COD") && payStatus != "unpaid") {
			return nil, errors.New("invalid manual payment status")
		}
		if _, e := uuid.Parse(in.Key); e != nil || !in.Confirmed || len(in.Items) > 30 || in.WarehouseID == "" || in.LeadID != "" || in.AdID != "" || in.CampaignID != "" || in.PageID != "" || in.ShippingFee < 0 || in.Discount < 0 || in.PackagingCost != nil || in.StoreShippingCost != nil || strings.TrimSpace(in.CustomerName) == "" || !usableContactPhone(in.CustomerPhone) {
			return nil, errors.New("invalid manual checkout")
		}
	}
	if strict {
		k := accountID + ":" + in.Key
		key = &k
		b, _ := json.Marshal(in)
		fingerprint = fmt.Sprintf("%x", sha256.Sum256(b))
		in.AdID = ""
		in.CampaignID = ""
	}
	origin, platform := "manual", ""
	if in.POS {
		origin = "pos"
	}
	if quick {
		origin = "live_chat"
		if in.invite != nil {
			origin, platform, in.CreatorID = "customer_checkout", in.invite.Platform, in.invite.CreatedBy
		} else if u.stream != nil {
			platform = u.stream.customerPlatform(ctx, accountID, in.PageID, in.SenderID)
		}
	}
	var subtotal float64
	var totalProductCost float64
	var calcPackagingCost float64
	var calcStoreShippingCost float64
	var orderItems []database.OrderItemModel

	// Transaction: create order, create items, deduct stock
	// A failed COMMIT or post-commit read cannot be classified as rejection.
	callbackCompleted := false
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope, scopeErr := requestWarehouseScope(ctx, tx, accountID, true)
		if scopeErr != nil {
			return scopeErr
		}
		if scopeErr = scope.Require(warehouseID); scopeErr != nil {
			return scopeErr
		}
		if strict {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", *key).Error; err != nil {
				return err
			}
			var prior database.OrderModel
			if err := tx.Where("account_id=? AND request_key=?", accountID, *key).Take(&prior).Error; err == nil {
				if err := scope.Require(prior.WarehouseID); err != nil {
					return err
				}
				if prior.Fingerprint != fingerprint {
					return errors.New("request already used")
				}
				replay = prior.ID
				callbackCompleted = true
				return nil
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}
		if in.ReservationID != "" {
			if !strict || in.POS || in.invite != nil {
				return ErrReservation
			}
			if e := consumeStockReservation(tx, accountID, in.CreatorID, warehouseID, in.ReservationID, orderID, in.Items); e != nil {
				return e
			}
		}
		if in.POS {
			// Keep stored-request replays intact; validate new money evidence before stock mutations.
			if !validPOSMoney(in.Discount, currency) || in.CashReceived != nil && !validPOSMoney(*in.CashReceived, currency) {
				return ErrMoneyEvidence
			}
			for _, line := range in.Items {
				if !validPOSMoney(line.UnitPrice, currency) || line.UnitPrice <= 0 {
					return ErrMoneyEvidence
				}
			}
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "money-event:"+accountID).Error; err != nil {
				return err
			}
			if err := openCashDate(tx, accountID, time.Now().In(time.FixedZone("ICT", 7*3600)).Format(time.DateOnly)); err != nil {
				return err
			}
			if in.PaymentMethod == "transfer" {
				var exists int64
				if err := tx.Model(&database.MoneyEvent{}).Where("account_id=? AND kind='receipt' AND reference=?", accountID, in.PaymentReference).Count(&exists).Error; err != nil {
					return err
				}
				if exists > 0 {
					return ErrMoneyConflict
				}
			}
		}

		if quick && platform == "ambiguous" {
			return errors.New("ambiguous customer channel")
		}
		if quick && platform == "" && in.LeadID == "" {
			return errors.New("no matching customer in this workspace")
		}
		branch, branchErr := branchFields(tx, accountID, in.DeliveryCourier, in.BranchID, in.CarrierCategoryID)
		if branchErr != nil {
			return branchErr
		}
		if in.DeliveryCourier == "Anousith Express" && in.BranchID != "" && strings.TrimSpace(in.CustomerAddress) == "" {
			in.CustomerAddress = branch["branch_name"].(string)
			if place := branch["branch_address"].(string); place != "" {
				in.CustomerAddress += " · " + place
			}
		}
		var warehouse database.WarehouseModel
		if err := tx.Where("id = ? AND account_id = ?", warehouseID, accountID).First(&warehouse).Error; err != nil {
			return fmt.Errorf("resolve order warehouse: %w", err)
		}
		originName := ""
		// The warehouse is the authoritative default for new Anousith orders.
		// Do not override an explicitly selected branch or silently trust an
		// old default after a merchant/directory change.
		if in.DeliveryCourier == "Anousith Express" && in.ShippingOriginBranchID == "" && warehouse.DefaultAnousithOriginID != "" {
			if fields, e := branchFields(tx, accountID, in.DeliveryCourier, warehouse.DefaultAnousithOriginID, ""); e == nil {
				in.ShippingOriginBranchID = warehouse.DefaultAnousithOriginID
				originName = fields["branch_name"].(string)
			}
		}
		if in.ShippingOriginBranchID != "" {
			fields, e := branchFields(tx, accountID, in.DeliveryCourier, in.ShippingOriginBranchID, "")
			if e != nil {
				return e
			}
			originName = fields["branch_name"].(string)
			if in.RememberOrigin {
				if e := tx.Model(&database.WarehouseModel{}).Where("id=? AND account_id=?", warehouseID, accountID).Updates(map[string]any{"default_anousith_origin_id": in.ShippingOriginBranchID, "default_anousith_origin_name": originName}).Error; e != nil {
					return e
				}
			}
		}
		if !warehouse.IsActive {
			return errors.New("warehouse inactive")
		}
		if strict {
			productIDs := make([]string, 0, len(in.Items))
			seen := map[string]bool{}
			for _, line := range in.Items {
				if !seen[line.ProductID] {
					productIDs = append(productIDs, line.ProductID)
					seen[line.ProductID] = true
				}
			}
			sort.Strings(productIDs)
			for _, id := range productIDs {
				var locked database.ProductModel
				if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND account_id=?", id, accountID).First(&locked).Error; e != nil {
					return errors.New("product unavailable")
				}
			}
		}

		for _, itemIn := range in.Items {
			if itemIn.Quantity <= 0 || itemIn.Quantity > 1000000 {
				return errors.New("invalid quantity")
			}

			var prod database.ProductModel
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND account_id = ?", itemIn.ProductID, accountID).First(&prod).Error; err != nil {
				return fmt.Errorf("product %s not found: %w", itemIn.ProductID, err)
			}

			if prod.Quantity != nil && *prod.Quantity < int64(itemIn.Quantity) {
				return errors.New("insufficient stock")
			}
			unitPrice := itemIn.UnitPrice
			if strict {
				price, err := adjustVariant(tx, prod, itemIn.Color, itemIn.Size, -itemIn.Quantity)
				if err != nil {
					return err
				}
				if price == nil || *price <= 0 || *price != itemIn.UnitPrice || prod.Status != "active" || (prod.Currency != "" && prod.Currency != currency) || (prod.Currency == "" && currency != "LAK") {
					return errors.New("check price and currency")
				}
				unitPrice = *price
			}
			if !strict && prod.Variants != "" && prod.Variants != "[]" {
				return errors.New("use updated order checkout for variant products")
			}
			if unitPrice <= 0 && prod.SalePrice != nil {
				unitPrice = *prod.SalePrice
			}

			itemTotal := unitPrice * float64(itemIn.Quantity)
			subtotal += itemTotal

			unitCost := 0.0
			costSource := "unknown"
			if prod.Cost != nil && (prod.Currency == "" && currency == "LAK" || prod.Currency == currency) {
				unitCost = *prod.Cost
				costSource = "catalog"
			}
			itemTotalCost := unitCost * float64(itemIn.Quantity)
			totalProductCost += itemTotalCost
			calcPackagingCost += prod.PackagingCost * float64(itemIn.Quantity)
			calcStoreShippingCost += prod.ShippingCostStore

			orderItems = append(orderItems, database.OrderItemModel{
				ID:              uuid.NewString(),
				OrderID:         orderID,
				ProductID:       prod.ID,
				ProductCode:     prod.Code,
				ProductName:     prod.Name,
				ProductImage:    prod.ImageUrl,
				Color:           itemIn.Color,
				Size:            itemIn.Size,
				Quantity:        itemIn.Quantity,
				UnitPrice:       unitPrice,
				TotalPrice:      itemTotal,
				WeightKg:        prod.Weight,
				PackageLengthCM: prod.PackageLengthCM,
				PackageWidthCM:  prod.PackageWidthCM,
				PackageHeightCM: prod.PackageHeightCM,
				CostSource:      costSource,
				CostPrice:       unitCost,
				TotalCost:       itemTotalCost,
			})

			// 3. Deduct stock from specific warehouse
			var whStock database.WarehouseStockModel
			whStockErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id = ? AND product_id = ? AND warehouse_id = ?", accountID, prod.ID, warehouseID).First(&whStock).Error
			if errors.Is(whStockErr, gorm.ErrRecordNotFound) {
				return errors.New("warehouse stock missing")
			} else if whStockErr == nil {
				if whStock.Quantity < int64(itemIn.Quantity) {
					return errors.New("insufficient warehouse stock")
				}
				// Before the stock deduction, consume the same SKU/warehouse cost pool.
				// An incomplete pool must not fall back to an invented zero cost.
				var tracked int64
				if err := tx.Model(&database.PurchaseSKUCost{}).Where("account_id=? AND warehouse_id=? AND product_id=? AND sku=?", accountID, warehouseID, prod.ID, skuKey(itemIn.Color, itemIn.Size)).Count(&tracked).Error; err != nil {
					return err
				}
				if tracked > 0 {
					amount, err := ConsumePurchaseSKUCost(tx, prod, whStock, itemIn.Color, itemIn.Size, currency, int64(itemIn.Quantity))
					if err != nil {
						return err
					}
					totalProductCost -= itemTotalCost
					itemTotalCost = 0
					unitCost = 0
					costSource = "unknown"
					if amount != nil && monetaryScale(currency) > 0 {
						itemTotalCost = float64(*amount) / float64(monetaryScale(currency))
						unitCost = itemTotalCost / float64(itemIn.Quantity)
						costSource = "weighted_purchase"
					}
					totalProductCost += itemTotalCost
					current := &orderItems[len(orderItems)-1]
					current.TotalCost = itemTotalCost
					current.CostPrice = unitCost
					current.CostSource = costSource
				}
				if costSource == "unknown" {
					costKnown = false
				}
				skuStock, e := moveLocationSKU(tx, prod, whStock, itemIn.Color, itemIn.Size, -int64(itemIn.Quantity))
				if e != nil {
					return e
				}
				if skuStock != "" {
					if e := tx.Model(&whStock).Update("sku_stock", skuStock).Error; e != nil {
						return e
					}
				}

				if updateStockErr := tx.Model(&whStock).Updates(map[string]any{
					"quantity":   gorm.Expr("quantity - ?", itemIn.Quantity),
					"updated_at": time.Now(),
				}).Error; updateStockErr != nil {
					return updateStockErr
				}
				if err := movement(tx, accountID, prod.ID, warehouseID, in.CreatorID, uuid.NewString(), "order_created", orderID, skuKey(itemIn.Color, itemIn.Size), -int64(itemIn.Quantity), whStock.Quantity-int64(itemIn.Quantity)); err != nil {
					return err
				}
			} else {
				return whStockErr
			}

			// 4. Deduct total product quantity
			if prod.Quantity != nil {
				newTot := *prod.Quantity - int64(itemIn.Quantity)
				if err := tx.Model(&prod).Update("quantity", newTot).Error; err != nil {
					return err
				}
			}
		}

		if strict && in.Discount > subtotal+in.ShippingFee {
			return errors.New("discount exceeds subtotal")
		}
		totalAmount := subtotal + in.ShippingFee - in.Discount
		if totalAmount < 0 {
			totalAmount = 0
		}

		var cashReceived, changeAmount *float64
		if in.CashReceived != nil {
			if !in.POS || in.PaymentMethod != "cash" || math.IsNaN(*in.CashReceived) || math.IsInf(*in.CashReceived, 0) || math.Round(*in.CashReceived*100) < math.Round(totalAmount*100) || *in.CashReceived < 0 {
				return errors.New("cash tender is less than total or invalid")
			}
			tender := math.Round(*in.CashReceived*100) / 100
			change := math.Round((tender-totalAmount)*100) / 100
			cashReceived = &tender
			changeAmount = &change
		}

		var leadIDPtr *string
		if in.LeadID != "" {
			leadIDPtr = &in.LeadID
		}

		if quick && in.RememberDestination && leadIDPtr == nil {
			var rows []database.LeadModel
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND page_id=? AND sender_id=?", accountID, in.PageID, in.SenderID).Limit(2).Find(&rows).Error; err != nil {
				return err
			}
			if len(rows) > 1 {
				return errors.New("ambiguous customer; select a Page")
			}
			if len(rows) == 1 {
				leadIDPtr = &rows[0].ID
			} else {
				if platform == "" || platform == "ambiguous" {
					return errors.New("customer channel unavailable")
				}
				lead := database.LeadModel{ID: uuid.NewString(), AccountID: accountID, PageID: in.PageID, SenderID: in.SenderID, SourceType: "message", Status: "new", AlertRead: true}
				if e := tx.Omit("ProductID", "AssignedUserID").Create(&lead).Error; e != nil {
					return e
				}
				leadIDPtr = &lead.ID
			}
		}
		adID := strings.TrimSpace(in.AdID)
		campaignID := strings.TrimSpace(in.CampaignID)
		if leadIDPtr != nil {
			var lead database.LeadModel
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND account_id = ?", *leadIDPtr, accountID).First(&lead).Error; err != nil {
				return fmt.Errorf("resolve order lead: %w", err)
			}
			if in.invite != nil && lead.Status == "purchased" {
				return unavailable
			}
			if quick && (lead.SenderID != in.SenderID || lead.PageID != in.PageID) {
				return errors.New("lead mismatch")
			}
			if quick && platform == "" {
				// Existing account/page relation must never be guessed from a sender ID.
				var wa, fb int64
				if err := tx.Model(&database.MetaWhatsAppConnectionModel{}).Where("account_id=? AND phone_number_id=?", accountID, in.PageID).Count(&wa).Error; err != nil {
					return err
				}
				if err := tx.Model(&database.MetaPageTokenModel{}).Where("account_id=? AND page_id=?", accountID, in.PageID).Count(&fb).Error; err != nil {
					return err
				}
				if wa > 0 && fb == 0 {
					platform = "whatsapp"
				} else if fb > 0 && wa == 0 {
					platform = "facebook"
				}
			}

			if lead.SourceType == "ad" && lead.SourceID != "" {
				id, err := binding(tx, lead)
				if err != nil {
					return err
				}
				boundIncluded := false
				for _, item := range in.Items {
					if id != "" && item.ProductID == id {
						boundIncluded = true
						break
					}
				}
				if boundIncluded {
					verified = lead.SourceID
					var evidence database.AdEvidence
					if err := tx.Where("account_id=? AND ad_id=?", accountID, verified).Take(&evidence).Error; err == nil {
						adAccount, campaign, adSet = evidence.AdAccount, evidence.Campaign, evidence.AdSet
					} else if !errors.Is(err, gorm.ErrRecordNotFound) {
						return err
					} else {
						var snapshot database.SpendSnapshot
						if err := tx.Where("account_id=? AND ad_id=?", accountID, verified).Take(&snapshot).Error; err == nil {
							adAccount = snapshot.AdAccount
							campaign = snapshot.Campaign
							adSet = snapshot.AdSet
						} else if !errors.Is(err, gorm.ErrRecordNotFound) {
							return err
						}
					}
				}
			}
			if lead.SourceType == "ad" && adID == "" && !quick {
				adID = lead.SourceID
			} else if lead.SourceType == "campaign" && campaignID == "" {
				campaignID = lead.SourceID
			}
		}

		if quick && platform == "" {
			return errors.New("customer channel unavailable; select the correct Page or WhatsApp conversation")
		}
		if quick || verified != "" {
			adID = verified
			if campaign != "" {
				campaignID = campaign
			}
		}
		if in.invite != nil && (verified != in.invite.AdID || !time.Now().Before(in.invite.Expires)) {
			return unavailable
		}
		isCOD := strings.EqualFold(strings.TrimSpace(in.PaymentMethod), "cod")
		prepaidAmount := 0.0
		codAmount := 0.0
		if isCOD {
			codAmount = totalAmount
		} else if payStatus == "paid" {
			prepaidAmount = totalAmount
		}

		finalPkgCost := calcPackagingCost
		if in.PackagingCost != nil {
			finalPkgCost = *in.PackagingCost
		}
		finalStoreShipCost := calcStoreShippingCost
		if in.StoreShippingCost != nil {
			finalStoreShipCost = *in.StoreShippingCost
		}
		totalVariableCost := totalProductCost + finalPkgCost + finalStoreShipCost
		netProfitBeforeAds := totalAmount - totalVariableCost

		reference, _ := branch["carrier_reference_price"].(*float64)
		orderRow := database.OrderModel{
			ShippingOriginBranchID: in.ShippingOriginBranchID, ShippingOriginBranchName: originName,
			CarrierCategoryID: in.CarrierCategoryID, CarrierCategoryTitle: branch["carrier_category_title"].(string), CarrierReferencePrice: reference,
			BranchID: in.BranchID, BranchName: branch["branch_name"].(string), BranchAddress: branch["branch_address"].(string), BranchProvinceID: branch["branch_province_id"].(string),
			CreatorID: in.CreatorID, Origin: origin, CustomerPlatform: platform,
			RequestKey: key, Fingerprint: fingerprint, StatusToken: &token, CostKnown: costKnown, VerifiedAd: verified, AdAccount: adAccount, AdSet: adSet,
			ID:              orderID,
			AccountID:       accountID,
			OrderNumber:     orderNumber,
			LeadID:          leadIDPtr,
			AdID:            adID,
			CampaignID:      campaignID,
			SenderID:        strings.TrimSpace(in.SenderID),
			PageID:          strings.TrimSpace(in.PageID),
			WarehouseID:     warehouseID,
			CustomerName:    strings.TrimSpace(in.CustomerName),
			CustomerPhone:   strings.TrimSpace(in.CustomerPhone),
			CustomerAddress: strings.TrimSpace(in.CustomerAddress),
			Subtotal:        subtotal,
			Discount:        in.Discount,
			ShippingFee:     in.ShippingFee,
			TotalAmount:     totalAmount,
			CashReceived:    cashReceived, ChangeAmount: changeAmount,
			ProductCost:        totalProductCost,
			PackagingCost:      finalPkgCost,
			StoreShippingCost:  finalStoreShipCost,
			TotalVariableCost:  totalVariableCost,
			NetProfitBeforeAds: netProfitBeforeAds,
			IsCOD:              isCOD,
			PrepaidAmount:      prepaidAmount,
			CODAmount:          codAmount,
			CODTransferStatus:  "pending",
			Currency:           currency,
			PaymentStatus:      payStatus,
			PaymentMethod:      strings.TrimSpace(in.PaymentMethod),
			FulfillmentStatus:  fulStatus,
			DeliveryCourier:    strings.TrimSpace(in.DeliveryCourier),
			DeliveryTracking:   strings.TrimSpace(in.DeliveryTracking),
			Notes:              strings.TrimSpace(in.Notes),
			FacebookLeadSent:   false,
			CreatedAt:          time.Now(),
			UpdatedAt:          time.Now(),
		}

		if _, err := uuid.Parse(in.CreatorID); err == nil {
			var rate database.StaffCommissionRate
			found := tx.Where("account_id=? AND staff_id=? AND effective_at<=?", accountID, in.CreatorID, orderRow.CreatedAt).Order("effective_at DESC, created_at DESC").Take(&rate).Error
			if found == nil {
				bps := rate.BPS
				orderRow.CommissionBPS = &bps
			} else if !errors.Is(found, gorm.ErrRecordNotFound) {
				return found
			}
		}
		if in.AutoSendConfirmation && quick && in.invite == nil && (orderRow.CustomerPlatform == "facebook" || orderRow.CustomerPlatform == "whatsapp") && orderRow.SenderID != "" && orderRow.PageID != "" {
			orderRow.OrderNoticeState = "pending"
			orderRow.OrderNoticeText = orderConfirmationMessage(orderRow, orderItems)
		}
		if err := tx.Create(&orderRow).Error; err != nil {
			return err
		}
		if err := tx.Create(&database.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: accountID, ActorID: in.CreatorID, Action: "order_created", TargetID: orderID, Detail: origin}).Error; err != nil {
			return err
		}
		if in.POS && orderRow.TotalAmount > 0 {
			scale := monetaryScale(currency)
			minor := int64(math.Round(orderRow.TotalAmount * float64(scale)))
			if minor <= 0 || minor > 1e13 || math.Abs(float64(minor)-orderRow.TotalAmount*float64(scale)) > 0.00001 {
				return ErrMoneyEvidence
			}
			reference := "pos:" + orderRow.ID
			if in.PaymentMethod == "transfer" {
				reference = in.PaymentReference
			}
			receipt := database.MoneyEvent{ID: uuid.NewString(), AccountID: accountID, CreatorID: in.CreatorID, Kind: "receipt", Reference: reference, OrderID: &orderRow.ID, Method: in.PaymentMethod, Currency: currency, AmountMinor: minor, OccurredAt: orderRow.CreatedAt, Fingerprint: fingerprint, Note: "Confirmed POS checkout"}
			if err := tx.Create(&receipt).Error; err != nil {
				return err
			}
		}
		if u.push != nil {
			if e := u.push.Enqueue(tx, accountID, orderID); e != nil {
				return e
			}
		}

		if quick && leadIDPtr != nil {
			leadUpdates := map[string]any{"name": orderRow.CustomerName, "phone": orderRow.CustomerPhone, "address": orderRow.CustomerAddress, "status": "purchased", "follow_up_enabled": false}
			if in.RememberDestination {
				leadUpdates["default_anousith_branch_id"] = orderRow.BranchID
				leadUpdates["default_anousith_branch_name"] = orderRow.BranchName
			}
			if err := tx.Model(&database.LeadModel{}).Where("id=? AND account_id=? AND sender_id=? AND page_id=?", *leadIDPtr, accountID, in.SenderID, in.PageID).Updates(leadUpdates).Error; err != nil {
				return err
			}
		}
		for i := range orderItems {
			if err := tx.Create(&orderItems[i]).Error; err != nil {
				return err
			}
		}

		callbackCompleted = true
		return nil
	})

	if err != nil {
		if callbackCompleted {
			return nil, fmt.Errorf("%w: %v", ErrOrderOutcomeUnknown, err)
		}
		return nil, err
	}

	// 5. Load complete order with preloads. The transaction is already committed.
	if replay != "" {
		order, err := u.GetOrder(ctx, accountID, replay)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrOrderOutcomeUnknown, err)
		}
		return order, nil
	}
	order, err := u.GetOrder(ctx, accountID, orderID)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOrderOutcomeUnknown, err)
	}
	if !strict && u.leads != nil {

		// 6. Update or link Lead in CRM
		senderOrPhone := in.SenderID
		if senderOrPhone == "" {
			senderOrPhone = in.CustomerPhone
		}
		if senderOrPhone != "" {
			memo := fmt.Sprintf("[Order %s] ຍອດລວມ: %.2f %s · ສະຖານະ: %s", orderNumber, order.TotalAmount, order.Currency, order.FulfillmentStatus)
			statusVal := "purchased"
			_, _ = u.leads.UpdateLeadDetails(ctx, accountID, senderOrPhone, LeadDetailsInput{
				Name:    &in.CustomerName,
				Phone:   &in.CustomerPhone,
				Address: &in.CustomerAddress,
				Status:  &statusVal,
				Notes:   &memo,
				Tags:    nil, // tag update handled in leads
			})
		}

	}
	if !in.POS && !manualStrict && u.leads != nil && (!quick || payStatus == "paid") {
		// 7. Dispatch Meta CAPI (Purchase event)
		go func() {
			bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()

			var targetLead database.LeadModel
			if in.LeadID != "" {
				_ = u.db.WithContext(bgCtx).Where("id = ? AND account_id = ?", in.LeadID, accountID).First(&targetLead).Error
			} else if in.SenderID != "" {
				_ = u.db.WithContext(bgCtx).Where("account_id = ? AND page_id=? AND sender_id = ?", accountID, in.PageID, in.SenderID).First(&targetLead).Error
			}

			if targetLead.ID == "" {
				targetLead = database.LeadModel{
					ID:         order.ID,
					AccountID:  accountID,
					PageID:     order.PageID,
					SenderID:   order.SenderID,
					Name:       order.CustomerName,
					Phone:      order.CustomerPhone,
					Address:    order.CustomerAddress,
					SourceType: "order",
					Status:     "purchased",
				}
			}

			if u.leads.sendCAPI(bgCtx, targetLead, "Purchase") {
				_ = u.db.WithContext(bgCtx).Model(&database.OrderModel{}).
					Where("id = ? AND account_id = ?", order.ID, accountID).Update("facebook_lead_sent", true).Error
			}
		}()

	}
	// 8. Broadcast SSE notification for instant frontend refresh
	if u.stream != nil {
		u.stream.Broadcast(accountID, ChatEvent{
			AccountID:  accountID,
			PageID:     order.PageID,
			SenderID:   order.SenderID,
			SenderName: order.CustomerName,
			Message:    fmt.Sprintf("⚡ ອໍເດີໃໝ່ %s: %.2f %s", order.OrderNumber, order.TotalAmount, order.Currency),
			Type:       "order_created",
			Timestamp:  fmt.Sprintf("%d", time.Now().UnixMilli()),
			Platform:   "system",
		})
	}

	return order, nil
}

func (u *Orders) UpdateOrderStatus(ctx context.Context, accountID, id string, in UpdateOrderStatusInput) (*database.OrderModel, error) {
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope, scopeErr := requestWarehouseScope(ctx, tx, accountID, true)
		if scopeErr != nil {
			return scopeErr
		}
		var order database.OrderModel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Items").
			Where("id = ? AND account_id = ?", id, accountID).First(&order).Error; err != nil {
			return err
		}

		if err := scope.Require(order.WarehouseID); err != nil {
			return err
		}

		// Legacy imported shipments can already have a verified registry even if
		// the old application did not persist carrier_sync_state.
		if order.CarrierSyncState == "" && (in.FulfillmentStatus != nil && strings.TrimSpace(*in.FulfillmentStatus) != order.FulfillmentStatus || in.ShipmentDraft != nil || in.DeliveryTracking != nil && strings.TrimSpace(*in.DeliveryTracking) != order.DeliveryTracking || in.DeliveryCourier != nil && strings.TrimSpace(*in.DeliveryCourier) != order.DeliveryCourier) {
			var shipmentCount int64
			if err := tx.Model(&database.AnousithShipment{}).Where("account_id=? AND order_id=?", accountID, id).Count(&shipmentCount).Error; err != nil {
				return err
			}
			if shipmentCount > 0 {
				return errors.New("verified shipment already exists; reconcile before changing shipment")
			}
		}
		if order.CarrierSyncState != "" && (in.ShipmentDraft != nil || in.BranchID != nil && *in.BranchID != order.BranchID || in.CarrierCategoryID != nil && *in.CarrierCategoryID != order.CarrierCategoryID || in.DeliveryCourier != nil && *in.DeliveryCourier != order.DeliveryCourier || in.DeliveryTracking != nil && *in.DeliveryTracking != order.DeliveryTracking) {
			return errors.New("carrier submission is recorded; reconcile before changing shipment")
		}
		// Provider-owned fulfillment can't be advanced by an operator's manual PATCH.
		if in.FulfillmentStatus != nil && strings.TrimSpace(*in.FulfillmentStatus) != order.FulfillmentStatus {
			next := strings.TrimSpace(*in.FulfillmentStatus)
			auto := order.DeliveryCourier == "Anousith Express" || in.DeliveryCourier != nil && strings.TrimSpace(*in.DeliveryCourier) == "Anousith Express"
			if auto && (order.CarrierSyncState != "" || next == "shipping" || next == "delivered" || next == "returned") {
				return errors.New("Anousith must confirm shipment status; use carrier sync")
			}
		}
		if in.FulfillmentStatus != nil && *in.FulfillmentStatus == "cancelled" && order.FulfillmentStatus != "cancelled" {
			// Cancellation must never restock goods already physically handed over,
			// or void a shipment or merchant advance without verified provider evidence.
			if carrierHandedOff(order) || order.FulfillmentStatus != "pending" && order.FulfillmentStatus != "confirmed" {
				return errors.New("physical fulfillment already started; record return and refund separately")
			}
			if order.CarrierSyncState != "" || order.CarrierSubmittedAt != nil || order.CarrierParcelID != "" || order.DeliveryCourier == "Anousith Express" && order.DeliveryTracking != "" {
				return errors.New("cancel carrier parcel before cancelling order")
			}
			if order.CODMerchantAdvanceLAK > 0 || order.CODRecordedGrossLAK > 0 || order.CODRecordedNetLAK > 0 {
				return ErrRemittanceConflict
			}
		}
		if order.CODRecordedGrossLAK > 0 {
			if in.CODTransferStatus != nil && strings.TrimSpace(*in.CODTransferStatus) != order.CODTransferStatus ||
				in.PaymentStatus != nil && *in.PaymentStatus != order.PaymentStatus ||
				in.PaymentMethod != nil && *in.PaymentMethod != order.PaymentMethod ||
				in.FulfillmentStatus != nil && *in.FulfillmentStatus != order.FulfillmentStatus {
				return ErrRemittanceConflict
			}
		}
		oldFulStatus := order.FulfillmentStatus
		updates := map[string]any{"updated_at": time.Now()}

		if in.FulfillmentStatus != nil {
			switch *in.FulfillmentStatus {
			case "confirmed", "pending", "shipping", "delivered", "returned", "cancelled":
			default:
				return errors.New("invalid status")
			}
			if (oldFulStatus == "cancelled" || oldFulStatus == "returned") && *in.FulfillmentStatus != oldFulStatus {
				return errors.New("terminal status")
			}
		}
		if in.PaymentStatus != nil && *in.PaymentStatus != "paid" && *in.PaymentStatus != "unpaid" && *in.PaymentStatus != "refunded" {
			return errors.New("invalid payment")
		}
		for k, v := range map[string]*float64{"actual_shipping": in.ActualShipping, "fees": in.Fees, "return_fee": in.ReturnFee} {
			if v != nil {
				if *v < 0 {
					return errors.New("negative fee")
				}
				updates[k] = *v
			}
		}
		courier := order.DeliveryCourier
		if in.DeliveryCourier != nil {
			courier = strings.TrimSpace(*in.DeliveryCourier)
		}
		branchID := order.BranchID
		if courier != "Anousith Express" {
			branchID = ""
		}
		if in.BranchID != nil {
			branchID = *in.BranchID
		}
		category := order.CarrierCategoryID
		if courier != "Anousith Express" {
			category = ""
		}
		if in.CarrierCategoryID != nil {
			category = *in.CarrierCategoryID
		}
		if branchID != order.BranchID || category != order.CarrierCategoryID || (branchID != "" || category != "") && courier != "Anousith Express" {
			fields, e := branchFields(tx, accountID, courier, branchID, category)
			if e != nil {
				return e
			}
			for key, value := range fields {
				updates[key] = value
			}
		}
		if in.RememberOrigin && in.ShipmentDraft == nil {
			return errors.New("origin default requires a validated shipment draft")
		}
		if in.ShipmentDraft != nil {
			if in.ActualShipping != nil || in.Fees != nil || in.LabelURL != nil || in.PaymentStatus != nil || in.FulfillmentStatus != nil || in.DeliveryTracking != nil || in.Notes != nil || in.ReturnFee != nil || in.CODTransferStatus != nil || order.DeliveryTracking != "" || (order.FulfillmentStatus != "pending" && order.FulfillmentStatus != "confirmed") {
				return errors.New("draft requires an unshipped order and a separate save")
			}
			d := *in.ShipmentDraft
			d.Recipient = strings.TrimSpace(d.Recipient)
			d.ParcelName = strings.TrimSpace(d.ParcelName)
			if courier != "Anousith Express" || branchID == "" || category == "" || d.OriginBranchID == "" || d.Recipient == "" || len(d.Recipient) > 600 || d.ParcelName == "" || len(d.ParcelName) > 1200 || (!draftPhone.MatchString(d.Phone) || anousithSubscriber(d.Phone) == "") || in.PaymentMethod != nil || d.CODAmount < 0 || (d.COD && (order.Currency != "LAK" || d.CODAmount <= 0)) || (!d.COD && d.CODAmount != 0) {
				return errors.New("invalid domestic shipment draft")
			}
			for _, v := range []float64{d.WeightKg, d.WidthCM, d.LengthCM, d.HeightCM} {
				if v < 0 || v > 1000000 || category == "46" && v <= 0 {
					return errors.New("invalid parcel dimensions")
				}
			}
			// Replaying the same normalized local draft must not change updated_at or require a directory refresh.
			if saved := order.ShipmentDraft; saved != nil && !in.RememberOrigin && branchID == order.BranchID && category == order.CarrierCategoryID && courier == order.DeliveryCourier {
				d.OriginBranchName, d.OriginProvinceID, d.State = saved.OriginBranchName, saved.OriginProvinceID, "draft"
				if d == *saved {
					return nil
				}
			}
			origin, e := branchFields(tx, accountID, courier, d.OriginBranchID, "")
			if e != nil {
				return e
			}
			dest, e := branchFields(tx, accountID, courier, branchID, category)
			if e != nil {
				return e
			}
			for key, value := range dest {
				updates[key] = value
			}
			d.OriginBranchName = origin["branch_name"].(string)
			d.OriginProvinceID = origin["branch_province_id"].(string)
			updates["shipping_origin_branch_id"] = d.OriginBranchID
			updates["shipping_origin_branch_name"] = d.OriginBranchName
			if in.RememberOrigin {
				r := tx.Model(&database.WarehouseModel{}).Where("id=? AND account_id=?", order.WarehouseID, accountID).Updates(map[string]any{"default_anousith_origin_id": d.OriginBranchID, "default_anousith_origin_name": d.OriginBranchName})
				if r.Error != nil {
					return r.Error
				}
				if r.RowsAffected != 1 {
					return errors.New("warehouse unavailable")
				}
			}
			d.State = "draft"
			raw, e := json.Marshal(d)
			if e != nil {
				return e
			}
			updates["shipment_draft"] = string(raw)
		} else if courier != "Anousith Express" || branchID != order.BranchID || category != order.CarrierCategoryID {
			updates["shipment_draft"] = nil
			if courier != "Anousith Express" {
				updates["shipping_origin_branch_id"] = ""
				updates["shipping_origin_branch_name"] = ""
			}
		}
		if err := applyShipment(manualCarrier{}, order, in, updates); err != nil {
			return err
		}
		// Reconcile payment facts regardless of whether the method or status
		// changed. An unpaid transfer is not revenue received; COD is separate.
		if in.PaymentStatus != nil || in.PaymentMethod != nil {
			payStatus, pm := order.PaymentStatus, order.PaymentMethod
			if in.PaymentStatus != nil {
				payStatus = strings.TrimSpace(*in.PaymentStatus)
				updates["payment_status"] = payStatus
			}
			if in.PaymentMethod != nil {
				pm = strings.TrimSpace(*in.PaymentMethod)
				updates["payment_method"] = pm
			}
			isCOD := strings.EqualFold(pm, "cod")
			if isCOD != order.IsCOD && (order.CarrierSyncState != "" || order.DeliveryTracking != "") {
				return errors.New("cannot change COD after carrier submission")
			}
			if isCOD != order.IsCOD && order.ShipmentDraft != nil {
				updates["shipment_draft"] = nil
			}
			updates["is_cod"] = isCOD
			if isCOD {
				updates["cod_amount"] = order.TotalAmount
				updates["prepaid_amount"] = 0.0
			} else {
				prepaid := 0.0
				if payStatus == "paid" {
					prepaid = order.TotalAmount
				}
				updates["prepaid_amount"] = prepaid
				updates["cod_amount"] = 0.0
				if order.IsCOD {
					updates["cod_transfer_status"] = "pending"
				}
			}
		}
		if in.FulfillmentStatus != nil && strings.TrimSpace(*in.FulfillmentStatus) != "" {
			updates["fulfillment_status"] = strings.TrimSpace(*in.FulfillmentStatus)
		}
		if in.Notes != nil {
			updates["notes"] = strings.TrimSpace(*in.Notes)
		}
		// Persist the same cost basis that the profit report actually uses.
		if in.ReturnFee != nil || in.ActualShipping != nil || in.Fees != nil {
			shipping, fees, returnFee := order.StoreShippingCost, 0.0, order.ReturnFee
			if order.ActualShipping != nil {
				shipping = *order.ActualShipping
			}
			if order.Fees != nil {
				fees = *order.Fees
			}
			if in.ActualShipping != nil {
				shipping = *in.ActualShipping
			}
			if in.Fees != nil {
				fees = *in.Fees
			}
			if in.ReturnFee != nil {
				returnFee = *in.ReturnFee
			}
			totVar := order.ProductCost + order.PackagingCost + shipping + fees + returnFee
			updates["total_variable_cost"] = totVar
			updates["net_profit_before_ads"] = order.TotalAmount - totVar
		}
		if in.CODTransferStatus != nil {
			status := strings.TrimSpace(*in.CODTransferStatus)
			switch status {
			case "pending", "settled", "transferred", "partial":
			default:
				return ErrRemittance
			}
			updates["cod_transfer_status"] = status
		}

		// Keep cancellation and stock restoration in the same transaction.
		if updates["fulfillment_status"] == "cancelled" && oldFulStatus != "cancelled" && order.ExternalStockMode != "already_accounted" {
			if oldFulStatus != "pending" && oldFulStatus != "confirmed" {
				return errors.New("physical fulfillment already started; record return and refund separately")
			}
			for _, item := range order.Items {
				if order.RequestKey != nil {
					var p database.ProductModel
					if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", accountID, item.ProductID).First(&p).Error; err != nil {
						return err
					}
					var row database.WarehouseStockModel
					if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND product_id=? AND warehouse_id=?", accountID, item.ProductID, order.WarehouseID).First(&row).Error; e != nil {
						return e
					}
					if e := RestorePurchaseSKUCost(tx, p, row, item, order.Currency, 0, int64(item.Quantity)); e != nil {
						return e
					}
					sku, e := moveLocationSKU(tx, p, row, item.Color, item.Size, int64(item.Quantity))
					if e != nil {
						return e
					}
					if sku != "" {
						if e := tx.Model(&row).Update("sku_stock", sku).Error; e != nil {
							return e
						}
					}
					if _, err := adjustVariant(tx, p, item.Color, item.Size, item.Quantity); err != nil {
						return err
					}
					if e := movement(tx, accountID, item.ProductID, order.WarehouseID, in.ActorID, uuid.NewString(), "order_cancelled", order.ID, skuKey(item.Color, item.Size), int64(item.Quantity), row.Quantity+int64(item.Quantity)); e != nil {
						return e
					}
				}
				if err := tx.Model(&database.ProductModel{}).
					Where("id = ? AND account_id = ? AND quantity IS NOT NULL", item.ProductID, accountID).
					Update("quantity", gorm.Expr("quantity + ?", item.Quantity)).Error; err != nil {
					return err
				}
				if err := tx.Model(&database.WarehouseStockModel{}).
					Where("account_id = ? AND product_id = ? AND warehouse_id = ?", accountID, item.ProductID, order.WarehouseID).
					Update("quantity", gorm.Expr("quantity + ?", item.Quantity)).Error; err != nil {
					return err
				}
			}
		}

		if e := tx.Model(&order).Updates(updates).Error; e != nil {
			return e
		}
		if in.ActorID != "" {
			detail := "order fields updated"
			if in.FulfillmentStatus != nil {
				detail = "fulfillment: " + *in.FulfillmentStatus
			}
			if in.PaymentStatus != nil {
				detail += "; payment: " + *in.PaymentStatus
			}
			if e := tx.Create(&database.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: accountID, ActorID: in.ActorID, Action: "order_status_updated", TargetID: order.ID, Detail: detail}).Error; e != nil {
				return e
			}
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	return u.GetOrder(ctx, accountID, id)
}

// Posted sales are durable evidence for stock, cash and order history.
var ErrOrderDeletionRequiresCancellation = errors.New("issued order cannot be deleted; cancel eligible order or record a return")

func (u *Orders) DeleteOrder(ctx context.Context, accountID, id string) error {
	return u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope, err := requestWarehouseScope(ctx, tx, accountID, true)
		if err != nil {
			return err
		}
		var order database.OrderModel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND account_id=?", id, accountID).First(&order).Error; err != nil {
			return err
		}
		if err := scope.Require(order.WarehouseID); err != nil {
			return err
		}
		// Do not delete even legacy orders without a request key. Their stock,
		// receipt, history and carrier records can still be linked.
		return ErrOrderDeletionRequiresCancellation
	})
}
