package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CODAdvanceInput struct {
	OrderID      string `json:"orderId"`
	Reference    string `json:"reference"`
	Date         string `json:"date"`
	GrossLAK     int64  `json:"grossLak"`
	EvidenceNote string `json:"evidenceNote"`
	Confirmed    bool   `json:"confirmed"`
}

func merchantAdvanceEvidence(o db.OrderModel, link db.AnousithShipment) bool {
	if carrierRedispatchEvidence(o, link) {
		return true
	}
	return o.CarrierSubmittedAt != nil && o.Origin != "carrier_import" && o.ExternalImportedAt == nil && o.DeliveryCourier == "Anousith Express" && o.CarrierSyncState == "synced" && o.CarrierParcelID != "" && numericHistoryTracking.MatchString(o.DeliveryTracking) && link.AccountID == o.AccountID && link.OrderID == o.ID && link.Tracking == o.DeliveryTracking && link.Merchant == o.CarrierMerchant && link.CarrierStatus == "COMPLETED" && o.CarrierTrackingStatus == "COMPLETED"
}
func (u *Orders) RecordCODAdvance(ctx context.Context, a, actor string, in CODAdvanceInput) (db.CODAdvance, error) {
	var out db.CODAdvance
	in.Reference = strings.TrimSpace(in.Reference)
	in.EvidenceNote = strings.TrimSpace(in.EvidenceNote)
	if _, err := uuid.Parse(in.OrderID); err != nil || a == "" || actor == "" || !in.Confirmed || in.Reference == "" || len(in.Reference) > 120 || in.EvidenceNote == "" || len(in.EvidenceNote) > 500 || in.GrossLAK <= 0 || in.GrossLAK > 1e11 {
		return out, ErrRemittance
	}
	at, err := time.ParseInLocation(time.DateOnly, in.Date, ownerZone)
	if err != nil || at.After(time.Now().In(ownerZone)) {
		return out, ErrRemittance
	}
	raw, _ := json.Marshal(in)
	hash := sha256.Sum256(raw)
	fp := hex.EncodeToString(hash[:])
	err = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Lock order matches cash close and other finance postings.
		for _, key := range []string{"money-event:" + a, "cod-remittance:" + a} {
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", key).Error; e != nil {
				return e
			}
		}
		var prior db.CODAdvance
		e := tx.Where("account_id=? AND reference=?", a, in.Reference).Take(&prior).Error
		if e == nil {
			if prior.Fingerprint != fp {
				return ErrRemittanceConflict
			}
			out = prior
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		if e = openCashDate(tx, a, in.Date); e != nil {
			return e
		}
		count := int64(0)
		if e = tx.Model(&db.MoneyEvent{}).Where("account_id=? AND reference=?", a, in.Reference).Count(&count).Error; e != nil {
			return e
		}
		if count > 0 {
			return ErrRemittanceConflict
		}
		if e = tx.Model(&db.CODRemittanceBatch{}).Where("account_id=? AND bank_reference=?", a, in.Reference).Count(&count).Error; e != nil {
			return e
		}
		if count > 0 {
			return ErrRemittanceConflict
		}
		var o db.OrderModel
		if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, in.OrderID).Take(&o).Error; e != nil {
			return ErrRemittanceConflict
		}
		var link db.AnousithShipment
		if e = tx.Where("account_id=? AND order_id=?", a, o.ID).Take(&link).Error; e != nil || !merchantAdvanceEvidence(o, link) || !o.IsCOD || o.Currency != "LAK" || o.PaymentStatus == "refunded" || o.CODRecordedGrossLAK > 0 || float64(in.GrossLAK) > o.CODAmount {
			return ErrRemittanceConflict
		}
		var previous int64
		if e = tx.Model(&db.CODAdvance{}).Where("account_id=? AND order_id=?", a, o.ID).Select("COALESCE(SUM(gross_lak),0)").Scan(&previous).Error; e != nil {
			return e
		}
		if float64(previous+in.GrossLAK) > o.CODAmount {
			return ErrRemittanceConflict
		}
		out = db.CODAdvance{ID: uuid.NewString(), AccountID: a, Reference: in.Reference, OrderID: o.ID, Provider: o.DeliveryCourier, Merchant: link.Merchant, Tracking: link.Tracking, GrossLAK: in.GrossLAK, OccurredAt: at, EvidenceNote: in.EvidenceNote, CreatorID: actor, Fingerprint: fp}
		if e = tx.Create(&out).Error; e != nil {
			return e
		}
		// Separate funding evidence; never convert carrier completion into a customer receipt.
		return tx.Model(&o).Update("cod_merchant_advance_lak", previous+in.GrossLAK).Error
	})
	return out, err
}
func (u *Orders) ListCODAdvances(ctx context.Context, a string) ([]db.CODAdvance, error) {
	rows := []db.CODAdvance{}
	err := u.db.WithContext(ctx).Where("account_id=?", a).Order("created_at DESC").Limit(100).Find(&rows).Error
	return rows, err
}

type CODAdvanceSummary struct {
	AdvancePaidLAK       int64 `json:"advancePaidLak"`
	AdvanceNetLAK        int64 `json:"advanceNetLak"`
	AdvanceDeductionsLAK int64 `json:"advanceDeductionsLak"`
	ExternalNetLAK       int64 `json:"externalNetLak"`
	BankNetLAK           int64 `json:"bankNetLak"`
}

func codAdvanceSummary(g *gorm.DB, a string, start, end time.Time) (CODAdvanceSummary, error) {
	var t CODAdvanceSummary
	if e := g.Model(&db.CODAdvance{}).Where("account_id=? AND occurred_at>=? AND occurred_at<?", a, start, end).Select("COALESCE(SUM(gross_lak),0)").Scan(&t.AdvancePaidLAK).Error; e != nil {
		return t, e
	}
	var r CODAdvanceSummary
	if e := g.Model(&db.CODRemittanceBatch{}).Where("account_id=? AND transferred_at>=? AND transferred_at<?", a, start, end).Select("COALESCE(SUM(advance_net_lak),0) AS advance_net_lak, COALESCE(SUM(advance_deductions_lak),0) AS advance_deductions_lak, COALESCE(SUM(external_net_lak),0) AS external_net_lak, COALESCE(SUM(CASE WHEN bank_net_lak>0 THEN bank_net_lak ELSE net_lak END),0) AS bank_net_lak").Scan(&r).Error; e != nil {
		return t, e
	}
	r.AdvancePaidLAK = t.AdvancePaidLAK
	return r, nil
}
