package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ExternalOrderLine struct {
	ProductID string  `json:"productId"`
	Color     string  `json:"color"`
	Size      string  `json:"size"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unitPrice"`
}
type ExternalAdoptInput struct {
	RequestKey  string              `json:"requestKey"`
	Tracking    string              `json:"tracking"`
	WarehouseID string              `json:"warehouseId"`
	StockMode   string              `json:"stockMode"`
	SaleDate    string              `json:"saleDate"`
	ShippingFee float64             `json:"shippingFee"`
	Discount    float64             `json:"discount"`
	Confirmed   bool                `json:"confirmed"`
	Items       []ExternalOrderLine `json:"items"`
}

// Adopt an already-existing verified COD carrier bill into the local sales
// process. Explicit choice of stock action; no new carrier mutation or payment.
func (u *Anousith) AdoptExternal(ctx context.Context, a, actor string, in ExternalAdoptInput) (*db.OrderModel, error) {
	if _, e := uuid.Parse(in.RequestKey); e != nil || !in.Confirmed || actor == "" || in.Tracking == "" || len(in.Tracking) > 100 || len(in.Items) == 0 || len(in.Items) > 30 || (in.StockMode != "deduct_now" && in.StockMode != "already_accounted") || in.ShippingFee < 0 || in.Discount < 0 || math.IsNaN(in.ShippingFee) || math.IsNaN(in.Discount) || math.Trunc(in.ShippingFee) != in.ShippingFee || math.Trunc(in.Discount) != in.Discount {
		return nil, ErrShipmentConflict
	}
	if _, e := uuid.Parse(in.WarehouseID); e != nil {
		return nil, ErrShipmentConflict
	}
	zone := time.FixedZone("ICT", 7*3600)
	saleAt, e := time.ParseInLocation(time.DateOnly, in.SaleDate, zone)
	if e != nil || saleAt.After(time.Now().In(zone)) {
		return nil, ErrShipmentConflict
	}
	for _, item := range in.Items {
		if _, e := uuid.Parse(item.ProductID); e != nil || item.Quantity <= 0 || item.Quantity > 1000000 || item.UnitPrice <= 0 || math.IsNaN(item.UnitPrice) || math.IsInf(item.UnitPrice, 0) || math.Trunc(item.UnitPrice) != item.UnitPrice || item.UnitPrice > 1e11 {
			return nil, ErrShipmentConflict
		}
	}
	raw, _ := json.Marshal(in)
	sum := sha256.Sum256(raw)
	fp := hex.EncodeToString(sum[:])
	request := a + ":external:" + in.RequestKey
	g := u.db.WithContext(ctx)
	var out db.OrderModel
	e = g.Transaction(func(tx *gorm.DB) error {
		scope, e := ResolveWarehouseScopeForMutation(ctx, tx, a, actor)
		if e != nil {
			return e
		}
		if e = scope.Require(in.WarehouseID); e != nil {
			return e
		}
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "external-adopt:"+a+":"+in.Tracking).Error; e != nil {
			return e
		}
		err := tx.Preload("Items").Where("account_id=? AND request_key=?", a, request).Take(&out).Error
		if err == nil {
			if out.Fingerprint != fp || out.DeliveryTracking != in.Tracking {
				return ErrShipmentConflict
			}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		// Exact replay is a local committed-order lookup. Carrier login is
		// required only for a new adoption, not to recover a committed sale.
		session, _, e := u.session(tx, a)
		if e != nil {
			return e
		}
		var current db.AnousithConnection
		if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, session.Revision, session.Merchant).Take(&current).Error; e != nil {
			return carrier.Unauthorized
		}
		var parcel db.CarrierParcelSnapshot
		if e := tx.Where("account_id=? AND provider=? AND merchant=? AND tracking=? AND revision=? AND last_seen_at>?", a, "Anousith Express", session.Merchant, in.Tracking, session.Revision, time.Now().Add(-24*time.Hour)).Take(&parcel).Error; e != nil {
			return carrier.Missing
		}
		var row carrier.MerchantParcel
		if e := json.Unmarshal(parcel.Data, &row); e != nil || row.Customer.ID.String() != session.Merchant || row.TrackingID != in.Tracking || row.ID.String() != parcel.ParcelID {
			return carrier.Missing
		}
		status := carrierParcelFulfillment(row, "")
		// Non-COD may be a gift, return or previously paid sale. Never invent revenue.
		if row.RequestedOnly || row.StatusOnly || row.InvalidMonetaryFields || status == "" || status == "returned" || row.IsBackward != nil && *row.IsBackward == 1 || row.IsCOD.String() != "1" || row.ItemValueKIP == nil || *row.ItemValueKIP <= 0 || row.ItemValueTHB != nil && *row.ItemValueTHB != 0 || row.ItemValueUSD != nil && *row.ItemValueUSD != 0 || anousithSubscriber(row.ReceiverPhone) == "" || strings.TrimSpace(row.ReceiverName) == "" {
			return ErrShipmentConflict
		}
		var duplicates int64
		if e := tx.Model(&db.AnousithShipment{}).Where("account_id=? AND tracking=?", a, in.Tracking).Count(&duplicates).Error; e != nil || duplicates > 0 {
			return ErrShipmentConflict
		}
		if e := tx.Model(&db.OrderModel{}).Where("account_id=? AND (delivery_tracking=? OR (carrier_merchant=? AND carrier_parcel_id=?))", a, in.Tracking, session.Merchant, parcel.ParcelID).Count(&duplicates).Error; e != nil || duplicates > 0 {
			return ErrShipmentConflict
		}
		var warehouse db.WarehouseModel
		if e := tx.Where("account_id=? AND id=? AND is_active=true", a, in.WarehouseID).Take(&warehouse).Error; e != nil {
			return ErrShipmentConflict
		}
		ids := []string{}
		seen := map[string]bool{}
		for _, item := range in.Items {
			if !seen[item.ProductID] {
				ids = append(ids, item.ProductID)
				seen[item.ProductID] = true
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			var locked db.ProductModel
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, id).Take(&locked).Error; e != nil {
				return ErrShipmentConflict
			}
		}
		id := uuid.NewString()
		out = db.OrderModel{ID: id, AccountID: a, CreatorID: "", Origin: "carrier_import", ExternalStockMode: in.StockMode, OrderNumber: "ORD-" + time.Now().Format("20060102") + "-" + strings.ToUpper(id[:13]), RequestKey: &request, Fingerprint: fp, WarehouseID: warehouse.ID, CustomerName: row.ReceiverName, CustomerPhone: row.ReceiverPhone, CustomerAddress: row.DestinationBranch.Name, ShippingOriginBranchName: row.OriginBranch.Name, BranchName: row.DestinationBranch.Name, Currency: "LAK", ShippingFee: in.ShippingFee, Discount: in.Discount, IsCOD: true, CODAmount: float64(*row.ItemValueKIP), PaymentMethod: "cod", PaymentStatus: "unpaid", CODTransferStatus: "pending", FulfillmentStatus: status, DeliveryCourier: "Anousith Express", DeliveryTracking: in.Tracking, CarrierMerchant: session.Merchant, CarrierParcelID: parcel.ParcelID, CarrierSyncState: "synced", CarrierTrackingStatus: row.ItemStatus, CarrierBillURL: AnousithBillURL(in.Tracking), CarrierBillNoticeState: "manual", CostKnown: true, Items: []db.OrderItemModel{}}
		now := time.Now()
		out.CreatedAt = saleAt
		out.UpdatedAt = now
		out.ExternalImportedAt = &now
		out.CarrierTrackingCheckedAt = &now
		for _, item := range in.Items {
			var p db.ProductModel
			if e := tx.Where("account_id=? AND id=?", a, item.ProductID).Take(&p).Error; e != nil || p.Status != "active" || (p.Currency != "" && p.Currency != "LAK") {
				return ErrShipmentConflict
			}
			delta := 0
			if in.StockMode == "deduct_now" {
				if !saleSKUEnabled(p, skuKey(item.Color, item.Size)) {
					return ErrShipmentConflict
				}
				delta = -item.Quantity
				if p.Quantity != nil && *p.Quantity < int64(item.Quantity) {
					return ErrShipmentConflict
				}
			}
			price, e := adjustVariant(tx, p, item.Color, item.Size, delta)
			if e != nil || price == nil || *price <= 0 {
				return ErrShipmentConflict
			}
			line := db.OrderItemModel{ID: uuid.NewString(), OrderID: out.ID, ProductID: p.ID, ProductCode: p.Code, ProductName: p.Name, ProductImage: p.ImageUrl, Color: item.Color, Size: item.Size, Quantity: item.Quantity, UnitPrice: item.UnitPrice, TotalPrice: item.UnitPrice * float64(item.Quantity), WeightKg: p.Weight, PackageLengthCM: p.PackageLengthCM, PackageWidthCM: p.PackageWidthCM, PackageHeightCM: p.PackageHeightCM, CostSource: "unknown"}
			out.Subtotal += line.TotalPrice
			if in.StockMode == "deduct_now" {
				var stock db.WarehouseStockModel
				if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND product_id=? AND warehouse_id=?", a, p.ID, warehouse.ID).Take(&stock).Error; e != nil || stock.Quantity < int64(item.Quantity) {
					return ErrShipmentConflict
				}
				var pool int64
				if e := tx.Model(&db.PurchaseSKUCost{}).Where("account_id=? AND warehouse_id=? AND product_id=? AND sku=?", a, warehouse.ID, p.ID, skuKey(item.Color, item.Size)).Count(&pool).Error; e != nil {
					return e
				}
				if pool > 0 {
					cost, e := ConsumePurchaseSKUCost(tx, p, stock, item.Color, item.Size, "LAK", int64(item.Quantity))
					if e != nil {
						return e
					}
					if cost != nil {
						line.TotalCost = float64(*cost)
						line.CostPrice = line.TotalCost / float64(item.Quantity)
						line.CostSource = "weighted_purchase"
					}
				}
				if pool == 0 && p.Cost != nil && *p.Cost >= 0 {
					line.CostPrice = *p.Cost
					line.TotalCost = *p.Cost * float64(item.Quantity)
					line.CostSource = "catalog"
				}
				sku, e := moveLocationSKU(tx, p, stock, item.Color, item.Size, -int64(item.Quantity))
				if e != nil {
					return e
				}
				if e = tx.Model(&stock).Updates(map[string]any{"quantity": gorm.Expr("quantity-?", item.Quantity), "sku_stock": sku}).Error; e != nil {
					return e
				}
				if p.Quantity != nil {
					if e = tx.Model(&p).Update("quantity", gorm.Expr("quantity-?", item.Quantity)).Error; e != nil {
						return e
					}
				}
				if e = movement(tx, a, p.ID, warehouse.ID, actor, uuid.NewString(), "external_sale", id, skuKey(item.Color, item.Size), -int64(item.Quantity), stock.Quantity-int64(item.Quantity)); e != nil {
					return e
				}
			}
			if line.CostSource == "unknown" {
				out.CostKnown = false
			}
			out.ProductCost += line.TotalCost
			out.PackagingCost += p.PackagingCost * float64(item.Quantity)
			out.StoreShippingCost += p.ShippingCostStore
			out.Items = append(out.Items, line)
		}
		out.TotalAmount = out.Subtotal + out.ShippingFee - out.Discount
		if out.TotalAmount != out.CODAmount || out.TotalAmount <= 0 {
			return ErrShipmentConflict
		}
		out.TotalVariableCost = out.ProductCost + out.PackagingCost + out.StoreShippingCost
		out.NetProfitBeforeAds = out.TotalAmount - out.TotalVariableCost
		if e := tx.Create(&out).Error; e != nil {
			return e
		}
		if e := tx.Create(&db.AnousithShipment{AccountID: a, OrderID: out.ID, Tracking: row.TrackingID, Merchant: session.Merchant, CarrierStatus: row.ItemStatus, CompletionDirection: completionDirection(row.ItemStatus, out.FulfillmentStatus)}).Error; e != nil {
			return ErrShipmentConflict
		}
		return tx.Create(&db.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: a, ActorID: actor, Action: "external_cod_order_adopted", TargetID: out.ID, Detail: in.StockMode}).Error
	})
	if e != nil {
		return nil, e
	}
	return &out, nil
}
