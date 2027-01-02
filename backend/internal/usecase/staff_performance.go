package usecase

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

var ErrCommission = errors.New("invalid commission rate or member")

func (u *Orders) SetStaffRate(ctx context.Context, a, actor, staff string, bps int) (db.StaffCommissionRate, error) {
	out := db.StaffCommissionRate{}
	if a == "" || actor == "" || bps < 0 || bps > 10000 {
		return out, ErrCommission
	}
	if _, e := uuid.Parse(staff); e != nil {
		return out, ErrCommission
	}
	e := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var m db.MembershipModel
		if e := tx.Where("account_id=? AND user_id=?", a, staff).Take(&m).Error; e != nil {
			return ErrCommission
		}
		out = db.StaffCommissionRate{ID: uuid.NewString(), AccountID: a, StaffID: staff, BPS: bps, CreatorID: actor, EffectiveAt: time.Now()}
		if e := tx.Create(&out).Error; e != nil {
			return e
		}
		return tx.Create(&db.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: a, ActorID: actor, TargetID: staff, Action: "commission_rate_set", Detail: "effective for new orders only"}).Error
	})
	return out, e
}

type StaffPerformanceRow struct {
	StaffID                  string  `json:"staffId"`
	Name                     string  `json:"name"`
	Role                     string  `json:"role"`
	Currency                 string  `json:"currency"`
	Orders                   int     `json:"orders"`
	Delivered                int     `json:"delivered"`
	Returns                  int     `json:"returns"`
	Sales                    float64 `json:"sales"`
	EstimatedCommission      float64 `json:"estimatedCommission"`
	RecordedEarnedCommission float64 `json:"recordedEarnedCommission"`
	MissingRate              int     `json:"missingRate"`
	PaymentReview            int     `json:"paymentReview"`
	DeliveryReview           int     `json:"deliveryReview"`
}
type StaffPerformanceResult struct {
	From     string                   `json:"from"`
	Through  string                   `json:"through"`
	Complete bool                     `json:"complete"`
	Rows     []StaffPerformanceRow    `json:"rows"`
	Rates    []db.StaffCommissionRate `json:"rates"`
	Audit    []db.WorkspaceAuditEvent `json:"audit"`
}

