package usecase

import (
	"context"
	"errors"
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
}
type StaffPerformanceResult struct {
	Rows  []StaffPerformanceRow    `json:"rows"`
	Rates []db.StaffCommissionRate `json:"rates"`
	Audit []db.WorkspaceAuditEvent `json:"audit"`
}

func (u *Orders) StaffPerformance(ctx context.Context, a, from, through string) (StaffPerformanceResult, error) {
	out := StaffPerformanceResult{Rows: []StaffPerformanceRow{}, Rates: []db.StaffCommissionRate{}, Audit: []db.WorkspaceAuditEvent{}}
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
	if e = g.Where("account_id=? AND created_at>=? AND created_at<?", a, start, end).Find(&orders).Error; e != nil {
		return out, e
	}
	var receipts []struct {
		OrderID string
		Kind    string
		Amount  int64
	}
	if e = g.Model(&db.MoneyEvent{}).Where("account_id=? AND order_id IS NOT NULL", a).Select("order_id,kind,SUM(amount_minor) AS amount").Group("order_id,kind").Scan(&receipts).Error; e != nil {
		return out, e
	}
	paid := map[string]int64{}
	for _, r := range receipts {
		if r.Kind == "receipt" {
			paid[r.OrderID] += r.Amount
		} else if r.Kind == "refund" {
			paid[r.OrderID] -= r.Amount
		}
	}
	rows := map[[2]string]*StaffPerformanceRow{}
	for _, o := range orders {
		if o.CreatorID == "" {
			continue
		}
		key := [2]string{o.CreatorID, o.Currency}
		if rows[key] == nil {
			m := names[o.CreatorID]
			rows[key] = &StaffPerformanceRow{StaffID: o.CreatorID, Name: m.User.Name, Role: m.Role, Currency: o.Currency}
		}
		r := rows[key]
		r.Orders++
		if o.FulfillmentStatus == "returned" {
			r.Returns++
		}
		if o.FulfillmentStatus == "delivered" {
			r.Delivered++
		}
		if o.FulfillmentStatus == "cancelled" || o.FulfillmentStatus == "returned" || o.PaymentStatus == "refunded" {
			continue
		}
		r.Sales += o.TotalAmount
		if o.CommissionBPS == nil {
			r.MissingRate++
			continue
		}
		base := o.Subtotal - o.Discount
		if base < 0 {
			base = 0
		}
		commission := base * float64(*o.CommissionBPS) / 10000
		r.EstimatedCommission += commission
		full := o.IsCOD && o.Currency == "LAK" && o.CODRecordedGrossLAK > 0 && float64(o.CODRecordedGrossLAK) >= o.CODAmount || !o.IsCOD && monetaryScale(o.Currency) > 0 && float64(paid[o.ID])/float64(monetaryScale(o.Currency)) >= o.TotalAmount
		if o.FulfillmentStatus == "delivered" && full {
			r.RecordedEarnedCommission += commission
		}
	}
	for _, r := range rows {
		out.Rows = append(out.Rows, *r)
	}
	return out, nil
}
