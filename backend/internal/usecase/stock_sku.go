package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type SKUCount struct {
	Color    string `json:"color"`
	Size     string `json:"size"`
	Quantity int64  `json:"quantity"`
}
type StockAdjustment struct {
	WarehouseID string     `json:"warehouseId"`
	Reason      string     `json:"reason"`
	Note        string     `json:"note"`
	Quantity    int64      `json:"quantity"`
	Color       string     `json:"color"`
	Size        string     `json:"size"`
	Counts      []SKUCount `json:"counts"`
	RequestKey  string     `json:"requestKey"`
}

type stockAuditLine struct {
	SKU    string `json:"sku"`
	Before *int64 `json:"before,omitempty"`
	After  int64  `json:"after"`
	Delta  *int64 `json:"delta,omitempty"`
}
type stockAudit struct {
	Fingerprint string           `json:"fingerprint"`
	Lines       []stockAuditLine `json:"lines"`
}

func skuKey(color, size string) string {
	if color == "-" {
		color = ""
	}
	if size == "-" {
		size = ""
	}
	b, _ := json.Marshal([]string{color, size})
	return string(b)
}
func catalogCounts(p db.ProductModel) (map[string]int64, []map[string]any, error) {
	var entries []map[string]any
	if p.Variants != "" && json.Unmarshal([]byte(p.Variants), &entries) != nil {
		return nil, nil, errors.New("invalid product variants")
	}
	out := map[string]int64{}
	for _, v := range entries {
		c, _ := v["color"].(string)
		s, _ := v["size"].(string)
		q, ok := v["quantity"].(float64)
		k := skuKey(c, s)
		if !ok || q < 0 || q != float64(int64(q)) {
			return nil, nil, errors.New("invalid variant count")
		}
		if _, exists := out[k]; exists {
			return nil, nil, errors.New("duplicate variant")
		}
		out[k] = int64(q)
	}
	return out, entries, nil
}

// Closing a SKU affects selling only. Returns, inventory adjustments and
// historic order references still need the original physical SKU identity.
func saleSKUEnabled(p db.ProductModel, key string) bool {
	counts, rows, e := catalogCounts(p)
	if e != nil {
		return false
	}
	if len(counts) == 0 {
		return true
	}
	for _, v := range rows {
		c, _ := v["color"].(string)
		size, _ := v["size"].(string)
		if skuKey(c, size) == key {
			disabled, _ := v["disabled"].(bool)
			return !disabled
		}
	}
	return false
}
func countSum(values map[string]int64) int64 {
	var n int64
	for _, q := range values {
		n += q
	}
	return n
}
func decodeSKU(raw string, catalog map[string]int64) (map[string]int64, error) {
	var values map[string]int64
	if json.Unmarshal([]byte(raw), &values) != nil || len(values) != len(catalog) {
		return nil, errors.New("count each SKU in this warehouse first")
	}
	for k, q := range values {
		if _, ok := catalog[k]; !ok || q < 0 {
			return nil, errors.New("invalid location SKU counts")
		}
	}
	return values, nil
}

