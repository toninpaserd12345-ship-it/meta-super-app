package usecase

import (
	"errors"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
	"time"
)

func TestRecipientAmendment(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if err := g.AutoMigrate(&db.WorkspaceAuditEvent{}, &db.WarehouseScopePolicy{}, &db.MembershipModel{}, &db.AnousithShipment{}); err != nil {
		t.Fatal(err)
	}
	a, actor := uuid.NewString(), uuid.NewString()
	w := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Synthetic", IsActive: true}
	o := db.OrderModel{ID: uuid.NewString(), AccountID: a, OrderNumber: "QA-" + uuid.NewString(), WarehouseID: w.ID, CustomerName: "Before", CustomerPhone: "02012345678", CustomerAddress: "Before", Currency: "LAK", PaymentStatus: "paid", PaymentMethod: "transfer", TotalAmount: 110000, PrepaidAmount: 110000, FulfillmentStatus: "confirmed", DeliveryCourier: "HAL Logistics", PackedAt: new(time.Time), SenderID: "original"}
	insertOwnerFixtures(t, g, &w, &o)
	u := NewOrders(g, nil, nil, nil)
	in := UpdateOrderRecipientInput{ActorID: actor, UpdatedAt: o.UpdatedAt, Name: "After", Phone: "020 9876 5432", Address: "After"}
	// PostgreSQL timestamps have microsecond precision.
	initial, err := u.GetOrder(t.Context(), a, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	in.UpdatedAt = initial.UpdatedAt
	saved, err := u.UpdateOrderRecipient(t.Context(), a, o.ID, in)
	if err != nil || saved.CustomerName != "After" || saved.CustomerPhone != "02098765432" || saved.CustomerAddress != "After" || saved.TotalAmount != 110000 || saved.PrepaidAmount != 110000 || saved.PaymentStatus != "paid" || saved.SenderID != "original" || saved.PackedAt != nil {
		t.Fatalf("recipient amendment: %+v %v", saved, err)
	}
	if _, err := u.UpdateOrderRecipient(t.Context(), a, o.ID, in); err != nil {
		t.Fatalf("same retry: %v", err)
	}
	in.Name = "Stale"
	if _, err := u.UpdateOrderRecipient(t.Context(), a, o.ID, in); !errors.Is(err, ErrOrderRevision) {
		t.Fatalf("stale revision %v", err)
	}
	if _, err := u.UpdateOrderRecipient(t.Context(), uuid.NewString(), o.ID, in); err == nil {
		t.Fatal("cross tenant accepted")
	}
	if err := g.Create(&db.AnousithShipment{AccountID: a, OrderID: o.ID, Tracking: "8260000000010", Merchant: "fixture", CarrierStatus: "REQUESTED"}).Error; err != nil {
		t.Fatal(err)
	}
	in.UpdatedAt = saved.UpdatedAt
	if _, err := u.UpdateOrderRecipient(t.Context(), a, o.ID, in); !errors.Is(err, ErrRecipientLocked) {
		t.Fatalf("carrier lock: %v", err)
	}
	var n int64
	if err := g.Model(&db.WorkspaceAuditEvent{}).Where("account_id=? AND target_id=? AND action=?", a, o.ID, "order_recipient_updated").Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("audit count %d %v", n, err)
	}
}
