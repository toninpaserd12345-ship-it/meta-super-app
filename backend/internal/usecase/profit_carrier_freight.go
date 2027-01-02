package usecase

import (
	"math"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

type ProfitCarrierFreight struct {
	KnownParcels           int   `json:"knownParcels"`
	AllocatedParcels       int   `json:"allocatedParcels"`
	OriginKIP              int64 `json:"originKip"`
	DestinationKIP         int64 `json:"destinationKip"`
	MerchantKIP            int64 `json:"merchantKip"`
	OriginShopKIP          int64 `json:"originShopKip"`
	CODDeductedKIP         int64 `json:"codDeductedKip"`
	ReceiverSeparateKIP    int64 `json:"receiverSeparateKip"`
	PendingAllocationKIP   int64 `json:"pendingAllocationKip"`
	UnknownOrders          int   `json:"unknownOrders"`
	RedispatchKIP          int64 `json:"redispatchKip"`
	RedispatchShopKIP      int64 `json:"redispatchShopKip"`
	RedispatchPending      int   `json:"redispatchPending"`
	RedispatchKnown        int   `json:"redispatchKnown"`
	RedispatchAllocatedKIP int64 `json:"redispatchAllocatedKip"`
}

func acceptedCarrierFee(o db.OrderModel, p carrier.MerchantParcel) (int64, bool) {
	if o.Currency != "LAK" || o.DeliveryCourier != "Anousith Express" || o.DeliveryTracking == "" || p.TrackingID != o.DeliveryTracking ||
		(o.CarrierParcelID != "" && p.ID.String() != o.CarrierParcelID) || p.RequestedOnly || p.StatusOnly || p.InvalidMonetaryFields ||
		p.OriginReceiveDate == nil || *p.OriginReceiveDate == "" || p.ItemStatus == "REQUESTED" || p.PackagePrice == nil ||
		p.ChargeOnShop == nil || (*p.ChargeOnShop != 0 && *p.ChargeOnShop != 1) {
		return 0, false
	}
	fee := *p.PackagePrice
	if math.IsNaN(fee) || math.IsInf(fee, 0) || fee < 0 || fee > 1e12 || math.Trunc(fee) != fee {
		return 0, false
	}
	return int64(fee), true
}
func verifiedBankCost(o db.OrderModel, bank statementCOD) bool {
	gross, ok := attributionAmount(o.CODAmount, 1)
	return o.IsCOD && o.Currency == "LAK" && ok && gross > 0 && bank.Gross == gross && bank.Net == bank.Gross-bank.Freight-bank.Fee && bank.Freight >= 0 && bank.Fee >= 0 && bank.Net >= 0
}

// Return a reporting-only order copy. Never persist inferred expenses or
// bank payments. Origin charge is the shop's accepted parcel fee; destination
// charge only affects shop profit if a reconciled bank deduction proves it.
// Pending COD with no net deduction is evidence of a separate receiver fee.
func (f *ProfitCarrierFreight) apply(o db.OrderModel, p carrier.MerchantParcel, bank statementCOD, hasChildren bool) db.OrderModel {
	if o.DeliveryCourier != "Anousith Express" || o.Origin == "carrier_import" || o.ExternalImportedAt != nil || o.CODMerchantAdvanceLAK > 0 || o.FulfillmentStatus == "cancelled" {
		return o
	}
	price, ok := acceptedCarrierFee(o, p)
	if !ok {
		if o.DeliveryTracking != "" {
			f.UnknownOrders++
		}
		return o
	}
	f.KnownParcels++
	if *p.ChargeOnShop == 1 {
		f.OriginKIP += price
	} else {
		f.DestinationKIP += price
	}
	// The original parcel charge is not proof for a separate return/rekey/child leg.
	if hasChildren || p.IsBackward == nil || *p.IsBackward != 0 || o.FulfillmentStatus == "returned" {
		f.PendingAllocationKIP += price
		f.UnknownOrders++
		return o
	}
	destinationSeparate := o.ShipmentDraft != nil && !o.ShipmentDraft.FeePaid
	if o.ActualShipping != nil && *o.ActualShipping == 0 {
		destinationSeparate = true
	}
	bankKnown := verifiedBankCost(o, bank)
	gross, net, collected := verifiedCollectedCOD(o, p)
	var merchant *int64
	if *p.ChargeOnShop == 1 {
		// Charge on shop is origin service fee. A bank freight line for the
		// same single parcel is the same fee, not an additional charge.
		if bankKnown && bank.Freight != 0 && bank.Freight != price {
			f.PendingAllocationKIP += price
			f.UnknownOrders++
			return o
		}
		merchant = &price
	} else if bankKnown {
		// Destination charges are not shop expenses unless actually deducted
		// from merchant COD settlement. Do not infer a second fee.
		if bank.Freight != 0 && bank.Freight != price || bank.Freight == 0 && price > 0 && !destinationSeparate {
			f.PendingAllocationKIP += price
			f.UnknownOrders++
			return o
		}
		n := bank.Freight
		merchant = &n
	} else if destinationSeparate && o.FulfillmentStatus == "delivered" && p.ItemStatus == "COMPLETED" && (!o.IsCOD || collected && gross == net) {
		n := int64(0)
		merchant = &n
	}
	if merchant == nil {
		f.PendingAllocationKIP += price
		f.UnknownOrders++
		return o
	}
	if o.ActualShipping != nil {
		n, valid := attributionAmount(*o.ActualShipping, 1)
		if !valid || n != *merchant {
			f.PendingAllocationKIP += price
			f.UnknownOrders++
			return o
		}
	} else {
		n := float64(*merchant)
		o.ActualShipping = &n
	}
	f.AllocatedParcels++
	f.MerchantKIP += *merchant
	if bankKnown && bank.Freight == *merchant && *merchant > 0 {
		f.CODDeductedKIP += *merchant
	} else if *p.ChargeOnShop == 1 {
		f.OriginShopKIP += *merchant
	}
	if *p.ChargeOnShop == 0 {
		f.ReceiverSeparateKIP += price - *merchant
	}
	if o.Fees == nil && bankKnown {
		n := float64(bank.Fee)
		o.Fees = &n
	}
	if o.Fees == nil && collected && gross == net {
		n := 0.0
		o.Fees = &n
	}
	return o
}
func carrierProfitChildren(tx *gorm.DB, account string, orders []db.OrderModel) (map[string][]db.CarrierRedispatch, error) {
	out := map[string][]db.CarrierRedispatch{}
	ids := []string{}
	for _, o := range orders {
		if o.DeliveryCourier == "Anousith Express" && o.DeliveryTracking != "" {
			ids = append(ids, o.ID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	var children []db.CarrierRedispatch
	if e := tx.Select("order_id,tracking,parcel_id,merchant,association_kind").Where("account_id=? AND order_id IN ?", account, ids).Find(&children).Error; e != nil {
		return nil, e
	}
	for _, c := range children {
		out[c.OrderID] = append(out[c.OrderID], c)
	}
	return out, nil
}

// A replacement/rekey is not a fresh fee. A distinct forward child parcel
// accepted by the carrier with explicit charge-on-shop evidence may be
// allocated only if no prior expense/settlement can overlap its charge.
func (f *ProfitCarrierFreight) observeRedispatch(o db.OrderModel, child db.CarrierRedispatch, p carrier.MerchantParcel, overlap bool) int64 {
	if child.AssociationKind != "redispatch" {
		return 0
	}
	f.RedispatchPending++
	if child.Merchant == "" || child.Merchant != p.Customer.ID.String() {
		return 0
	}
	o.DeliveryTracking = child.Tracking
	o.CarrierParcelID = child.ParcelID
	fee, ok := acceptedCarrierFee(o, p)
	if !ok {
		return 0
	}
	f.RedispatchKnown++
	f.RedispatchKIP += fee
	if *p.ChargeOnShop != 1 {
		return 0
	}
	f.RedispatchShopKIP += fee
	if overlap || p.IsBackward == nil || *p.IsBackward != 0 {
		return 0
	}
	f.RedispatchPending--
	f.RedispatchAllocatedKIP += fee
	return fee
}
func redispatchCostConflicts(tx *gorm.DB, account string, children map[string][]db.CarrierRedispatch) (map[string]bool, error) {
	out := map[string]bool{}
	ids := []string{}
	for id := range children {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct{ OrderID string }
	err := tx.Table("cod_supplement_lines s").Select("DISTINCT a.order_id").Joins("JOIN cod_advances a ON a.id=s.advance_id AND a.account_id=s.account_id").Where("s.account_id=? AND a.order_id IN ? AND s.source=? AND (s.freight_lak>0 OR s.fee_lak>0)", account, ids, CODAdvanceRecovery).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.OrderID] = true
	}
	return out, nil
}
