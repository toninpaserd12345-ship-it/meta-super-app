package usecase

import (
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
)

func TestProfitFreightFromCarrierNoDoubleDeduction(t *testing.T) {
	zero, one := 0, 1
	price := 8.0
	origin := "2027-01-01"
	gross, net := int64(100), int64(100)
	o := db.OrderModel{DeliveryCourier: "Anousith Express", ShipmentDraft: &db.ShipmentDraft{FeePaid: false}, DeliveryTracking: "T1", CarrierParcelID: "1", Currency: "LAK", IsCOD: true, CODAmount: 100, TotalAmount: 100, FulfillmentStatus: "delivered", CostKnown: true, ProductCost: 40}
	p := carrier.MerchantParcel{ID: "1", TrackingID: "T1", ItemStatus: "COMPLETED", OriginReceiveDate: &origin, IsBackward: &zero, IsCOD: "1", ItemValueKIP: &gross, RealItemValueKIP: &net, BillNumber: "42", PackagePrice: &price, ChargeOnShop: &one}
	f := ProfitCarrierFreight{}
	r := f.apply(o, p, statementCOD{}, false)
	if r.ActualShipping == nil || *r.ActualShipping != 8 || r.Fees == nil || *r.Fees != 0 || f.MerchantKIP != 8 || f.OriginKIP != 8 || f.ReceiverSeparateKIP != 0 {
		t.Fatalf("origin actual: %+v / %+v", r, f)
	}
	actual := CollectedProfit{}
	actual.add(r, attributionCash{}, statementCOD{}, p, nil)
	if actual.Shipping != 8 || actual.KnownOrderContribution != 52 || actual.CompletedOrders != 1 {
		t.Fatalf("origin contribution: %+v", actual)
	}
	p.ChargeOnShop = &zero
	f = ProfitCarrierFreight{}
	r = f.apply(o, p, statementCOD{}, false)
	if r.ActualShipping == nil || *r.ActualShipping != 0 || f.ReceiverSeparateKIP != 8 || f.DestinationKIP != 8 || f.MerchantKIP != 0 {
		t.Fatalf("receiver pays separately: %+v / %+v", r, f)
	}
	legacy := o
	legacy.ShipmentDraft = nil
	f = ProfitCarrierFreight{}
	r = f.apply(legacy, p, statementCOD{}, false)
	if r.ActualShipping != nil || f.UnknownOrders != 1 {
		t.Fatalf("legacy payer not inferred: %+v / %+v", r, f)
	}
	net = 90
	bank := statementCOD{Gross: 100, Net: 90, Freight: 8, Fee: 2}
	f = ProfitCarrierFreight{}
	r = f.apply(o, p, bank, false)
	actual = CollectedProfit{}
	actual.add(r, attributionCash{}, bank, p, nil)
	if actual.Shipping != 8 || actual.Fees != 2 || actual.KnownOrderContribution != 50 || f.MerchantKIP != 8 || f.ReceiverSeparateKIP != 0 {
		t.Fatalf("bank deduction once: %+v / %+v", actual, f)
	}
	f = ProfitCarrierFreight{}
	r = f.apply(o, p, statementCOD{}, false)
	if r.ActualShipping != nil || f.PendingAllocationKIP != 8 || f.UnknownOrders != 1 {
		t.Fatalf("ambiguous net difference: %+v / %+v", r, f)
	}
	p.IsBackward = &one
	f = ProfitCarrierFreight{}
	r = f.apply(o, p, bank, false)
	if r.ActualShipping != nil || f.UnknownOrders != 1 {
		t.Fatalf("return not inferred: %+v / %+v", r, f)
	}
	p.IsBackward = &zero
	f = ProfitCarrierFreight{}
	r = f.apply(o, p, bank, true)
	if r.ActualShipping != nil || f.UnknownOrders != 1 {
		t.Fatalf("split not inferred: %+v / %+v", r, f)
	}
	p.RequestedOnly = true
	f = ProfitCarrierFreight{}
	r = f.apply(o, p, bank, false)
	if r.ActualShipping != nil || f.KnownParcels != 0 {
		t.Fatalf("quote isn't actual: %+v / %+v", r, f)
	}
}
