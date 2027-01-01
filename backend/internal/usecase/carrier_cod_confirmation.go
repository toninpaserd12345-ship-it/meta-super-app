package usecase

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var ErrCODConfirmationConflict = errors.New("COD statement changed or confirmation already attempted")

type CODConfirmInput struct {
	Reference      string   `json:"reference"`
	ItemCount      *int64   `json:"itemCount"`
	ReportedKIP    *int64   `json:"reportedKip"`
	ReportedTHB    *float64 `json:"reportedThb"`
	ReportedUSD    *float64 `json:"reportedUsd"`
	ReportedFee    *float64 `json:"reportedFee"`
	ReportedCODFee *float64 `json:"reportedCodFee"`
}
type CODConfirmResult struct {
	State string             `json:"state"`
	Batch *carrier.CODBundle `json:"batch,omitempty"`
}

func codInputMatches(in CODConfirmInput, b carrier.CODBundle) bool {
	return in.Reference == b.Reference && in.ItemCount != nil && *in.ItemCount > 0 &&
		reflect.DeepEqual(in.ItemCount, b.ItemCount) &&
		reflect.DeepEqual(in.ReportedKIP, b.ReportedKIP) &&
		reflect.DeepEqual(in.ReportedTHB, b.ReportedTHB) &&
		reflect.DeepEqual(in.ReportedUSD, b.ReportedUSD) &&
		reflect.DeepEqual(in.ReportedFee, b.ReportedFee) &&
		reflect.DeepEqual(in.ReportedCODFee, b.ReportedCODFee)
}

// Explicit staff action only. No bank ledger, receipt, sales or stock changes.
func (u *Anousith) ConfirmCarrierCOD(ctx context.Context, a, actor, batchID string, from, through time.Time, expected CODConfirmInput) (CODConfirmResult, error) {
	var result CODConfirmResult
	if actor == "" || strings.TrimSpace(expected.Reference) == "" || len(expected.Reference) > 120 || through.Before(from) || through.After(from.AddDate(0, 0, 30)) {
		return result, ErrCODConfirmationConflict
	}
	g := u.db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	conn, token, err := u.session(g, a)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = carrier.Unauthorized
	}
	if err != nil {
		return result, err
	}
	read := func() (carrier.CODBundle, error) {
		if e := checkCooldown(g, a); e != nil {
			return carrier.CODBundle{}, e
		}
		p, e := u.api.CODBundles(ctx, token, conn.Merchant, "all", batchID, from, through, 0)
		if x := saveCooldown(g, a, e); x != nil {
			return carrier.CODBundle{}, x
		}
		if e != nil {
			return carrier.CODBundle{}, e
		}
		if p.Total != 1 || len(p.Rows) != 1 || p.Rows[0].ID != batchID {
			return carrier.CODBundle{}, carrier.Missing
		}
		var current db.AnousithConnection
		if e = g.Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, conn.Revision, conn.Merchant).Take(&current).Error; e != nil {
			return carrier.CODBundle{}, carrier.Unauthorized
		}
		return p.Rows[0], nil
	}
	bill, err := read()
	if err != nil {
		return result, err
	}
	if !codInputMatches(expected, bill) || bill.Confirmed == nil || bill.Transferred == nil {
		return result, ErrCODConfirmationConflict
	}
	if *bill.Confirmed == 1 {
		return CODConfirmResult{"confirmed", &bill}, nil
	}
	if *bill.Confirmed != 0 || *bill.Transferred != 0 {
		return result, ErrCODConfirmationConflict
	}
	if err = checkCooldown(g, a); err != nil {
		return result, err
	}
	ready, err := u.api.CODConfirmationReady(ctx, token, conn.Merchant, bill)
	if x := saveCooldown(g, a, err); x != nil {
		return result, x
	}
	if err != nil {
		return result, err
	}
	if !ready {
		return result, ErrCarrierCOD
	}
	key := g.Where("account_id=? AND merchant=? AND batch_id=?", a, conn.Merchant, batchID)
	// Persist the attempt before the external side effect. Never retry an ambiguous write.
	err = u.changeSession(ctx, a, func(tx *gorm.DB) error {
		current, _, e := u.session(tx, a)
		if e != nil || current.Revision != conn.Revision || current.Merchant != conn.Merchant {
			return carrier.Unauthorized
		}
		if e = checkCooldown(tx, a); e != nil {
			return e
		}
		row := db.CODCarrierConfirmation{AccountID: a, Merchant: conn.Merchant, BatchID: batchID, Reference: bill.Reference, ActorID: actor, State: "submitted"}
		return tx.Create(&row).Error
	})
	if err != nil {
		var existing db.CODCarrierConfirmation
		if key.Take(&existing).Error == nil {
			return CODConfirmResult{State: "unverified"}, nil
		}
		return result, err
	}
	// Serialize against a connection replacement. The durable marker survives rollback.
	err = u.changeSession(ctx, a, func(tx *gorm.DB) error {
		current, _, e := u.session(tx, a)
		if e != nil || current.Revision != conn.Revision || current.Merchant != conn.Merchant {
			return carrier.Unauthorized
		}
		if e = checkCooldown(tx, a); e != nil {
			return e
		}
		return u.api.ConfirmCODBundle(ctx, token, batchID)
	})
	if x := saveCooldown(g, a, err); x != nil {
		return CODConfirmResult{State: "unverified"}, nil
	}
	var limited *carrier.RateLimit
	if errors.As(err, &limited) || errors.Is(err, carrier.Unauthorized) {
		return CODConfirmResult{State: "unverified"}, nil
	}
	// Even a timeout might have accepted the mutation. Only an authoritative
	// read can report success; do not release the submission marker.
	if ctx.Err() != nil {
		return CODConfirmResult{State: "unverified"}, nil
	}
	actual, e := read()
	if e != nil || actual.Confirmed == nil || *actual.Confirmed != 1 || actual.Reference != bill.Reference {
		return CODConfirmResult{State: "unverified"}, nil
	}
	if e = key.Model(&db.CODCarrierConfirmation{}).Update("state", "confirmed").Error; e != nil {
		return CODConfirmResult{State: "unverified"}, nil
	}
	return CODConfirmResult{"confirmed", &actual}, nil
}
