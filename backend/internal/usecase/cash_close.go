package usecase

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

var ErrClosedCashDate = errors.New("cash date or month is closed; record an auditable current-date correction")

type CloseDayInput struct {
	Date      string `json:"date"`
	Note      string `json:"note"`
	Confirmed bool   `json:"confirmed"`
}
type CashCloseResult struct {
	BusinessDate string       `json:"businessDate"`
	ActorID      string       `json:"actorId"`
	Note         string       `json:"note"`
	ClosedAt     time.Time    `json:"closedAt"`
	Totals       []CashTotals `json:"totals"`
}

func openCashDate(tx *gorm.DB, a, date string) error {
	if len(date) != 10 {
		return ErrMoneyEvidence
	}
	var count int64
	if e := tx.Model(&db.CashDayClose{}).Where("account_id=? AND business_date IN ?", a, []string{date, date[:7]}).Count(&count).Error; e != nil {
		return e
	}
	if count > 0 {
		return ErrClosedCashDate
	}
	return nil
}

// cashClosePeriod accepts legacy daily keys and full calendar months, in ICT.
// The current month cannot be closed before all its dates have elapsed.
func cashClosePeriod(key string, now time.Time) (string, string, error) {
	zone := time.FixedZone("ICT", 7*3600)
	if len(key) == 7 {
		start, err := time.ParseInLocation("2006-01", key, zone)
		if err != nil || start.Format("2006-01") != key || start.AddDate(0, 1, 0).After(now.In(zone)) {
			return "", "", ErrMoneyEvidence
		}
		return start.Format(time.DateOnly), start.AddDate(0, 1, -1).Format(time.DateOnly), nil
	}
	day, err := time.ParseInLocation(time.DateOnly, key, zone)
	if err != nil || day.Format(time.DateOnly) != key || day.After(now.In(zone)) {
		return "", "", ErrMoneyEvidence
	}
	return key, key, nil
}
func (u *Orders) CloseCashDay(ctx context.Context, a, actor string, in CloseDayInput) (CashCloseResult, error) {
	out := CashCloseResult{}
	if !in.Confirmed || actor == "" || len(in.Note) > 500 {
		return out, ErrMoneyEvidence
	}
	from, through, e := cashClosePeriod(in.Date, time.Now())
	if e != nil {
		return out, ErrMoneyEvidence
	}
	e = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, key := range []string{"money-event:" + a, "cod-remittance:" + a} {
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", key).Error; e != nil {
				return e
			}
		}
		var prior db.CashDayClose
		err := tx.Where("account_id=? AND business_date=?", a, in.Date).Take(&prior).Error
		if err == nil {
			out = CashCloseResult{BusinessDate: prior.BusinessDate, ActorID: prior.ActorID, Note: prior.Note, ClosedAt: prior.ClosedAt}
			return json.Unmarshal(prior.Data, &out.Totals)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if len(in.Date) == 10 {
			if err := openCashDate(tx, a, in.Date); err != nil {
				return err
			}
		}
		service := &Orders{db: tx}
		view, e := service.CashOverview(ctx, a, from, through)
		if e != nil {
			return e
		}
		data, e := json.Marshal(view.Totals)
		if e != nil {
			return e
		}
		now := time.Now()
		row := db.CashDayClose{AccountID: a, BusinessDate: in.Date, ActorID: actor, Note: strings.TrimSpace(in.Note), Data: data, ClosedAt: now}
		if e = tx.Create(&row).Error; e != nil {
			return e
		}
		out = CashCloseResult{BusinessDate: in.Date, ActorID: actor, Note: row.Note, ClosedAt: now, Totals: view.Totals}
		return nil
	})
	return out, e
}
func (u *Orders) ListCashCloses(ctx context.Context, a string) ([]CashCloseResult, error) {
	result := []CashCloseResult{}
	var list []db.CashDayClose
	if e := u.db.WithContext(ctx).Where("account_id=?", a).Order("business_date DESC").Find(&list).Error; e != nil {
		return result, e
	}
	for _, row := range list {
		out := CashCloseResult{BusinessDate: row.BusinessDate, ActorID: row.ActorID, Note: row.Note, ClosedAt: row.ClosedAt}
		if e := json.Unmarshal(row.Data, &out.Totals); e != nil {
			return nil, e
		}
		result = append(result, out)
	}
	return result, nil
}
func safeCSV(s string) string {
	trimmed := strings.TrimLeftFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\uFEFF' })
	if len(s) > 0 && (strings.ContainsAny(s[:1], "=+-@\t\r\n") || (len(trimmed) > 0 && strings.ContainsAny(trimmed[:1], "=+-@"))) {
		return "'" + s
	}
	return s
}
func (u *Orders) ExportCash(ctx context.Context, a, from, through string) ([]byte, error) {
	zone := time.FixedZone("ICT", 7*3600)
	st, e := time.ParseInLocation(time.DateOnly, from, zone)
	if e != nil {
		return nil, ErrMoneyEvidence
	}
	end, e := time.ParseInLocation(time.DateOnly, through, zone)
	if e != nil || end.Before(st) || end.After(st.AddDate(0, 0, 365)) {
		return nil, ErrMoneyEvidence
	}
	end = end.AddDate(0, 0, 1)
	var output []byte
	e = u.db.WithContext(ctx).Transaction(func(g *gorm.DB) error {
		var err error
		output, err = exportCashSnapshot(g, a, st, end, zone)
		return err
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return output, e
}
func exportCashSnapshot(g *gorm.DB, a string, st, end time.Time, zone *time.Location) ([]byte, error) {
	var e error
	var events []db.MoneyEvent
	if e = g.Where("account_id=? AND occurred_at>=? AND occurred_at<?", a, st, end).Order("occurred_at,created_at").Limit(10001).Find(&events).Error; e != nil {
		return nil, e
	}
	var batches []db.CODRemittanceBatch
	if e = g.Where("account_id=? AND transferred_at>=? AND transferred_at<?", a, st, end).Order("transferred_at,created_at").Limit(10001).Find(&batches).Error; e != nil {
		return nil, e
	}
	var advances []db.CODAdvance
	if e = g.Where("account_id=? AND occurred_at>=? AND occurred_at<?", a, st, end).Order("occurred_at,created_at").Limit(10001).Find(&advances).Error; e != nil {
		return nil, e
	}
	if len(events) > 10000 || len(batches) > 10000 || len(advances) > 10000 {
		return nil, ErrMoneyEvidence
	}
	b := bytes.Buffer{}
	// UTF-8 BOM helps spreadsheet software display Lao correctly.
	b.WriteString("\uFEFF")
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"date_ict", "source", "type", "reference", "order_id", "currency", "amount_minor", "gross_minor", "deductions_minor", "note", "category", "method", "packdee_movement_minor", "bank_inclusive_movement_minor", "bank_reference", "external_cod_reference_minor", "cod_allocation_difference_minor"})
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	for _, r := range events {
		order := ""
		if r.OrderID != nil {
			order = *r.OrderID
		}
		signed := ""
		switch r.Kind {
		case "receipt":
			signed = n(r.AmountMinor)
		case "expense", "refund":
			signed = n(-r.AmountMinor)
		}
		_ = w.Write([]string{r.OccurredAt.In(zone).Format(time.DateOnly), "owner_cash_ledger", safeCSV(r.Kind), safeCSV(r.Reference), safeCSV(order), safeCSV(r.Currency), n(r.AmountMinor), "", "", safeCSV(r.Note), safeCSV(r.Category), safeCSV(r.Method), signed, signed, "", "", ""})
	}
	for _, r := range advances {
		signed := n(-r.GrossLAK)
		_ = w.Write([]string{r.OccurredAt.In(zone).Format(time.DateOnly), safeCSV(r.Provider), "merchant_advance_out", safeCSV(r.Reference), safeCSV(r.OrderID), "LAK", signed, "", "", safeCSV(r.EvidenceNote), "", "", signed, signed, "", "", ""})
	}
	for _, r := range batches {
		day, provider, ref, bankRef := r.TransferredAt.In(zone).Format(time.DateOnly), safeCSV(r.Provider), safeCSV(r.Reference), safeCSV(r.BankReference)
		_ = w.Write([]string{day, provider, "cod_remittance_net", ref, "", "LAK", n(r.NetLAK), n(r.GrossLAK), n(r.FreightLAK + r.FeeLAK), "", "", "", n(r.NetLAK), "", bankRef, "", ""})
		if r.AdvanceGrossLAK > 0 || r.AdvanceNetLAK != 0 {
			_ = w.Write([]string{day, provider, "merchant_advance_recovery_net", ref, "", "LAK", n(r.AdvanceNetLAK), n(r.AdvanceGrossLAK), n(r.AdvanceDeductionsLAK), "", "", "", n(r.AdvanceNetLAK), "", bankRef, "", ""})
		}
		if r.ExternalNetLAK != 0 {
			_ = w.Write([]string{day, provider, "external_cod_reference_only", ref, "", "LAK", "", "", "", "Outside Packdee sales; included in recorded bank COD", "", "", "", "", bankRef, n(r.ExternalNetLAK), ""})
		}
		bank := r.BankNetLAK
		if bank <= 0 {
			bank = r.NetLAK
		} // same legacy fallback as CashOverview
		_ = w.Write([]string{day, provider, "cod_bank_inclusive_total", ref, "", "LAK", "", "", "", "Recorded bank movement; do not add to Packdee movement", "", "", "", n(bank), bankRef, "", n(bank - r.NetLAK - r.AdvanceNetLAK - r.ExternalNetLAK)})
	}
	w.Flush()
	if w.Error() != nil {
		return nil, w.Error()
	}
	return b.Bytes(), nil
}
