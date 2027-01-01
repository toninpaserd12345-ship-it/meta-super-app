package usecase

import (
	"encoding/json"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
	"time"
)

func TestRedispatchSplitConservesQuantityAndNoAccountingSideEffects(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.AnousithConnection{}, &db.AnousithShipment{}, &db.CarrierParcelSnapshot{}); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	a, b := uuid.NewString(), uuid.NewString()
	now := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
	o := testCarrierOrder(a)
	req := uuid.NewString()
	o.RequestKey = &req
	o.CarrierSubmittedAt = &now
	o.Origin = "manual"
	o.FulfillmentStatus = "returned"
	o.CarrierSyncState = "synced"
	o.CarrierMerchant = "123"
	o.CarrierParcelID = "100"
	o.DeliveryTracking = "8260000000001"
	o.CarrierTrackingStatus = "ORIGIN_BRANCH_RECEIVED_BACKWARD"
	o.IsCOD = true
	item := db.OrderItemModel{ID: uuid.NewString(), OrderID: o.ID, ProductID: uuid.NewString(), ProductName: "Synthetic shirt", Quantity: 2}
	session := db.AnousithConnection{AccountID: a, Merchant: "123", Revision: uuid.NewString(), Ciphertext: []byte("fixture-only"), ExpiresAt: time.Now().Add(time.Hour)}
	insertOwnerFixtures(t, g, &o, &item, &session, &db.AnousithShipment{AccountID: a, OrderID: o.ID, Merchant: "123", Tracking: o.DeliveryTracking, CarrierStatus: o.CarrierTrackingStatus})
	fixture := func(account, id, tracking, name string, seen time.Time) {
		raw, e := json.Marshal(map[string]any{"_id": id, "trackingId": tracking, "customerId": map[string]any{"id_list": "123"}, "itemStatus": "REQUESTED", "receiverName": name, "receiverPhone": "02000000000", "destBranchId": map[string]any{"branch_name": "Branch " + name, "branch_address": "Branch address " + name}})
		if e != nil {
			t.Fatal(e)
		}
		insertOwnerFixtures(t, g, &db.CarrierParcelSnapshot{AccountID: account, Provider: "Anousith Express", Merchant: "123", ParcelID: id, Tracking: tracking, Revision: session.Revision, Data: raw, LastSeenAt: seen})
	}
	t1, t2, t3, t4, t5 := "8260000000002", "8260000000003", "8260000000004", "8260000000005", "8260000000006"
	fixture(a, "101", t1, "A", now)
	fixture(a, "102", t2, "B", now)
	fixture(a, "103", t3, "C", now)
	fixture(b, "104", t4, "Other", now)
	fixture(a, "105", t5, "Old", now.Add(-48*time.Hour))
	svc := &Anousith{db: g}
	preview, e := svc.PreviewRedispatch(ctx, a, o.ID, t1)
	if e != nil || preview.DestinationAddress != "Branch address A" || preview.ReceiverName != "A" {
		t.Fatalf("preview %+v %v", preview, e)
	}
	reqFor := func(t string, n int) RedispatchInput {
		return RedispatchInput{Tracking: t, Confirmed: true, ObservedAt: now, Items: []RedispatchItemInput{{OrderItemID: item.ID, Quantity: n}}}
	}
	if _, e = svc.AssociateRedispatch(ctx, a, "owner", o.ID, reqFor(t4, 1)); e == nil {
		t.Fatal("foreign snapshot accepted")
	}
	if _, e = svc.AssociateRedispatch(ctx, a, "owner", o.ID, reqFor(t5, 1)); e == nil {
		t.Fatal("stale evidence accepted")
	}
	first, e := svc.AssociateRedispatch(ctx, a, "owner", o.ID, reqFor(t1, 1))
	if e != nil || first.ParentTracking != o.DeliveryTracking || len(first.Items) != 1 {
		t.Fatalf("first %+v %v", first, e)
	}
	again, e := svc.AssociateRedispatch(ctx, a, "owner", o.ID, reqFor(t1, 1))
	if e != nil || again.ID != first.ID {
		t.Fatalf("idempotency %+v %v", again, e)
	}
	if _, e = svc.AssociateRedispatch(ctx, a, "owner", o.ID, reqFor(t1, 2)); e == nil {
		t.Fatal("changed repeat accepted")
	}
	second, e := svc.AssociateRedispatch(ctx, a, "owner", o.ID, reqFor(t2, 1))
	if e != nil || second.DestinationBranch != "Branch B" {
		t.Fatalf("second %+v %v", second, e)
	}
	if _, e = svc.AssociateRedispatch(ctx, a, "owner", o.ID, reqFor(t3, 1)); e == nil {
		t.Fatal("overallocated 3rd item")
	}
	list, e := svc.Redispatches(ctx, a, o.ID)
	if e != nil || len(list) != 2 {
		t.Fatalf("list %+v %v", list, e)
	}
	if _, e = svc.Redispatches(ctx, b, o.ID); e == nil {
		t.Fatal("foreign order exposed")
	}
	// Even a confirmed local return inspection must not restock units still with carrier.
	orders := &Orders{db: g}
	_, e = orders.InspectReturn(ctx, a, "owner", o.ID, ReturnInspectionInput{RequestKey: uuid.NewString(), Confirmed: true, Note: "fixture", Items: []ReturnLineInput{{OrderItemID: item.ID, Sellable: 1}}})
	if e != ErrReturnInspection {
		t.Fatalf("allocated units allowed restock: %v", e)
	}
	var persisted db.OrderModel
	if e = g.Where("id=?", o.ID).Take(&persisted).Error; e != nil || persisted.DeliveryTracking != o.DeliveryTracking || persisted.FulfillmentStatus != "returned" {
		t.Fatalf("original changed %+v %v", persisted, e)
	}
	for _, model := range []any{&db.StockMovement{}, &db.MoneyEvent{}, &db.CODRemittanceBatch{}} {
		var n int64
		if e = g.Model(model).Where("account_id=?", a).Count(&n).Error; e != nil || n != 0 {
			t.Fatalf("side effects %T %d %v", model, n, e)
		}
	}
}

