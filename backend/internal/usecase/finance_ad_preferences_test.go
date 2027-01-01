package usecase

import (
	"github.com/meta-super-app/backend/internal/domain"
	"testing"
)

func TestFinanceAdCalculationSelectedVATFX(t *testing.T) {
	usd, vnd, unknown := 100., 200000., 20.
	status := 2
	source := &domain.MetaFinanceSpend{From: "2026-12-02", Through: "2027-01-01", FXDate: "2026-12-31", FXRates: map[string]float64{"USD": 22000, "VND": 0.8728}, Rows: []domain.MetaFinanceSpendRow{
		{AdAccount: "act_1", Currency: "USD", Country: "TH", TaxStatus: &status, Spend: &usd},
		{AdAccount: "act_2", Currency: "VND", Country: "VN", Spend: &vnd},
		{AdAccount: "act_3", Currency: "USD", Spend: &unknown},
	}}
	p := FinanceAdPreferences{Configured: true, Selected: []string{"act_1", "act_2"}, Primary: "act_2", VAT: map[string]float64{"act_2": 0}, FX: map[string]float64{}}
	out := calculateFinanceAdReport(source, p)
	if !out.Complete || !out.CostComplete || out.GrandLAK == nil || *out.GrandLAK != 2528560 || out.VATLAK == nil || *out.VATLAK != 154000 || !out.Rows[0].Primary || out.Totals["USD"] != 100 {
		t.Fatalf("incorrect calculation %+v", out)
	}
	p.Selected = append(p.Selected, "act_3")
	out = calculateFinanceAdReport(source, p)
	if out.CostComplete || out.GrandLAK != nil {
		t.Fatal("unknown VAT became zero")
	}
	p.Selected = []string{"act_missing"}
	p.Primary = "act_missing"
	if out = calculateFinanceAdReport(source, p); out.Complete || out.CostComplete {
		t.Fatal("missing selected accounts treated as complete")
	}
}

func TestFinanceAdPreferencesTenantDB(t *testing.T) {
	db := openOwnerLedgerFixture(t)
	u := &Orders{db: db}
	a, b := "b46c496a-2b2e-43c7-a83c-bece763b355d", "b46c496a-2b2e-43c7-a83c-bece763b355e"
	allowed := []domain.MetaAdAccount{{ID: "act_1"}, {ID: "act_2"}}
	p := FinanceAdPreferences{Selected: []string{"act_2"}, Primary: "act_2", VAT: map[string]float64{"act_2": 0}, FX: map[string]float64{"act_2": 0.8728}}
	if err := u.SaveFinanceAdPreferences(t.Context(), a, p, allowed); err != nil {
		t.Fatal(err)
	}
	if err := u.SaveFinanceAdPreferences(t.Context(), a, FinanceAdPreferences{Selected: []string{"act_999"}, Primary: "act_999"}, allowed); err == nil {
		t.Fatal("foreign ad account accepted")
	}
	own, e := readFinanceAdPreferences(db, a)
	if e != nil || !own.Configured || own.Primary != "act_2" || len(own.Selected) != 1 || own.VAT["act_2"] != 0 || own.FX["act_2"] != 0.8728 {
		t.Fatalf("invalid own config %+v %v", own, e)
	}
	other, e := readFinanceAdPreferences(db, b)
	if e != nil || other.Configured || len(other.Selected) != 0 {
		t.Fatalf("foreign config leaked %+v %v", other, e)
	}
}
