package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type CarrierFinanceReport struct {
	Report          carrier.FinanceReport      `json:"report"`
	COD             *CarrierCODSummary         `json:"cod,omitempty"`
	CODUnavailable  bool                       `json:"codUnavailable,omitempty"`
	NonCODFees      *NonCODFeeReference        `json:"nonCodFees,omitempty"`
	DestinationFees *DestinationFeeEvidence    `json:"destinationFees,omitempty"`
	ReturnedParcels *CarrierReturnFeeReference `json:"returnedParcels,omitempty"`
	From            string                     `json:"from"`
	Through         string                     `json:"through"`
	CheckedAt       time.Time                  `json:"checkedAt"`
}

// Optional detail must not consume the entire handler deadline after the
// primary carrier summary already succeeded. Reserve time for session validation.
func financeOptionalContext(ctx context.Context, maxTime, reserve time.Duration) (context.Context, context.CancelFunc) {
	if deadline, ok := ctx.Deadline(); ok {
		maxTime = min(maxTime, time.Until(deadline)-reserve)
	}
	return context.WithTimeout(ctx, maxTime)
}

func (u *Anousith) FinanceReport(ctx context.Context, a string, from, through time.Time, summaryOnly ...bool) (CarrierFinanceReport, error) {
	g := u.db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	c, token, e := u.session(g, a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		e = carrier.Unauthorized
	}
	if e != nil {
		return CarrierFinanceReport{}, e
	}
	if through.Before(from) || through.After(from.AddDate(0, 0, 30)) {
		return CarrierFinanceReport{}, carrier.Unavailable
	}
	summary := len(summaryOnly) > 0 && summaryOnly[0]
	key := fmt.Sprintf("carrier-finance:%s:%s:%s:%s:%t", a, c.Revision, from.Format(time.DateOnly), through.Format(time.DateOnly), summary)
	v, e, _ := u.requests.Do(key, func() (any, error) {
		if e := checkCooldown(g, a); e != nil {
			return nil, e
		}
		report, e := u.api.FinanceReport(ctx, token, c.Merchant, from, through)
		if errors.Is(e, carrier.Unauthorized) {
			g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, c.Revision).Update("ciphertext", nil)
		}
		if se := saveCooldown(g, a, e); se != nil {
			return nil, se
		}
		if e != nil {
			return nil, e
		}
		if summary {
			// Forecast uses only current provider totals, not optional payer and settlement scans.
			var current db.AnousithConnection
			if e := g.Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, c.Revision, c.Merchant).Take(&current).Error; e != nil {
				return nil, carrier.Unauthorized
			}
			return CarrierFinanceReport{Report: report, From: from.Format(time.DateOnly), Through: through.Format(time.DateOnly), CheckedAt: time.Now()}, nil
		}
		codCtx, cancelCOD := financeOptionalContext(ctx, 6*time.Second, 3*time.Second)
		var cod *CarrierCODSummary
		codErr := codCtx.Err()
		if codErr == nil {
			cod, codErr = u.financeCODSummary(codCtx, g, a, token, c.Merchant, from, through)
		}
		cancelCOD()
		if errors.Is(codErr, carrier.Unauthorized) {
			g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, c.Revision).Update("ciphertext", nil)
		}
		// Cached verified carrier bills are reference evidence, not an additional expense.
		var returns *CarrierReturnFeeReference
		var destinationFees *DestinationFeeEvidence
		var nonCODFees *NonCODFeeReference
		registerCtx, cancelRegister := financeOptionalContext(ctx, 2*time.Second, time.Second)
		if register, err := u.CarrierRegister(registerCtx, a); err == nil {
			v := summarizeCarrierReturnFees(register, from, through)
			returns = &v
			fees := summarizeDestinationFees(register, from, through)
			destinationFees = &fees
			nonCOD := summarizeNonCODFees(register, from, through)
			nonCODFees = &nonCOD
		}
		cancelRegister()
		var current db.AnousithConnection
		if e := g.Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, c.Revision, c.Merchant).Take(&current).Error; e != nil {
			return nil, carrier.Unauthorized
		}
		return CarrierFinanceReport{Report: report, COD: cod, CODUnavailable: codErr != nil, ReturnedParcels: returns, DestinationFees: destinationFees, NonCODFees: nonCODFees, From: from.Format(time.DateOnly), Through: through.Format(time.DateOnly), CheckedAt: time.Now()}, nil
	})
	if e != nil {
		return CarrierFinanceReport{}, e
	}
	return v.(CarrierFinanceReport), nil
}
