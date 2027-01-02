package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestCustomerInsightProductionSchemaDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if err := g.AutoMigrate(&db.AdAccountObservation{}, &db.InsightSnapshot{}, &db.AnousithConnection{}, &db.AnousithInbox{}, &db.CarrierParcelSnapshot{}, &db.AnousithShipment{}); err != nil {
		t.Fatal(err)
	}
	a, b := uuid.NewString(), uuid.NewString()
	now := time.Now().In(ownerZone)
	day := now.Format(time.DateOnly)
	period := day + "/" + day
	o := testCarrierOrder(a)
	o.DeliveryCourier = "Store Pickup"
	o.CreatedAt = now
	o.FulfillmentStatus = "delivered"
	o.PaymentStatus = "paid"
	o.TotalAmount = 100000
	other := testCarrierOrder(b)
	other.DeliveryCourier = "Store Pickup"
	other.CreatedAt = now
	other.FulfillmentStatus = "delivered"
	insertOwnerFixtures(t, g, &o, &other, &db.AdAccountObservation{AccountID: a, AdAccount: "act_covered"}, &db.AdAccountObservation{AccountID: a, AdAccount: "act_missing"}, &db.AdAccountObservation{AccountID: b, AdAccount: "act_foreign"}, &db.InsightSnapshot{AccountID: a, AdAccount: "act_covered", Period: period}, &db.InsightSnapshot{AccountID: b, AdAccount: "act_missing", Period: period})
	u := &Orders{db: g}
	report, err := u.CustomerInsight(context.Background(), a, day, day)
	if err != nil {
		t.Fatal(err)
	}
	if report.DeliveredOrders != 1 || report.Alerts.MissingAdAccountSpend != 1 {
		t.Fatalf("unexpected scoped report: %+v", report)
	}
}

func TestCustomerInsightExcludesExternalAndMerchantFunded(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if err := g.AutoMigrate(&db.AdAccountObservation{}, &db.InsightSnapshot{}, &db.AnousithConnection{}, &db.AnousithInbox{}, &db.CarrierParcelSnapshot{}, &db.AnousithShipment{}); err != nil {
		t.Fatal(err)
	}
	a, b := uuid.NewString(), uuid.NewString()
	now := time.Now().In(ownerZone)
	day := now.Format(time.DateOnly)
	p1, p2 := uuid.NewString(), uuid.NewString()
	makeOrder := func(account, origin, status, payment string, external bool, advance int64, at time.Time) {
		o := testCarrierOrder(account)
		o.DeliveryCourier = "Store Pickup"
		o.CreatedAt = at
		o.FulfillmentStatus = status
		o.PaymentStatus = payment
		o.Origin = origin
		o.CustomerPlatform = "facebook"
		o.PageID = "qa-page"
		o.SenderID = "qa-sender"
		o.IsCOD = true
		o.CODAmount = 100000
		o.TotalAmount = 100000
		o.CODMerchantAdvanceLAK = advance
		if external {
			o.ExternalImportedAt = &now
		}
		insertOwnerFixtures(t, g, &o, &db.OrderItemModel{ID: uuid.NewString(), OrderID: o.ID, ProductID: p1, ProductName: "A", Quantity: 1}, &db.OrderItemModel{ID: uuid.NewString(), OrderID: o.ID, ProductID: p2, ProductName: "B", Quantity: 1})
	}
	makeOrder(a, "live_chat", "delivered", "paid", false, 0, now)
	makeOrder(a, "live_chat", "delivered", "paid", false, 0, now)
	makeOrder(a, "carrier_import", "delivered", "paid", true, 0, now)
	makeOrder(a, "live_chat", "delivered", "paid", false, 100000, now)
	makeOrder(a, "live_chat", "delivered", "paid", true, 0, now.AddDate(0, 0, -1))
	makeOrder(a, "live_chat", "confirmed", "refunded", false, 0, now)
	makeOrder(a, "live_chat", "confirmed", "unpaid", false, 0, now)
	makeOrder(b, "live_chat", "delivered", "paid", false, 0, now)
	for i, at := range []time.Time{now, now.AddDate(0, 0, -1)} {
		o := testCarrierOrder(a)
		o.CreatedAt = at
		o.Origin = "live_chat"
		o.CustomerPlatform = "facebook"
		o.PageID = "qa-page"
		o.SenderID = "qa-sender"
		o.IsCOD = true
		o.CODAmount = 100000
		o.FulfillmentStatus = "delivered"
		o.CarrierSyncState = "synced"
		o.CarrierTrackingStatus = "COMPLETED"
		o.CarrierMerchant = "123"
		o.CarrierParcelID = "legacy"
		o.DeliveryTracking = []string{"8260000000772", "8260000000773"}[i]
		insertOwnerFixtures(t, g, &o, &db.AnousithShipment{AccountID: a, OrderID: o.ID, Merchant: "123", Tracking: o.DeliveryTracking, CarrierStatus: "COMPLETED"})
	}
	u := &Orders{db: g}
	r, e := u.CustomerInsight(context.Background(), a, day, day)
	if e != nil || r.DeliveredOrders != 2 || r.Segments.FirstObservedRepeat != 1 || r.Segments.Returning != 0 || r.BasketsEvaluated != 2 || len(r.Pairs) != 1 || r.Pairs[0].Orders != 2 || r.PendingCount != 1 || len(r.FollowUp) != 2 || r.ReviewCount != 1 || r.Alerts.CODWithoutRemittance != 2 {
		t.Fatalf("%+v %v", r, e)
	}
}