func TestCarrierRekeyRequiresActualHandoffAndPendingOriginal(t *testing.T) {
	now := time.Now()
	o := testCarrierOrder(uuid.NewString())
	o.CarrierSubmittedAt = &now
	o.DispatchHandoffAt = &now
	o.Origin = "manual"
	o.FulfillmentStatus = "shipping"
	o.CarrierSyncState = "synced"
	o.CarrierMerchant = "123"
	o.CarrierParcelID = "100"
	o.DeliveryTracking = "8260000000001"
	o.CarrierTrackingStatus = "REQUESTED"
	o.DeliveryCourier = "Anousith Express"
	link := db.AnousithShipment{AccountID: o.AccountID, OrderID: o.ID, Merchant: o.CarrierMerchant, Tracking: o.DeliveryTracking, CarrierStatus: "REQUESTED"}
	if !carrierRekeyEvidence(o, link) || associationKind(o, link) != "carrier_rekey" {
		t.Fatal("actual handoff cannot be reconciled")
	}
	noHandoff := o
	noHandoff.DispatchHandoffAt = nil
	if carrierRekeyEvidence(noHandoff, link) {
		t.Fatal("unhanded bill eligible")
	}
	confirmed := o
	confirmed.CarrierOriginReceivedAt = &now
	if carrierRekeyEvidence(confirmed, link) {
		t.Fatal("already acknowledged original eligible")
	}
	foreign := link
	foreign.Merchant = "other"
	if carrierRekeyEvidence(o, foreign) {
		t.Fatal("foreign carrier eligible")
	}
	settled := o
	settled.CODRecordedGrossLAK = 100
	if carrierRekeyEvidence(settled, link) {
		t.Fatal("already settled original eligible")
	}
	if carrierRedispatchEvidence(o, link) {
		t.Fatal("rekey must not authorize COD advance")
	}
}
