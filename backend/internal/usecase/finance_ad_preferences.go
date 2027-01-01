package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/meta-super-app/backend/internal/domain"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrFinanceAdSelection = errors.New("invalid selected ad accounts, main account, VAT or FX")

type FinanceAdPreferences struct {
	Selected   []string           `json:"selected"`
	Primary    string             `json:"primary"`
	VAT        map[string]float64 `json:"vat"`
	FX         map[string]float64 `json:"fx"`
	Configured bool               `json:"configured"`
}
type FinanceAdCostRow struct {
	domain.MetaFinanceSpendRow
	Included  bool     `json:"included"`
	Primary   bool     `json:"primary"`
	VATRate   *float64 `json:"vatRate"`
	VATSource string   `json:"vatSource"`
	VATAmount *float64 `json:"vatAmount"`
	Gross     *float64 `json:"gross"`
	FX        *float64 `json:"fx"`
	FXSource  string   `json:"fxSource"`
	GrossLAK  *int64   `json:"grossLak"`
}
type FinanceAdReport struct {
	From         string               `json:"from"`
	Through      string               `json:"through"`
	Rows         []FinanceAdCostRow   `json:"rows"`
	Totals       map[string]float64   `json:"totals"`
	GeneratedAt  time.Time            `json:"generatedAt"`
	Complete     bool                 `json:"complete"`
	Preferences  FinanceAdPreferences `json:"preferences"`
	FXDate       string               `json:"fxDate,omitempty"`
	GrandLAK     *int64               `json:"grandLak"`
	VATLAK       *int64               `json:"vatLak"`
	CostComplete bool                 `json:"costComplete"`
}

func readFinanceAdPreferences(tx *gorm.DB, account string) (FinanceAdPreferences, error) {
	out := FinanceAdPreferences{Selected: []string{}, VAT: map[string]float64{}, FX: map[string]float64{}}
	var model db.FinanceAdPreference
	e := tx.Where("account_id=?", account).Take(&model).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal([]byte(model.SelectionJSON), &out); e != nil {
		return out, e
	}
	out.Configured = true
	return out, nil
}
func (u *Orders) SaveFinanceAdPreferences(ctx context.Context, account string, p FinanceAdPreferences, accounts []domain.MetaAdAccount) error {
	allowed := map[string]bool{}
	for _, a := range accounts {
		allowed[a.ID] = true
	}
	selected := map[string]bool{}
	if len(p.Selected) == 0 || len(p.Selected) > len(allowed) || !allowed[p.Primary] {
		return ErrFinanceAdSelection
	}
	for _, a := range p.Selected {
		if !allowed[a] || selected[a] {
			return ErrFinanceAdSelection
		}
		selected[a] = true
	}
	if !selected[p.Primary] {
		return ErrFinanceAdSelection
	}
	for a, v := range p.VAT {
		if !allowed[a] || math.IsInf(v, 0) || math.IsNaN(v) || v < 0 || v > 100 {
			return ErrFinanceAdSelection
		}
	}
	for a, v := range p.FX {
		if !allowed[a] || math.IsInf(v, 0) || math.IsNaN(v) || v <= 0 || v > 1000000 {
			return ErrFinanceAdSelection
		}
	}
	sort.Strings(p.Selected)
	p.Configured = true
	encoded, e := json.Marshal(p)
	if e != nil {
		return e
	}
	return u.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&db.FinanceAdPreference{AccountID: account, SelectionJSON: string(encoded)}).Error
}
func (u *Orders) FinanceAdReport(ctx context.Context, account string, source *domain.MetaFinanceSpend) (FinanceAdReport, error) {
	p, e := readFinanceAdPreferences(u.db.WithContext(ctx), account)
	if e != nil {
		return FinanceAdReport{}, e
	}
	return calculateFinanceAdReport(source, p), nil
}

