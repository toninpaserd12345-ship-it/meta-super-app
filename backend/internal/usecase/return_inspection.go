package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrReturnInspection = errors.New("invalid or conflicting return inspection")

type ReturnLineInput struct {
	OrderItemID string `json:"orderItemId"`
	Sellable    int    `json:"sellable"`
	Damaged     int    `json:"damaged"`
	Lost        int    `json:"lost"`
}
type ReturnInspectionInput struct {
	RequestKey string            `json:"requestKey"`
	Confirmed  bool              `json:"confirmed"`
	Note       string            `json:"note"`
	Items      []ReturnLineInput `json:"items"`
}

func (u *Orders) InspectReturn(ctx context.Context, a, actor, orderID string, in ReturnInspectionInput) (db.ReturnInspection, error) {
	out := db.ReturnInspection{}
	if _, e := uuid.Parse(in.RequestKey); e != nil || a == "" || actor == "" || !in.Confirmed || strings.TrimSpace(in.Note) == "" || len(in.Note) > 1000 || len(in.Items) == 0 || len(in.Items) > 100 {
		return out, ErrReturnInspection
	}
	sort.Slice(in.Items, func(i, j int) bool { return in.Items[i].OrderItemID < in.Items[j].OrderItemID })
	for i, l := range in.Items {
		if _, e := uuid.Parse(l.OrderItemID); e != nil || i > 0 && l.OrderItemID == in.Items[i-1].OrderItemID || l.Sellable < 0 || l.Damaged < 0 || l.Lost < 0 || l.Sellable > 1000000 || l.Damaged > 1000000 || l.Lost > 1000000 || l.Sellable+l.Damaged+l.Lost <= 0 {
			return out, ErrReturnInspection
		}
	}
	raw, _ := json.Marshal(in)
	sum := sha256.Sum256(raw)
	fp := hex.EncodeToString(sum[:])
	e := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope, err := requestWarehouseScope(ctx, tx, a, true)
		if err != nil {
			return err
		}
		var order db.OrderModel
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, orderID).Take(&order).Error; e != nil {
			return ErrReturnInspection
		}
		if err := scope.Require(order.WarehouseID); err != nil {
			return err
		}
		// Strict orders have a traceable stock cut. Legacy returns need manual
		// inventory reconciliation rather than an assumed quantity increase.
		if order.FulfillmentStatus != "returned" || order.RequestKey == nil || order.ExternalStockMode == "already_accounted" {
			return ErrReturnInspection
		}
		var prior db.ReturnInspection
		e := tx.Preload("Items", "account_id=?", a).Where("account_id=? AND request_key=?", a, in.RequestKey).Take(&prior).Error
		if e == nil {
			if prior.OrderID != orderID || prior.Fingerprint != fp {
				return ErrReturnInspection
			}
			out = prior
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		var items []db.OrderItemModel
		if e := tx.Where("order_id=?", orderID).Find(&items).Error; e != nil {
			return e
		}
		byID := map[string]db.OrderItemModel{}
		for _, item := range items {
			byID[item.ID] = item
		}
		// Deterministic product lock order for concurrent multi-SKU receipts.
		ordered := append([]ReturnLineInput(nil), in.Items...)
		sort.Slice(ordered, func(i, j int) bool {
			a, b := byID[ordered[i].OrderItemID], byID[ordered[j].OrderItemID]
			if a.ProductID == b.ProductID {
				return a.ID < b.ID
			}
			return a.ProductID < b.ProductID
		})
		out = db.ReturnInspection{ID: uuid.NewString(), AccountID: a, OrderID: orderID, ActorID: actor, Note: strings.TrimSpace(in.Note), RequestKey: in.RequestKey, Fingerprint: fp, Items: []db.ReturnInspectionItem{}}
		for _, l := range ordered {
			item, ok := byID[l.OrderItemID]
			if !ok {
				return ErrReturnInspection
			}
			var checked int64
			if e := tx.Model(&db.ReturnInspectionItem{}).Where("account_id=? AND order_item_id=?", a, item.ID).Select("COALESCE(SUM(sellable+damaged+lost),0)").Scan(&checked).Error; e != nil {
				return e
			}
			redispatched, err := redispatchAllocated(tx, a, item.ID)
			if err != nil {
				return err
			}
			if checked+redispatched+int64(l.Sellable+l.Damaged+l.Lost) > int64(item.Quantity) {
				return ErrReturnInspection
			}
			if l.Sellable > 0 {
				var p db.ProductModel
				if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, item.ProductID).Take(&p).Error; e != nil {
					return e
				}
				var row db.WarehouseStockModel
				if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND product_id=? AND warehouse_id=?", a, item.ProductID, order.WarehouseID).Take(&row).Error; e != nil {
					return e
				}
				var restored int64
				if e := tx.Model(&db.ReturnInspectionItem{}).Where("account_id=? AND order_item_id=?", a, item.ID).Select("COALESCE(SUM(sellable),0)").Scan(&restored).Error; e != nil {
					return e
				}
				if e := RestorePurchaseSKUCost(tx, p, row, item, order.Currency, restored, int64(l.Sellable)); e != nil {
					return e
				}
				sku, e := moveLocationSKU(tx, p, row, item.Color, item.Size, int64(l.Sellable))
				if e != nil {
					return e
				}
				if sku != "" {
					if e := tx.Model(&row).Update("sku_stock", sku).Error; e != nil {
						return e
					}
				}
				if _, e := adjustVariant(tx, p, item.Color, item.Size, l.Sellable); e != nil {
					return e
				}
				if e := tx.Model(&p).Where("quantity IS NOT NULL").Update("quantity", gorm.Expr("quantity+?", l.Sellable)).Error; e != nil {
					return e
				}
				if e := tx.Model(&row).Update("quantity", gorm.Expr("quantity+?", l.Sellable)).Error; e != nil {
					return e
				}
				if e := movement(tx, a, p.ID, row.WarehouseID, actor, uuid.NewString(), "return_received", out.ID, skuKey(item.Color, item.Size), int64(l.Sellable), row.Quantity+int64(l.Sellable)); e != nil {
					return e
				}
			}
			out.Items = append(out.Items, db.ReturnInspectionItem{InspectionID: out.ID, AccountID: a, OrderItemID: item.ID, Sellable: l.Sellable, Damaged: l.Damaged, Lost: l.Lost})
		}
		return tx.Create(&out).Error
	})
	return out, e
}
func (u *Orders) ListReturnInspections(ctx context.Context, a string) ([]db.ReturnInspection, error) {
	rows := []db.ReturnInspection{}
	scope, err := requestWarehouseScope(ctx, u.db, a, false)
	if err != nil {
		return nil, err
	}
	orders := scope.Apply(u.db.WithContext(ctx).Model(&db.OrderModel{}), "", "warehouse_id").Select("id")
	e := u.db.WithContext(ctx).Where("account_id=? AND order_id IN (?)", a, orders).Preload("Items", "account_id=?", a).Order("created_at DESC").Limit(100).Find(&rows).Error
	return rows, e
}
