package usecase

import (
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
	"time"
)

func TestOwnerDailyDispatchEventsAndCarrierSnapshot(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.AnousithShipment{}); e != nil {
		t.Fatal(e)
	}
	a, foreign := uuid.NewString(), uuid.NewString()
	today := time.Date(2027, 1, 1, 8, 0, 0, 0, ownerZone)
	yesterday := today.Add(-24 * time.Hour)
	one, two, three, four, five := testCarrierOrder(a), testCarrierOrder(a), testCarrierOrder(a), testCarrierOrder(a), testCarrierOrder(foreign)
	one.CreatedAt = today
	one.PackedAt = nil
	one.PaymentStatus = "unpaid"
	two.CreatedAt = yesterday
	two.PackedAt = &yesterday
	two.DispatchHandoffAt = &today
	two.CarrierSyncState = "synced"
	two.CarrierTrackingStatus = "REQUESTED"
	two.DeliveryTracking = "8260000000011"
	two.PaymentStatus = "unpaid"
	three.CreatedAt = today
	three.PackedAt = &today
	three.DeliveryCourier = "HAL Logistics"
	three.PaymentStatus = "paid"
	four.CreatedAt = yesterday
	four.DeliveryCourier = "Anousith Express"
	four.CarrierSyncState = "synced"
	four.CarrierTrackingStatus = "ORIGIN_BRANCH_RECEIVED_FORWARD"
	four.DeliveryTracking = "8260000000012"
	four.FulfillmentStatus = "shipping"
	four.PaymentStatus = "unpaid"
	five.CreatedAt = today
	five.DispatchHandoffAt = &today
	link := func(o *db.OrderModel) *db.AnousithShipment {
		o.CarrierMerchant = "123"
		o.CarrierParcelID = uuid.NewString()
		return &db.AnousithShipment{AccountID: o.AccountID, OrderID: o.ID, Tracking: o.DeliveryTracking, Merchant: o.CarrierMerchant, CarrierStatus: o.CarrierTrackingStatus}
	}
	l2, l4 := link(&two), link(&four)
	insertOwnerFixtures(t, g, &one, &two, &three, &four, &five, l2, l4)
	var out OwnerDailyDispatch
	if e := loadOwnerDailyDispatch(g, a, today, &out); e != nil {
		t.Fatal(e)
	}
	if out.Date != "2027-01-01" || out.NewOrders != 2 || out.PackedToday != 1 || out.SentToday != 1 || out.AwaitPacking != 1 || out.PackedAwaitingHandoff != 1 || out.CarrierAwaiting != 1 || out.CarrierOrigin != 1 || out.CarrierBranchReceived != 1 || out.CarrierDelivered != 0 {
		t.Fatalf("events and carrier states mixed: %+v", out)
	}
	locked := testCarrierOrder(a)
	locked.CreatedAt = yesterday
	locked.CarrierSyncState, locked.CarrierTrackingStatus, locked.DeliveryTracking = "synced", "LOCKED", "8260000000019"
	locked.FulfillmentStatus = "shipping"
	returning := testCarrierOrder(a)
	returning.CreatedAt = yesterday
	returning.CarrierSyncState, returning.CarrierTrackingStatus, returning.DeliveryTracking = "synced", "TRANSIT_TO_ORIGIN_BRANCH", "8260000000020"
	returning.FulfillmentStatus = "shipping"
	lLocked, lReturning := link(&locked), link(&returning)
	orphan := testCarrierOrder(a)
	orphan.CreatedAt = yesterday
	orphan.CarrierSyncState, orphan.CarrierTrackingStatus, orphan.DeliveryTracking = "synced", "COMPLETED", "8260000000021"
	orphan.FulfillmentStatus = "delivered"
	orphan.CarrierMerchant = "123"
	orphan.CarrierParcelID = "missing"
	history := testCarrierOrder(a)
	history.CreatedAt = today
	history.Origin = "carrier_import"
	history.ExternalImportedAt = &today
	history.FulfillmentStatus = "delivered"
	insertOwnerFixtures(t, g, &locked, &returning, lLocked, lReturning, &orphan, &history)
	unsynced := testCarrierOrder(a)
	unsynced.CreatedAt = yesterday
	unsynced.FulfillmentStatus = "delivered"
	insertOwnerFixtures(t, g, &unsynced)
	if e := loadOwnerDailyDispatch(g, a, today, &out); e != nil || out.CarrierAwaiting != 1 || out.CarrierBranchReceived != 2 || out.CarrierReturning != 1 || out.CarrierReview != 3 || out.CarrierDelivered != 0 || out.NewOrders != 2 {
		t.Fatalf("exact provider status counts: %+v %v", out, e)
	}
	for i, dir := range []*int{nil, completionDirection("COMPLETED", "delivered"), completionDirection("COMPLETED", "returned")} {
		o := testCarrierOrder(a)
		o.CreatedAt = yesterday
		o.CarrierSyncState = "synced"
		o.CarrierTrackingStatus = "COMPLETED"
		o.DeliveryTracking = []string{"8260000000031", "8260000000032", "8260000000033"}[i]
		o.FulfillmentStatus = "delivered"
		if i == 2 {
			o.FulfillmentStatus = "returned"
		}
		l := link(&o)
		l.CompletionDirection = dir
		insertOwnerFixtures(t, g, &o, l)
	}
	if e := loadOwnerDailyDispatch(g, a, today, &out); e != nil || out.CarrierReview != 4 || out.CarrierDelivered != 1 || out.CarrierReturning != 2 {
		t.Fatalf("completion buckets %+v %v", out, e)
	}
	var row db.OrderModel
	if e := g.First(&row, "id=?", two.ID).Error; e != nil || row.CarrierTrackingStatus != "REQUESTED" {
		t.Fatal("carrier state changed", e)
	}
}
