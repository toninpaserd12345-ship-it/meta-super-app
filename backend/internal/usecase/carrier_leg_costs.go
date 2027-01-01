package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

type CarrierLegFee struct {
	Tracking       string     `json:"tracking"`
	Kind           string     `json:"kind"`
	ParentTracking string     `json:"parentTracking,omitempty"`
	ServiceFeeKIP  *int64     `json:"serviceFeeKip"`
	ChargeOnShop   *int       `json:"chargeOnShop"`
	CarrierStatus  string     `json:"carrierStatus,omitempty"`
	ObservedAt     *time.Time `json:"observedAt,omitempty"`
}
type CarrierLegCosts struct {
	OrderID               string          `json:"orderId"`
	OrderNumber           string          `json:"orderNumber"`
	OrderCurrency         string          `json:"orderCurrency"`
	Legs                  []CarrierLegFee `json:"legs"`
	KnownServiceFeeKIP    int64           `json:"knownServiceFeeKip"`
	UnknownFeeCount       int             `json:"unknownFeeCount"`
	RecordedFreight       *float64        `json:"recordedFreight"`
	RecordedReturnFee     float64         `json:"recordedReturnFee"`
	CODFreightDeductedKIP int64           `json:"codFreightDeductedKip"`
}

// Carrier amounts are evidence, not merchant expense postings. A return may
// share the original tracking; its separate fee must not be inferred from
// packagePrice. A split child has its own tracking and a separate fee.
func (u *Anousith) LegCosts(ctx context.Context, account, orderID string) (CarrierLegCosts, error) {
	out := CarrierLegCosts{Legs: []CarrierLegFee{}}
	g := u.db.WithContext(ctx)
	scope, e := requestWarehouseScope(ctx, g, account, true)
	if e != nil {
		return out, e
	}
	var order db.OrderModel
	if e = scope.Apply(g, "", "warehouse_id").Where("id=?", orderID).Take(&order).Error; e != nil {
		return out, e
	}
	if order.Origin == "carrier_import" || order.DeliveryCourier != "Anousith Express" {
		return out, carrier.Missing
	}
	var parent db.AnousithShipment
	if e = g.Where("account_id=? AND order_id=?", account, orderID).Take(&parent).Error; e != nil {
		return out, e
	}
	c, _, e := u.session(g, account)
	if e != nil {
		return out, e
	}
	if c.Merchant == "" || parent.Merchant != c.Merchant || order.DeliveryTracking != parent.Tracking {
		return out, carrier.Missing
	}
	out.OrderID = order.ID
	out.OrderNumber = order.OrderNumber
	out.OrderCurrency = order.Currency
	out.RecordedFreight = order.ActualShipping
	out.RecordedReturnFee = order.ReturnFee
	out.Legs = append(out.Legs, CarrierLegFee{Tracking: parent.Tracking, Kind: "original", CarrierStatus: parent.CarrierStatus})
	var children []db.CarrierRedispatch
	if e = g.Where("account_id=? AND order_id=? AND merchant=?", account, orderID, c.Merchant).Order("created_at,id").Find(&children).Error; e != nil {
		return CarrierLegCosts{}, e
	}
	seen := map[string]bool{parent.Tracking: true}
	for _, child := range children {
		if seen[child.Tracking] || child.ParentTracking != parent.Tracking || child.Tracking == "" {
			return CarrierLegCosts{}, carrier.QueryDecode
		}
		seen[child.Tracking] = true
		kind := "forward"
		if child.AssociationKind == "carrier_rekey" {
			kind = "rekey"
		}
		out.Legs = append(out.Legs, CarrierLegFee{Tracking: child.Tracking, Kind: kind, ParentTracking: parent.Tracking, CarrierStatus: child.CurrentStatus})
	}
	tracks := []string{}
	for track := range seen {
		tracks = append(tracks, track)
	}
	var snapshots []db.CarrierParcelSnapshot
	if e = g.Where("account_id=? AND merchant=? AND provider=? AND revision=? AND tracking IN ?", account, c.Merchant, "Anousith Express", c.Revision, tracks).Find(&snapshots).Error; e != nil {
		return CarrierLegCosts{}, e
	}
	byTrack := map[string]db.CarrierParcelSnapshot{}
	for _, s := range snapshots {
		if _, ok := byTrack[s.Tracking]; ok {
			return CarrierLegCosts{}, carrier.QueryDecode
		}
		byTrack[s.Tracking] = s
	}
	for i := range out.Legs {
		leg := &out.Legs[i]
		s, ok := byTrack[leg.Tracking]
		var row carrier.MerchantParcel
		if ok && json.Unmarshal(s.Data, &row) == nil && row.TrackingID == leg.Tracking && row.Customer.ID.String() == c.Merchant {
			leg.ObservedAt = &s.LastSeenAt
			leg.ChargeOnShop = row.ChargeOnShop
			leg.CarrierStatus = row.ItemStatus
			if row.PackagePrice != nil && !row.StatusOnly && !row.RequestedOnly && !row.InvalidMonetaryFields && row.ItemStatus != "REQUESTED" && row.OriginReceiveDate != nil {
				v := *row.PackagePrice
				if v >= 0 && v <= 1e12 && !math.IsNaN(v) && math.Trunc(v) == v {
					n := int64(v)
					leg.ServiceFeeKIP = &n
					out.KnownServiceFeeKIP += n
				}
			}
		}
		if leg.ServiceFeeKIP == nil {
			out.UnknownFeeCount++
		}
	}
	if e = g.Model(&db.CODRemittanceLine{}).Where("account_id=? AND order_id=?", account, orderID).Select("COALESCE(SUM(freight_lak),0)").Scan(&out.CODFreightDeductedKIP).Error; e != nil {
		return CarrierLegCosts{}, e
	}
	var current db.AnousithConnection
	if e = g.Where("account_id=? AND revision=? AND merchant=?", account, c.Revision, c.Merchant).Take(&current).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return CarrierLegCosts{}, carrier.Unauthorized
		}
		return CarrierLegCosts{}, e
	}
	return out, nil
}
