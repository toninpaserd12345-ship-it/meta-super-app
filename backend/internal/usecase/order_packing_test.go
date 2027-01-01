package usecase

import (
	"context"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
	"time"
)

func TestOrderPackingIntegration(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if err := g.AutoMigrate(&db.WorkspaceAuditEvent{}, &db.AnousithShipment{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	account, foreign := uuid.NewString(), uuid.NewString()
	u := &Orders{db: g}
	a, b, c := testCarrierOrder(account), testCarrierOrder(account), testCarrierOrder(foreign)
	a.DeliveryCourier = "Own Delivery"
	a.TotalAmount = 100000
	b.CarrierSyncState = "synced"
	b.CarrierTrackingStatus = "REQUESTED"
	insertOwnerFixtures(t, g, &a, &b, &c)
	change := func(id, action, date string) (*db.OrderModel, error) {
		return u.UpdateOrderPacking(ctx, account, id, OrderPackingInput{ActorID: "fixture-staff", Action: action, DispatchDate: date})
	}
	if _, err := change(c.ID, "pack", ""); err == nil {
		t.Fatal("foreign order allowed")
	}
	if _, err := change(a.ID, "schedule", "2027-02-30"); err == nil {
		t.Fatal("invalid date accepted")
	}
	if _, err := change(a.ID, "handoff", ""); err == nil {
		t.Fatal("unpacked order handed over")
	}
	if got, err := change(a.ID, "schedule", "2027-01-02"); err != nil || got.DispatchDate != "2027-01-02" {
		t.Fatalf("schedule: %+v %v", got, err)
	}
	first, err := change(a.ID, "pack", "")
	if err != nil || first.PackedAt == nil {
		t.Fatalf("pack: %+v %v", first, err)
	}
	again, err := change(a.ID, "pack", "")
	if err != nil || !first.PackedAt.Equal(*again.PackedAt) {
		t.Fatalf("duplicate pack: %v", err)
	}
	got, err := change(a.ID, "handoff", "")
	if err != nil || got.DispatchHandoffAt == nil || got.FulfillmentStatus != "shipping" || got.TotalAmount != a.TotalAmount || got.PaymentStatus != a.PaymentStatus {
		t.Fatalf("manual handoff: %+v %v", got, err)
	}
	if _, err = change(a.ID, "unpack", ""); err == nil {
		t.Fatal("accepted handoff undone")
	}
	if _, err = change(b.ID, "pack", ""); err != nil {
		t.Fatal(err)
	}
	if _, err = change(b.ID, "handoff", ""); err == nil {
		t.Fatal("unverified carrier handoff allowed")
	}
	// A verified carrier collection records only our dispatch timestamp.
	if err = g.Model(&b).Updates(map[string]any{"delivery_tracking": "8260000000009", "carrier_merchant": "123", "carrier_parcel_id": "987"}).Error; err != nil {
		t.Fatal(err)
	}
	if err = g.Create(&db.AnousithShipment{AccountID: account, OrderID: b.ID, Tracking: "8260000000009", Merchant: "123", CarrierStatus: "REQUESTED"}).Error; err != nil {
		t.Fatal(err)
	}
	got, err = change(b.ID, "handoff", "")
	if err != nil || got.DispatchHandoffAt == nil || got.FulfillmentStatus != "confirmed" || got.CarrierTrackingStatus != "REQUESTED" || got.CarrierSyncState != "synced" {
		t.Fatalf("local carrier handoff changed delivery evidence: %+v %v", got, err)
	}
	again, err = change(b.ID, "handoff", "")
	if err != nil || !again.DispatchHandoffAt.Equal(*got.DispatchHandoffAt) {
		t.Fatal("handoff replay changed timestamp", err)
	}
	if _, err = change(b.ID, "unpack", ""); err == nil {
		t.Fatal("handed over parcel unpacked")
	}
	if err = g.Model(&b).Update("carrier_tracking_status", "ORIGIN_BRANCH_RECEIVED_FORWARD").Error; err != nil {
		t.Fatal(err)
	}
	if _, err = change(b.ID, "unpack", ""); err == nil {
		t.Fatal("carrier-accepted parcel unpacked")
	}
	var count int64
	if err = g.Model(&db.WorkspaceAuditEvent{}).Where("account_id=? AND target_id=?", account, a.ID).Count(&count).Error; err != nil || count != 3 {
		t.Fatalf("audit count %d %v", count, err)
	}
}

func TestPostedOrderDeletionAndHandoffCancellationGuard(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if err := g.AutoMigrate(&db.AnousithShipment{}, &db.WorkspaceAuditEvent{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	account := uuid.NewString()
	order := testCarrierOrder(account)
	order.RequestKey = nil
	order.DeliveryCourier = "Own Delivery"
	order.CarrierSyncState = ""
	order.PaymentStatus = "unpaid"
	order.FulfillmentStatus = "confirmed"
	insertOwnerFixtures(t, g, &order)
	u := &Orders{db: g}
	if err := u.DeleteOrder(ctx, account, order.ID); err != ErrOrderDeletionRequiresCancellation {
		t.Fatalf("legacy order erased: %v", err)
	}
	var preserved db.OrderModel
	if err := g.First(&preserved, "id=?", order.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := g.Model(&order).Update("dispatch_handoff_at", time.Now()).Error; err != nil {
		t.Fatal(err)
	}
	status := "cancelled"
	if _, err := u.UpdateOrderStatus(ctx, account, order.ID, UpdateOrderStatusInput{FulfillmentStatus: &status}); err == nil {
		t.Fatal("handed-over goods cancelled")
	}
	if err := g.First(&preserved, "id=?", order.ID).Error; err != nil || preserved.FulfillmentStatus != "confirmed" {
		t.Fatalf("order modified: %v", err)
	}
}
