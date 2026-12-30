package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type InboxParcel struct {
	carrier.MerchantParcel
	LinkedOrderID string `json:"linkedOrderId,omitempty"`
}
type CarrierInboxResult struct {
	Rows      []InboxParcel `json:"rows"`
	FetchedAt *time.Time    `json:"fetchedAt,omitempty"`
	From      string        `json:"from"`
	Through   string        `json:"through"`
}

// Warehouse and financial records are not inferred from carrier-only bills.
func (u *Anousith) Inbox(ctx context.Context, a string, from, through time.Time, refresh bool) (CarrierInboxResult, error) {
	result := CarrierInboxResult{Rows: []InboxParcel{}, From: from.Format(time.DateOnly), Through: through.Format(time.DateOnly)}
	g := u.db.WithContext(ctx)
	session, token, e := u.session(g, a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		e = carrier.Unauthorized
	}
	if e != nil {
		return result, e
	}
	if through.Before(from) || through.After(from.AddDate(0, 0, 30)) {
		return result, carrier.Unavailable
	}
	var saved db.AnousithInbox
	e = g.Where("account_id=? AND revision=?", a, session.Revision).Take(&saved).Error
	if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
		return result, &carrier.InboxFailure{Stage: "cache_read", Cause: e}
	}
	matches := saved.From == result.From && saved.Through == result.Through
	if refresh && (!matches || time.Since(saved.FetchedAt) >= 5*time.Minute) {
		val, err, _ := u.requests.Do("inbox:"+a+":"+session.Revision, func() (any, error) {
			// Re-read under the singleflight and refuse overlapping window fetches.
			var prior db.AnousithInbox
			if err := g.Where("account_id=? AND revision=?", a, session.Revision).Take(&prior).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, &carrier.InboxFailure{Stage: "cache_read", Cause: err}
			}
			if !prior.FetchedAt.IsZero() && time.Since(prior.FetchedAt) < 30*time.Second {
				return prior, nil
			}
			if err := checkCooldown(g, a); err != nil {
				return nil, err
			}
			rows, err := u.api.MerchantParcels(ctx, session.Merchant, token, from, through)
			if errors.Is(err, carrier.Unauthorized) {
				g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, session.Revision).Update("ciphertext", nil)
			}
			if saveErr := saveCooldown(g, a, err); saveErr != nil {
				return nil, saveErr
			}
			if err != nil {
				return nil, err
			}
			data, err := json.Marshal(rows)
			if err != nil {
				return nil, &carrier.InboxFailure{Stage: "cache_encode", Cause: err}
			}
			next := db.AnousithInbox{AccountID: a, Revision: session.Revision, From: result.From, Through: result.Through, Data: data, FetchedAt: time.Now()}
			err = g.Transaction(func(tx *gorm.DB) error {
				var current db.AnousithConnection
				if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, session.Revision, session.Merchant).Take(&current).Error; err != nil {
					return carrier.Unauthorized
				}
				return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&next).Error
			})
			if err != nil {
				return nil, &carrier.InboxFailure{Stage: "cache_write", Cause: err}
			}
			return next, nil
		})
		if err != nil {
			return result, err
		}
		saved = val.(db.AnousithInbox)
	}
	// Concurrent different-window refreshes never masquerade as requested dates.
	if saved.From != result.From || saved.Through != result.Through {
		return result, nil
	}
	if len(saved.Data) == 0 {
		return result, nil
	}
	var rows []carrier.MerchantParcel
	if e = json.Unmarshal(saved.Data, &rows); e != nil {
		return result, &carrier.InboxFailure{Stage: "cache_decode", Cause: e}
	}
	// A current, verified registry association is the only accepted order match.
	var links []db.AnousithShipment
	if e = g.Where("account_id=? AND merchant=?", a, session.Merchant).Find(&links).Error; e != nil {
		return result, &carrier.InboxFailure{Stage: "link_lookup", Cause: e}
	}
	byTracking := map[string]string{}
	for _, link := range links {
		byTracking[link.Tracking] = link.OrderID
	}
	// Verify session again before serving private carrier data.
	var current db.AnousithConnection
	if e = g.Where("account_id=? AND revision=? AND ciphertext IS NOT NULL", a, session.Revision).Take(&current).Error; e != nil {
		return result, carrier.Unauthorized
	}
	result.FetchedAt = &saved.FetchedAt
	for _, row := range rows {
		if row.Customer.ID.String() != session.Merchant {
			return CarrierInboxResult{}, carrier.Unauthorized
		}
		// Do not expose provider merchant identity in UI.
		row.Customer.ID = ""
		result.Rows = append(result.Rows, InboxParcel{MerchantParcel: row, LinkedOrderID: byTracking[row.TrackingID]})
	}
	return result, nil
}
