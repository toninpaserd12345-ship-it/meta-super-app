package usecase

import (
	"context"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func claimRedispatchTracking(g *gorm.DB, now time.Time, a, merchant string, limit int) ([]db.CarrierRedispatch, error) {
	rows := []db.CarrierRedispatch{}
	if limit <= 0 {
		return rows, nil
	}
	e := g.Transaction(func(tx *gorm.DB) error {
		due := func(q *gorm.DB) *gorm.DB {
			return q.Where("(next_check_at IS NULL OR next_check_at<=?) AND COALESCE(NULLIF(current_status,''),status) NOT IN ('COMPLETED','ORIGIN_BRANCH_RECEIVED_BACKWARD')", now).Where("EXISTS (SELECT 1 FROM anousith_connections c WHERE c.account_id=carrier_redispatches.account_id AND c.merchant=carrier_redispatches.merchant AND c.ciphertext IS NOT NULL)")
		}
		if a == "" {
			var first db.CarrierRedispatch
			if e := due(tx.Model(&db.CarrierRedispatch{})).Order("next_check_at NULLS FIRST, created_at").Limit(1).Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Find(&first).Error; e != nil || first.ID == "" {
				return e
			}
			a, merchant = first.AccountID, first.Merchant
		}
		var locked bool
		if e := tx.Raw("SELECT pg_try_advisory_xact_lock(hashtext(?))", "carrier-tracking:"+a).Scan(&locked).Error; e != nil || !locked {
			return e
		}
		if e := due(tx.Model(&db.CarrierRedispatch{})).Where("account_id=? AND merchant=?", a, merchant).Order("next_check_at NULLS FIRST, created_at").Limit(limit).Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Find(&rows).Error; e != nil {
			return e
		}
		for _, r := range rows {
			if e := tx.Model(&db.CarrierRedispatch{}).Where("account_id=? AND id=?", a, r.ID).UpdateColumn("next_check_at", now.Add(20*time.Minute)).Error; e != nil {
				return e
			}
		}
		return nil
	})
	return rows, e
}

func (u *Anousith) applyRedispatchTracking(ctx context.Context, session db.AnousithConnection, child db.CarrierRedispatch, ev carrier.TrackingEvidence, now time.Time) error {
	if ev.Status == "" {
		return nil
	}
	return u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current db.AnousithConnection
		if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", child.AccountID, session.Revision, child.Merchant).Take(&current).Error; e != nil {
			return nil
		}
		var row db.CarrierRedispatch
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND merchant=? AND id=? AND tracking=?", child.AccountID, child.Merchant, child.ID, child.Tracking).Take(&row).Error; e != nil {
			return e
		}
		if row.LastCheckedAt != nil && !row.LastCheckedAt.Before(now) {
			return nil
		}
		previous := row.CurrentStatus
		if previous == "" {
			previous = row.Status
		}
		next := carrierFulfillmentEvidence(ev.Status, ev.Backward, ev.BackwardKnown, previous)
		if next == "" || (carrierFulfillment(previous) == "shipping" && next == "confirmed") {
			return nil
		}
		// Dynamic carrier status only. Never overwrite original association or post stock/sales.
		return tx.Model(&row).Updates(map[string]any{"current_status": ev.Status, "current_fulfillment": next, "last_checked_at": now}).Error
	})
}
