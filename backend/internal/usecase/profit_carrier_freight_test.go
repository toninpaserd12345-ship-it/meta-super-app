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

func TestRedispatchFreightIsSeparateEvidence(t *testing.T) {
	origin := "2027-01-01"
	one := 1
	price := 12.0
	o := db.OrderModel{Currency: "LAK", DeliveryCourier: "Anousith Express", DeliveryTracking: "parent"}
	c := db.CarrierRedispatch{AssociationKind: "redispatch", Merchant: "4", Tracking: "child", ParcelID: "9"}
	row := carrier.MerchantParcel{ID: "9", TrackingID: "child", OriginReceiveDate: &origin, ChargeOnShop: &one, PackagePrice: &price, ItemStatus: "ORIGIN_BRANCH_RECEIVED_FORWARD"}
	row.Customer.ID = "4"
	var f ProfitCarrierFreight
	f.observeRedispatch(o, c, row, true)
	c.AssociationKind = "carrier_rekey"
	f.observeRedispatch(o, c, row, true)
	if f.RedispatchKIP != 12 || f.RedispatchShopKIP != 12 || f.RedispatchPending != 1 || f.MerchantKIP != 0 {
		t.Fatalf("child evidence: %+v", f)
	}
}

func TestRedispatchShopCostAllocatedOnlyWithNoOverlap(t *testing.T) {
	origin := "2027-01-01"
	one, zero := 1, 0
	price := 12000.0
	o := db.OrderModel{Currency: "LAK", DeliveryCourier: "Anousith Express"}
	child := db.CarrierRedispatch{AssociationKind: "redispatch", Merchant: "4", Tracking: "child", ParcelID: "9"}
	row := carrier.MerchantParcel{ID: "9", TrackingID: "child", OriginReceiveDate: &origin, ChargeOnShop: &one, IsBackward: &zero, PackagePrice: &price, ItemStatus: "ORIGIN_BRANCH_RECEIVED_FORWARD"}
	row.Customer.ID = "4"
	var f ProfitCarrierFreight
	if n := f.observeRedispatch(o, child, row, false); n != 12000 || f.RedispatchAllocatedKIP != 12000 || f.RedispatchPending != 0 {
		t.Fatalf("safe distinct forward cost: %+v", f)
	}
	if n := f.observeRedispatch(o, child, row, true); n != 0 || f.RedispatchPending != 1 || f.RedispatchAllocatedKIP != 12000 {
		t.Fatalf("overlap: %+v", f)
	}
	row.ChargeOnShop = &zero
	if n := f.observeRedispatch(o, child, row, false); n != 0 || f.RedispatchPending != 2 {
		t.Fatalf("unknown payer: %+v", f)
	}
}

func TestCarrierFreightConflictBlocksFinalProfit(t *testing.T) {
	zero, one := 0, 1
	price, recorded, fee := 8.0, 2.0, 0.0
	received := "2027-01-01"
	o := db.OrderModel{DeliveryCourier: "Anousith Express", DeliveryTracking: "T1", CarrierParcelID: "1", Currency: "LAK", TotalAmount: 100, FulfillmentStatus: "delivered", CostKnown: true, ProductCost: 40, ActualShipping: &recorded, Fees: &fee}
	p := carrier.MerchantParcel{ID: "1", TrackingID: "T1", ItemStatus: "COMPLETED", OriginReceiveDate: &received, IsBackward: &zero, PackagePrice: &price, ChargeOnShop: &one}
	spend := int64(0)
	out := ProfitStatement{Missing: map[string]int{}, SavedSpend: &spend}
	out.addOrderWithCarrierFreight(o, attributionCash{receipt: 100}, statementCOD{}, p, false, nil)
	out.finalizeCollectedProfit()
	if out.CarrierFreight.AllocatedParcels != 0 || out.CarrierFreight.PendingAllocationKIP != 8 || out.Missing["carrier_freight_allocation"] != 1 || out.Collected.Missing["carrier_freight_allocation"] != 1 || out.Forecast.Missing["carrier_freight_allocation"] != 1 || out.Cohort.Finalized != 0 || out.Collected.CompletedOrders != 0 || out.Collected.KnownOrderContribution != 0 || out.Collected.NetProfit != nil {
		t.Fatalf("conflicting accepted freight must block final result: %+v", out)
	}
	o.ActualShipping = &price
	out = ProfitStatement{Missing: map[string]int{}, SavedSpend: &spend}
	out.addOrderWithCarrierFreight(o, attributionCash{receipt: 100}, statementCOD{}, p, false, nil)
	out.finalizeCollectedProfit()
	if out.CarrierFreight.AllocatedParcels != 1 || out.Cohort.Finalized != 1 || out.Collected.NetProfit == nil || *out.Collected.NetProfit != 52 {
		t.Fatalf("fully reconciled origin freight: %+v", out)
	}
}

func TestForecastAnousithSubtotalsForProviderReplacement(t *testing.T) {
	f := ProfitForecast{}
	actual := float64(8000)
	an := db.OrderModel{DeliveryCourier: "Anousith Express", Currency: "LAK", TotalAmount: 120000, FulfillmentStatus: "delivered", CostKnown: true, ProductCost: 50000, ActualShipping: &actual, ReturnFee: 3000}
	other := db.OrderModel{DeliveryCourier: "Other carrier", Currency: "LAK", TotalAmount: 100000, FulfillmentStatus: "pending", CostKnown: true, ProductCost: 40000, StoreShippingCost: 5000, ReturnFee: 1000}
	f.add(an, nil)
	f.add(other, nil)
	if f.Shipping != 13000 || f.AnousithShipping != 8000 || f.ReturnFreight != 4000 || f.AnousithReturnFreight != 3000 || f.Gross != 220000 {
		t.Fatalf("forecast split: %+v", f)
	}
	if an.ActualShipping == nil || *an.ActualShipping != 8000 {
		t.Fatal("forecast changed actual charge")
	}
}
