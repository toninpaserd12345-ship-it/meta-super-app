package usecase

import (
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestFinanceRevenueSourceReconciliationDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	a, b := uuid.NewString(), uuid.NewString()
	day := time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC)
	start := day.Add(-time.Hour)
	end := start.AddDate(0, 0, 1)
	create := func(account, origin, courier, status string, amount float64) db.OrderModel {
		o := testCarrierOrder(account)
		o.Origin = origin
		o.DeliveryCourier = courier
		o.FulfillmentStatus = status
		o.Currency = "LAK"
		o.TotalAmount = amount
		o.CreatedAt = day
		insertOwnerFixtures(t, g, &o)
		return o
	}
	ans := create(a, "manual", "Anousith Express", "delivered", 100000)
	ans.CarrierRegistryState = "delivered"
	ans.IsCOD = true
	ans.CODAmount = 100000
	other := create(a, "live_chat", "HAL Logistics", "shipping", 200000)
	pos := create(a, "pos", "Store Pickup", "delivered", 150000)
	pickup := create(a, "manual", "Store Pickup", "delivered", 80000)
	ret := create(a, "manual", "Anousith Express", "returned", 110000)
	ret.CarrierRegistryState = "returning"
	ret.CarrierTrackingStatus = "COMPLETED"
	review := create(a, "manual", "Anousith Express", "delivered", 120000)
	review.CarrierRegistryState = "review"
	stale := create(a, "manual", "HAL Logistics", "delivered", 50000)
	ext := create(a, "carrier_import", "Anousith Express", "shipping", 900000)
	foreign := create(b, "pos", "Store Pickup", "delivered", 999999)
	record := func(o db.OrderModel, kind string, amount int64, at time.Time) {
		id := o.ID
		insertOwnerFixtures(t, g, &db.MoneyEvent{ID: uuid.NewString(), AccountID: o.AccountID, Kind: kind, Reference: uuid.NewString(), OrderID: &id, Method: "cash", Currency: "LAK", AmountMinor: amount, OccurredAt: at, CreatorID: "fixture"})
	}
	record(pos, "receipt", 150000, day)
	record(pos, "refund", 10000, day)
	record(pickup, "receipt", 80000, day)
	record(stale, "receipt", 50000, day)
	record(stale, "receipt", 40000, start.Add(-time.Hour))
	record(foreign, "receipt", 999999, day)
	batch := db.CODRemittanceBatch{ID: uuid.NewString(), AccountID: a, Provider: "Anousith Express", Reference: "fixture", BankReference: "fixture", TransferredAt: day, GrossLAK: 60000, NetLAK: 55000}
	insertOwnerFixtures(t, g, &batch, &db.CODRemittanceLine{BatchID: batch.ID, OrderID: ans.ID, AccountID: a, GrossLAK: 60000, NetLAK: 55000, FreightLAK: 5000})
	got, e := loadOwnerFinanceRevenue(g, a, "LAK", []db.OrderModel{ans, other, pos, pickup, ret, ext, review}, map[string]ownerRemittance{ans.ID: {Gross: 60000, Net: 55000}}, start, end)
	if e != nil {
		t.Fatal(e)
	}
	if got.DeliveredGrossMinor != 330000 || got.ShippedEstimateMinor != 200000 || got.ReturnedGrossMinor != 110000 || got.ReviewGrossMinor != 120000 {
		t.Fatalf("wrong sale values %+v", got)
	}
	sources := map[string]FinanceRevenueSource{}
	var actual, refund int64
	for _, r := range got.Sources {
		sources[r.Source] = r
		actual += r.ReceiptMinor + r.CODNetLAK
		refund += r.RefundMinor
	}
	if actual != 335000 || refund != 10000 || sources["anousith"].CODAwaitingLAK != 40000 || sources["anousith"].CODNetLAK != 55000 || sources["other_carrier"].ReceiptMinor != 50000 || sources["other_carrier"].ShippedEstimateMinor != 200000 || sources["pos"].ReceiptMinor != 150000 || sources["pickup"].ReceiptMinor != 80000 {
		t.Fatalf("wrong source reconciliation %+v", sources)
	}
}
