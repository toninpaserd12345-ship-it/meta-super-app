package usecase

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestManualCarrierRouteSyncDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.AnousithConnection{}, &db.AnousithShipment{}, &db.CarrierParcelSnapshot{}, &db.CarrierRouteSync{}); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	a, b := uuid.NewString(), uuid.NewString()
	now := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
	o := testCarrierOrder(a)
	o.DeliveryCourier = "Anousith Express"
	o.Origin = "manual"
	o.CarrierSubmittedAt = &now
	o.CarrierSyncState = "synced"
	o.CarrierMerchant = "123"
	o.CarrierParcelID = "101"
	o.DeliveryTracking = "8260000010101"
	o.BranchName = "Original"
	o.BranchAddress = "Original address"
	o.FulfillmentStatus = "shipping"
	o.CarrierTrackingStatus = "TRANSIT_TO_DEST_BRANCH"
	session := db.AnousithConnection{AccountID: a, Merchant: "123", Revision: uuid.NewString(), Ciphertext: []byte("fixture"), ExpiresAt: time.Now().Add(time.Hour)}
	insertOwnerFixtures(t, g, &o, &session, &db.AnousithShipment{AccountID: a, OrderID: o.ID, Merchant: "123", Tracking: o.DeliveryTracking, CarrierStatus: o.CarrierTrackingStatus})
	child := db.CarrierRedispatch{ID: uuid.NewString(), AccountID: a, OrderID: o.ID, Merchant: "123", Tracking: "8260000010102", ParcelID: "102", ParentTracking: o.DeliveryTracking, DestinationBranch: "Child original", DestinationAddress: "Child original address", Status: "REQUESTED", ObservedAt: now}
	insertOwnerFixtures(t, g, &child)
	snap := func(id, tracking, branch string) {
		data, _ := json.Marshal(map[string]any{"_id": id, "trackingId": tracking, "customerId": map[string]any{"id_list": "123"}, "itemStatus": "TRANSIT_TO_DEST_BRANCH", "receiverName": "Fixture", "receiverPhone": "02000000000", "destBranchId": map[string]any{"branch_name": branch, "branch_address": branch + " address"}})
		insertOwnerFixtures(t, g, &db.CarrierParcelSnapshot{AccountID: a, Provider: "Anousith Express", Merchant: "123", ParcelID: id, Tracking: tracking, Data: data, Revision: session.Revision, LastSeenAt: now})
	}
	// The real provider can report the same branch and omit its address.
	// That must not overwrite the known destination or create a route revision.
	raw, _ := json.Marshal(map[string]any{"_id": "101", "trackingId": o.DeliveryTracking, "customerId": map[string]any{"id_list": "123"}, "itemStatus": "REQUESTED", "destBranchId": map[string]any{"branch_name": "Original"}})
	insertOwnerFixtures(t, g, &db.CarrierParcelSnapshot{AccountID: a, Provider: "Anousith Express", Merchant: "123", ParcelID: "101", Tracking: o.DeliveryTracking, Data: raw, Revision: session.Revision, LastSeenAt: now})
	u := &Anousith{db: g}
	unchanged, e := u.PreviewRouteSync(ctx, a, o.ID, o.DeliveryTracking)
	if e != nil || unchanged.Changed || unchanged.AddressReported || unchanged.DestinationAddress != o.BranchAddress {
		t.Fatalf("missing address is not a change: %+v %v", unchanged, e)
	}
	if _, e = u.ConfirmRouteSync(ctx, a, "owner", o.ID, CarrierRouteInput{Tracking: o.DeliveryTracking, Confirmed: true, ObservedAt: now}); e != nil {
		t.Fatal(e)
	}
	if e = g.Where("account_id=? AND parcel_id=?", a, "101").Delete(&db.CarrierParcelSnapshot{}).Error; e != nil {
		t.Fatal(e)
	}
	snap("101", o.DeliveryTracking, "New branch")
	snap("102", child.Tracking, "New child branch")
	p, e := u.PreviewRouteSync(ctx, a, o.ID, o.DeliveryTracking)
	if e != nil || !p.Changed || p.PreviousBranch != "Original" || p.DestinationBranch != "New branch" {
		t.Fatalf("preview %+v %v", p, e)
	}
	if _, e = u.ConfirmRouteSync(ctx, b, "owner", o.ID, CarrierRouteInput{Tracking: o.DeliveryTracking, Confirmed: true, ObservedAt: now}); e == nil {
		t.Fatal("cross tenant")
	}
	if _, e = u.ConfirmRouteSync(ctx, a, "owner", o.ID, CarrierRouteInput{Tracking: o.DeliveryTracking, Confirmed: true, ObservedAt: now.Add(-time.Second)}); e == nil {
		t.Fatal("stale evidence")
	}
	for _, tracking := range []string{o.DeliveryTracking, child.Tracking, o.DeliveryTracking} {
		if _, e = u.ConfirmRouteSync(ctx, a, "owner", o.ID, CarrierRouteInput{Tracking: tracking, Confirmed: true, ObservedAt: now}); e != nil {
			t.Fatal(e)
		}
	}
	var order db.OrderModel
	if e = g.Where("id=?", o.ID).Take(&order).Error; e != nil || order.BranchName != "Original" || order.CarrierCurrentBranch != "New branch" || order.DeliveryTracking != o.DeliveryTracking || order.FulfillmentStatus != "shipping" {
		t.Fatalf("original overwritten %+v %v", order, e)
	}
	var c db.CarrierRedispatch
	if e = g.Where("id=?", child.ID).Take(&c).Error; e != nil || c.DestinationBranch != "Child original" || c.CurrentBranch != "New child branch" {
		t.Fatalf("child overwritten %+v %v", c, e)
	}
	var count int64
	if e = g.Model(&db.CarrierRouteSync{}).Where("account_id=?", a).Count(&count).Error; e != nil || count != 2 {
		t.Fatal("route replay", count, e)
	}
	for _, m := range []any{&db.MoneyEvent{}, &db.StockMovement{}, &db.CODRemittanceBatch{}} {
		if e = g.Model(m).Where("account_id=?", a).Count(&count).Error; e != nil || count != 0 {
			t.Fatal("side effect", m, count, e)
		}
	}
}
