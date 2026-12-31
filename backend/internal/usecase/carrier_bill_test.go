package usecase

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"strings"
	"sync"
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

// Actual worker fixture, never invokes a live Meta/WA connection.
type billTestCall struct{ account, page, recipient, platform, text, title, link string }
type billTestSender struct {
	mu       sync.Mutex
	calls    []billTestCall
	fallback int
}

func (s *billTestSender) SendMessage(context.Context, string, string, string, string) error {
	s.mu.Lock()
	s.fallback++
	s.mu.Unlock()
	return errors.New("unexpected plain-text fallback")
}
func (s *billTestSender) SendLinkButton(_ context.Context, a, p, r, platform, text, title, link string) error {
	s.mu.Lock()
	s.calls = append(s.calls, billTestCall{a, p, r, platform, text, title, link})
	s.mu.Unlock()
	if r == "failure" {
		return errors.New("uncertain delivery")
	}
	return nil
}
func TestCarrierBillWorkerDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = g.AutoMigrate(&db.OrderModel{}, &db.AnousithShipment{}); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	account, other := uuid.NewString(), uuid.NewString()
	states := map[string]string{"facebook": "sent", "whatsapp": "sent", "failure": "needs_review", "closed": "window_closed", "cancelled": "skipped", "returned": "skipped", "refunded": "skipped", "missing": "needs_review", "wrong-tenant": "needs_review", "forged": "needs_review", "unverified": "needs_review", "no-opt-in": "needs_review", "wrong-merchant": "needs_review", "old": ""}
	orders := map[string]db.OrderModel{}
	for i, name := range []string{"missing", "wrong-tenant", "forged", "unverified", "no-opt-in", "wrong-merchant", "cancelled", "returned", "refunded", "facebook", "whatsapp", "failure", "closed", "old"} {
		o := testCarrierOrder(account)
		o.PageID = "page"
		o.SenderID = name
		o.CustomerPlatform = "facebook"
		if name == "whatsapp" {
			o.CustomerPlatform = "whatsapp"
		}
		o.CarrierSyncState = "synced"
		o.CarrierMerchant = "merchant"
		o.DeliveryTracking = fmt.Sprintf("12345678901%02d", i)
		o.CarrierBillURL = AnousithBillURL(o.DeliveryTracking)
		o.ShipmentDraft.AutoSendBill = true
		o.CarrierBillNoticeState = "pending"
		switch name {
		case "cancelled", "returned":
			o.FulfillmentStatus = name
		case "refunded":
			o.PaymentStatus = "refunded"
		case "forged":
			o.CarrierBillURL = "https://invalid.example/bill"
		case "unverified":
			o.CarrierSyncState = "accepted"
		case "no-opt-in":
			o.ShipmentDraft.AutoSendBill = false
		case "old":
			o.CarrierBillNoticeState = ""
			o.ShipmentDraft.AutoSendBill = false
		}
		if e = g.Create(&o).Error; e != nil {
			t.Fatal(e)
		}
		if name != "missing" {
			regAccount, merchant := account, "merchant"
			if name == "wrong-tenant" {
				regAccount = other
			}
			if name == "wrong-merchant" {
				merchant = "different"
			}
			if e = g.Create(&db.AnousithShipment{AccountID: regAccount, OrderID: o.ID, Tracking: o.DeliveryTracking, Merchant: merchant, CarrierStatus: "REQUESTED"}).Error; e != nil {
				t.Fatal(e)
			}
		}
		orders[name] = o
	}
	svc := &Anousith{db: g}
	chat := NewChatStream(confirmationChat{})
	sender := &billTestSender{}
	// Multiple queue sweeps, including the initially blocked rows. Replay never
	// sends twice even if a native CTA got an uncertain response.
	for i := 0; i < 4; i++ {
		if e = svc.ProcessBillNotices(ctx, chat, sender); e != nil {
			t.Fatal(e)
		}
	}
	if len(sender.calls) != 3 || sender.fallback != 0 {
		t.Fatalf("wrong send count %d fallback %d", len(sender.calls), sender.fallback)
	}
	seen := map[string]int{}
	for _, c := range sender.calls {
		o := orders[c.recipient]
		seen[c.recipient]++
		if c.account != account || c.page != "page" || c.platform != o.CustomerPlatform || c.link != AnousithBillURL(o.DeliveryTracking) || !strings.Contains(c.text, o.DeliveryTracking) || !strings.Contains(c.text, c.link) || c.title == "" {
			t.Fatalf("misrouted or invalid bill: %+v", c)
		}
	}
	for _, n := range []string{"facebook", "whatsapp", "failure"} {
		if seen[n] != 1 {
			t.Fatalf("unsafe duplicate/missing %s %d", n, seen[n])
		}
	}
	for name, want := range states {
		var o db.OrderModel
		if e = g.Where("account_id=? AND id=?", account, orders[name].ID).Take(&o).Error; e != nil || o.CarrierBillNoticeState != want {
			t.Fatalf("%s: got %s want %s %v", name, o.CarrierBillNoticeState, want, e)
		}
	}
}
