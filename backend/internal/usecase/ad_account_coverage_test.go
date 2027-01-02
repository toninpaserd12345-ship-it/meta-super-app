package usecase

import (
	"context"
	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"math"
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

func TestPositiveSavedSpendRequiresVATAndPaymentEvidenceDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if err := g.AutoMigrate(&db.InsightSnapshot{}, &db.AdEvidence{}, &db.AdAccountObservation{}, &db.FinanceAdPreference{}); err != nil {
		t.Fatal(err)
	}
	a := uuid.NewString()
	day := time.Now().In(ownerZone).AddDate(0, 0, -1).Format(time.DateOnly)
	start, _ := time.ParseInLocation(time.DateOnly, day, ownerZone)
	end := start.AddDate(0, 0, 1)
	ad := db.AdEvidence{AccountID: a, AdID: "ad", AdAccount: "act_123", Campaign: "campaign", AdSet: "set"}
	if err := g.Create(&ad).Error; err != nil {
		t.Fatal(err)
	}
	snap := db.InsightSnapshot{AccountID: a, AdAccount: "act_123", Period: day + "/" + day, Zone: "Asia/Vientiane", Currency: "USD", FX: 22000, Data: `[{"adAccount":"act_123","adId":"ad","campaign":"campaign","adSet":"set","currency":"USD","spend":2,"fx":22000}]`}
	if err := g.Create(&snap).Error; err != nil {
		t.Fatal(err)
	}
	report := ProfitStatement{Filter: ProfitStatementFilter{From: day, Through: day, Currency: "LAK"}, Missing: map[string]int{}}
	if err := loadStatementSpend(g, a, start, end, &report); err != nil {
		t.Fatal(err)
	}
	if report.SavedSpend == nil || *report.SavedSpend != 44000 || report.Missing["ads_vat_fx_review"] != 1 {
		t.Fatalf("positive pre-VAT spend must be review only: %+v", report)
	}
	report.finalizeCollectedProfit()
	if report.Collected.NetProfit != nil {
		t.Fatal("pre-VAT spend is not net profit")
	}
	// Actual cash payment is kept separate and does not reduce spend twice.
	report = ProfitStatement{Filter: ProfitStatementFilter{From: day, Through: day, Currency: "USD"}, Cash: ProfitStatementCash{AdsPayments: 200}, Missing: map[string]int{}}
	if err := loadStatementSpend(g, a, start, end, &report); err != nil {
		t.Fatal(err)
	}
	if report.SavedSpend == nil || *report.SavedSpend != 200 || report.Missing["ads_payment_review"] != 1 || report.Missing["ads_vat_fx_review"] != 1 {
		t.Fatalf("USD cash/payment reconciliation: %+v", report)
	}
	report.finalizeCollectedProfit()
	if report.Collected.NetProfit != nil || report.Collected.Missing["ads_payment_review"] != 1 {
		t.Fatal("unallocated ad cash must not be counted as confirmed cost")
	}
}

type positiveDetailFixture struct{ partial bool }

func (positiveDetailFixture) ListAdAccounts(context.Context, string, string) ([]domain.MetaAdAccount, error) {
	return []domain.MetaAdAccount{{ID: "act_123"}}, nil
}
func (f positiveDetailFixture) AdsInsights(_ context.Context, _, _, _, level, start, end string) (*domain.MetaInsightsReport, error) {
	amount := 412.34
	items := []domain.MetaInsightItem{{AdID: "ad", CampaignID: "campaign", AdSetID: "set", Spend: &amount}}
	if f.partial {
		items = append(items, domain.MetaInsightItem{AdID: "missing"})
	}
	return &domain.MetaInsightsReport{Level: level, Currency: "USD", Timezone: "Asia/Vientiane", DateStart: start, DateStop: end, Summary: &domain.MetaInsightItem{Spend: &amount}, Items: items}, nil
}
func TestPositiveDetailImportRequiresCompleteReportDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if err := g.AutoMigrate(&db.InsightSnapshot{}, &db.AdEvidence{}, &db.AdAccountObservation{}); err != nil {
		t.Fatal(err)
	}
	a := uuid.NewString()
	u := &Orders{db: g}
	day := time.Now().In(ownerZone).AddDate(0, 0, -1).Format(time.DateOnly)
	in := SpendImport{AdAccount: "act_123", Since: day, Until: day, Currency: "USD", FX: 22761}
	bad := in
	bad.FX = math.NaN()
	if u.ImportReport(t.Context(), positiveDetailFixture{}, "fixture", a, bad) == nil {
		t.Fatal("invalid FX accepted")
	}
	if u.ImportReport(t.Context(), positiveDetailFixture{partial: true}, "fixture", a, in) == nil {
		t.Fatal("unknown spend row accepted")
	}
	var count int64
	if err := g.Model(&db.InsightSnapshot{}).Where("account_id=?", a).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("failed import persisted snapshot %d %v", count, err)
	}
	if err := u.ImportReport(t.Context(), positiveDetailFixture{}, "fixture", a, in); err != nil {
		t.Fatal(err)
	}
	if err := u.ImportReport(t.Context(), positiveDetailFixture{}, "fixture", a, in); err != nil {
		t.Fatal(err)
	}
	if err := g.Model(&db.InsightSnapshot{}).Where("account_id=?", a).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("expected one exact snapshot %d %v", count, err)
	}
}
