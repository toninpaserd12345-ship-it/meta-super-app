package usecase

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestCashMonthBoundaries(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	for _, c := range []struct {
		key, from, to string
		valid         bool
	}{
		{"2026-12", "2026-12-01", "2026-12-31", true},
		{"2024-02", "2024-02-01", "2024-02-29", true},
		{"2027-01", "", "", false}, {"2026-13", "", "", false}, {"2027-1", "", "", false},
	} {
		from, to, err := cashClosePeriod(c.key, now)
		if (err == nil) != c.valid || from != c.from || to != c.to {
			t.Fatalf("%s: %s %s %v", c.key, from, to, err)
		}
	}
}
func TestCashMonthCloseIntegration(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	u := &Orders{db: g}
	ctx := t.Context()
	account, foreign, actor := uuid.NewString(), uuid.NewString(), uuid.NewString()
	zone := time.FixedZone("ICT", 7*3600)
	now := time.Now().In(zone)
	current := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, zone)
	start := current.AddDate(0, -1, 0)
	end := current.AddDate(0, 0, -1)
	for _, v := range []struct {
		a, ref string
		t      time.Time
		amt    int64
	}{
		{account, "first", start, 1000}, {account, "last", end.Add(23 * time.Hour), 2000},
		{account, "next", current, 9000}, {account, "before", start.Add(-time.Second), 8000}, {foreign, "foreign", start, 5000},
	} {
		insertOwnerFixtures(t, g, &db.MoneyEvent{ID: uuid.NewString(), AccountID: v.a, CreatorID: actor, Kind: "expense", Currency: "LAK", Category: "rent", Reference: v.ref, Method: "cash", Note: "fixture", AmountMinor: v.amt, OccurredAt: v.t})
	}
	// Existing daily close remains intact; it must not double-count monthly cash.
	if _, err := u.CloseCashDay(ctx, account, actor, CloseDayInput{Date: start.Format(time.DateOnly), Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	key := start.Format("2006-01")
	input := CloseDayInput{Date: key, Confirmed: true}
	closed, err := u.CloseCashDay(ctx, account, actor, input)
	if err != nil || len(closed.Totals) != 1 || closed.Totals[0].ExpenseMinor != 3000 {
		t.Fatalf("month: %+v %v", closed, err)
	}
	again, err := u.CloseCashDay(ctx, account, actor, input)
	if err != nil || !reflect.DeepEqual(closed.Totals, again.Totals) || closed.ClosedAt.Sub(again.ClosedAt).Abs() > time.Microsecond {
		t.Fatalf("retry: %+v %v", again, err)
	}
	if rows, err := u.ListCashCloses(ctx, account); err != nil || len(rows) != 2 {
		t.Fatalf("history: %+v %v", rows, err)
	}
	for _, date := range []string{start.Format(time.DateOnly), end.Format(time.DateOnly)} {
		expense := MoneyInput{Kind: "expense", Category: "rent", Note: "fixture", Reference: "new-" + date, AmountMinor: 10, Currency: "LAK", Method: "cash", Date: date, Confirmed: true}
		if _, err := u.RecordMoney(ctx, account, actor, expense); !errors.Is(err, ErrClosedCashDate) {
			t.Fatalf("allowed closed %s: %v", date, err)
		}
		if _, err := u.RecordMoney(ctx, foreign, actor, expense); err != nil {
			t.Fatalf("tenant isolation: %v", err)
		}
	}
	if _, err := u.RecordMoney(ctx, account, actor, MoneyInput{Kind: "expense", Category: "rent", Note: "fixture", Reference: "current", AmountMinor: 10, Currency: "LAK", Method: "cash", Date: current.Format(time.DateOnly), Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := u.CloseCashDay(ctx, account, actor, CloseDayInput{Date: current.Format("2006-01"), Confirmed: true}); !errors.Is(err, ErrMoneyEvidence) {
		t.Fatalf("open month allowed: %v", err)
	}
}