// Resolve legacy stock only when its location is unambiguous. Never invent
// color/size allocations across separate shops or warehouses.
func locationSKU(tx *gorm.DB, p db.ProductModel, row db.WarehouseStockModel, catalog map[string]int64) (map[string]int64, error) {
	if row.SKUStock != "" {
		v, e := decodeSKU(row.SKUStock, catalog)
		if e != nil {
			return nil, e
		}
		if countSum(v) != row.Quantity {
			return nil, errors.New("warehouse SKU count mismatch")
		}
		return v, nil
	}
	out := map[string]int64{}
	for k := range catalog {
		out[k] = 0
	}
	if row.Quantity == 0 {
		return out, nil
	}
	var other int64
	if e := tx.Model(&db.WarehouseStockModel{}).Where("account_id=? AND product_id=? AND id<>? AND quantity>0", row.AccountID, row.ProductID, row.ID).Count(&other).Error; e != nil {
		return nil, e
	}
	if other != 0 || countSum(catalog) != row.Quantity {
		return nil, errors.New("count each SKU by warehouse before selling")
	}
	for k, q := range catalog {
		out[k] = q
	}
	return out, nil
}
func moveLocationSKU(tx *gorm.DB, p db.ProductModel, row db.WarehouseStockModel, color, size string, delta int64) (string, error) {
	catalog, _, e := catalogCounts(p)
	if e != nil {
		return "", e
	}
	if len(catalog) == 0 {
		if delta < 0 {
			row.Quantity += delta
			if e := assertReservedBalance(tx, row); e != nil {
				return "", e
			}
		}
		return "", nil
	}
	// Refuse ambiguous legacy multi-location quantities until each location has been counted.
	var locations []db.WarehouseStockModel
	if e := tx.Where("account_id=? AND product_id=?", row.AccountID, row.ProductID).Find(&locations).Error; e != nil {
		return "", e
	}
	for _, r := range locations {
		if _, e := locationSKU(tx, p, r, catalog); e != nil {
			return "", e
		}
	}
	values, e := locationSKU(tx, p, row, catalog)
	if e != nil {
		return "", e
	}
	k := skuKey(color, size)
	if _, ok := values[k]; !ok || values[k]+delta < 0 {
		return "", errors.New("insufficient stock for this SKU in selected warehouse")
	}
	values[k] += delta
	b, e := json.Marshal(values)
	if e != nil {
		return "", e
	}
	if delta < 0 {
		row.Quantity += delta
		row.SKUStock = string(b)
		if e := assertReservedBalance(tx, row); e != nil {
			return "", e
		}
	}
	return string(b), nil
}
func movement(tx *gorm.DB, a, p, w, actor, key, reason, note, sku string, delta, balance int64, losses ...stockDamageSnapshot) error {
	m := db.StockMovement{ID: key, AccountID: a, ProductID: p, WarehouseID: w, ActorID: actor, Reason: reason, Note: note, SKU: sku, Delta: delta, Balance: balance, CreatedAt: time.Now()}
	if len(losses) > 0 {
		m.LossMinor = losses[0].amount
		m.LossCurrency = losses[0].currency
		m.LossUnverified = losses[0].unknown
	}
	return tx.Create(&m).Error
}
func (u *Inventory) StockHistory(ctx context.Context, a, p string) ([]db.StockMovement, error) {
	var rows []db.StockMovement
	scope, err := requestWarehouseScope(ctx, u.db, a, false)
	if err != nil {
		return nil, err
	}
	e := scope.Apply(u.db.WithContext(ctx), "", "warehouse_id").Where("product_id=?", p).Order("created_at desc,id desc").Limit(100).Find(&rows).Error
	return rows, e
}
func (u *Inventory) AdjustStock(ctx context.Context, a, p, actor string, in StockAdjustment) error {
	key, e := uuid.Parse(in.RequestKey)
	if e != nil || actor == "" || in.WarehouseID == "" || in.Quantity < 0 || in.Quantity > 1000000 {
		return errors.New("invalid stock adjustment")
	}
	if in.Reason != "received" && in.Reason != "damaged" && in.Reason != "count" {
		return errors.New("select stock adjustment reason")
	}
	if in.Reason != "received" && strings.TrimSpace(in.Note) == "" {
		return errors.New("reason note required")
	}
	if in.Reason != "count" && len(in.Counts) == 0 && in.Quantity <= 0 {
		return errors.New("quantity must be positive")
	}
	raw, _ := json.Marshal(in)
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(raw))
	return u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireRequestWarehouses(ctx, tx, a, in.WarehouseID); err != nil {
			return err
		}
		var prod db.ProductModel
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, p).First(&prod).Error; e != nil {
			return errors.New("product unavailable")
		}
		var prior db.StockMovement
		if e := tx.Where("id=? AND account_id=? AND product_id=?", key.String(), a, p).Take(&prior).Error; e == nil {
			var audit stockAudit
			if json.Unmarshal([]byte(prior.SKU), &audit) != nil || audit.Fingerprint != fingerprint || prior.ActorID != actor {
				return errors.New("stock adjustment request already used; refresh inventory")
			}
			return nil
		} else if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		var wh db.WarehouseModel
		if e := tx.Where("account_id=? AND id=? AND is_active=true", a, in.WarehouseID).First(&wh).Error; e != nil {
			return errors.New("warehouse unavailable")
		}
		var row db.WarehouseStockModel
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND product_id=? AND warehouse_id=?", a, p, wh.ID).First(&row).Error; errors.Is(e, gorm.ErrRecordNotFound) {
			row = db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, ProductID: p, WarehouseID: wh.ID}
			if e := tx.Create(&row).Error; e != nil {
				return e
			}
		} else if e != nil {
			return e
		}
		old := row.Quantity
		beforeStock := row
		catalog, entries, e := catalogCounts(prod)
		if e != nil {
			return e
		}
		delta := in.Quantity
		if in.Reason == "damaged" {
			delta = -delta
		}
		audit := stockAudit{Fingerprint: fingerprint, Lines: []stockAuditLine{}}
		if len(catalog) > 0 {
			// Persist any unambiguous old single-warehouse allocation before
			// adding stock to a second location.
			var existing []db.WarehouseStockModel
			if e := tx.Where("account_id=? AND product_id=? AND id<>?", a, p, row.ID).Find(&existing).Error; e != nil {
				return e
			}
			for _, r := range existing {
				if r.SKUStock == "" {
					if v, e := locationSKU(tx, prod, r, catalog); e == nil {
						b, _ := json.Marshal(v)
						if e := tx.Model(&r).Update("sku_stock", string(b)).Error; e != nil {
							return e
						}
					}
				}
			}
			var values map[string]int64
			priorValues, priorErr := locationSKU(tx, prod, row, catalog)
			if in.Reason == "count" && len(in.Counts) > 0 {
				values = map[string]int64{}
				for _, c := range in.Counts {
					k := skuKey(c.Color, c.Size)
					if _, ok := catalog[k]; !ok || c.Quantity < 0 || c.Quantity > 1000000 {
						return errors.New("invalid SKU count")
					}
					if _, ok := values[k]; ok {
						return errors.New("duplicate count")
					}
					values[k] = c.Quantity
					line := stockAuditLine{SKU: k, After: c.Quantity}
					if priorErr == nil {
						before := priorValues[k]
						delta := c.Quantity - before
						line.Before = &before
						line.Delta = &delta
					}
					audit.Lines = append(audit.Lines, line)
				}
				if len(values) != len(catalog) {
					return errors.New("count every SKU")
				}
			} else {
				if priorErr != nil {
					return priorErr
				}
				values = priorValues
				changes := in.Counts
				if len(changes) == 0 {
					changes = []SKUCount{{Color: in.Color, Size: in.Size, Quantity: in.Quantity}}
				}
				if len(changes) > len(catalog) {
					return errors.New("too many SKU adjustments")
				}
				seen := map[string]bool{}
				var moved int64
				for _, c := range changes {
					k := skuKey(c.Color, c.Size)
					before, ok := values[k]
					if !ok || seen[k] || c.Quantity < 0 || c.Quantity > 1000000 {
						return errors.New("invalid or duplicate SKU adjustment")
					}
					seen[k] = true
					next := before
					switch in.Reason {
					case "count":
						next = c.Quantity
					case "received":
						next += c.Quantity
						moved += c.Quantity
					case "damaged":
						next -= c.Quantity
						moved += c.Quantity
					}
					if next < 0 {
						return errors.New("not enough stock for selected SKU")
					}
					values[k] = next
					d := next - before
					oldValue := before
					if d != 0 || in.Reason == "count" {
						audit.Lines = append(audit.Lines, stockAuditLine{SKU: k, Before: &oldValue, After: next, Delta: &d})
					}
				}
				if in.Reason != "count" && moved <= 0 {
					return errors.New("enter at least one positive SKU quantity")
				}
			}
			b, e := json.Marshal(values)
			if e != nil {
				return e
			}
			row.SKUStock = string(b)

			row.Quantity = countSum(values)
		} else {
			if len(in.Counts) > 0 || in.Color != "" || in.Size != "" {
				return errors.New("product has no SKU variants")
			}
			if in.Reason == "count" {
				row.Quantity = in.Quantity
			} else {
				row.Quantity += delta
			}
			if row.Quantity < 0 {
				return errors.New("not enough stock")
			}
			before := old
			d := row.Quantity - old
			audit.Lines = append(audit.Lines, stockAuditLine{Before: &before, After: row.Quantity, Delta: &d})
		}
		if e := assertReservedBalance(tx, row); e != nil {
			return e
		}
		var losses []stockDamageSnapshot
		if in.Reason == "damaged" {
			loss, e := snapshotStockDamage(tx, prod, beforeStock, audit.Lines)
			if e != nil {
				return e
			}
			losses = append(losses, loss)
		}
		if e := tx.Model(&row).Updates(map[string]any{"quantity": row.Quantity, "sku_stock": row.SKUStock, "updated_at": time.Now()}).Error; e != nil {
			return e
		}
		var all []db.WarehouseStockModel
		if e := tx.Where("account_id=? AND product_id=?", a, p).Find(&all).Error; e != nil {
			return e
		}
		total := int64(0)
		merged := map[string]int64{}
		complete := true
		for _, r := range all {
			total += r.Quantity
			if len(catalog) > 0 {
				v, err := locationSKU(tx, prod, r, catalog)
				if err != nil {
					complete = false
					continue
				}
				for k, q := range v {
					merged[k] += q
				}
			}
		}
		updates := map[string]any{"quantity": total}
		if complete && len(catalog) > 0 {
			for _, v := range entries {
				c, _ := v["color"].(string)
				s, _ := v["size"].(string)
				v["quantity"] = merged[skuKey(c, s)]
			}
			b, e := json.Marshal(entries)
			if e != nil {
				return e
			}
			updates["variants"] = string(b)
		}
		if e := tx.Model(&prod).Updates(updates).Error; e != nil {
			return e
		}
		auditJSON, e := json.Marshal(audit)
		if e != nil {
			return e
		}
		if in.Reason != "damaged" && (in.Reason == "count" || row.Quantity != old) {
			if e := InvalidatePurchaseSKUCosts(tx, a, wh.ID, p); e != nil {
				return e
			}
		}
		return movement(tx, a, p, wh.ID, actor, key.String(), in.Reason, in.Note, string(auditJSON), row.Quantity-old, row.Quantity, losses...)
	})
}
