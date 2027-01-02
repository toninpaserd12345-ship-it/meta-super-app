package usecase

import (
	"context"
	"errors"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func carrierFulfillment(status string) string {
	switch status {
	case "REQUESTED", "LOCKED":
		return "confirmed"
	case "ORIGIN_BRANCH_RECEIVED_FORWARD", "TRANSIT_TO_DEST_BRANCH", "DEST_BRANCH_RECEIVED_FORWARD", "TRANSIT_TO_ORIGIN_BRANCH", "DEST_BRANCH_RECEIVED_BACKWARD":
		return "shipping"
	case "COMPLETED":
		return "delivered"
	case "ORIGIN_BRANCH_RECEIVED_BACKWARD", "RETURN_COMPLETED":
		return "returned"
	}
	return ""
}

// A carrier completion after a verified backward leg is return completion,
// not a successful customer delivery. Do not invent a new provider enum.
func carrierFulfillmentEvidence(status string, backward, backwardKnown bool, previous string) string {
	if status == "COMPLETED" {
		if backward || previous == "TRANSIT_TO_ORIGIN_BRANCH" || previous == "DEST_BRANCH_RECEIVED_BACKWARD" || previous == "ORIGIN_BRANCH_RECEIVED_BACKWARD" || previous == "RETURN_COMPLETED" {
			return "returned"
		}
		// COMPLETED without verified direction may mean a returned parcel.
		// Keep the order state unchanged until direction is known.
		if !backwardKnown {
			return ""
		}
	}
	return carrierFulfillment(status)
}

func completionDirection(status, fulfillment string) *int {
	if status != "COMPLETED" {
		return nil
	}
	switch fulfillment {
	case "delivered":
		v := 0
		return &v
	case "returned":
		v := 1
		return &v
	default:
		return nil
	}
}

func carrierParcelFulfillment(row carrier.MerchantParcel, previous string) string {
	return carrierFulfillmentEvidence(row.ItemStatus, row.IsBackward != nil && *row.IsBackward == 1, row.IsBackward != nil && (*row.IsBackward == 0 || *row.IsBackward == 1), previous)
}

// One bounded batch per tick, never one full 30-day provider list per order.
// Only already-verified parcels, with the current merchant's saved session.
func (u *Anousith) ProcessTracking(ctx context.Context) error {
	if u == nil {
		return nil
	}
	g := u.db.WithContext(ctx)
	now := time.Now()
	// Recover a carrier-accepted parcel whose tracking ID has not been returned.
	// CheckShipment is read-only, never retries a carrier create mutation.
	var accepted db.OrderModel
	e := g.Transaction(func(tx *gorm.DB) error {
		q := tx.Where("carrier_sync_state=? AND carrier_parcel_id<>? AND carrier_submitted_at>? AND fulfillment_status NOT IN ? AND (carrier_next_check_at IS NULL OR carrier_next_check_at<=?)", "accepted", "", now.Add(-30*24*time.Hour), []string{"cancelled", "returned", "delivered"}, now).Where("EXISTS (SELECT 1 FROM anousith_connections c WHERE c.account_id=order_models.account_id AND c.merchant=order_models.carrier_merchant AND c.ciphertext IS NOT NULL)").Order("carrier_next_check_at NULLS FIRST").Limit(1).Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Find(&accepted)
		if q.Error != nil || accepted.ID == "" {
			return q.Error
		}
		return tx.Model(&accepted).UpdateColumn("carrier_next_check_at", now.Add(15*time.Minute)).Error
	})
	if e != nil {
		return e
	}
	if accepted.ID != "" && checkCooldown(g, accepted.AccountID) == nil {
		_, _ = u.CheckShipment(ctx, accepted.AccountID, accepted.ID)
	}
	// Claim a whole workspace batch atomically. A lease prevents concurrent ticks
	// from hammering the provider after a restart or when two workers overlap.
	var links []db.AnousithShipment
	e = g.Transaction(func(tx *gorm.DB) error {
		due := func(q *gorm.DB) *gorm.DB {
			return q.Where("(next_check_at IS NULL OR next_check_at<=?) AND (carrier_status NOT IN ? OR (carrier_status='COMPLETED' AND completion_direction IS NULL))", now, []string{"COMPLETED", "ORIGIN_BRANCH_RECEIVED_BACKWARD", "RETURN_COMPLETED"}).Where("EXISTS (SELECT 1 FROM anousith_connections c WHERE c.account_id=anousith_shipments.account_id AND c.merchant=anousith_shipments.merchant AND c.ciphertext IS NOT NULL)").Where("EXISTS (SELECT 1 FROM order_models o WHERE o.id=anousith_shipments.order_id AND o.account_id=anousith_shipments.account_id AND o.delivery_tracking=anousith_shipments.tracking AND o.delivery_courier='Anousith Express' AND (o.fulfillment_status NOT IN ('cancelled','delivered','returned') OR (o.fulfillment_status IN ('delivered','returned') AND anousith_shipments.carrier_status='COMPLETED' AND anousith_shipments.completion_direction IS NULL)))")
		}
		var first db.AnousithShipment
		if e := due(tx.Model(&db.AnousithShipment{})).Order("next_check_at NULLS FIRST, updated_at").Limit(1).Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Find(&first).Error; e != nil {
			return e
		}
		if first.AccountID == "" {
			return nil
		}
		// Take a per-workspace transaction lock so another worker cannot split a batch.
		var locked bool
		if e := tx.Raw("SELECT pg_try_advisory_xact_lock(hashtext(?))", "carrier-tracking:"+first.AccountID).Scan(&locked).Error; e != nil || !locked {
			return e
		}
		if e := due(tx.Model(&db.AnousithShipment{})).Where("account_id=? AND merchant=?", first.AccountID, first.Merchant).Order("next_check_at NULLS FIRST, updated_at").Limit(100).Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Find(&links).Error; e != nil {
			return e
		}
		for _, link := range links {
			delay := 20 * time.Minute
			if link.CarrierStatus == "COMPLETED" {
				delay = 24 * time.Hour
			}
			if e := tx.Model(&db.AnousithShipment{}).Where("account_id=? AND order_id=?", link.AccountID, link.OrderID).UpdateColumn("next_check_at", now.Add(delay)).Error; e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		return e
	}
	var children []db.CarrierRedispatch
	// Use the same paced carrier read, not a second call for every child.
	if len(links) > 0 {
		children, e = claimRedispatchTracking(g, now, links[0].AccountID, links[0].Merchant, 100-len(links))
	} else {
		children, e = claimRedispatchTracking(g, now, "", "", 100)
	}
	if e != nil {
		return e
	}
	if len(links) == 0 && len(children) == 0 {
		return nil
	}
	a, merchant := "", ""
	if len(links) > 0 {
		a, merchant = links[0].AccountID, links[0].Merchant
	} else {
		a, merchant = children[0].AccountID, children[0].Merchant
	}
	session, token, e := u.session(g, a)
	if e != nil {
		return nil
	}
	if session.Merchant != merchant {
		return nil
	}
	if e = checkCooldown(g, a); e != nil {
		return nil
	}
	ids := make([]string, 0, len(links)+len(children))
	for _, l := range links {
		ids = append(ids, l.Tracking)
	}
	for _, child := range children {
		ids = append(ids, child.Tracking)
	}
	statuses, e := u.api.TrackMany(ctx, session.Merchant, token, ids)
	if persist := saveCooldown(g, a, e); persist != nil {
		return persist
	}
	if errors.Is(e, carrier.Unauthorized) {
		_ = g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, session.Revision).Updates(map[string]any{"expires_at": time.Now(), "ciphertext": nil}).Error
	}
	if e != nil {
		return nil
	}
	for _, link := range links {
		status := statuses[link.Tracking]
		if e = u.applyTrackingBatch(ctx, session, link, status, now); e != nil {
			return e
		}
	}
	for _, child := range children {
		if e = u.applyRedispatchTracking(ctx, session, child, statuses[child.Tracking], now); e != nil {
			return e
		}
	}
	return nil
}

func (u *Anousith) applyTrackingBatch(ctx context.Context, session db.AnousithConnection, link db.AnousithShipment, evidence carrier.TrackingEvidence, now time.Time) error {
	status := evidence.Status
	return u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var current db.AnousithConnection
		if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", link.AccountID, session.Revision, link.Merchant).Take(&current).Error; e != nil {
			return nil
		}
		var order db.OrderModel
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", link.AccountID, link.OrderID).Take(&order).Error; e != nil {
			return e
		}
		if order.DeliveryCourier != "Anousith Express" || order.DeliveryTracking != link.Tracking || order.FulfillmentStatus == "cancelled" {
			return nil
		}
		var verified db.AnousithShipment
		if e := tx.Where("account_id=? AND order_id=? AND merchant=? AND tracking=?", link.AccountID, link.OrderID, link.Merchant, link.Tracking).Take(&verified).Error; e != nil {
			return e
		}
		// Missing from the 30-day carrier listing is not evidence of cancellation.
		if status == "" {
			return nil
		}
		patch := map[string]any{}
		next := carrierFulfillmentEvidence(status, evidence.Backward, evidence.BackwardKnown, verified.CarrierStatus)
		terminal := order.FulfillmentStatus == "delivered" || order.FulfillmentStatus == "returned"
		if terminal && (verified.CarrierStatus != "COMPLETED" || verified.CompletionDirection != nil || status != "COMPLETED" || next == "" || order.FulfillmentStatus == "returned" && next != "returned") {
			return nil
		}
		if next != "" && !(order.FulfillmentStatus == "shipping" && next == "confirmed") {
			if e := tx.Model(&verified).Updates(map[string]any{"carrier_status": status, "completion_direction": completionDirection(status, next)}).Error; e != nil {
				return e
			}
			patch["carrier_tracking_checked_at"] = now
			patch["fulfillment_status"] = next
			setCarrierReceiptDate(patch, order, evidence.OriginReceived, now)
			setCarrierDestinationReceiptDate(patch, order, evidence.DestinationReceived, evidence.DestinationBranch, status, now)
			for k, v := range billPatch(order, link.Tracking, status) {
				patch[k] = v
			}
		} else if order.CarrierBillURL == "" {
			patch["carrier_bill_url"] = AnousithBillURL(link.Tracking)
		}
		if len(patch) == 0 {
			return nil
		}
		return tx.Model(&order).Updates(patch).Error
	})
}
