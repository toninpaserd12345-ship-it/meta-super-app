package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CarrierRouteInput struct {
	Tracking   string    `json:"tracking"`
	ObservedAt time.Time `json:"observedAt"`
	Confirmed  bool      `json:"confirmed"`
}
type RoutePreview struct {
	db.CarrierRouteSync
	Changed         bool   `json:"changed"`
	AddressReported bool   `json:"addressReported"`
	ReceiverName    string `json:"receiverName"`
	ReceiverPhone   string `json:"receiverPhone"`
	Status          string `json:"status"`
}

// Target identity is derived from the order or a previously verified child,
// never from a phone number, amount, or destination.
func routeOrder(tx *gorm.DB, a, id string, lock bool) (db.OrderModel, error) {
	var o db.OrderModel
	q := tx.Where("account_id=? AND id=?", a, id)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if e := q.Take(&o).Error; e != nil || o.CarrierSubmittedAt == nil || o.Origin == "carrier_import" || o.ExternalImportedAt != nil || o.DeliveryCourier != "Anousith Express" || o.CarrierSyncState != "synced" || o.CarrierMerchant == "" || o.CarrierParcelID == "" || !numericHistoryTracking.MatchString(o.DeliveryTracking) {
		return o, ErrRedispatch
	}
	var link db.AnousithShipment
	if e := tx.Where("account_id=? AND order_id=? AND tracking=? AND merchant=?", a, o.ID, o.DeliveryTracking, o.CarrierMerchant).Take(&link).Error; e != nil {
		return o, ErrRedispatch
	}
	return o, nil
}
func routeEvidence(tx *gorm.DB, o db.OrderModel, tracking string, lock bool) (RoutePreview, *db.CarrierRedispatch, error) {
	var out RoutePreview
	var child *db.CarrierRedispatch
	var routeAt *time.Time
	parcelID, oldBranch, oldAddress := o.CarrierParcelID, o.BranchName, o.BranchAddress
	if o.CarrierCurrentBranch != "" {
		oldBranch, oldAddress = o.CarrierCurrentBranch, o.CarrierCurrentBranchAddress
		routeAt = o.CarrierRouteObservedAt
	}
	if tracking != o.DeliveryTracking {
		var c db.CarrierRedispatch
		q := tx.Where("account_id=? AND order_id=? AND merchant=? AND tracking=?", o.AccountID, o.ID, o.CarrierMerchant, tracking)
		if lock {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if e := q.Take(&c).Error; e != nil {
			return out, nil, ErrRedispatch
		}
		child = &c
		parcelID, oldBranch, oldAddress = c.ParcelID, c.DestinationBranch, c.DestinationAddress
		if c.CurrentBranch != "" {
			oldBranch, oldAddress = c.CurrentBranch, c.CurrentBranchAddress
			routeAt = c.RouteObservedAt
		}
	}
	var session db.AnousithConnection
	q := tx.Where("account_id=? AND merchant=? AND ciphertext IS NOT NULL", o.AccountID, o.CarrierMerchant)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "SHARE"})
	}
	if e := q.Take(&session).Error; e != nil || !session.ExpiresAt.IsZero() && !session.ExpiresAt.After(time.Now()) {
		return out, nil, carrier.Unauthorized
	}
	var snap db.CarrierParcelSnapshot
	q = tx.Where("account_id=? AND provider=? AND merchant=? AND tracking=? AND parcel_id=?", o.AccountID, o.DeliveryCourier, o.CarrierMerchant, tracking, parcelID)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "SHARE"})
	}
	if e := q.Take(&snap).Error; e != nil || snap.Revision != session.Revision || snap.LastSeenAt.After(time.Now()) || snap.LastSeenAt.Before(time.Now().Add(-24*time.Hour)) || routeAt != nil && snap.LastSeenAt.Before(*routeAt) {
		return out, nil, ErrRedispatch
	}
	var row carrier.MerchantParcel
	if e := json.Unmarshal(snap.Data, &row); e != nil || row.ID.String() != parcelID || row.TrackingID != tracking || row.Customer.ID.String() != o.CarrierMerchant || row.RequestedOnly || row.StatusOnly || strings.TrimSpace(row.DestinationBranch.Name) == "" {
		return out, nil, ErrRedispatch
	}
	branch := strings.TrimSpace(row.DestinationBranch.Name)
	address := strings.TrimSpace(row.DestinationBranch.Address)
	addressReported := address != ""
	// Omitted carrier addresses are not evidence of an address change. Preserve
	// the known address only on the same branch; never copy it to a new branch.
	branchChanged := strings.TrimSpace(oldBranch) != branch
	if !addressReported && !branchChanged {
		address = oldAddress
	}
	changed := branchChanged || (addressReported && strings.TrimSpace(oldAddress) != address)
	out = RoutePreview{CarrierRouteSync: db.CarrierRouteSync{AccountID: o.AccountID, OrderID: o.ID, Merchant: o.CarrierMerchant, Tracking: tracking, ParcelID: parcelID, PreviousBranch: oldBranch, PreviousAddress: oldAddress, DestinationBranch: branch, DestinationAddress: address, ObservedAt: snap.LastSeenAt}, Changed: changed, AddressReported: addressReported, ReceiverName: row.ReceiverName, ReceiverPhone: row.ReceiverPhone, Status: row.ItemStatus}
	return out, child, nil
}
func (u *Anousith) PreviewRouteSync(ctx context.Context, a, id, tracking string) (RoutePreview, error) {
	g := u.db.WithContext(ctx)
	scope, e := requestWarehouseScope(ctx, g, a, false)
	if e != nil {
		return RoutePreview{}, e
	}
	o, e := routeOrder(g, a, id, false)
	if e != nil {
		return RoutePreview{}, e
	}
	if e = scope.Require(o.WarehouseID); e != nil {
		return RoutePreview{}, e
	}
	out, _, e := routeEvidence(g, o, strings.TrimSpace(tracking), false)
	return out, e
}
func (u *Anousith) ConfirmRouteSync(ctx context.Context, a, actor, id string, in CarrierRouteInput) (RoutePreview, error) {
	var out RoutePreview
	if !in.Confirmed || actor == "" || in.ObservedAt.IsZero() || !numericHistoryTracking.MatchString(in.Tracking) {
		return out, ErrRedispatch
	}
	e := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope, e := requestWarehouseScope(ctx, tx, a, true)
		if e != nil {
			return e
		}
		o, e := routeOrder(tx, a, id, true)
		if e != nil {
			return e
		}
		if e = scope.Require(o.WarehouseID); e != nil {
			return e
		}
		var child *db.CarrierRedispatch
		out, child, e = routeEvidence(tx, o, in.Tracking, true)
		if e != nil {
			return e
		}
		if !out.ObservedAt.Equal(in.ObservedAt) {
			return ErrRedispatch
		}
		if !out.Changed {
			return nil
		}
		out.ID = uuid.NewString()
		out.ActorID = actor
		if e = tx.Create(&out.CarrierRouteSync).Error; e != nil {
			return e
		}
		if child == nil {
			patch := map[string]any{"carrier_current_branch": out.DestinationBranch, "carrier_current_branch_address": out.DestinationAddress, "carrier_route_observed_at": out.ObservedAt}
			if out.PreviousBranch != out.DestinationBranch {
				patch["carrier_destination_received_at"] = nil
				patch["carrier_destination_branch"] = ""
				patch["carrier_pickup_reset_at"] = out.ObservedAt
			}
			return tx.Model(&o).Updates(patch).Error
		}
		return tx.Model(child).Updates(map[string]any{"current_branch": out.DestinationBranch, "current_branch_address": out.DestinationAddress, "route_observed_at": out.ObservedAt}).Error
	})
	return out, e
}

