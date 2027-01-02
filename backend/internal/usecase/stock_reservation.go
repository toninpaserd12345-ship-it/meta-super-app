package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrStockHeld = errors.New("stock reserved by another draft or insufficient available stock")
var ErrReservation = errors.New("draft reservation expired or changed; return to products and renew")

const stockHoldDuration = 15 * time.Minute

type StockHoldItem struct {
	ProductID string `json:"productId"`
	Color     string `json:"color"`
	Size      string `json:"size"`
	Quantity  int64  `json:"quantity"`
}
type StockHoldInput struct {
	RequestKey  string          `json:"requestKey"`
	WarehouseID string          `json:"warehouseId"`
	Items       []StockHoldItem `json:"items"`
}

func canonicalStockHold(items []StockHoldItem) ([]db.StockReservationLine, string, error) {
	if len(items) == 0 || len(items) > 30 {
		return nil, "", ErrReservation
	}
	type key struct{ product, sku string }
	quantities := map[key]int64{}
	for _, i := range items {
		p, e := uuid.Parse(i.ProductID)
		if e != nil || i.Quantity <= 0 || i.Quantity > 1000000 || len(i.Color) > 200 || len(i.Size) > 200 {
			return nil, "", ErrReservation
		}
		k := key{p.String(), skuKey(i.Color, i.Size)}
		quantities[k] += i.Quantity
		if quantities[k] > 1000000 {
			return nil, "", ErrReservation
		}
	}
	lines := make([]db.StockReservationLine, 0, len(quantities))
	for k, q := range quantities {
		lines = append(lines, db.StockReservationLine{ProductID: k.product, SKU: k.sku, Quantity: q})
	}
	sort.Slice(lines, func(i, j int) bool {
		if lines[i].ProductID == lines[j].ProductID {
			return lines[i].SKU < lines[j].SKU
		}
		return lines[i].ProductID < lines[j].ProductID
	})
	raw, _ := json.Marshal(lines)
	return lines, fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}
