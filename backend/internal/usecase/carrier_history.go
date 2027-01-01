package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

var numericHistoryTracking = regexp.MustCompile(`^[0-9]{8,30}$`)

type historyRef struct {
	ID       string `json:"id"`
	Tracking string `json:"tracking"`
	Status   string `json:"status"`
}
type HistoryMatch struct {
	historyRef
	Match       string `json:"match"`
	OrderNumber string `json:"orderNumber,omitempty"`
}
type HistoryResult struct {
	ScanID        string         `json:"scanId"`
	State         string         `json:"state"`
	Offset        int            `json:"offset"`
	Total         int            `json:"total"`
	Linked        int            `json:"linked"`
	Candidate     int            `json:"candidate"`
	Unlinked      int            `json:"unlinked"`
	Unverified    int            `json:"unverified"`
	Rows          []HistoryMatch `json:"rows"`
	Filtered      int            `json:"filtered"`
	LocalMissing  int            `json:"localMissing"`
	LocalAwaiting int            `json:"localAwaiting"`
}

func (u *Anousith) readHistory(g *gorm.DB, a, revision string) (db.AnousithHistory, error) {
	var h db.AnousithHistory
	q := g.Where("account_id=? AND revision=?", a, revision).Find(&h)
	return h, q.Error
}
func historyRefs(h db.AnousithHistory) ([]historyRef, error) {
	refs := []historyRef{}
	if len(h.Manifest) > 0 {
		if e := json.Unmarshal(h.Manifest, &refs); e != nil {
			return nil, e
		}
	}
	if len(refs) != h.Offset {
		return nil, carrier.Unavailable
	}
	return refs, nil
}
func (u *Anousith) History(ctx context.Context, a, search, filter string, page int) (HistoryResult, error) {
	g := u.db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	c, _, e := u.session(g, a)
	if e != nil {
		return HistoryResult{}, e
	}
	h, e := u.readHistory(g, a, c.Revision)
	if e != nil {
		return HistoryResult{}, e
	}
	out := HistoryResult{ScanID: h.ScanID, State: h.State, Offset: h.Offset, Total: h.Total, Rows: []HistoryMatch{}}
	if h.ScanID == "" {
		out.State = "idle"
		return out, nil
	}
	refs, e := historyRefs(h)
	if e != nil {
		return out, e
	}
	var links []db.AnousithShipment
	if e = g.Where("account_id=? AND merchant=?", a, c.Merchant).Find(&links).Error; e != nil {
		return out, e
	}
	var orders []inboxOrderRef
	if e = g.Model(&db.OrderModel{}).Select("id", "order_number", "origin", "delivery_courier", "delivery_tracking", "carrier_parcel_id", "carrier_merchant", "carrier_submitted_at").Where("account_id=? AND delivery_courier=?", a, "Anousith Express").Scan(&orders).Error; e != nil {
		return out, e
	}
	linked := map[string]string{}
	for _, r := range links {
		linked[r.Tracking] = r.OrderID
	}
	byTracking := map[string][]inboxOrderRef{}
	for _, r := range orders {
		byTracking[r.DeliveryTracking] = append(byTracking[r.DeliveryTracking], r)
	}
	if h.State == "complete" {
		present := map[string]bool{}
		for _, r := range refs {
			if numericHistoryTracking.MatchString(r.Tracking) {
				present[r.Tracking] = true
			}
		}
		for _, r := range orders {
			if !numericHistoryTracking.MatchString(r.DeliveryTracking) {
				out.LocalAwaiting++
			} else if !present[r.DeliveryTracking] {
				out.LocalMissing++
			}
		}
	}
	start := max(0, page-1) * 100
	for _, r := range refs {
		row := HistoryMatch{historyRef: r, Match: "unlinked"}
		found := byTracking[r.Tracking]
		switch {
		case !numericHistoryTracking.MatchString(r.Tracking):
			row.Match = "unverified"
			out.Unverified++
		case len(found) == 1 && linked[r.Tracking] == found[0].ID && found[0].CarrierMerchant == c.Merchant && found[0].CarrierParcelID == r.ID:
			row.Match = "linked"
			row.OrderNumber = found[0].OrderNumber
			out.Linked++
		case len(found) > 0:
			row.Match = "candidate"
			out.Candidate++
			if len(found) == 1 {
				row.OrderNumber = found[0].OrderNumber
			}
		default:
			out.Unlinked++
		}
		if (search == "" || r.Tracking == search || row.OrderNumber == search) && (filter == "" || filter == "all" || row.Match == filter) {
			if out.Filtered >= start && len(out.Rows) < 100 {
				out.Rows = append(out.Rows, row)
			}
			out.Filtered++
		}
	}
	// Do not serve a prior merchant after reconnect or disconnect.
	var current db.AnousithConnection
	if e = g.Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, c.Revision, c.Merchant).Take(&current).Error; e != nil {
		return HistoryResult{}, carrier.Unauthorized
	}
	return out, nil
}

type HistoryStep struct {
	ScanID  string `json:"scanId"`
	Offset  int    `json:"offset"`
	Restart bool   `json:"restart"`
}

