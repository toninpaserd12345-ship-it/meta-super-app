package usecase

import (
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
	"time"
)

func TestOwnerDailyDispatchEventsAndCarrierSnapshot(t *testing.T) {
	g := openOwnerLedgerFixture(t)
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
	insertOwnerFixtures(t, g, &one, &two, &three, &four, &five)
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
	insertOwnerFixtures(t, g, &locked, &returning)
	if e := loadOwnerDailyDispatch(g, a, today, &out); e != nil || out.CarrierAwaiting != 1 || out.CarrierBranchReceived != 2 || out.CarrierReturning != 1 {
		t.Fatalf("exact provider status counts: %+v %v", out, e)
	}
	var row db.OrderModel
	if e := g.First(&row, "id=?", two.ID).Error; e != nil || row.CarrierTrackingStatus != "REQUESTED" {
		t.Fatal("carrier state changed", e)
	}
}
