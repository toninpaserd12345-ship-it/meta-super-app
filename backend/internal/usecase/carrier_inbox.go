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
	LinkedOrderID     string                     `json:"linkedOrderId,omitempty"`
	LinkedOrderNumber string                     `json:"linkedOrderNumber,omitempty"`
	BillSource        string                     `json:"billSource"`
	ParentTracking    string                     `json:"parentTracking,omitempty"`
	AssociationKind   string                     `json:"associationKind,omitempty"`
	Allocations       []db.CarrierRedispatchItem `json:"allocations,omitempty"`
}

// A linked order alone is not proof that Packdee created the carrier bill.
// Keep the booking provenance separate from the sales order source.
type inboxOrderRef struct {
	ID, OrderNumber, Origin, DeliveryCourier, DeliveryTracking, CarrierParcelID, CarrierMerchant string
	CarrierSubmittedAt                                                                           *time.Time
}

func carrierBillSource(row carrier.MerchantParcel, order *inboxOrderRef, merchant, link string) string {
	if link == "" {
		return "carrier_unlinked"
	}
	if order == nil {
		return "linked_unknown"
	}
	if order.DeliveryCourier == "Anousith Express" && order.DeliveryTracking == row.TrackingID && order.CarrierParcelID == row.ID.String() && order.CarrierMerchant == merchant {
		if order.CarrierSubmittedAt != nil {
			return "packdee_booked"
		}
		if order.Origin == "carrier_import" {
			return "carrier_imported"
		}
	}
	return "linked_unknown"
}

type partialInboxResult struct {
	Rows                   []carrier.MerchantParcel
	From, Through, Warning string
	FetchedAt              time.Time
}
type CarrierInboxResult struct {
	Partial     bool          `json:"partial,omitempty"`
	WarningCode string        `json:"warningCode,omitempty"`
	Rows        []InboxParcel `json:"rows"`
	FetchedAt   *time.Time    `json:"fetchedAt,omitempty"`
	From        string        `json:"from"`
	Through     string        `json:"through"`
}

