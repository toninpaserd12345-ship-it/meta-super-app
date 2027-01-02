package usecase

import (
	"errors"
	"testing"
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestOwnerOverviewWindow(t *testing.T) {
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, ownerZone)
	filter := OwnerOverviewFilter{From: "2026-12-30", Through: "2026-12-31", Currency: "LAK"}
	from, until, err := ownerWindow(filter, now)
	if err != nil || !from.Equal(time.Date(2026, 12, 29, 17, 0, 0, 0, time.UTC)) || until.Sub(from) != 48*time.Hour {
		t.Fatalf("unexpected window: %s through %s: %v", from, until, err)
	}
	filter.Through = "2027-01-01"
	if _, _, err := ownerWindow(filter, now); !errors.Is(err, ErrOwnerOverviewFilter) {
		t.Fatalf("future period yielded %v", err)
	}
}

func TestOwnerOverviewCohortDoesNotTreatOrderStatusAsCash(t *testing.T) {
	overview := OwnerOverview{Filter: OwnerOverviewFilter{Currency: "LAK"}, Queues: map[string]OwnerQueue{}}
	orders := []db.OrderModel{
		{ID: "partial", FulfillmentStatus: "delivered", PaymentStatus: "paid", IsCOD: true, CODAmount: 100, TotalAmount: 100, Currency: "LAK", CostKnown: true, ProductCost: 40, VerifiedAd: "ad", AdAccount: "act_1"},
		{ID: "legacy", FulfillmentStatus: "delivered", IsCOD: true, CODAmount: 200, TotalAmount: 200, Currency: "LAK", CODTransferStatus: "transferred"},
		{ID: "returned", FulfillmentStatus: "returned", IsCOD: true, CODAmount: 300, TotalAmount: 300, Currency: "LAK"},
		{ID: "cancelled", FulfillmentStatus: "cancelled", TotalAmount: 400, Currency: "LAK"},
	}
	verified := summarizeOwnerCohort(&overview, orders, map[string]ownerRemittance{
		"partial": {Gross: 60, Net: 55},
	}, map[string]bool{})
	if overview.Cohort.NetSalesMinor != 300 || overview.Cohort.CostKnownOrders != 1 || overview.Cohort.CostEligibleOrders != 3 {
		t.Fatalf("unexpected cohort %+v", overview.Cohort)
	}
	if overview.Cash != nil || overview.COD != (OwnerCOD{VerifiedGrossLAK: 60, VerifiedNetLAK: 55, RemainingLAK: 40, LegacyOrders: 1, LegacyGrossLAK: 200}) {
		t.Fatalf("unexpected cash/COD: %+v %+v", overview.Cash, overview.COD)
	}
	if overview.Queues["returns"].Count != 1 || overview.Queues["cod"].Count != 2 || !verified["act_1\x00ad"] {
		t.Fatalf("queues or attribution missing: %+v %+v", overview.Queues, verified)
	}
}

func TestOwnerCODOpenForecastSeparateFromActual(t *testing.T) {
	out := OwnerOverview{Filter: OwnerOverviewFilter{Currency: "LAK"}, Queues: map[string]OwnerQueue{}}
	orders := []db.OrderModel{
		{ID: "open", FulfillmentStatus: "shipping", IsCOD: true, Currency: "LAK", CODAmount: 120},
		{ID: "waiting", FulfillmentStatus: "pending", IsCOD: true, Currency: "LAK", CODAmount: 80},
		{ID: "delivered", FulfillmentStatus: "delivered", IsCOD: true, Currency: "LAK", CODAmount: 100},
		{ID: "returned", FulfillmentStatus: "returned", IsCOD: true, Currency: "LAK", CODAmount: 500},
		{ID: "cancelled", FulfillmentStatus: "cancelled", IsCOD: true, Currency: "LAK", CODAmount: 500},
		{ID: "external", Origin: "carrier_import", FulfillmentStatus: "shipping", IsCOD: true, Currency: "LAK", CODAmount: 500},
		{ID: "advance", FulfillmentStatus: "shipping", IsCOD: true, Currency: "LAK", CODAmount: 500, CODMerchantAdvanceLAK: 500},
	}
	summarizeOwnerCohort(&out, orders, map[string]ownerRemittance{"delivered": {Gross: 40, Net: 35}}, map[string]bool{})
	if out.COD.ExpectedOpenLAK != 200 || out.COD.ExpectedOpenOrders != 2 || out.COD.RemainingLAK != 60 || out.COD.VerifiedNetLAK != 35 {
		t.Fatalf("unexpected forecast/actual: %+v", out.COD)
	}
}

