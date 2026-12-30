package usecase

import (
	"context"
	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
	"time"
)

type zeroSpendFixture struct{}

func (zeroSpendFixture) ListAdAccounts(context.Context, string, string) ([]domain.MetaAdAccount, error) {
	return []domain.MetaAdAccount{{ID: "act_123"}, {ID: "act_456"}}, nil
}
func (zeroSpendFixture) AdsInsights(_ context.Context, _, _, _, level, start, end string) (*domain.MetaInsightsReport, error) {
	zero := 0.0
	return &domain.MetaInsightsReport{Level: level, Currency: "LAK", Timezone: "Asia/Vientiane", DateStart: start, DateStop: end, Summary: &domain.MetaInsightItem{Spend: &zero}}, nil
}
func TestObservedCoverageExplicitZeroDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.InsightSnapshot{}, &db.AdEvidence{}, &db.AdAccountObservation{}); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	a := uuid.NewString()
	u := &Orders{db: g}
	day := time.Now().In(ownerZone).AddDate(0, 0, -1).Format(time.DateOnly)
	if e := u.ImportReport(ctx, zeroSpendFixture{}, "fixture", a, SpendImport{AdAccount: "123", Since: day, Until: day, Currency: "LAK", FX: 1}); e != nil {
		t.Fatal(e)
	}
	start, _ := time.ParseInLocation(time.DateOnly, day, ownerZone)
	end := start.AddDate(0, 0, 1)
	report := ProfitStatement{Filter: ProfitStatementFilter{From: day, Through: day, Currency: "LAK"}, Missing: map[string]int{}}
	if e := loadStatementSpend(g, a, start, end, &report); e != nil {
		t.Fatal(e)
	}
	if report.SavedSpend == nil || *report.SavedSpend != 0 || len(report.UncoveredAdAccounts) != 1 || report.UncoveredAdAccounts[0] != "act_456" {
		t.Fatalf("coverage %+v", report)
	}
	if e := u.ImportReport(ctx, zeroSpendFixture{}, "fixture", a, SpendImport{AdAccount: "456", Since: day, Until: day, Currency: "LAK", FX: 1}); e != nil {
		t.Fatal(e)
	}
	report = ProfitStatement{Filter: ProfitStatementFilter{From: day, Through: day, Currency: "LAK"}, Missing: map[string]int{}}
	if e := loadStatementSpend(g, a, start, end, &report); e != nil || report.SavedSpend == nil || *report.SavedSpend != 0 || len(report.UncoveredAdAccounts) != 0 {
		t.Fatalf("zero evidence %+v %v", report, e)
	}
}
