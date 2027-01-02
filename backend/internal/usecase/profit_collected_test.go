package usecase

import (
	"testing"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestCollectedProfitAllChannelsAndAwaitingBank(t *testing.T) {
	zero := 0
	freight, fee := 8.0, 2.0
	gross, net := int64(100), int64(90)
	out := ProfitStatement{Missing: map[string]int{}}
	pos := db.OrderModel{Currency: "LAK", TotalAmount: 120, ProductCost: 40, CostKnown: true, FulfillmentStatus: "delivered", DeliveryCourier: "Store Pickup", PaymentMethod: "cash"}
	out.Collected.add(pos, attributionCash{receipt: 120}, statementCOD{}, carrier.MerchantParcel{}, nil)
	other := db.OrderModel{Currency: "LAK", TotalAmount: 100, CODAmount: 100, IsCOD: true, ProductCost: 40, CostKnown: true, FulfillmentStatus: "delivered", DeliveryCourier: "Other carrier", ActualShipping: &freight, Fees: &fee}
	out.Collected.add(other, attributionCash{}, statementCOD{Gross: 100, Net: 90, Freight: 8, Fee: 2}, carrier.MerchantParcel{}, nil)
	an := other
	an.DeliveryCourier = "Anousith Express"
	an.DeliveryTracking = "ABC"
	an.CarrierParcelID = "1"
	parcel := carrier.MerchantParcel{ID: "1", TrackingID: "ABC", ItemStatus: "COMPLETED", IsCOD: "1", IsBackward: &zero, ItemValueKIP: &gross, RealItemValueKIP: &net, BillNumber: "456"}
	out.Collected.add(an, attributionCash{}, statementCOD{}, parcel, nil)
	open := an
	open.FulfillmentStatus = "shipping"
	out.Collected.add(open, attributionCash{}, statementCOD{}, parcel, nil)
	if out.Collected.Gross != 320 || out.Collected.DirectReceipts != 120 || out.Collected.BankCODGross != 100 || out.Collected.CarrierCollectedAwaitingBank != 100 || out.Collected.KnownOrderContribution != 180 || out.Collected.ProductCost != 120 || out.Collected.CompletedOrders != 3 || len(out.Collected.Missing) != 0 {
		t.Fatalf("actual collected: %+v", out.Collected)
	}
	spend := int64(0)
	out.SavedSpend = &spend
	out.Cash.Overhead = 5
	out.finalizeCollectedProfit()
	if out.Collected.NetProfit == nil || *out.Collected.NetProfit != 175 {
		t.Fatalf("net profit: %+v", out.Collected)
	}
	duplicate := CollectedProfit{}
	duplicate.add(an, attributionCash{}, statementCOD{Gross: 100, Net: 90, Freight: 8, Fee: 2}, parcel, nil)
	if duplicate.Gross != 100 || duplicate.CarrierCollectedAwaitingBank != 0 {
		t.Fatalf("duplicate COD: %+v", duplicate)
	}
	duplicate.add(an, attributionCash{receipt: 100}, statementCOD{Gross: 100, Net: 90, Freight: 8, Fee: 2}, parcel, nil)
	if duplicate.Gross != 100 || duplicate.Missing["receipt_overlap"] != 1 {
		t.Fatalf("overlap: %+v", duplicate)
	}
}

func TestNonSaleReturnAndAdvanceCosts(t *testing.T) {
	freight, fee := 8.0, 2.0
	returned := db.OrderModel{Currency: "LAK", IsCOD: true, TotalAmount: 100, CODAmount: 100, ProductCost: 40, CostKnown: true, FulfillmentStatus: "returned", DeliveryCourier: "Anousith Express", ActualShipping: &freight, Fees: &fee, ReturnFee: 7, PackagingCost: 3, Items: []db.OrderItemModel{{ID: "item", Quantity: 1, CostPrice: 40}}}
	inspected := map[string]statementInspection{"item": {Sellable: 1, Inspected: 1}}
	var a CollectedProfit
	a.add(returned, attributionCash{}, statementCOD{}, carrier.MerchantParcel{}, inspected)
	if a.Gross != 0 || a.Shipping != 8 || a.ReturnFreight != 7 || a.Fees != 2 || a.Packaging != 3 || a.ProductCost != 0 || a.KnownOrderContribution != -20 || len(a.Missing) != 0 {
		t.Fatalf("return: %+v", a)
	}
	var f ProfitForecast
	returned.CODMerchantAdvanceLAK = 100
	a.add(returned, attributionCash{}, statementCOD{}, carrier.MerchantParcel{}, inspected)
	f.add(returned, inspected)
	if a.Gross != 0 || a.KnownOrderContribution != -40 || a.Missing["non_sale_product_allocation"] != 1 || f.Gross != 0 || f.Shipping != 8 || f.ReturnFreight != 7 || f.ProductCost != 0 {
		t.Fatalf("advance: %+v forecast: %+v", a, f)
	}
}

func TestDeliveredUnpaidRequiresReview(t *testing.T) {
	var actual CollectedProfit
	order := db.OrderModel{Currency: "LAK", DeliveryCourier: "Store Pickup", FulfillmentStatus: "delivered", TotalAmount: 100, PaymentStatus: "unpaid"}
	actual.add(order, attributionCash{}, statementCOD{}, carrier.MerchantParcel{}, nil)
	if actual.Gross != 0 || actual.Missing["delivered_payment_unverified"] != 1 {
		t.Fatalf("unpaid physical pickup: %+v", actual)
	}
}

func TestPendingReturnChargeIsNotSales(t *testing.T) {
	o := db.OrderModel{Currency: "LAK", IsCOD: true, TotalAmount: 100, CODAmount: 100, FulfillmentStatus: "shipping", DeliveryCourier: "Anousith Express", ReturnFee: 9}
	var a CollectedProfit
	a.add(o, attributionCash{}, statementCOD{}, carrier.MerchantParcel{}, nil)
	if a.Gross != 0 || a.ReturnFreight != 9 || a.KnownOrderContribution != -9 || a.Missing["return_cost_open"] != 1 {
		t.Fatalf("pending return fee: %+v", a)
	}
	o.FulfillmentStatus = "returned"
	var b CollectedProfit
	b.add(o, attributionCash{receipt: 100, refund: 100}, statementCOD{}, carrier.MerchantParcel{}, nil)
	if b.ReturnFreight != 9 || b.KnownOrderContribution != -9 || b.CompletedOrders != 0 {
		t.Fatalf("known fee missing with partial evidence: %+v", b)
	}
}

func TestReviewCompletionNeverFinalizesForecast(t *testing.T) {
	o := db.OrderModel{FulfillmentStatus: "review", DeliveryCourier: "Anousith Express", Currency: "LAK", TotalAmount: 100000, CODAmount: 100000, IsCOD: true, CostKnown: true, ProductCost: 40000}
	var f ProfitForecast
	f.add(o, nil)
	if f.Gross != 0 || f.ProductCost != 40000 || f.Missing["carrier_completion_review"] != 1 {
		t.Fatalf("review forecast %+v", f)
	}
	out := ProfitStatement{Missing: map[string]int{}}
	out.addCohortOrder(o, attributionCash{}, statementCOD{Gross: 100000, Net: 100000}, nil)
	if out.Cohort.Finalized != 0 || out.Cohort.Sales != 0 || out.Cohort.CODGross != 100000 || out.Missing["carrier_completion_review"] != 1 {
		t.Fatalf("review cohort %+v", out)
	}
}