func (u *Anousith) HistoryStep(ctx context.Context, a string, in HistoryStep) (HistoryResult, error) {
	g := u.db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	c, token, e := u.session(g, a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		e = carrier.Unauthorized
	}
	if e != nil {
		return HistoryResult{}, e
	}
	_, e, _ = u.requests.Do("history:"+a+":"+c.Revision, func() (any, error) {
		h, e := u.readHistory(g, a, c.Revision)
		if e != nil {
			return nil, e
		}
		if h.ScanID == "" || (in.Restart && h.ScanID == in.ScanID && (h.State == "complete" || h.State == "changed")) {
			h = db.AnousithHistory{AccountID: a, Revision: c.Revision, ScanID: uuid.NewString(), State: "running", Total: -1, Manifest: []byte("[]"), StartedAt: time.Now()}
			if e = g.Transaction(func(tx *gorm.DB) error {
				var current db.AnousithConnection
				if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, c.Revision, c.Merchant).Take(&current).Error; e != nil {
					return carrier.Unauthorized
				}
				return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&h).Error
			}); e != nil {
				return nil, e
			}
		} else if h.ScanID != in.ScanID || h.Offset != in.Offset || h.State != "running" {
			return nil, nil
		}
		if e = checkCooldown(g, a); e != nil {
			return nil, e
		}
		// One provider page per action; the client stops on a limit/error and resumes from the durable offset.
		rows, total, e := u.api.MerchantHistoryPage(ctx, c.Merchant, token, h.Offset)
		if errors.Is(e, carrier.Unauthorized) {
			g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, c.Revision).Update("ciphertext", nil)
		}
		if se := saveCooldown(g, a, e); se != nil {
			return nil, se
		}
		if e != nil {
			return nil, &carrier.InboxFailure{Stage: "accepted", Cause: e}
		}
		refs, e := historyRefs(h)
		if e != nil {
			return nil, e
		}
		ids, tracking := map[string]bool{}, map[string]bool{}
		for _, r := range refs {
			ids[r.ID] = true
			if r.Tracking != "" {
				tracking[r.Tracking] = true
			}
		}
		changed := h.Total >= 0 && h.Total != total
		for _, r := range rows {
			if ids[r.ID.String()] || r.TrackingID != "" && tracking[r.TrackingID] {
				changed = true
			}
			ids[r.ID.String()] = true
			if r.TrackingID != "" {
				tracking[r.TrackingID] = true
			}
		}
		if total > 20000 {
			changed = true
		} // bounded memory, never claim completion
		if changed {
			return nil, g.Model(&db.AnousithHistory{}).Where("account_id=? AND revision=? AND scan_id=? AND scan_offset=?", a, c.Revision, h.ScanID, h.Offset).Update("state", "changed").Error
		}
		next := h
		for _, r := range rows {
			refs = append(refs, historyRef{r.ID.String(), r.TrackingID, r.ItemStatus})
		}
		next.Total = total
		next.Offset = len(refs)
		next.Manifest, e = json.Marshal(refs)
		if e != nil {
			return nil, e
		}
		if next.Offset == total {
			next.State = "complete"
		}
		e = g.Transaction(func(tx *gorm.DB) error {
			var current db.AnousithConnection
			if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, c.Revision, c.Merchant).Take(&current).Error; e != nil {
				return carrier.Unauthorized
			}
			q := tx.Model(&db.AnousithHistory{}).Where("account_id=? AND revision=? AND scan_id=? AND scan_offset=?", a, c.Revision, h.ScanID, h.Offset).Updates(map[string]any{"scan_offset": next.Offset, "total": next.Total, "state": next.State, "manifest": next.Manifest, "updated_at": time.Now()})
			if q.Error != nil {
				return q.Error
			}
			if q.RowsAffected != 1 {
				return ErrShipmentConflict
			}
			for _, r := range rows {
				if !numericHistoryTracking.MatchString(r.TrackingID) {
					continue
				}
				raw, e := json.Marshal(r)
				if e != nil {
					return e
				}
				p := db.CarrierParcelSnapshot{AccountID: a, Provider: "Anousith Express", Merchant: c.Merchant, ParcelID: r.ID.String(), Tracking: r.TrackingID, ReceiverPhone: r.ReceiverPhone, Data: raw, Revision: c.Revision, LastSeenAt: time.Now()}
				update := clause.OnConflict{Columns: []clause.Column{{Name: "account_id"}, {Name: "provider"}, {Name: "merchant"}, {Name: "parcel_id"}}, DoUpdates: clause.AssignmentColumns([]string{"receiver_phone", "data", "revision", "last_seen_at"}), Where: clause.Where{Exprs: []clause.Expression{gorm.Expr("carrier_parcel_snapshots.tracking = excluded.tracking")}}}
				saved := tx.Clauses(update).Create(&p)
				if saved.Error != nil {
					return saved.Error
				}
				if saved.RowsAffected != 1 {
					return ErrShipmentConflict
				}
			}
			return nil
		})
		if e != nil {
			return nil, &carrier.InboxFailure{Stage: "cache_write", Cause: e}
		}
		return nil, nil
	})
	if e != nil {
		return HistoryResult{}, e
	}
	h, e := u.readHistory(g, a, c.Revision)
	if e != nil {
		return HistoryResult{}, e
	}
	return HistoryResult{ScanID: h.ScanID, State: h.State, Offset: h.Offset, Total: h.Total}, nil
}
