package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/meta-super-app/backend/internal/domain"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var invalidReport = errors.New("missing or conflicting account, date range, spend, currency, timezone or FX")

type ReportSource interface {
	ListAdAccounts(context.Context, string, string) ([]domain.MetaAdAccount, error)
	AdsInsights(context.Context, string, string, string, string, string, string) (*domain.MetaInsightsReport, error)
}
type SpendImport struct {
	AdAccount, Since, Until, Currency string
	FX                                float64
}

func (u *Orders) ImportReport(ctx context.Context, source ReportSource, user, a string, in SpendImport) error {
	if _, _, err := ownerWindow(OwnerOverviewFilter{From: in.Since, Through: in.Until, Currency: "LAK"}, time.Now()); err != nil || math.IsNaN(in.FX) || math.IsInf(in.FX, 0) || in.FX <= 0 || in.FX > 1000000 {
		return invalidReport
	}
	id := "act_" + strings.TrimPrefix(in.AdAccount, "act_")
	accounts, e := source.ListAdAccounts(ctx, user, a)
	if e != nil {
		return e
	}
	if e = u.RecordObservedAdAccounts(ctx, a, accounts); e != nil {
		return e
	}
	allowed := false
	for _, account := range accounts {
		if "act_"+strings.TrimPrefix(account.ID, "act_") == id {
			allowed = true
			break
		}
	}
	if !allowed {
		return invalidReport
	}
	report, e := source.AdsInsights(ctx, user, a, id, "ad", in.Since, in.Until)
	if e != nil {
		return e
	}
	if report == nil || report.Level != "ad" || report.DateStart != in.Since || report.DateStop != in.Until || report.Currency == "" || report.Currency != in.Currency || report.Timezone == "" || in.FX <= 0 || report.Currency == "LAK" && in.FX != 1 {
		return invalidReport
	}
	if _, e = time.LoadLocation(report.Timezone); e != nil {
		return invalidReport
	}
	rows := []db.SpendSnapshot{}
	seen := map[string]bool{}
	total := 0.
	for _, item := range report.Items {
		if item.Spend == nil || math.IsNaN(*item.Spend) || math.IsInf(*item.Spend, 0) {
			return invalidReport
		}
		if item.AdID == "" || seen[item.AdID] || *item.Spend < 0 {
			return invalidReport
		}
		seen[item.AdID] = true
		total += *item.Spend
		rows = append(rows, db.SpendSnapshot{AdAccount: id, AdID: item.AdID, Campaign: item.CampaignID, AdSet: item.AdSetID, Currency: report.Currency, Spend: *item.Spend, FX: in.FX, UpdatedAt: time.Now()})
	}
	if report.Summary == nil || report.Summary.Spend == nil || math.IsNaN(*report.Summary.Spend) || math.IsInf(*report.Summary.Spend, 0) || *report.Summary.Spend < 0 || math.IsInf(total, 0) || len(rows) == 0 && *report.Summary.Spend != 0 || total-*report.Summary.Spend > 0.01 || *report.Summary.Spend-total > 0.01 {
		return invalidReport
	}
	b, e := json.Marshal(rows)
	if e != nil {
		return e
	}
	s := db.InsightSnapshot{AccountID: a, AdAccount: id, Period: in.Since + "/" + in.Until, Zone: report.Timezone, Currency: report.Currency, FX: in.FX, VerifiedZero: len(rows) == 0 && total == 0, Data: string(b), UpdatedAt: time.Now()}
	return u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", a+s.Period).Error; e != nil {
			return e
		}
		var other []db.InsightSnapshot
		if e := tx.Where("account_id=? AND period=? AND ad_account<>?", a, s.Period, id).Find(&other).Error; e != nil {
			return e
		}
		for _, o := range other {
			var old []db.SpendSnapshot
			if json.Unmarshal([]byte(o.Data), &old) != nil {
				return invalidReport
			}
			for _, r := range old {
				if seen[r.AdID] {
					return invalidReport
				}
			}
		}
		for _, r := range rows {
			evidence := db.AdEvidence{AccountID: a, AdID: r.AdID, AdAccount: r.AdAccount, Campaign: r.Campaign, AdSet: r.AdSet}
			if e := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&evidence).Error; e != nil {
				return e
			}
			var prior db.AdEvidence
			if e := tx.Where("account_id=? AND ad_id=?", a, r.AdID).First(&prior).Error; e != nil || prior != evidence {
				return invalidReport
			}
		}
		return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&s).Error
	})
}

func (u *Orders) PeriodProfit(ctx context.Context, a, since, until string) ([]*Profit, error) {
	var snapshots []db.InsightSnapshot
	tx := u.db.WithContext(ctx)
	if err := tx.Where("account_id=? AND period=?", a, since+"/"+until).Find(&snapshots).Error; err != nil {
		return nil, err
	}
	if len(snapshots) == 0 {
		return nil, invalidReport
	}
	loc, e := time.LoadLocation(snapshots[0].Zone)
	if e != nil {
		return nil, e
	}
	start, e := time.ParseInLocation("2006-01-02", since, loc)
	if e != nil {
		return nil, e
	}
	end, e := time.ParseInLocation("2006-01-02", until, loc)
	if e != nil {
		return nil, e
	}
	var orders []db.OrderModel
	if e = tx.Where("account_id=? AND created_at>=? AND created_at<?", a, start, end.AddDate(0, 0, 1)).Find(&orders).Error; e != nil {
		return nil, e
	}
	var spend []db.SpendSnapshot
	for _, s := range snapshots {
		if s.Zone != snapshots[0].Zone {
			return nil, invalidReport
		}
		var rows []db.SpendSnapshot
		if e = json.Unmarshal([]byte(s.Data), &rows); e != nil {
			return nil, e
		}
		spend = append(spend, rows...)
	}
	return summarize(orders, spend), nil
}
