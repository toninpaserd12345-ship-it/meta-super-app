package usecase

import (
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
)

func TestManualAnousithTrackingMustBeVerified(t *testing.T) {
	wrong := "wrong"
	empty := ""
	o := db.OrderModel{DeliveryCourier: "Anousith Express"}
	if e := (manualCarrier{}).Apply(o, UpdateOrderStatusInput{DeliveryTracking: &wrong}, map[string]any{}); e == nil {
		t.Fatal("unverified tracking was accepted")
	}
	o.DeliveryTracking = wrong
	if e := (manualCarrier{}).Apply(o, UpdateOrderStatusInput{DeliveryTracking: &empty}, map[string]any{}); e != nil {
		t.Fatal("legacy unverified value cannot be cleared", e)
	}
}
func TestCarrierBillOptIn(t *testing.T) {
	o := db.OrderModel{PageID: "page", SenderID: "sender", CustomerPlatform: "facebook"}
	if billPatch(o, "TRACK123", "REQUESTED")["carrier_bill_notice_state"] != nil {
		t.Fatal("old order queued")
	}
	o.ShipmentDraft = &db.ShipmentDraft{AutoSendBill: true}
	patch := billPatch(o, "TRACK123", "REQUESTED")
	if patch["carrier_bill_notice_state"] != "pending" || patch["carrier_bill_url"] != "https://app.anousith.express/landing/search_tracking/bill_share?tacking_number=TRACK123" {
		t.Fatalf("bad bill %#v", patch)
	}
	o.CarrierBillNoticeState = "sent"
	if billPatch(o, "TRACK123", "REQUESTED")["carrier_bill_notice_state"] != nil {
		t.Fatal("duplicate message queued")
	}
}
