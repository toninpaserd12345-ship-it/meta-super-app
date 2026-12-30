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
