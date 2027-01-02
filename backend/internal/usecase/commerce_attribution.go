package usecase

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"sort"
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

type AttributionFilter struct {
	From     string `json:"from"`
	Through  string `json:"through"`
	Currency string `json:"currency"`
}

type AttributionOrder struct {
	ID       string   `json:"id"`
	Number   string   `json:"number"`
	Page     string   `json:"page"`
	Channel  string   `json:"channel"`
	Products []string `json:"products"`
}

type AttributionRow struct {
	AdAccount         string             `json:"adAccount"`
	Campaign          string             `json:"campaign"`
	AdSet             string             `json:"adSet"`
	Ad                string             `json:"ad"`
	Orders            int                `json:"orders"`
	Returned          int                `json:"returned"`
	SalesMinor        int64              `json:"salesMinor"`
	KnownCOGSMinor    int64              `json:"knownCogsMinor"`
	ReceiptsMinor     int64              `json:"receiptsMinor"`
	RefundsMinor      int64              `json:"refundsMinor"`
	CODGrossLAK       int64              `json:"codGrossLak"`
	CODNetLAK         int64              `json:"codNetLak"`
	SpendMinor        *int64             `json:"spendMinor"`
	ContributionMinor *int64             `json:"contributionMinor"`
	SpendCurrency     string             `json:"spendCurrency,omitempty"`
	SpendSource       *float64           `json:"spendSource,omitempty"`
	FXToLAK           float64            `json:"fxToLak,omitempty"`
	ImportedAt        *time.Time         `json:"importedAt,omitempty"`
	Missing           []string           `json:"missing"`
	Suggestion        string             `json:"suggestion,omitempty"`
	Details           []AttributionOrder `json:"details"`
}

type AttributionReport struct {
	Filter                AttributionFilter         `json:"filter"`
	Zone                  string                    `json:"zone"`
	Rows                  []AttributionRow          `json:"rows"`
	Unattributed          AttributionRow            `json:"unattributed"`
	UnperiodizedSpendRows int64                     `json:"unperiodizedSpendRows"`
	OtherCurrencyOrders   int64                     `json:"otherCurrencyOrders"`
	UncoveredAccounts     []string                  `json:"uncoveredAccounts"`
	ObservedAccounts      []db.AdAccountObservation `json:"observedAccounts"`
}

type attributionCash struct{ receipt, refund int64 }

func (u *Orders) CommerceAttribution(ctx context.Context, account string, f AttributionFilter) (AttributionReport, error) {
	out := AttributionReport{Filter: f, Zone: ownerZone.String(), Rows: []AttributionRow{}, UncoveredAccounts: []string{}}
	start, end, err := ownerWindow(OwnerOverviewFilter{From: f.From, Through: f.Through, Currency: f.Currency}, time.Now())
	if err != nil {
		return out, err
	}
	err = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var orders []db.OrderModel
		cohort := tx.Model(&db.OrderModel{}).Where("account_id = ? AND created_at >= ? AND created_at < ?", account, start, end).Where(ownerPackdeeOrderSQL).Where("COALESCE(cod_merchant_advance_lak,0)=0")
		if err := cohort.Session(&gorm.Session{}).Where("currency <> ?", f.Currency).Count(&out.OtherCurrencyOrders).Error; err != nil {
			return err
		}
		if err := cohort.Session(&gorm.Session{}).Where("currency = ?", f.Currency).Preload("Items").Order("created_at, id").Limit(2001).Find(&orders).Error; err != nil {
			return err
		}
		if len(orders) > 2000 {
			return ErrOwnerOverviewRange
		}
		if e := attachCarrierFollowups(tx, account, orders, time.Now()); e != nil {
			return e
		}
		var ads []db.AdEvidence
		var snapshots []db.InsightSnapshot
		if err := tx.Where("account_id = ?", account).Find(&ads).Error; err != nil {
			return err
		}
		if err := tx.Where("account_id = ? AND period = ?", account, f.From+"/"+f.Through).Find(&snapshots).Error; err != nil {
			return err
		}
		if err := tx.Model(&db.SpendSnapshot{}).Where("account_id = ?", account).Count(&out.UnperiodizedSpendRows).Error; err != nil {
			return err
		}
		ids := make([]string, 0, len(orders))
		for _, o := range orders {
			ids = append(ids, o.ID)
		}
		cod, returned, err := ownerEvidence(tx, account, ids, ids)
		if err != nil {
			return err
		}
		cash := map[string]attributionCash{}
		if len(ids) > 0 {
			var events []db.MoneyEvent
			if err := tx.Where("account_id = ? AND order_id IN ? AND currency = ? AND kind IN ?", account, ids, f.Currency, []string{"receipt", "refund"}).Find(&events).Error; err != nil {
				return err
			}
			for _, e := range events {
				v := cash[*e.OrderID]
				if e.Kind == "receipt" {
					v.receipt += e.AmountMinor
				} else {
					v.refund += e.AmountMinor
				}
				cash[*e.OrderID] = v
			}
		}
		observed, e := observedAdAccounts(tx, account)
		if e != nil {
			return e
		}
		out.ObservedAccounts = observed
		summarizeAttribution(&out, start, end, orders, ads, snapshots, cod, returned, cash)
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return out, err
}

