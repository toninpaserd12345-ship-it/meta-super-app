package usecase

import (
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
	"time"
)

func TestPublicOrderStatusEvidence(t *testing.T) {
	now := time.Now()
	for _, test := range []struct {
		o        db.OrderModel
		verified bool
		want     string
	}{
		{db.OrderModel{FulfillmentStatus: "confirmed", PackedAt: &now}, false, "packed"},
		{db.OrderModel{FulfillmentStatus: "confirmed", DeliveryCourier: "Anousith Express", CarrierTrackingStatus: "REQUESTED"}, true, "awaiting_branch_receipt"},
		{db.OrderModel{FulfillmentStatus: "confirmed", DeliveryCourier: "Anousith Express", CarrierTrackingStatus: "REQUESTED", DispatchHandoffAt: &now, PackedAt: &now}, true, "awaiting_branch_receipt"},
		{db.OrderModel{FulfillmentStatus: "shipping", DeliveryCourier: "Anousith Express", CarrierTrackingStatus: "ORIGIN_BRANCH_RECEIVED_FORWARD"}, true, "branch_received"},
		{db.OrderModel{FulfillmentStatus: "shipping", DeliveryCourier: "Anousith Express", CarrierTrackingStatus: "TRANSIT_TO_DEST_BRANCH"}, true, "in_transit"},
		{db.OrderModel{FulfillmentStatus: "shipping", DeliveryCourier: "Anousith Express", CarrierTrackingStatus: "DEST_BRANCH_RECEIVED_FORWARD"}, true, "arrived"},
		{db.OrderModel{FulfillmentStatus: "shipping", DeliveryCourier: "Anousith Express", CarrierTrackingStatus: "TRANSIT_TO_ORIGIN_BRANCH"}, true, "returning"},
		{db.OrderModel{FulfillmentStatus: "returned", DeliveryCourier: "Anousith Express", CarrierTrackingStatus: "COMPLETED"}, true, "returned"},
		{db.OrderModel{FulfillmentStatus: "delivered", DeliveryCourier: "Anousith Express", CarrierTrackingStatus: "COMPLETED"}, true, "delivered"},
		{db.OrderModel{FulfillmentStatus: "delivered", DeliveryCourier: "Anousith Express", CarrierTrackingStatus: "COMPLETED"}, false, "carrier_review"},
		{db.OrderModel{FulfillmentStatus: "confirmed", DeliveryCourier: "HAL Logistics", DispatchHandoffAt: &now}, false, "shipping"},
		{db.OrderModel{FulfillmentStatus: "cancelled", DeliveryCourier: "Anousith Express", CarrierTrackingStatus: "COMPLETED"}, true, "cancelled"},
	} {
		if got := publicOrderStatus(test.o, test.verified); got != test.want {
			t.Fatalf("expected %q got %q: %+v", test.want, got, test.o)
		}
	}
}

func TestPublicOrderStatusRegistryDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.AnousithShipment{}); e != nil {
		t.Fatal(e)
	}
	a := uuid.NewString()
	token := uuid.NewString()
	o := testCarrierOrder(a)
	o.OrderNumber = uuid.NewString()
	o.StatusToken = &token
	o.CarrierSyncState = "synced"
	o.CarrierMerchant = "fixture"
	o.CarrierParcelID = "123"
	o.DeliveryTracking = "8260000012345"
	o.CarrierTrackingStatus = "TRANSIT_TO_DEST_BRANCH"
	o.FulfillmentStatus = "shipping"
	insertOwnerFixtures(t, g, &o)
	u := &Orders{db: g}
	if status, e := u.Status(t.Context(), token); e != nil || status != "carrier_review" {
		t.Fatalf("unlinked: %q %v", status, e)
	}
	link := db.AnousithShipment{AccountID: a, OrderID: o.ID, Tracking: o.DeliveryTracking, Merchant: o.CarrierMerchant, CarrierStatus: o.CarrierTrackingStatus}
	insertOwnerFixtures(t, g, &link)
	if status, e := u.Status(t.Context(), token); e != nil || status != "in_transit" {
		t.Fatalf("linked: %q %v", status, e)
	}
	if e := g.Model(&o).Updates(map[string]any{"carrier_tracking_status": "COMPLETED", "fulfillment_status": "delivered"}).Error; e != nil {
		t.Fatal(e)
	}
	if e := g.Model(&link).Update("carrier_status", "COMPLETED").Error; e != nil {
		t.Fatal(e)
	}
	if status, e := u.Status(t.Context(), token); e != nil || status != "carrier_review" {
		t.Fatalf("legacy completion %q %v", status, e)
	}
	if e := g.Model(&link).Update("completion_direction", 0).Error; e != nil {
		t.Fatal(e)
	}
	if status, e := u.Status(t.Context(), token); e != nil || status != "delivered" {
		t.Fatalf("verified delivery %q %v", status, e)
	}
	if e := g.Model(&o).Update("fulfillment_status", "returned").Error; e != nil {
		t.Fatal(e)
	}
	if e := g.Model(&link).Update("completion_direction", 1).Error; e != nil {
		t.Fatal(e)
	}
	if status, e := u.Status(t.Context(), token); e != nil || status != "returned" {
		t.Fatalf("verified return %q %v", status, e)
	}
	if status, e := u.Status(t.Context(), uuid.NewString()); e == nil || status != "" {
		t.Fatalf("unknown token: %q %v", status, e)
	}
}
