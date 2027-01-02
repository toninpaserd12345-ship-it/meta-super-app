package usecase

import (
	"bytes"
	"encoding/csv"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestCashExportMatchesLedgerDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	a, foreign, actor := uuid.NewString(), uuid.NewString(), uuid.NewString()
	zone := time.FixedZone("ICT", 7*3600)
	day := time.Now().In(zone).Format(time.DateOnly)
	start, e := time.ParseInLocation(time.DateOnly, day, zone)
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range []struct {
		account, kind, currency, ref, category, note string
		amount                                       int64
		date                                         time.Time
	}{
		{a, "receipt", "LAK", "sale", "", "ລາຍຮັບ", 419000, start},
		{a, "expense", "LAK", "  =2+2", "rent", "\uFEFF  @SUM(1,2)", 150000, start.Add(time.Hour)},
		{a, "refund", "LAK", "refund", "", "refund", 10000, start.Add(time.Hour)},
		{a, "receipt", "USD", "USD sale", "", "", 1250, start},
		{a, "expense", "USD", "USD expense", "utilities", "", 250, start},
		{foreign, "receipt", "LAK", "outside-tenant", "", "", 999999, start},
		{a, "receipt", "LAK", "previous-day", "", "", 999999, start.Add(-time.Second)},
		{a, "receipt", "LAK", "next-day", "", "", 999999, start.AddDate(0, 0, 1)},
	} {
		insertOwnerFixtures(t, g, &db.MoneyEvent{ID: uuid.NewString(), AccountID: x.account, CreatorID: actor, Kind: x.kind, Currency: x.currency, Reference: x.ref, Category: x.category, Method: "cash", Note: x.note, AmountMinor: x.amount, OccurredAt: x.date})
	}
	insertOwnerFixtures(t, g, &db.CODAdvance{ID: uuid.NewString(), AccountID: a, Reference: "advance-paid", Provider: "Anousith", OrderID: uuid.NewString(), GrossLAK: 210000, OccurredAt: start, CreatorID: actor}, &db.CODRemittanceBatch{ID: uuid.NewString(), AccountID: a, Provider: "Anousith", Reference: "mixed", BankReference: "bank-1", TransferredAt: start, GrossLAK: 310000, FreightLAK: 10000, NetLAK: 300000, BankNetLAK: 550000, AdvanceGrossLAK: 210000, AdvanceNetLAK: 200000, AdvanceDeductionsLAK: 10000, ExternalNetLAK: 50000, CreatorID: actor}, &db.CODRemittanceBatch{ID: uuid.NewString(), AccountID: a, Provider: "Anousith", Reference: "legacy", BankReference: "bank-2", TransferredAt: start, GrossLAK: 10000, NetLAK: 10000, CreatorID: actor})
	u := &Orders{db: g}
	view, e := u.CashOverview(t.Context(), a, day, day)
	if e != nil {
		t.Fatal(e)
	}
	close, e := u.CloseCashDay(t.Context(), a, actor, CloseDayInput{Date: day, Confirmed: true})
	if e != nil {
		t.Fatal(e)
	}
	data, e := u.ExportCash(t.Context(), a, day, day)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.HasPrefix(data, []byte("\uFEFF")) {
		t.Fatal("missing spreadsheet Unicode BOM")
	}
	rows, e := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\uFEFF"))).ReadAll()
	if e != nil {
		t.Fatal(e)
	}
	cols := map[string]int{}
	for i, x := range rows[0] {
		cols[x] = i
	}
	shop, bank := map[string]int64{}, map[string]int64{}
	amount := func(s string) int64 {
		if s == "" {
			return 0
		}
		v, e := strconv.ParseInt(s, 10, 64)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	var external int64
	var safe, category, legacy bool
	for _, r := range rows[1:] {
		ref, kind, currency := r[cols["reference"]], r[cols["type"]], r[cols["currency"]]
		if r[cols["date_ict"]] != day || ref == "outside-tenant" || ref == "previous-day" || ref == "next-day" {
			t.Fatalf("leaked %v", r)
		}
		shop[currency] += amount(r[cols["packdee_movement_minor"]])
		bank[currency] += amount(r[cols["bank_inclusive_movement_minor"]])
		external += amount(r[cols["external_cod_reference_minor"]])
		if ref == "'  =2+2" {
			safe = strings.HasPrefix(r[cols["note"]], "'")
			category = r[cols["category"]] == "rent" && r[cols["method"]] == "cash"
		}
		if kind == "cod_bank_inclusive_total" && ref == "legacy" {
			legacy = amount(r[cols["bank_inclusive_movement_minor"]]) == 10000
		}
	}
	if !safe || !category || !legacy || external != 50000 {
		t.Fatalf("missing export evidence safe=%v category=%v legacy=%v external=%d", safe, category, legacy, external)
	}
	for _, totals := range [][]CashTotals{view.Totals, close.Totals} {
		for _, r := range totals {
			if r.BankInclusiveFlowMinor == nil || shop[r.Currency] != r.NetFlowMinor || bank[r.Currency] != *r.BankInclusiveFlowMinor {
				t.Fatalf("export does not reconcile %s shop=%d bank=%d totals=%+v", r.Currency, shop[r.Currency], bank[r.Currency], r)
			}
		}
	}
	if shop["LAK"] != 559000 || bank["LAK"] != 609000 || shop["USD"] != 1000 || bank["USD"] != 1000 {
		t.Fatalf("unexpected sums %+v %+v", shop, bank)
	}
}