func (u *Orders) StaffPerformance(ctx context.Context, a, from, through string) (StaffPerformanceResult, error) {
	out := StaffPerformanceResult{From: from, Through: through, Complete: true, Rows: []StaffPerformanceRow{}, Rates: []db.StaffCommissionRate{}, Audit: []db.WorkspaceAuditEvent{}}
	zone := time.FixedZone("ICT", 7*3600)
	start, e := time.ParseInLocation(time.DateOnly, from, zone)
	if e != nil {
		return out, ErrCommission
	}
	end, e := time.ParseInLocation(time.DateOnly, through, zone)
	if e != nil || end.Before(start) || end.After(start.AddDate(0, 0, 365)) {
		return out, ErrCommission
	}
	end = end.AddDate(0, 0, 1)
	g := u.db.WithContext(ctx)
	var people []db.MembershipModel
	if e = g.Preload("User").Where("account_id=?", a).Find(&people).Error; e != nil {
		return out, e
	}
	names := map[string]db.MembershipModel{}
	for _, m := range people {
		names[m.UserID] = m
	}
	if e = g.Where("account_id=?", a).Order("effective_at DESC").Find(&out.Rates).Error; e != nil {
		return out, e
	}
	if e = g.Where("account_id=? AND created_at>=? AND created_at<?", a, start, end).Order("created_at DESC").Limit(200).Find(&out.Audit).Error; e != nil {
		return out, e
	}
	var orders []db.OrderModel
	if e = g.Where("account_id=? AND created_at>=? AND created_at<?", a, start, end).Order("created_at DESC,id DESC").Limit(10001).Find(&orders).Error; e != nil {
		return out, e
	}
	if len(orders) > 10000 {
		out.Complete = false
		return out, nil
	}
	if e = attachCarrierFollowups(g, a, orders, time.Now()); e != nil {
		return out, e
	}
	ids := make([]string, 0, len(orders))
	for _, o := range orders {
		ids = append(ids, o.ID)
	}
	paid := map[[2]string]attributionCash{}
	banks := map[string]statementCOD{}
	if len(ids) > 0 {
		var receipts []struct {
			OrderID, Currency, Kind string
			Amount                  int64
		}
		if e = g.Model(&db.MoneyEvent{}).Where("account_id=? AND order_id IN ? AND kind IN ?", a, ids, []string{"receipt", "refund"}).Select("order_id,currency,kind,SUM(amount_minor) AS amount").Group("order_id,currency,kind").Scan(&receipts).Error; e != nil {
			return out, e
		}
		for _, r := range receipts {
			key := [2]string{r.OrderID, r.Currency}
			v := paid[key]
			if r.Kind == "receipt" {
				v.receipt = r.Amount
			} else {
				v.refund = r.Amount
			}
			paid[key] = v
		}
		var lines []statementCOD
		if e = g.Model(&db.CODRemittanceLine{}).Where("account_id=? AND order_id IN ?", a, ids).Select("order_id,SUM(gross_lak) AS gross,SUM(net_lak) AS net,SUM(freight_lak) AS freight,SUM(fee_lak) AS fee").Group("order_id").Scan(&lines).Error; e != nil {
			return out, e
		}
		for _, r := range lines {
			banks[r.OrderID] = r
		}
	}
	rows := map[[2]string]*StaffPerformanceRow{}
	for _, o := range orders {
		if o.CreatorID == "" || o.Origin == "carrier_import" || o.ExternalImportedAt != nil {
			continue
		}
		key := [2]string{o.CreatorID, o.Currency}
		if rows[key] == nil {
			m := names[o.CreatorID]
			rows[key] = &StaffPerformanceRow{StaffID: o.CreatorID, Name: m.User.Name, Role: m.Role, Currency: o.Currency}
		}
		r := rows[key]
		r.Orders++
		if carrierReportFulfillment(o) == "review" {
			r.DeliveryReview++
			continue
		}
		if o.FulfillmentStatus == "returned" {
			r.Returns++
		}
		if o.FulfillmentStatus == "delivered" {
			r.Delivered++
		}
		if o.FulfillmentStatus == "cancelled" || o.FulfillmentStatus == "returned" || o.PaymentStatus == "refunded" || o.CODMerchantAdvanceLAK > 0 {
			continue
		}
		r.Sales += o.TotalAmount
		minor, earned, valid := staffCommissionEvidence(o, paid[[2]string{o.ID, o.Currency}], banks[o.ID])
		if !valid {
			r.MissingRate++
			continue
		}
		commission := float64(minor) / float64(monetaryScale(o.Currency))
		r.EstimatedCommission += commission
		if earned {
			r.RecordedEarnedCommission += commission
		} else if o.FulfillmentStatus == "delivered" {
			r.PaymentReview++
		}
	}
	for _, r := range rows {
		out.Rows = append(out.Rows, *r)
	}
	sort.Slice(out.Rows, func(i, j int) bool {
		if out.Rows[i].StaffID == out.Rows[j].StaffID {
			return out.Rows[i].Currency < out.Rows[j].Currency
		}
		return out.Rows[i].StaffID < out.Rows[j].StaffID
	})
	return out, nil
}

func staffCommissionEvidence(o db.OrderModel, cash attributionCash, bank statementCOD) (minor int64, earned, valid bool) {
	scale := monetaryScale(o.Currency)
	if scale <= 0 || o.CommissionBPS == nil || *o.CommissionBPS < 0 || *o.CommissionBPS > 10000 || o.CODMerchantAdvanceLAK > 0 || o.ExternalImportedAt != nil || o.Origin == "carrier_import" {
		return 0, false, false
	}
	base, ok := attributionAmount(o.Subtotal-o.Discount, float64(scale))
	if !ok {
		return 0, false, false
	}
	bps := int64(*o.CommissionBPS)
	// Integer quotient/remainder avoids float rounding and intermediate overflow.
	minor = base/10000*bps + (base%10000*bps+5000)/10000
	total, ok := attributionAmount(o.TotalAmount, float64(scale))
	if !ok || total <= 0 || cash.receipt < 0 || cash.refund != 0 || carrierReportFulfillment(o) != "delivered" || o.PaymentStatus == "refunded" {
		return minor, false, true
	}
	if !o.IsCOD {
		return minor, cash.receipt == total && bank.Gross == 0, true
	}
	cod, ok := attributionAmount(o.CODAmount, 1)
	full := o.Currency == "LAK" && ok && cod > 0 && cod <= total && bank.Gross == cod && o.CODRecordedGrossLAK == cod && bank.Freight >= 0 && bank.Fee >= 0 && bank.Net >= 0 && bank.Net == bank.Gross-bank.Freight-bank.Fee && cash.receipt == total-cod
	return minor, full, true
}