// Warehouse and financial records are not inferred from carrier-only bills.
func (u *Anousith) recentPartial(key, from, through string) (partialInboxResult, bool) {
	u.partialMu.Lock()
	defer u.partialMu.Unlock()
	p, ok := u.partialCache[key]
	if !ok {
		return p, false
	}
	age := time.Since(p.FetchedAt)
	if p.From == from && p.Through == through && age < 5*time.Minute {
		return p, true
	}
	if age < 30*time.Second {
		return p, true
	}
	return p, false
}
func (u *Anousith) savePartial(key string, p partialInboxResult) {
	u.partialMu.Lock()
	defer u.partialMu.Unlock()
	if u.partialCache == nil {
		u.partialCache = map[string]partialInboxResult{}
	}
	for k, v := range u.partialCache {
		if time.Since(v.FetchedAt) >= 5*time.Minute {
			delete(u.partialCache, k)
		}
	}
	if len(u.partialCache) >= 1000 {
		for k := range u.partialCache {
			delete(u.partialCache, k)
			break
		}
	}
	u.partialCache[key] = p
}
func (u *Anousith) Inbox(ctx context.Context, a string, from, through time.Time, refresh bool) (CarrierInboxResult, error) {
	result := CarrierInboxResult{Rows: []InboxParcel{}, From: from.Format(time.DateOnly), Through: through.Format(time.DateOnly)}
	g := u.db.WithContext(ctx)
	session, token, e := u.session(g, a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		e = carrier.Unauthorized
	}
	if e != nil {
		if errors.Is(e, carrier.Unauthorized) {
			return result, e
		}
		return result, &carrier.InboxFailure{Stage: "session", Cause: e}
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
	var partial *partialInboxResult
	partialKey := a + ":" + session.Revision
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
			if p, ok := u.recentPartial(partialKey, result.From, result.Through); ok {
				return p, nil
			}
			if err := checkCooldown(g, a); err != nil {
				var limit *carrier.RateLimit
				if errors.As(err, &limit) {
					return nil, err
				}
				return nil, &carrier.InboxFailure{Stage: "cooldown_read", Cause: err}
			}
			rows, err := u.api.MerchantParcels(ctx, session.Merchant, token, from, through, true)
			if errors.Is(err, carrier.Unauthorized) {
				g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, session.Revision).Update("ciphertext", nil)
			}
			if saveErr := saveCooldown(g, a, err); saveErr != nil {
				return nil, &carrier.InboxFailure{Stage: "cooldown_write", Cause: saveErr}
			}
			if err != nil {
				var f *carrier.InboxFailure
				var rate *carrier.RateLimit
				if errors.As(err, &f) && (f.Stage == "accepted" || f.Stage == "accepted_details") && !errors.As(err, &rate) && !errors.Is(err, carrier.Unauthorized) {
					p := partialInboxResult{Rows: rows, From: result.From, Through: result.Through, Warning: f.Code(), FetchedAt: time.Now()}
					u.savePartial(partialKey, p)
					return p, nil
				}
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
				if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&next).Error; err != nil {
					return err
				}
				for _, row := range rows {
					// Requested lookup exposes IDs only. Do not persist a durable,
					// independently merchant-verified parcel or allow adoption.
					if row.RequestedOnly || row.StatusOnly {
						continue
					}
					raw, err := json.Marshal(row)
					if err != nil {
						return err
					}
					parcel := db.CarrierParcelSnapshot{AccountID: a, Provider: "Anousith Express", Merchant: session.Merchant, ParcelID: row.ID.String(), Tracking: row.TrackingID, ReceiverPhone: row.ReceiverPhone, Data: raw, Revision: session.Revision, LastSeenAt: next.FetchedAt}
					update := clause.OnConflict{Columns: []clause.Column{{Name: "account_id"}, {Name: "provider"}, {Name: "merchant"}, {Name: "parcel_id"}}, DoUpdates: clause.AssignmentColumns([]string{"receiver_phone", "data", "revision", "last_seen_at"}), Where: clause.Where{Exprs: []clause.Expression{gorm.Expr("carrier_parcel_snapshots.tracking = excluded.tracking")}}}
					saved := tx.Clauses(update).Create(&parcel)
					if saved.Error != nil {
						return saved.Error
					}
					if saved.RowsAffected != 1 {
						return ErrShipmentConflict
					}
				}
				return nil
			})
			if err != nil {
				return nil, &carrier.InboxFailure{Stage: "cache_write", Cause: err}
			}
			return next, nil
		})
		if err != nil {
			return result, err
		}
		switch value := val.(type) {
		case db.AnousithInbox:
			saved = value
		case partialInboxResult:
			partial = &value
		default:
			return result, carrier.Unavailable
		}
	}
	// Concurrent different-window refreshes never masquerade as requested dates.
	if partial == nil && (saved.From != result.From || saved.Through != result.Through) {
		return result, nil
	}
	var rows []carrier.MerchantParcel
	if partial != nil {
		if partial.From != result.From || partial.Through != result.Through {
			return result, nil
		}
		rows = partial.Rows
		result.Partial = true
		result.WarningCode = partial.Warning
		result.FetchedAt = &partial.FetchedAt
	} else {
		if len(saved.Data) == 0 {
			return result, nil
		}
		if e = json.Unmarshal(saved.Data, &rows); e != nil {
			return result, &carrier.InboxFailure{Stage: "cache_decode", Cause: e}
		}
		result.FetchedAt = &saved.FetchedAt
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
	var children []db.CarrierRedispatch
	if e = g.Preload("Items", "account_id=?", a).Where("account_id=? AND merchant=?", a, session.Merchant).Find(&children).Error; e != nil {
		return result, &carrier.InboxFailure{Stage: "link_lookup", Cause: e}
	}
	childByTracking := map[string]db.CarrierRedispatch{}
	for _, child := range children {
		childByTracking[child.Tracking] = child
	}
	// Fetch only lightweight order references for bills in this result window.
	orderIDs := []string{}
	seenOrders := map[string]bool{}
	for _, row := range rows {
		id := byTracking[row.TrackingID]
		if id == "" {
			id = childByTracking[row.TrackingID].OrderID
		}
		if id != "" && !seenOrders[id] {
			seenOrders[id] = true
			orderIDs = append(orderIDs, id)
		}
	}
	orderRefs := map[string]*inboxOrderRef{}
	if len(orderIDs) > 0 {
		var refs []inboxOrderRef
		if e = g.Model(&db.OrderModel{}).Select("id", "order_number", "origin", "delivery_courier", "delivery_tracking", "carrier_parcel_id", "carrier_merchant", "carrier_submitted_at").Where("account_id=? AND id IN ?", a, orderIDs).Scan(&refs).Error; e != nil {
			return result, &carrier.InboxFailure{Stage: "link_lookup", Cause: e}
		}
		for i := range refs {
			orderRefs[refs[i].ID] = &refs[i]
		}
	}
	// Verify session again before serving private carrier data.
	var current db.AnousithConnection
	if e = g.Where("account_id=? AND revision=? AND ciphertext IS NOT NULL", a, session.Revision).Take(&current).Error; e != nil {
		return result, carrier.Unauthorized
	}
	for _, row := range rows {
		if !row.RequestedOnly && row.Customer.ID.String() != session.Merchant {
			return CarrierInboxResult{}, carrier.Unauthorized
		}
		// Do not expose provider merchant identity in UI.
		row.Customer.ID = ""
		link := ""
		if row.TrackingID != "" {
			link = byTracking[row.TrackingID]
		}
		ref := orderRefs[link]
		if ref == nil || ref.DeliveryCourier != "Anousith Express" || ref.CarrierMerchant != session.Merchant || ref.CarrierParcelID != row.ID.String() || ref.DeliveryTracking != row.TrackingID {
			ref = nil
			link = ""
		}
		orderNumber := ""
		if ref != nil {
			orderNumber = ref.OrderNumber
		}
		entry := InboxParcel{MerchantParcel: row, LinkedOrderID: link, LinkedOrderNumber: orderNumber, BillSource: carrierBillSource(row, ref, session.Merchant, link)}
		if child := childByTracking[row.TrackingID]; link == "" && child.ID != "" && child.ParcelID == row.ID.String() && !row.RequestedOnly {
			if parent := orderRefs[child.OrderID]; parent != nil && parent.CarrierMerchant == session.Merchant && parent.DeliveryCourier == "Anousith Express" && parent.DeliveryTracking == child.ParentTracking {
				entry.LinkedOrderID = parent.ID
				entry.LinkedOrderNumber = parent.OrderNumber
				entry.BillSource = "carrier_replacement"
				entry.ParentTracking = child.ParentTracking
				entry.AssociationKind = child.AssociationKind
				entry.Allocations = child.Items
			}
		}
		result.Rows = append(result.Rows, entry)
	}
	return result, nil
}
