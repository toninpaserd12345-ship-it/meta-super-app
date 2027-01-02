package usecase

import (
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
	"time"
)

func TestCarrierFollowupVerifiedStages(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, ownerZone)
	start := now.Add(-8 * 24 * time.Hour)
	a := uuid.NewString()
	o := testCarrierOrder(a)
	o.Origin = "manual"
	o.CreatedAt = start
	o.IsCOD = true
	o.CarrierSubmittedAt = &start
	o.CarrierMerchant = "123"
	o.CarrierParcelID = "55"
	o.CarrierSyncState = "synced"
	o.DeliveryCourier = "Anousith Express"
	o.DeliveryTracking = "8260000000001"
	o.CarrierTrackingStatus = "TRANSIT_TO_DEST_BRANCH"
	o.CarrierTrackingCheckedAt = &now
	o.FulfillmentStatus = "shipping"
	o.PaymentStatus = "unpaid"
	link := db.AnousithShipment{AccountID: a, OrderID: o.ID, Tracking: o.DeliveryTracking, Merchant: o.CarrierMerchant, CarrierStatus: o.CarrierTrackingStatus}
	for _, tc := range []struct {
		days int
		want string
	}{{0, ""}, {2, ""}, {3, "urgent3"}, {4, "urgent3"}, {5, "urgent5"}, {6, "urgent5"}, {7, "urgent7"}, {9, "urgent7"}} {
		since := now.Add(-time.Duration(tc.days) * 24 * time.Hour)
		o.DispatchHandoffAt = &start
		o.CarrierOriginReceivedAt = &since
		f := carrierFollowup(o, link, now)
		if tc.want == "" {
			if f != nil {
				t.Fatal(tc, f)
			}
		} else if f == nil || f.Kind != tc.want || f.Days != tc.days {
			t.Fatal(tc, f)
		}
	}
	// Only a verified carrier receipt starts the customer follow-up clock.
	o.CarrierOriginReceivedAt = nil
	if f := carrierFollowup(o, link, now); f == nil || f.Kind != "needs_review" {
		t.Fatal("handoff used as carrier receipt", f)
	}
	o.CarrierTrackingStatus = "REQUESTED"
	link.CarrierStatus = o.CarrierTrackingStatus
	if f := carrierFollowup(o, link, now); f == nil || f.Kind != "awaiting_branch" {
		t.Fatal("unaccepted bill treated as customer delay", f)
	}
	o.CarrierTrackingStatus = "LOCKED"
	link.CarrierStatus = o.CarrierTrackingStatus
	if f := carrierFollowup(o, link, now); f == nil || f.Kind != "awaiting_branch" {
		t.Fatal(f)
	}
	o.DispatchHandoffAt = nil
	if f := carrierFollowup(o, link, now); f != nil {
		t.Fatal("bill creation used as handoff", f)
	}
	o.CarrierTrackingStatus = "TRANSIT_TO_DEST_BRANCH"
	link.CarrierStatus = o.CarrierTrackingStatus
	patch := map[string]any{}
	setCarrierReceiptDate(patch, o, start.Format(time.RFC3339), now)
	at, ok := patch["carrier_origin_received_at"].(time.Time)
	if !ok {
		t.Fatal("missing actual receipt")
	}
	o.CarrierOriginReceivedAt = &at
	if f := carrierFollowup(o, link, now); f == nil || f.Kind != "urgent7" {
		t.Fatal(f)
	}
	stale := now.Add(-24 * time.Hour)
	o.CarrierTrackingCheckedAt = &stale
	if f := carrierFollowup(o, link, now); f == nil || f.Kind != "needs_review" {
		t.Fatal("stale status", f)
	}
	o.CarrierTrackingCheckedAt = nil
	if f := carrierFollowup(o, link, now); f == nil || f.Kind != "needs_review" {
		t.Fatal("missing status timestamp", f)
	}
	future := now.Add(time.Hour)
	o.CarrierTrackingCheckedAt = &future
	if f := carrierFollowup(o, link, now); f == nil || f.Kind != "needs_review" {
		t.Fatal("future timestamp", f)
	}
	o.CarrierTrackingCheckedAt = &now
	copy := o
	copy.Origin = "carrier_import"
	if carrierFollowup(copy, link, now) != nil {
		t.Fatal("external historical parcel counted")
	}
	bad := link
	bad.AccountID = uuid.NewString()
	if carrierFollowup(o, bad, now) != nil {
		t.Fatal("cross-workspace parcel counted")
	}
	bad = link
	bad.Tracking = "8260000000002"
	if carrierFollowup(o, bad, now) != nil {
		t.Fatal("mismatched tracking")
	}
	o.CarrierTrackingStatus = "TRANSIT_TO_ORIGIN_BRANCH"
	link.CarrierStatus = o.CarrierTrackingStatus
	if f := carrierFollowup(o, link, now); f == nil || f.Kind != "returning" {
		t.Fatal(f)
	}
	o.CarrierTrackingStatus = "COMPLETED"
	link.CarrierStatus = "COMPLETED"
	o.FulfillmentStatus = "delivered"
	if carrierFollowup(o, link, now) != nil {
		t.Fatal("completed parcel still overdue")
	}
}