func attributionFlag(row *AttributionRow, flag string) {
	for _, existing := range row.Missing {
		if existing == flag {
			return
		}
	}
	row.Missing = append(row.Missing, flag)
}

func attributionAmount(n, scale float64) (int64, bool) {
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n*scale >= float64(math.MaxInt64)/4096 {
		return 0, false
	}
	return int64(math.Round(n * scale)), true
}

func summarizeAttribution(out *AttributionReport, start, end time.Time, orders []db.OrderModel, evidence []db.AdEvidence, snapshots []db.InsightSnapshot, cod map[string]ownerRemittance, returned map[string]bool, cash map[string]attributionCash) {
	ads := map[string]db.AdEvidence{}
	for _, ad := range evidence {
		if ad.AdID != "" && ad.AdAccount != "" {
			ads[ad.AdID] = ad
		}
	}
	rows := map[string]*AttributionRow{}
	rowFor := func(ad db.AdEvidence) *AttributionRow {
		row := rows[ad.AdID]
		if row == nil {
			row = &AttributionRow{Ad: ad.AdID, AdAccount: ad.AdAccount, AdSet: ad.AdSet, Campaign: ad.Campaign, Missing: []string{}, Details: []AttributionOrder{}}
			rows[ad.AdID] = row
		}
		return row
	}
	covered := map[string]bool{}
	zeroProof := map[string]db.InsightSnapshot{}
	for _, snapshot := range snapshots {
		zone, err := time.LoadLocation(snapshot.Zone)
		var spend []db.SpendSnapshot
		if err != nil || !start.Equal(time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, zone)) ||
			!end.Equal(time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, zone)) ||
			json.Unmarshal([]byte(snapshot.Data), &spend) != nil || len(spend) == 0 && (!snapshot.VerifiedZero || snapshot.Currency == "" || snapshot.FX <= 0) {
			continue
		}
		if len(spend) == 0 && snapshot.VerifiedZero {
			if snapshot.Currency != out.Filter.Currency && out.Filter.Currency != "LAK" {
				continue
			}
			zeroProof[snapshot.AdAccount] = snapshot
		}
		seen := map[string]bool{}
		valid := true
		for _, line := range spend {
			ad := ads[line.AdID]
			if ad.AdID == "" || ad.AdAccount != snapshot.AdAccount || line.AdAccount != ad.AdAccount || line.AdSet != ad.AdSet || line.Campaign != ad.Campaign || seen[line.AdID] {
				valid = false
				break
			}
			seen[line.AdID] = true
		}
		if !valid {
			continue
		}
		covered[snapshot.AdAccount] = true
		for _, line := range spend {
			row := rowFor(ads[line.AdID])
			row.SpendCurrency, row.SpendSource, row.FXToLAK, row.ImportedAt = line.Currency, &line.Spend, line.FX, &snapshot.UpdatedAt
			rate := line.FX
			if line.Currency == out.Filter.Currency {
				rate = 1
			} else if out.Filter.Currency != "LAK" {
				rate = 0
			}
			if n, valid := attributionAmount(line.Spend*rate, float64(monetaryScale(out.Filter.Currency))); valid && rate > 0 && line.Currency != "" {
				row.SpendMinor = &n
			} else {
				attributionFlag(row, "spend_fx_missing")
			}
		}
	}
	uncovered := map[string]bool{}
	for _, row := range out.ObservedAccounts {
		if !covered[row.AdAccount] {
			uncovered[row.AdAccount] = true
		}
	}
	for _, ad := range ads {
		if !covered[ad.AdAccount] {
			uncovered[ad.AdAccount] = true
		}
	}
	for account := range uncovered {
		out.UncoveredAccounts = append(out.UncoveredAccounts, account)
	}
	sort.Strings(out.UncoveredAccounts)
	out.Unattributed = AttributionRow{Missing: []string{"unattributed"}, Details: []AttributionOrder{}}
	totals := map[string]int64{}
	scale := float64(monetaryScale(out.Filter.Currency))
	for _, o := range orders {
		if isExternalCarrierHistory(o) || o.CODMerchantAdvanceLAK > 0 {
			continue
		}
		row := &out.Unattributed
		ad := ads[o.VerifiedAd]
		if ad.AdID != "" && o.AdAccount == ad.AdAccount &&
			(o.AdID == "" || o.AdID == ad.AdID) && (o.CampaignID == "" || o.CampaignID == ad.Campaign) && (o.AdSet == "" || o.AdSet == ad.AdSet) {
			row = rowFor(ad)
		}
		totals[row.Ad] += addAttributionOrder(row, o, cod[o.ID], returned[o.ID], cash[o.ID], scale)
	}
	for _, row := range rows {
		if proof, ok := zeroProof[row.AdAccount]; ok && row.SpendMinor == nil {
			zero := int64(0)
			src := float64(0)
			row.SpendMinor = &zero
			row.SpendSource = &src
			row.SpendCurrency = proof.Currency
			row.FXToLAK = proof.FX
			row.ImportedAt = &proof.UpdatedAt
		}
		if row.SpendMinor == nil {
			attributionFlag(row, "exact_spend_missing")
		}
		if row.Orders == 0 {
			attributionFlag(row, "no_verified_orders")
		}
		if out.OtherCurrencyOrders > 0 || out.Unattributed.Orders > 0 {
			attributionFlag(row, "cohort_coverage_incomplete")
		}
		if len(row.Missing) == 0 {
			n := totals[row.Ad] - *row.SpendMinor
			row.ContributionMinor = &n
			// A minimum sample and material margin avoid advice based on noise.
			if row.Orders >= 10 && *row.SpendMinor > 0 && !end.After(time.Now()) {
				if n < -*row.SpendMinor/5 {
					row.Suggestion = "review_stop"
				}
				if n > *row.SpendMinor/5 {
					row.Suggestion = "review_scale"
				}
			}
		}
		out.Rows = append(out.Rows, *row)
	}
	sort.Slice(out.Rows, func(i, j int) bool { return out.Rows[i].Ad < out.Rows[j].Ad })
}