func TestOwnerCompletedModesAreSeparate(t *testing.T) {
	out := OwnerOverview{Filter: OwnerOverviewFilter{Currency: "LAK"}, Queues: map[string]OwnerQueue{}}
	orders := []db.OrderModel{
		{ID: "pos", Origin: "pos", FulfillmentStatus: "delivered"},
		{ID: "pickup", DeliveryCourier: "Store Pickup", FulfillmentStatus: "delivered"},
		{ID: "carrier", DeliveryCourier: "Anousith Express", CarrierSyncState: "synced", CarrierTrackingStatus: "COMPLETED", CarrierRegistryState: "delivered", DeliveryTracking: "123456789", FulfillmentStatus: "delivered"},
		{ID: "manual", DeliveryCourier: "Other", FulfillmentStatus: "delivered"},
		{ID: "shopadvance", DeliveryCourier: "Anousith Express", CarrierSyncState: "synced", CarrierTrackingStatus: "COMPLETED", DeliveryTracking: "123456780", FulfillmentStatus: "delivered", CODMerchantAdvanceLAK: 500},
	}
	summarizeOwnerCohort(&out, orders, nil, nil)
	if out.Cohort.Delivered != 4 || out.Cohort.CompletedPOS != 1 || out.Cohort.CompletedPickup != 1 || out.Cohort.CompletedCarrier != 1 || out.Cohort.CompletedOther != 1 {
		t.Fatalf("incorrect breakdown %+v", out.Cohort)
	}
}

func TestOwnerCohortExcludesExternalHistoryAndPreservesAdvanceCost(t *testing.T) {
	now := time.Now()
	out := OwnerOverview{Filter: OwnerOverviewFilter{Currency: "LAK"}, Queues: map[string]OwnerQueue{}}
	orders := []db.OrderModel{
		{ID: "own", Origin: "manual", FulfillmentStatus: "delivered", Currency: "LAK", IsCOD: true, CODAmount: 100, TotalAmount: 100, CostKnown: true, ProductCost: 40},
		{ID: "external", Origin: "carrier_import", FulfillmentStatus: "delivered", Currency: "LAK", IsCOD: true, CODAmount: 200, TotalAmount: 200, CostKnown: true, ProductCost: 80},
		{ID: "imported", Origin: "manual", ExternalImportedAt: &now, FulfillmentStatus: "delivered", Currency: "LAK", IsCOD: true, CODAmount: 300, TotalAmount: 300, CostKnown: true, ProductCost: 100},
		{ID: "merchant", Origin: "manual", FulfillmentStatus: "delivered", Currency: "LAK", IsCOD: true, CODAmount: 400, TotalAmount: 400, CODMerchantAdvanceLAK: 400, CostKnown: true, ProductCost: 120},
	}
	summarizeOwnerCohort(&out, orders, map[string]ownerRemittance{"external": {Gross: 200, Net: 190}, "own": {Gross: 25, Net: 20}}, nil)
	if out.Cohort.Orders != 2 || out.Cohort.Delivered != 1 || out.Cohort.NetSalesMinor != 100 || out.Cohort.KnownProductCostMinor != 160 || out.COD.RemainingLAK != 75 || out.COD.VerifiedNetLAK != 20 {
		t.Fatalf("%+v %+v", out.Cohort, out.COD)
	}
}
