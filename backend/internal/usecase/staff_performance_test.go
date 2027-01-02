package usecase

import (
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
	"time"
)

func TestStaffCommissionRequiresExactReceiptEvidence(t *testing.T) {
	bps := 1000
	o := db.OrderModel{Currency: "LAK", Subtotal: 100, TotalAmount: 110, CommissionBPS: &bps, FulfillmentStatus: "delivered"}
	for _, x := range []struct {
		cash attributionCash
		want bool
	}{{attributionCash{receipt: 110}, true}, {attributionCash{receipt: 111}, false}, {attributionCash{receipt: 109}, false}, {attributionCash{receipt: 120, refund: 10}, false}} {
		n, earned, valid := staffCommissionEvidence(o, x.cash, statementCOD{})
		if n != 10 || !valid || earned != x.want {
			t.Fatalf("direct %+v: %d %v %v", x, n, earned, valid)
		}
	}
	o.IsCOD = true
	o.CODAmount = 100
	o.CODRecordedGrossLAK = 100
	bank := statementCOD{Gross: 100, Net: 90, Freight: 8, Fee: 2}
	if _, earned, _ := staffCommissionEvidence(o, attributionCash{receipt: 10}, bank); !earned {
		t.Fatal("exact deposit plus COD rejected")
	}
	if _, earned, _ := staffCommissionEvidence(o, attributionCash{receipt: 11}, bank); earned {
		t.Fatal("overlap earned")
	}
	if _, earned, _ := staffCommissionEvidence(o, attributionCash{receipt: 10}, statementCOD{}); earned {
		t.Fatal("unverified COD field earned")
	}
	o.CODMerchantAdvanceLAK = 100
	if _, earned, valid := staffCommissionEvidence(o, attributionCash{receipt: 10}, bank); earned || valid {
		t.Fatal("merchant advance counted")
	}
	o.CODMerchantAdvanceLAK = 0
	o.Origin = "carrier_import"
	if _, earned, valid := staffCommissionEvidence(o, attributionCash{receipt: 10}, bank); earned || valid {
		t.Fatal("external import counted")
	}
}

func TestStaffPerformanceExactReceiptDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.StaffCommissionRate{}, &db.WorkspaceAuditEvent{}, &db.MembershipModel{}, &db.UserModel{}, &db.CODRemittanceLine{}); e != nil {
		t.Fatal(e)
	}
	a, staff := uuid.NewString(), uuid.NewString()
	bps := 1000
	makeOrder := func(amount int64) db.OrderModel {
		o := testCarrierOrder(a)
		o.DeliveryCourier = "Store Pickup"
		o.OrderNumber = uuid.NewString()
		o.CreatorID = staff
		o.Currency = "LAK"
		o.Subtotal = 100
		o.TotalAmount = 100
		o.FulfillmentStatus = "delivered"
		o.PaymentStatus = "paid"
		o.CommissionBPS = &bps
		insertOwnerFixtures(t, g, &o, &db.MoneyEvent{ID: uuid.NewString(), AccountID: a, OrderID: &o.ID, Kind: "receipt", Reference: uuid.NewString(), Currency: "LAK", AmountMinor: amount, OccurredAt: time.Now()})
		return o
	}
	makeOrder(100)
	makeOrder(101)
	legacy := makeOrder(100)
	if e := g.Model(&legacy).Updates(map[string]any{"delivery_courier": "Anousith Express", "carrier_sync_state": "synced", "carrier_tracking_status": "COMPLETED", "carrier_merchant": "123", "carrier_parcel_id": "legacy", "delivery_tracking": "8260000000771"}).Error; e != nil {
		t.Fatal(e)
	}
	insertOwnerFixtures(t, g, &db.AnousithShipment{AccountID: a, OrderID: legacy.ID, Tracking: "8260000000771", Merchant: "123", CarrierStatus: "COMPLETED"})
	day := time.Now().In(ownerZone).Format(time.DateOnly)
	u := &Orders{db: g}
	out, e := u.StaffPerformance(t.Context(), a, day, day)
	if e != nil || !out.Complete || len(out.Rows) != 1 {
		t.Fatalf("report %+v %v", out, e)
	}
	r := out.Rows[0]
	if r.Sales != 200 || r.EstimatedCommission != 20 || r.RecordedEarnedCommission != 10 || r.PaymentReview != 1 || r.DeliveryReview != 1 || r.Delivered != 2 || r.Orders != 3 {
		t.Fatalf("report row %+v", r)
	}
}