// Rates are explicitly estimates from the account's billing-country policy.
// Meta tax status 2 is information required, NOT a VAT exemption.
// Only explicit no-VAT status 1 or merchant invoice override can set exemption.
func financeAdVAT(row domain.MetaFinanceSpendRow, p FinanceAdPreferences) (*float64, string) {
	if v, ok := p.VAT[row.AdAccount]; ok {
		return &v, "merchant_override"
	}
	if row.TaxStatus != nil && *row.TaxStatus == 1 {
		v := 0.
		return &v, "meta_no_vat"
	}
	rates := map[string]float64{"LA": 10, "TH": 7, "VN": 5, "SG": 9, "MY": 8, "ID": 11, "PH": 12, "KH": 10, "JP": 10, "AU": 10, "GB": 20}
	country := strings.ToUpper(row.Country)
	if r, ok := rates[country]; ok {
		return &r, "country_reference"
	}
	if country != "" {
		return nil, "unknown"
	}
	// Currency is only a fallback estimate, not proof of billing address.
	fallback := map[string]string{"LAK": "LA", "THB": "TH", "VND": "VN"}
	if r, ok := rates[fallback[row.Currency]]; ok {
		return &r, "currency_reference"
	}
	return nil, "unknown"
}
func calculateFinanceAdReport(src *domain.MetaFinanceSpend, p FinanceAdPreferences) FinanceAdReport {
	out := FinanceAdReport{From: src.From, Through: src.Through, GeneratedAt: src.GeneratedAt, Preferences: p, FXDate: src.FXDate, Rows: []FinanceAdCostRow{}, Totals: map[string]float64{}, Complete: true, CostComplete: true}
	chosen := map[string]bool{}
	for _, a := range p.Selected {
		chosen[a] = true
	}
	visible := map[string]bool{}
	var grossSum, vatSum int64
	count := 0
	for _, r := range src.Rows {
		visible[r.AdAccount] = true
		row := FinanceAdCostRow{MetaFinanceSpendRow: r, Included: !p.Configured || chosen[r.AdAccount], Primary: p.Primary == r.AdAccount}
		row.VATRate, row.VATSource = financeAdVAT(r, p)
		if r.Currency == "LAK" {
			v := 1.
			row.FX = &v
			row.FXSource = "native"
		} else if v, ok := p.FX[r.AdAccount]; ok {
			row.FX = &v
			row.FXSource = "merchant_override"
		} else if v, ok := src.FXRates[r.Currency]; ok && src.FXDate != "" && v > 0 {
			row.FX = &v
			row.FXSource = "bcel_sell_reference"
		}
		var vatLAK int64
		if r.Spend != nil {
			if *r.Spend == 0 {
				zero := 0.
				z := int64(0)
				row.VATAmount = &zero
				row.Gross = &zero
				row.GrossLAK = &z
			} else if row.VATRate != nil {
				v := *r.Spend * *row.VATRate / 100
				g := *r.Spend + v
				row.VATAmount = &v
				row.Gross = &g
				if row.FX != nil {
					if n, ok := attributionAmount(g**row.FX, 1); ok {
						if vat, valid := attributionAmount(v**row.FX, 1); valid {
							row.GrossLAK = &n
							vatLAK = vat
						}
					}
				}
			}
		}
		if row.Included {
			count++
			if r.Spend == nil {
				out.Complete = false
			} else {
				out.Totals[r.Currency] += *r.Spend
			}
			if row.GrossLAK == nil || grossSum > math.MaxInt64-*row.GrossLAK || vatSum > math.MaxInt64-vatLAK {
				out.CostComplete = false
			} else {
				grossSum += *row.GrossLAK
				vatSum += vatLAK
			}
		}
		out.Rows = append(out.Rows, row)
	}
	if p.Configured {
		for _, a := range p.Selected {
			if !visible[a] {
				out.Complete = false
				out.CostComplete = false
				out.Rows = append(out.Rows, FinanceAdCostRow{MetaFinanceSpendRow: domain.MetaFinanceSpendRow{AdAccount: a, Name: a, Status: "unavailable"}, Included: true, Primary: a == p.Primary})
			}
		}
	}
	if count == 0 {
		out.Complete = false
		out.CostComplete = false
	}
	if out.CostComplete && out.Complete {
		out.GrandLAK = &grossSum
		out.VATLAK = &vatSum
	}
	sort.SliceStable(out.Rows, func(i, j int) bool {
		a, b := out.Rows[i], out.Rows[j]
		if a.Primary != b.Primary {
			return a.Primary
		}
		if a.Included != b.Included {
			return a.Included
		}
		return a.Name < b.Name
	})
	return out
}
