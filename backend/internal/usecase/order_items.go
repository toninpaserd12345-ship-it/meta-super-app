package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"math"
	"sort"
	"time"
)

var ErrItemsLocked = errors.New("items cannot change after payment, carrier submission or handoff")
var ErrItemsInvalid = errors.New("invalid item or stock; review the order and warehouse")

type AmendOrderLine struct {
	ItemID    string  `json:"itemId,omitempty"`
	ProductID string  `json:"productId"`
	Color     string  `json:"color"`
	Size      string  `json:"size"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unitPrice"`
}
type AmendOrderItemsInput struct {
	ActorID   string           `json:"-"`
	UpdatedAt time.Time        `json:"updatedAt"`
	Items     []AmendOrderLine `json:"items"`
}

func sameOrderLine(old db.OrderItemModel, next AmendOrderLine) bool {
	return old.ProductID == next.ProductID && old.Color == next.Color && old.Size == next.Size && old.UnitPrice == next.UnitPrice
}
func (u *Orders) AmendOrderItems(ctx context.Context, a, id string, in AmendOrderItemsInput) (*db.OrderModel, error) {
	if in.ActorID == "" || len(in.Items) == 0 || len(in.Items) > 100 {
		return nil, ErrItemsInvalid
	}
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope, e := requestWarehouseScope(ctx, tx, a, true)
		if e != nil {
			return e
		}
		var o db.OrderModel
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Items").Where("account_id=? AND id=?", a, id).First(&o).Error; e != nil {
			return e
		}
		if e := scope.Require(o.WarehouseID); e != nil {
			return e
		}
		if o.Origin == "pos" || o.Origin == "carrier_import" || o.ExternalImportedAt != nil || o.ExternalStockMode != "" || o.PaymentStatus != "unpaid" || o.PrepaidAmount != 0 || o.CashReceived != nil || o.CODRecordedGrossLAK != 0 || o.CODRecordedNetLAK != 0 || o.CODMerchantAdvanceLAK != 0 || o.CODTransferStatus == "transferred" || o.CarrierSyncState != "" || o.CarrierSubmittedAt != nil || o.CarrierOriginReceivedAt != nil || o.CarrierParcelID != "" || o.DeliveryTracking != "" || o.LabelURL != "" || o.OrderNoticeState == "attempted" || carrierHandedOff(o) || (o.FulfillmentStatus != "pending" && o.FulfillmentStatus != "confirmed") {
			return ErrItemsLocked
		}
		for _, model := range []any{&db.AnousithShipment{}, &db.CarrierRedispatch{}, &db.ReturnInspection{}, &db.CODAdvance{}, &db.CODRemittanceLine{}, &db.MoneyEvent{}} {
			var n int64
			if e := tx.Model(model).Where("account_id=? AND order_id=?", a, id).Count(&n).Error; e != nil {
				return e
			}
			if n > 0 {
				return ErrItemsLocked
			}
		}
		if in.UpdatedAt.IsZero() || !o.UpdatedAt.Equal(in.UpdatedAt) {
			return ErrOrderRevision
		}
		beforeTotal := o.TotalAmount
		if e := verifyOrderStockEvidence(tx, a, o); e != nil {
			return e
		}
		old := map[string]db.OrderItemModel{}
		pid := map[string]bool{}
		kept := map[string]AmendOrderLine{}
		nextProducts := map[string]bool{}
		for _, item := range o.Items {
			old[item.ID] = item
			pid[item.ProductID] = true
		}
		for _, line := range in.Items {
			if _, err := uuid.Parse(line.ProductID); err != nil || line.Quantity <= 0 || line.Quantity > 1000000 || math.IsNaN(line.UnitPrice) || math.IsInf(line.UnitPrice, 0) || line.UnitPrice <= 0 || len(line.Color) > 240 || len(line.Size) > 240 {
				return ErrItemsInvalid
			}
			if line.ItemID != "" {
				item, ok := old[line.ItemID]
				if !ok || !sameOrderLine(item, line) || kept[line.ItemID].ItemID != "" {
					return ErrItemsInvalid
				}
				kept[line.ItemID] = line
			}
			pid[line.ProductID] = true
			nextProducts[line.ProductID] = true
		}
		unchanged := len(in.Items) == len(o.Items)
		for _, line := range in.Items {
			if line.ItemID == "" || old[line.ItemID].Quantity != line.Quantity {
				unchanged = false
			}
		}
		if unchanged {
			return nil
		}
		if o.VerifiedAd != "" {
			for _, item := range o.Items {
				if !nextProducts[item.ProductID] {
					return ErrItemsLocked
				}
			}
		}
		ids := []string{}
		for p := range pid {
			ids = append(ids, p)
		}
		sort.Strings(ids)
		for _, p := range ids {
			var product db.ProductModel
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, p).First(&product).Error; e != nil {
				return e
			}
		}
		scale := monetaryScale(o.Currency)
		if scale <= 0 {
			return ErrItemsInvalid
		}
		for _, line := range in.Items {
			if !validPOSMoney(line.UnitPrice, o.Currency) {
				return ErrItemsInvalid
			}
		}
		// All stock movement is per SKU/location. Retained units preserve their sale
		// price and cost snapshot; added units receive a separate cost snapshot.
		move := func(item db.OrderItemModel, delta int64) (db.OrderItemModel, error) {
			var p db.ProductModel
			var w db.WarehouseStockModel
			if e := tx.Where("account_id=? AND id=?", a, item.ProductID).First(&p).Error; e != nil {
				return item, e
			}
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND product_id=? AND warehouse_id=?", a, p.ID, o.WarehouseID).First(&w).Error; e != nil {
				return item, e
			}
			if delta > 0 {
				if e := RestorePurchaseSKUCost(tx, p, w, item, o.Currency, 0, delta); e != nil {
					return item, e
				}
			} else {
				count := -delta
				if !saleSKUEnabled(p, skuKey(item.Color, item.Size)) || p.Status != "active" || p.Quantity != nil && *p.Quantity < count || w.Quantity < count || (p.Currency != "" && p.Currency != o.Currency) || (p.Currency == "" && o.Currency != "LAK") {
					return item, ErrItemsInvalid
				}
				var tracked int64
				if e := tx.Model(&db.PurchaseSKUCost{}).Where("account_id=? AND warehouse_id=? AND product_id=? AND sku=?", a, w.WarehouseID, p.ID, skuKey(item.Color, item.Size)).Count(&tracked).Error; e != nil {
					return item, e
				}
				item.CostSource = "unknown"
				item.CostPrice = 0
				item.TotalCost = 0
				if tracked > 0 {
					amount, e := ConsumePurchaseSKUCost(tx, p, w, item.Color, item.Size, o.Currency, count)
					if e != nil {
						return item, e
					}
					if amount != nil {
						item.TotalCost = float64(*amount) / float64(scale)
						item.CostPrice = item.TotalCost / float64(count)
						item.CostSource = "weighted_purchase"
					}
				} else if p.Cost != nil && *p.Cost >= 0 {
					item.CostPrice = *p.Cost
					item.TotalCost = *p.Cost * float64(count)
					item.CostSource = "catalog"
				}
			}
			stock, e := moveLocationSKU(tx, p, w, item.Color, item.Size, delta)
			if e != nil {
				return item, e
			}
			price, e := adjustVariant(tx, p, item.Color, item.Size, int(delta))
			if e != nil {
				return item, e
			}
			// A newly selected SKU must have exactly the current catalog price. Added
			// units of an existing sale retain the agreed original price instead.
			if delta < 0 && item.ID == "" && (price == nil || *price <= 0 || *price != item.UnitPrice) {
				return item, ErrItemsInvalid
			}
			fields := map[string]any{"quantity": gorm.Expr("quantity + ?", delta), "updated_at": time.Now()}
			if stock != "" {
				fields["sku_stock"] = stock
			}
			if e := tx.Model(&w).Updates(fields).Error; e != nil {
				return item, e
			}
			if e := tx.Model(&p).Where("quantity IS NOT NULL").Update("quantity", gorm.Expr("quantity + ?", delta)).Error; e != nil {
				return item, e
			}
			if e := movement(tx, a, p.ID, w.WarehouseID, in.ActorID, uuid.NewString(), "order_amended", o.ID, skuKey(item.Color, item.Size), delta, w.Quantity+delta); e != nil {
				return item, e
			}
			return item, nil
		}
		var result []db.OrderItemModel
		// Restore removed units first, so a same-warehouse swap can use returned stock.
		for _, item := range o.Items {
			line := kept[item.ID]
			remaining := line.Quantity
			if remaining > item.Quantity {
				remaining = item.Quantity
			}
			if remaining < item.Quantity {
				removed := item.Quantity - remaining
				if _, e := move(item, int64(removed)); e != nil {
					return e
				}
				if remaining == 0 {
					if e := tx.Delete(&item).Error; e != nil {
						return e
					}
					continue
				}
				restored := proratedCost(int64(math.Round(item.TotalCost*float64(scale))), int64(removed), int64(item.Quantity))
				item.TotalCost -= float64(restored) / float64(scale)
				item.Quantity = remaining
				item.TotalPrice = item.UnitPrice * float64(remaining)
				item.CostPrice = item.TotalCost / float64(remaining)
				if e := tx.Model(&item).Updates(map[string]any{"quantity": item.Quantity, "total_price": item.TotalPrice, "total_cost": item.TotalCost, "cost_price": item.CostPrice}).Error; e != nil {
					return e
				}
			}
			result = append(result, item)
		}
		for _, line := range in.Items {
			quantity := line.Quantity
			if line.ItemID != "" {
				quantity -= old[line.ItemID].Quantity
			}
			if quantity <= 0 {
				continue
			}
			var p db.ProductModel
			if e := tx.Where("account_id=? AND id=?", a, line.ProductID).First(&p).Error; e != nil {
				return e
			}
			item := db.OrderItemModel{ID: line.ItemID, OrderID: id, ProductID: p.ID, ProductCode: p.Code, ProductName: p.Name, ProductImage: p.ImageUrl, Color: line.Color, Size: line.Size, Quantity: quantity, UnitPrice: line.UnitPrice, TotalPrice: line.UnitPrice * float64(quantity), WeightKg: p.Weight, PackageLengthCM: p.PackageLengthCM, PackageWidthCM: p.PackageWidthCM, PackageHeightCM: p.PackageHeightCM}
			item, e = move(item, -int64(quantity))
			if e != nil {
				return e
			}
			item.ID = uuid.NewString()
			if e := tx.Create(&item).Error; e != nil {
				return e
			}
			result = append(result, item)
		}
		if len(result) == 0 {
			return ErrItemsInvalid
		}
		subtotal, cost := 0., 0.
		known := true
		for _, line := range result {
			subtotal += line.TotalPrice
			cost += line.TotalCost
			if line.CostSource == "unknown" || line.CostSource == "" {
				known = false
			}
		}
		total := subtotal + o.ShippingFee - o.Discount
		if !validPOSMoney(total, o.Currency) {
			return ErrItemsInvalid
		}
		cod := 0.
		if o.IsCOD {
			cod = total
		}
		variable := cost + o.PackagingCost + o.StoreShippingCost
		updates := map[string]any{"subtotal": subtotal, "total_amount": total, "cod_amount": cod, "product_cost": cost, "cost_known": known, "total_variable_cost": variable, "net_profit_before_ads": total - variable, "shipment_draft": nil, "packed_at": nil, "updated_at": time.Now()}
		if o.OrderNoticeState == "pending" {
			o.TotalAmount = total
			o.Subtotal = subtotal
			o.CODAmount = cod
			updates["order_notice_text"] = orderConfirmationMessage(o, result)
		}
		// A loaded OrderModel contains the original Items association. Updating that
		// model would re-save deleted lines; use a tenant-scoped scalar update.
		if e := tx.Model(&db.OrderModel{}).Where("account_id=? AND id=?", a, id).Updates(updates).Error; e != nil {
			return e
		}
		before, err := json.Marshal(o.Items)
		if err != nil {
			return err
		}
		after, err := json.Marshal(result)
		if err != nil {
			return err
		}
		if e := tx.Create(&db.OrderItemAmendment{ID: uuid.NewString(), AccountID: a, OrderID: id, ActorID: in.ActorID, BeforeItems: string(before), AfterItems: string(after), BeforeTotal: beforeTotal, AfterTotal: total}).Error; e != nil {
			return e
		}
		return tx.Create(&db.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: a, ActorID: in.ActorID, Action: "order_items_amended", TargetID: id, Detail: "items changed; stock adjusted; packing reset"}).Error
	})
	if err != nil {
		return nil, err
	}
	return u.GetOrder(ctx, a, id)
}