// Contribution is order-cohort cash evidence less verified variable costs.
// Returns and refunds stay provisional pending complete loss/reversal evidence.
func addAttributionOrder(row *AttributionRow, o db.OrderModel, cod ownerRemittance, inspected bool, cash attributionCash, scale float64) int64 {
	row.Orders++
	products := []string{}
	seen := map[string]bool{}
	for _, item := range o.Items {
		if item.ProductID != "" && !seen[item.ProductID] {
			products = append(products, item.ProductName+" · "+item.ProductID)
			seen[item.ProductID] = true
		}
	}
	row.Details = append(row.Details, AttributionOrder{o.ID, o.OrderNumber, o.PageID, o.CustomerPlatform, products})
	sales, salesOK := attributionAmount(o.TotalAmount, scale)
	status := carrierReportFulfillment(o)
	if status != "review" {
		row.SalesMinor += sales
	}
	row.ReceiptsMinor += cash.receipt
	row.RefundsMinor += cash.refund
	row.CODGrossLAK += cod.Gross
	row.CODNetLAK += cod.Net
	cogs, cogsOK := attributionAmount(o.ProductCost, scale)
	if o.CostKnown && cogsOK {
		row.KnownCOGSMinor += cogs
	} else {
		attributionFlag(row, "cogs_missing")
	}
	if status == "review" {
		attributionFlag(row, "carrier_completion_review")
		return 0
	}
	if status == "returned" {
		row.Returned++
		if !inspected {
			attributionFlag(row, "return_inspection_missing")
		}
	}
	if status != "delivered" || cash.refund > 0 || o.PaymentStatus == "refunded" || o.ReturnFee != 0 {
		attributionFlag(row, "open_or_reversed_order")
		return 0
	}
	if !salesOK || o.ActualShipping == nil || o.Fees == nil {
		attributionFlag(row, "actual_costs_missing")
		return 0
	}
	shipping, shippingOK := attributionAmount(*o.ActualShipping, scale)
	fees, feesOK := attributionAmount(*o.Fees, scale)
	packaging, packagingOK := attributionAmount(o.PackagingCost, scale)
	if !shippingOK || !feesOK || !packagingOK {
		attributionFlag(row, "actual_costs_missing")
		return 0
	}
	received := cash.receipt
	if o.IsCOD {
		expected, ok := attributionAmount(o.CODAmount, 1)
		if !ok || o.Currency != "LAK" || expected <= 0 || cod.Gross != expected || cod.Gross != sales || cod.Net < 0 || cod.Net > cod.Gross || cash.receipt != 0 || o.PrepaidAmount != 0 {
			attributionFlag(row, "cod_unreconciled")
			return 0
		}
		if fees != 0 || shipping != 0 {
			attributionFlag(row, "cod_deduction_overlap")
			return 0
		}
		received = cod.Net
	} else if received != sales || received <= 0 {
		attributionFlag(row, "receipt_unreconciled")
		return 0
	}
	return received - cogs - shipping - fees - packaging
}