func TestPickupClockFromVerifiedDestination(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, ownerZone)
	origin := now.Add(-10 * 24 * time.Hour)
	o := testCarrierOrder(uuid.NewString())
	o.CreatedAt = origin
	o.CarrierSubmittedAt = &origin
	o.CarrierOriginReceivedAt = &origin
	o.Origin = "manual"
	o.IsCOD = true
	o.CarrierMerchant = "123"
	o.CarrierParcelID = "55"
	o.CarrierSyncState = "synced"
	o.DeliveryTracking = "8260000000139"
	o.CarrierTrackingStatus = "DEST_BRANCH_RECEIVED_FORWARD"
	o.CarrierTrackingCheckedAt = &now
	o.FulfillmentStatus = "shipping"
	o.PaymentStatus = "unpaid"
	o.BranchName = "QA Destination"
	link := db.AnousithShipment{AccountID: o.AccountID, OrderID: o.ID, Merchant: o.CarrierMerchant, Tracking: o.DeliveryTracking, CarrierStatus: o.CarrierTrackingStatus}
	if f := carrierFollowup(o, link, now); f == nil || f.Kind != "needs_review" || f.Basis != "destination_pickup" {
		t.Fatalf("missing destination arrival must not use old origin: %+v", f)
	}
	for _, days := range []int{1, 3, 5, 7} {
		at := now.Add(-time.Duration(days) * 24 * time.Hour)
		patch := map[string]any{}
		setCarrierDestinationReceiptDate(patch, o, at.Format(time.RFC3339), "QA Destination", "DEST_BRANCH_RECEIVED_FORWARD", now)
		o.CarrierDestinationReceivedAt = &at
		o.CarrierDestinationBranch = "QA Destination"
		f := carrierFollowup(o, link, now)
		if days == 1 {
			if f != nil {
				t.Fatalf("long transit incorrectly triggers pickup: %+v", f)
			}
			continue
		}
		if f == nil || f.Days != days || f.Basis != "destination_pickup" || f.PickupDeadlineAt == nil || !f.PickupDeadlineAt.Equal(at.Add(7*24*time.Hour)) {
			t.Fatalf("wrong pickup clock: %+v", f)
		}
	}
	patch := map[string]any{}
	setCarrierDestinationReceiptDate(patch, o, "", "QA Destination", "DEST_BRANCH_RECEIVED_FORWARD", now)
	if len(patch) != 0 {
		t.Fatalf("missing field erased known same-branch evidence: %+v", patch)
	}
	o.CarrierCurrentBranch = "QA New Branch"
	if f := carrierFollowup(o, link, now); f == nil || f.Kind != "needs_review" {
		t.Fatal("old branch used as new pickup", f)
	}
	reset := now.Add(-time.Hour)
	o.CarrierPickupResetAt = &reset
	at := now.Add(-5 * 24 * time.Hour)
	patch = map[string]any{}
	setCarrierDestinationReceiptDate(patch, o, at.Format(time.RFC3339), "QA New Branch", "DEST_BRANCH_RECEIVED_FORWARD", now)
	if p, ok := patch["carrier_destination_received_at"]; !ok || p != nil {
		t.Fatalf("old date survived route change: %+v", patch)
	}
	newer := now.Add(-30 * time.Minute)
	patch = map[string]any{}
	setCarrierDestinationReceiptDate(patch, o, newer.Format(time.RFC3339), "QA New Branch", "DEST_BRANCH_RECEIVED_FORWARD", now)
	if got, ok := patch["carrier_destination_received_at"].(time.Time); !ok || !got.Equal(newer) {
		t.Fatalf("new route arrival rejected: %+v", patch)
	}
	patch = map[string]any{}
	setCarrierDestinationReceiptDate(patch, o, "", "QA New Branch", "TRANSIT_TO_DEST_BRANCH", now)
	if p, ok := patch["carrier_destination_received_at"]; !ok || p != nil {
		t.Fatal("forward transit regression did not clear pickup clock")
	}
}

func TestCarrierFollowupCountsDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if err := g.AutoMigrate(&db.AnousithShipment{}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, ownerZone)
	a, b := uuid.NewString(), uuid.NewString()
	w1, w2 := uuid.NewString(), uuid.NewString()
	fixture := func(account string, days int, status, origin string, verified bool) {
		at := now.Add(-time.Duration(days) * 24 * time.Hour)
		o := testCarrierOrder(account)
		o.Origin = origin
		o.WarehouseID = w1
		if days >= 7 {
			o.WarehouseID = w2
		}
		o.IsCOD = true
		o.CreatedAt = at
		o.CarrierSubmittedAt = &at
		o.DispatchHandoffAt = &at
		o.CarrierOriginReceivedAt = &at
		if status == "DEST_BRANCH_RECEIVED_FORWARD" {
			o.CarrierDestinationReceivedAt = &at
			o.CarrierDestinationBranch = "QA Destination"
			o.BranchName = "QA Destination"
		}
		o.CarrierTrackingCheckedAt = &now
		o.CarrierMerchant = "123"
		o.CarrierParcelID = uuid.NewString()
		o.CarrierSyncState = "synced"
		o.DeliveryCourier = "Anousith Express"
		o.DeliveryTracking = "82600000" + string(rune('0'+days)) + "123"
		o.CarrierTrackingStatus = status
		o.FulfillmentStatus = "shipping"
		o.PaymentStatus = "unpaid"
		o.OrderNumber = uuid.NewString()
		insertOwnerFixtures(t, g, &o)
		if verified {
			insertOwnerFixtures(t, g, &db.AnousithShipment{AccountID: account, OrderID: o.ID, Tracking: o.DeliveryTracking, Merchant: o.CarrierMerchant, CarrierStatus: status})
		}
	}
	fixture(a, 3, "REQUESTED", "manual", true)
	fixture(a, 5, "TRANSIT_TO_DEST_BRANCH", "manual", true)
	fixture(a, 7, "DEST_BRANCH_RECEIVED_FORWARD", "manual", true)
	fixture(a, 1, "TRANSIT_TO_ORIGIN_BRANCH", "manual", true)
	fixture(a, 8, "TRANSIT_TO_DEST_BRANCH", "carrier_import", true)
	fixture(a, 9, "TRANSIT_TO_DEST_BRANCH", "manual", false)
	fixture(b, 7, "DEST_BRANCH_RECEIVED_FORWARD", "manual", true)
	counts, err := loadCarrierFollowupCounts(g, a, now)
	if err != nil || counts != (CarrierFollowupCounts{AwaitingBranch: 1, Days5: 1, Days7: 1, Returning: 1, TransitOverdue: 1, PickupOverdue: 1}) {
		t.Fatalf("%+v %v", counts, err)
	}
	scoped, err := loadScopedCarrierFollowupCounts(g, WarehouseScope{account: a, Restricted: true, WarehouseIDs: []string{w1}}, now)
	if err != nil || scoped != (CarrierFollowupCounts{AwaitingBranch: 1, Days5: 1, Returning: 1, TransitOverdue: 1}) {
		t.Fatalf("restricted %+v %v", scoped, err)
	}
	scoped, err = loadScopedCarrierFollowupCounts(g, WarehouseScope{account: a, Restricted: true}, now)
	if err != nil || scoped != (CarrierFollowupCounts{}) {
		t.Fatalf("empty scope %+v %v", scoped, err)
	}
	scoped, err = loadScopedCarrierFollowupCounts(g, WarehouseScope{account: b, Restricted: true, WarehouseIDs: []string{w2}}, now)
	if err != nil || scoped != (CarrierFollowupCounts{Days7: 1, PickupOverdue: 1}) {
		t.Fatalf("foreign account %+v %v", scoped, err)
	}

}

func TestCarrierRegistryClassification(t *testing.T) {
	o := testCarrierOrder(uuid.NewString())
	o.CarrierSyncState = "synced"
	o.CarrierMerchant = "123"
	o.CarrierParcelID = "45"
	o.DeliveryTracking = "8260000000011"
	l := db.AnousithShipment{AccountID: o.AccountID, OrderID: o.ID, Merchant: o.CarrierMerchant, Tracking: o.DeliveryTracking}
	for _, tc := range []struct{ status, fulfillment, want string }{{"REQUESTED", "confirmed", "awaiting"}, {"LOCKED", "confirmed", "review"}, {"ORIGIN_BRANCH_RECEIVED_FORWARD", "shipping", "origin"}, {"TRANSIT_TO_DEST_BRANCH", "shipping", "transit"}, {"DEST_BRANCH_RECEIVED_FORWARD", "shipping", "destination"}, {"COMPLETED", "delivered", "delivered"}, {"COMPLETED", "returned", "returning"}, {"TRANSIT_TO_ORIGIN_BRANCH", "shipping", "returning"}} {
		o.CarrierTrackingStatus = tc.status
		o.FulfillmentStatus = tc.fulfillment
		l.CarrierStatus = tc.status
		l.CompletionDirection = completionDirection(tc.status, tc.fulfillment)
		v, k := classifyCarrierRegistry(o, l, true)
		if !v || k != tc.want {
			t.Fatal(tc, v, k)
		}
		v, k = classifyCarrierRegistry(o, l, false)
		if v || k != "review" {
			t.Fatal("missing", v, k)
		}
		if tc.status == "COMPLETED" {
			legacy := l
			legacy.CompletionDirection = nil
			if v, k := classifyCarrierRegistry(o, legacy, true); !v || k != "review" {
				t.Fatal("legacy completion", v, k)
			}
		}
		foreign := l
		foreign.AccountID = uuid.NewString()
		v, k = classifyCarrierRegistry(o, foreign, true)
		if v || k != "review" {
			t.Fatal("foreign", v, k)
		}
		mismatch := l
		mismatch.CarrierStatus = "BAD"
		v, k = classifyCarrierRegistry(o, mismatch, true)
		if v || k != "review" {
			t.Fatal("different status", v, k)
		}
	}
}
