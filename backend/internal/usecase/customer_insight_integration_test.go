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
	o.CreatedAt = now
	o.FulfillmentStatus = "delivered"
	o.PaymentStatus = "paid"
	o.TotalAmount = 100000
	other := testCarrierOrder(b)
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