// Explicit recent refresh of the selected tracking using the observed
// merchant list contract. Never changes order, inventory or finance data.
func (u *Anousith) RefreshSelectedTracking(ctx context.Context, a, id, tracking string) error {
	tracking = strings.TrimSpace(tracking)
	if !numericHistoryTracking.MatchString(tracking) {
		return ErrRedispatch
	}
	g := u.db.WithContext(ctx)
	scope, e := requestWarehouseScope(ctx, g, a, true)
	if e != nil {
		return e
	}
	o, e := routeOrder(g, a, id, false)
	if e != nil {
		return e
	}
	if e = scope.Require(o.WarehouseID); e != nil {
		return e
	}
	c, token, e := u.session(g, a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return carrier.Unauthorized
	}
	if e != nil {
		return e
	}
	if c.Merchant != o.CarrierMerchant {
		return ErrRedispatch
	}
	_, e, _ = u.requests.Do("selected-track:"+a+":"+tracking, func() (any, error) {
		if e := checkCooldown(g, a); e != nil {
			return nil, e
		}
		var prior db.CarrierParcelSnapshot
		if e := g.Where("account_id=? AND provider=? AND merchant=? AND tracking=? AND revision=?", a, o.DeliveryCourier, c.Merchant, tracking, c.Revision).Take(&prior).Error; e == nil && time.Since(prior.LastSeenAt) < 30*time.Second {
			return nil, nil
		}
		skip := 0
		for p := 0; p < 3; p++ {
			rows, total, err := u.api.MerchantHistoryPage(ctx, c.Merchant, token, skip)
			if errors.Is(err, carrier.Unauthorized) {
				g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, c.Revision).Update("ciphertext", nil)
			}
			if se := saveCooldown(g, a, err); se != nil {
				return nil, se
			}
			if err != nil {
				return nil, err
			}
			for _, r := range rows {
				if r.TrackingID != tracking || r.Customer.ID.String() != c.Merchant || r.RequestedOnly || r.StatusOnly {
					continue
				}
				raw, err := json.Marshal(r)
				if err != nil {
					return nil, err
				}
				parcel := db.CarrierParcelSnapshot{AccountID: a, Provider: o.DeliveryCourier, Merchant: c.Merchant, ParcelID: r.ID.String(), Tracking: r.TrackingID, ReceiverPhone: r.ReceiverPhone, Data: raw, Revision: c.Revision, LastSeenAt: time.Now()}
				err = g.Transaction(func(tx *gorm.DB) error {
					var session db.AnousithConnection
					if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, c.Revision, c.Merchant).Take(&session).Error; e != nil {
						return carrier.Unauthorized
					}
					update := clause.OnConflict{Columns: []clause.Column{{Name: "account_id"}, {Name: "provider"}, {Name: "merchant"}, {Name: "parcel_id"}}, DoUpdates: clause.AssignmentColumns([]string{"receiver_phone", "data", "revision", "last_seen_at"}), Where: clause.Where{Exprs: []clause.Expression{gorm.Expr("carrier_parcel_snapshots.tracking = excluded.tracking AND carrier_parcel_snapshots.last_seen_at <= excluded.last_seen_at")}}}
					result := tx.Clauses(update).Create(&parcel)
					if result.Error != nil {
						return result.Error
					}
					if result.RowsAffected != 1 {
						return ErrRedispatch
					}
					return nil
				})
				return nil, err
			}
			skip += len(rows)
			if skip >= total || len(rows) == 0 {
				break
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Second):
			}
		}
		return nil, carrier.Missing
	})
	return e
}