func activeHoldQuery(tx *gorm.DB, a, w, p string) *gorm.DB {
	q := tx.Table("stock_reservation_lines AS l").Joins("JOIN stock_reservations AS h ON h.id=l.reservation_id").Where("h.account_id=? AND h.state='active' AND h.expires_at>CURRENT_TIMESTAMP", a)
	if w != "" {
		q = q.Where("h.warehouse_id=?", w)
	}
	if p != "" {
		q = q.Where("l.product_id=?", p)
	}
	return q
}
func reservedSKU(tx *gorm.DB, a, w, p string) (map[string]int64, error) {
	var rows []struct {
		SKU      string
		Quantity int64
	}
	e := activeHoldQuery(tx, a, w, p).Select("l.sku, SUM(l.quantity) AS quantity").Group("l.sku").Scan(&rows).Error
	out := map[string]int64{}
	for _, r := range rows {
		out[r.SKU] = r.Quantity
	}
	return out, e
}
func reservationLock(tx *gorm.DB, a, id string) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "stock-hold:"+a+":"+id).Error
}
func stockHoldAudit(tx *gorm.DB, a, actor, id, action, detail string) error {
	return tx.Create(&db.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: a, ActorID: actor, Action: action, TargetID: id, Detail: detail}).Error
}
func (u *Inventory) HoldStock(ctx context.Context, a, actor string, in StockHoldInput) (db.StockReservation, error) {
	out := db.StockReservation{}
	id, e := uuid.Parse(in.RequestKey)
	if e != nil || actor == "" {
		return out, ErrReservation
	}
	whID, e := uuid.Parse(in.WarehouseID)
	if e != nil {
		return out, ErrReservation
	}
	lines, fp, e := canonicalStockHold(in.Items)
	if e != nil {
		return out, e
	}
	e = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := requireRequestWarehouses(ctx, tx, a, whID.String()); e != nil {
			return e
		}
		if e := reservationLock(tx, a, id.String()); e != nil {
			return e
		}
		e := tx.Where("account_id=? AND id=?", a, id).Take(&out).Error
		if e == nil {
			if out.ActorID != actor || out.WarehouseID != whID.String() || out.Fingerprint != fp || out.State != "active" || !out.ExpiresAt.After(time.Now()) {
				return ErrReservation
			}
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		var wh db.WarehouseModel
		if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=? AND is_active=true", a, whID).Take(&wh).Error; e != nil {
			return ErrReservation
		}
		// Bound active drafts per workspace, serialized by warehouse lock for that location.
		var count int64
		if e = tx.Model(&db.StockReservation{}).Where("account_id=? AND warehouse_id=? AND state='active' AND expires_at>CURRENT_TIMESTAMP", a, whID).Count(&count).Error; e != nil {
			return e
		}
		if count >= 100 {
			return ErrReservation
		}
		for i := 0; i < len(lines); {
			pID := lines[i].ProductID
			var p db.ProductModel
			if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, pID).Take(&p).Error; e != nil {
				return ErrReservation
			}
			var row db.WarehouseStockModel
			if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND warehouse_id=? AND product_id=?", a, whID, pID).Take(&row).Error; e != nil {
				return ErrStockHeld
			}
			catalog, _, e := catalogCounts(p)
			if e != nil {
				return e
			}
			available := map[string]int64{skuKey("", ""): row.Quantity}
			if len(catalog) > 0 {
				available, e = locationSKU(tx, p, row, catalog)
				if e != nil {
					return e
				}
			}
			held, e := reservedSKU(tx, a, whID.String(), pID)
			if e != nil {
				return e
			}
			var wanted int64
			for i < len(lines) && lines[i].ProductID == pID {
				l := lines[i]
				q, ok := available[l.SKU]
				if !ok || !saleSKUEnabled(p, l.SKU) || q-held[l.SKU] < l.Quantity {
					return ErrStockHeld
				}
				wanted += l.Quantity
				lines[i].ReservationID = id.String()
				i++
			}
			if row.Quantity-countSum(held) < wanted {
				return ErrStockHeld
			}
		}
		out = db.StockReservation{ID: id.String(), AccountID: a, WarehouseID: whID.String(), ActorID: actor, Fingerprint: fp, State: "active", ExpiresAt: time.Now().Add(stockHoldDuration)}
		if e := tx.Create(&out).Error; e != nil {
			return e
		}
		if e := tx.Create(&lines).Error; e != nil {
			return e
		}
		return stockHoldAudit(tx, a, actor, out.ID, "stock_draft_held", out.WarehouseID)
	})
	return out, e
}
func (u *Inventory) ReleaseStock(ctx context.Context, a, actor, id string) error {
	parsed, e := uuid.Parse(id)
	if e != nil || actor == "" {
		return ErrReservation
	}
	id = parsed.String()
	return u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var h db.StockReservation
		if e := tx.Where("account_id=? AND id=? AND actor_id=?", a, id, actor).Take(&h).Error; e != nil {
			return ErrReservation
		}
		if e := requireRequestWarehouses(ctx, tx, a, h.WarehouseID); e != nil {
			return e
		}
		if e := reservationLock(tx, a, id); e != nil {
			return e
		}
		if e := tx.Where("account_id=? AND id=? AND actor_id=?", a, id, actor).Take(&h).Error; e != nil {
			return ErrReservation
		}
		if h.State == "released" || h.State == "consumed" {
			return nil
		}
		if e := tx.Model(&h).Update("state", "released").Error; e != nil {
			return e
		}
		return stockHoldAudit(tx, a, actor, id, "stock_draft_released", h.WarehouseID)
	})
}
func consumeStockReservation(tx *gorm.DB, a, actor, w, id, orderID string, items []CreateOrderItemInput) error {
	parsed, e := uuid.Parse(id)
	if e != nil || actor == "" {
		return ErrReservation
	}
	id = parsed.String()
	lines := make([]StockHoldItem, 0, len(items))
	for _, i := range items {
		lines = append(lines, StockHoldItem{ProductID: i.ProductID, Color: i.Color, Size: i.Size, Quantity: int64(i.Quantity)})
	}
	_, fp, e := canonicalStockHold(lines)
	if e != nil {
		return e
	}
	if e = reservationLock(tx, a, id); e != nil {
		return e
	}
	var h db.StockReservation
	if e = tx.Where("account_id=? AND id=? AND actor_id=? AND warehouse_id=? AND state='active' AND expires_at>CURRENT_TIMESTAMP", a, id, actor, w).Take(&h).Error; e != nil || h.Fingerprint != fp {
		return ErrReservation
	}
	// Must be in the same order transaction. Rollback restores the hold.
	if e = tx.Model(&h).Updates(map[string]any{"state": "consumed", "order_id": orderID}).Error; e != nil {
		return e
	}
	return stockHoldAudit(tx, a, actor, id, "stock_draft_consumed", orderID)
}
func assertReservedBalance(tx *gorm.DB, row db.WarehouseStockModel) error {
	held, e := reservedSKU(tx, row.AccountID, row.WarehouseID, row.ProductID)
	if e != nil {
		return e
	}
	if countSum(held) > row.Quantity {
		return ErrStockHeld
	}
	if len(held) == 0 {
		return nil
	}
	if row.SKUStock == "" {
		if len(held) != 1 || held[skuKey("", "")] > row.Quantity {
			return ErrStockHeld
		}
		return nil
	}
	var balances map[string]int64
	if e = json.Unmarshal([]byte(row.SKUStock), &balances); e != nil {
		return e
	}
	for k, q := range held {
		if balances[k] < q {
			return ErrStockHeld
		}
	}
	return nil
}
func annotateStockAvailability(ctx context.Context, tx *gorm.DB, rows []db.WarehouseStockModel) error {
	if len(rows) == 0 {
		return nil
	}
	products, warehouses := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		products[r.ProductID] = true
		warehouses[r.WarehouseID] = true
	}
	pp, ww := []string{}, []string{}
	for p := range products {
		pp = append(pp, p)
	}
	for w := range warehouses {
		ww = append(ww, w)
	}
	var totals []struct {
		WarehouseID, ProductID, SKU string
		Quantity                    int64
	}
	e := activeHoldQuery(tx.WithContext(ctx), rows[0].AccountID, "", "").Where("l.product_id IN ? AND h.warehouse_id IN ?", pp, ww).Select("h.warehouse_id,l.product_id,l.sku,SUM(l.quantity) AS quantity").Group("h.warehouse_id,l.product_id,l.sku").Scan(&totals).Error
	if e != nil {
		return e
	}
	type location struct{ w, p string }
	heldBy := map[location]map[string]int64{}
	for _, r := range totals {
		k := location{r.WarehouseID, r.ProductID}
		if heldBy[k] == nil {
			heldBy[k] = map[string]int64{}
		}
		heldBy[k][r.SKU] = r.Quantity
	}
	for i := range rows {
		row := &rows[i]
		held := heldBy[location{row.WarehouseID, row.ProductID}]
		q := max(0, row.Quantity-countSum(held))
		row.AvailableQuantity = &q
		if row.SKUStock != "" {
			var counts map[string]int64
			if e = json.Unmarshal([]byte(row.SKUStock), &counts); e != nil {
				return e
			}
			for k, n := range held {
				counts[k] = max(0, counts[k]-n)
			}
			raw, e := json.Marshal(counts)
			if e != nil {
				return e
			}
			row.AvailableSKUStock = string(raw)
		}
	}
	return nil
}
