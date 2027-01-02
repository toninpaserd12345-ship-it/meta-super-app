package usecase

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestMixedCODLedgerDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.AnousithConnection{}, &db.AnousithShipment{}, &db.CarrierParcelSnapshot{}); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	a, b := uuid.NewString(), uuid.NewString()
	u := &Orders{db: g}
	now := time.Now().Add(-time.Minute)
	day := time.Now().In(ownerZone).Format(time.DateOnly)
	session := db.AnousithConnection{AccountID: a, Merchant: "123", Revision: uuid.NewString(), Ciphertext: []byte("fixture")}
	insertOwnerFixtures(t, g, &session)
	makeOrder := func(tracking, status, fulfillment string, amount float64) db.OrderModel {
		o := testCarrierOrder(a)
		o.OrderNumber = uuid.NewString()
		o.DeliveryCourier = "Anousith Express"
		o.Currency = "LAK"
		o.IsCOD = true
		o.CODAmount = amount
		o.Origin = "manual"
		o.CarrierSubmittedAt = &now
		o.CarrierSyncState = "synced"
		o.CarrierMerchant = "123"
		o.CarrierParcelID = uuid.NewString()
		o.DeliveryTracking = tracking
		o.CarrierTrackingStatus = status
		o.FulfillmentStatus = fulfillment
		insertOwnerFixtures(t, g, &o, &db.AnousithShipment{AccountID: a, OrderID: o.ID, Tracking: tracking, Merchant: "123", CarrierStatus: status, CompletionDirection: completionDirection(status, fulfillment)})
		return o
	}
	returned := makeOrder("8260000000101", "COMPLETED", "delivered", 210000)
	delivered := makeOrder("8260000000102", "COMPLETED", "delivered", 310000)
	raw, _ := json.Marshal(map[string]any{"_id": "105", "trackingId": "8260000000103", "customerId": map[string]any{"id_list": "123"}, "itemStatus": "COMPLETED", "isCod": "1", "itemValueKIP": 50000})
	insertOwnerFixtures(t, g, &db.CarrierParcelSnapshot{AccountID: a, Provider: "Anousith Express", Merchant: "123", ParcelID: "105", Tracking: "8260000000103", Revision: session.Revision, Data: raw, LastSeenAt: now})
	advanceInput := CODAdvanceInput{OrderID: returned.ID, Reference: "advance-bank-ref", Date: day, GrossLAK: 210000, EvidenceNote: "isolated test evidence", Confirmed: true}
	advance, e := u.RecordCODAdvance(ctx, a, "owner", advanceInput)
	if e != nil {
		t.Fatal(e)
	}
	if again, e := u.RecordCODAdvance(ctx, a, "owner", advanceInput); e != nil || again.ID != advance.ID {
		t.Fatal("advance replay", e)
	}
	if _, e := u.RecordCODAdvance(ctx, b, "owner", advanceInput); !errors.Is(e, ErrRemittanceConflict) {
		t.Fatal("foreign advance", e)
	}
	in := CODRemittanceInput{Provider: "Anousith Express", Reference: "statement-1", BankReference: "deposit-1", TransferDate: day, NetLAK: 550000, Confirmed: true, Items: []CODRemittanceItem{{OrderID: delivered.ID, GrossLAK: 310000, FreightLAK: 10000}}, Supplemental: []CODSupplementInput{
		{Reference: "recovery-1", Source: CODAdvanceRecovery, AdvanceID: advance.ID, Tracking: returned.DeliveryTracking, EvidenceNote: "isolated test evidence", GrossLAK: 210000, FeeLAK: 10000},
		{Reference: "external-1", Source: CODExternalFunds, Tracking: "8260000000103", EvidenceNote: "isolated test evidence", GrossLAK: 50000},
	}}
	invalid := in
	invalid.NetLAK++
	if _, e = u.RecordCODRemittance(ctx, a, "owner", invalid); !errors.Is(e, ErrRemittance) {
		t.Fatal("mismatch", e)
	}
	batch, e := u.RecordCODRemittance(ctx, a, "owner", in)
	if e != nil || batch.NetLAK != 300000 || batch.BankNetLAK != 550000 || batch.AdvanceNetLAK != 200000 || batch.ExternalNetLAK != 50000 {
		t.Fatalf("mixed batch %+v %v", batch, e)
	}
	if again, e := u.RecordCODRemittance(ctx, a, "owner", in); e != nil || again.ID != batch.ID {
		t.Fatal("batch replay", e)
	}
	var persisted db.CODAdvance
	if e = g.Where("id=?", advance.ID).Take(&persisted).Error; e != nil || persisted.RecoveredLAK != 210000 {
		t.Fatalf("recovery %+v %v", persisted, e)
	}
	var original db.OrderModel
	if e = g.Where("id=?", returned.ID).Take(&original).Error; e != nil || original.CODRecordedGrossLAK != 0 || original.CODMerchantAdvanceLAK != 210000 {
		t.Fatalf("advance became revenue %+v %v", original, e)
	}
	view, e := u.CashOverview(ctx, a, day, day)
	if e != nil || len(view.Totals) != 1 || view.Totals[0].NetFlowMinor != 290000 || view.Totals[0].BankCODMinor != 550000 || view.Totals[0].CODNetMinor != 300000 || view.Totals[0].TotalMoneyInMinor == nil || *view.Totals[0].TotalMoneyInMinor != 550000 || view.Totals[0].BankInclusiveFlowMinor == nil || *view.Totals[0].BankInclusiveFlowMinor != 340000 || view.Totals[0].CODAllocationDifferenceMinor == nil || *view.Totals[0].CODAllocationDifferenceMinor != 0 {
		t.Fatalf("cash %+v %v", view, e)
	}
	// Real ledger rows, not mocked values: recoveries enter bank cash but
	// never customer revenue, and their verified deduction is counted once.
	start, err := time.ParseInLocation(time.DateOnly, day, ownerZone)
	if err != nil {
		t.Fatal(err)
	}
	end := start.AddDate(0, 0, 1)
	profit := ProfitStatement{Cash: ProfitStatementCash{AdvanceDeductions: 10000}, Missing: map[string]int{}}
	if err = allocateAdvanceCosts(g, a, start, end, &profit); err != nil || profit.Cash.AdvanceCostAllocated != 10000 || profit.Collected.KnownOrderContribution != -10000 || len(profit.Missing) != 0 {
		t.Fatalf("advance deduction allocation: %+v %v", profit, err)
	}
	if err = g.Model(&db.OrderModel{}).Where("id=?", returned.ID).Update("actual_shipping", 10000).Error; err != nil {
		t.Fatal(err)
	}
	profit = ProfitStatement{Cash: ProfitStatementCash{AdvanceDeductions: 10000}, Missing: map[string]int{}}
	if err = allocateAdvanceCosts(g, a, start, end, &profit); err != nil || profit.Cash.AdvanceCostAllocated != 0 || profit.Missing["advance_deduction_review"] != 1 {
		t.Fatalf("possible double deduction: %+v %v", profit, err)
	}
	conflicts, err := redispatchCostConflicts(g, a, map[string][]db.CarrierRedispatch{returned.ID: nil, delivered.ID: nil})
	if err != nil || !conflicts[returned.ID] || conflicts[delivered.ID] {
		t.Fatalf("redispatch overlap by merchant advance: %+v %v", conflicts, err)
	}
	in.Reference = "statement-2"
	in.BankReference = "deposit-2"
	if _, e = u.RecordCODRemittance(ctx, a, "owner", in); e == nil {
		t.Fatal("duplicate source posted")
	}
	if _, e = u.RecordMoney(ctx, a, "owner", MoneyInput{Kind: "expense", Category: "other", Note: "duplicate bank reference", Reference: "deposit-1", Currency: "LAK", Method: "transfer", AmountMinor: 550000, Date: day, Confirmed: true}); !errors.Is(e, ErrMoneyConflict) {
		t.Fatal("deposit double entered as cash movement", e)
	}
	foreign, e := u.CashOverview(ctx, b, day, day)
	if e != nil || len(foreign.Totals) != 0 {
		t.Fatal("tenant leakage", e)
	}
}
