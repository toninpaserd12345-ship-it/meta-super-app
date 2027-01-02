package usecase

import (
	"context"
	"database/sql"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"time"
)

// The actual provider origin acceptance date is already part of the captured
// merchant activity GraphQL response; it is not the bill creation date.
func setCarrierReceiptDate(patch map[string]any, order db.OrderModel, raw string, now time.Time) {
	if raw == "" {
		return
	}
	at, ok := parseCarrierDate(&raw)
	if !ok || at.After(now) || at.Before(order.CreatedAt.Add(-24*time.Hour)) {
		return
	}
	if order.CarrierOriginReceivedAt == nil || !order.CarrierOriginReceivedAt.Equal(at) {
		patch["carrier_origin_received_at"] = at
	}
}

func eligibleCarrierFollowup(o db.OrderModel) bool {
	return o.IsCOD && o.Origin != "carrier_import" && o.ExternalImportedAt == nil && o.CarrierSubmittedAt != nil && o.Origin != "pos" && o.DeliveryCourier == "Anousith Express" && o.CarrierSyncState == "synced" && o.CarrierMerchant != "" && o.CarrierParcelID != "" && numericHistoryTracking.MatchString(o.DeliveryTracking) && o.FulfillmentStatus != "cancelled" && o.PaymentStatus != "refunded"
}

func carrierFollowup(o db.OrderModel, link db.AnousithShipment, now time.Time) *db.CarrierFollowup {
	if !eligibleCarrierFollowup(o) || link.AccountID != o.AccountID || link.OrderID != o.ID || link.Merchant != o.CarrierMerchant || link.Tracking != o.DeliveryTracking || link.CarrierStatus != o.CarrierTrackingStatus {
		return nil
	}
	// The shop handoff and branch acceptance are different events. Never use
	// the handoff to tell a customer that a parcel is moving through the carrier.
	if o.FulfillmentStatus == "delivered" || o.FulfillmentStatus == "returned" {
		return nil
	}
	switch link.CarrierStatus {
	case "ORIGIN_BRANCH_RECEIVED_BACKWARD", "COMPLETED":
		return nil
	case "REQUESTED", "LOCKED", "ORIGIN_BRANCH_RECEIVED_FORWARD", "TRANSIT_TO_DEST_BRANCH", "DEST_BRANCH_RECEIVED_FORWARD", "DEST_BRANCH_RECEIVED_BACKWARD", "TRANSIT_TO_ORIGIN_BRANCH":
	default:
		return &db.CarrierFollowup{Kind: "needs_review"}
	}
	checked := o.CarrierTrackingCheckedAt
	if checked == nil || checked.After(now) || now.Sub(*checked) >= 24*time.Hour {
		return &db.CarrierFollowup{Kind: "needs_review"}
	}
	switch link.CarrierStatus {
	case "DEST_BRANCH_RECEIVED_BACKWARD", "TRANSIT_TO_ORIGIN_BRANCH":
		return &db.CarrierFollowup{Kind: "returning"}
	case "REQUESTED", "LOCKED":
		if since := o.DispatchHandoffAt; since != nil && !since.After(now) && now.Sub(*since) >= 3*24*time.Hour {
			return &db.CarrierFollowup{Kind: "awaiting_branch", Days: int(now.Sub(*since) / (24 * time.Hour)), Since: since}
		}
		return nil
	}
	since := o.CarrierOriginReceivedAt
	if since == nil || since.After(now) || since.Before(o.CreatedAt.Add(-24*time.Hour)) {
		return &db.CarrierFollowup{Kind: "needs_review"}
	}
	days := int(now.Sub(*since) / (24 * time.Hour))
	kind := ""
	switch {
	case days >= 7:
		kind = "urgent7"
	case days >= 5:
		kind = "urgent5"
	case days >= 3:
		kind = "urgent3"
	}
	if kind == "" {
		return nil
	}
	return &db.CarrierFollowup{Kind: kind, Days: days, Since: since}
}

// Same exclusive saved-status buckets as owner dashboard. Unknown statuses
// are review tasks; a matching link can still identify the official parcel.
func classifyCarrierRegistry(o db.OrderModel, link db.AnousithShipment, ok bool) (bool, string) {
	if o.DeliveryCourier != "Anousith Express" || o.CarrierSyncState != "synced" {
		return false, ""
	}
	verified := ok && o.CarrierMerchant != "" && o.CarrierParcelID != "" && numericHistoryTracking.MatchString(o.DeliveryTracking) && link.AccountID == o.AccountID && link.OrderID == o.ID && link.Merchant == o.CarrierMerchant && link.Tracking == o.DeliveryTracking && link.CarrierStatus == o.CarrierTrackingStatus
	if !verified {
		return false, "review"
	}
	switch o.CarrierTrackingStatus {
	case "REQUESTED":
		return true, "awaiting"
	case "ORIGIN_BRANCH_RECEIVED_FORWARD":
		return true, "origin"
	case "TRANSIT_TO_DEST_BRANCH":
		return true, "transit"
	case "DEST_BRANCH_RECEIVED_FORWARD":
		return true, "destination"
	case "COMPLETED":
		if o.FulfillmentStatus == "returned" {
			return true, "returning"
		}
		return true, "delivered"
	case "DEST_BRANCH_RECEIVED_BACKWARD", "TRANSIT_TO_ORIGIN_BRANCH", "ORIGIN_BRANCH_RECEIVED_BACKWARD", "RETURN_COMPLETED":
		return true, "returning"
	default:
		return true, "review"
	}
}

func attachCarrierFollowups(g *gorm.DB, account string, orders []db.OrderModel, now time.Time) error {
	ids := make([]string, 0)
	for _, o := range orders {
		if o.DeliveryCourier == "Anousith Express" && o.CarrierSyncState == "synced" {
			ids = append(ids, o.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	links := map[string]db.AnousithShipment{}
	for start := 0; start < len(ids); start += 500 {
		var rows []db.AnousithShipment
		if err := g.Where("account_id=? AND order_id IN ?", account, ids[start:min(start+500, len(ids))]).Find(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			links[r.OrderID] = r
		}
	}
	for i := range orders {
		l, ok := links[orders[i].ID]
		verified, state := classifyCarrierRegistry(orders[i], l, ok)
		if state != "" {
			orders[i].CarrierRegistryVerified = &verified
			orders[i].CarrierRegistryState = state
		}
		if ok {
			orders[i].CarrierFollowup = carrierFollowup(orders[i], l, now)
		}
	}
	return nil
}

type CarrierFollowupCounts struct {
	Days3          int `json:"days3"`
	Days5          int `json:"days5"`
	Days7          int `json:"days7"`
	Returning      int `json:"returning"`
	AwaitingBranch int `json:"awaitingBranch"`
	NeedsReview    int `json:"needsReview"`
}

func loadCarrierFollowupCounts(g *gorm.DB, account string, now time.Time) (CarrierFollowupCounts, error) {
	return loadScopedCarrierFollowupCounts(g, WarehouseScope{account: account}, now)
}

// Staff notifications use the same classification as the owner dashboard, but
// the request actor's allowed warehouses. No customer PII or financial data.
func (u *Orders) CarrierFollowupCounts(ctx context.Context, account string) (CarrierFollowupCounts, error) {
	var out CarrierFollowupCounts
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope, e := requestWarehouseScope(ctx, tx, account, false)
		if e != nil {
			return e
		}
		out, e = loadScopedCarrierFollowupCounts(tx, scope, time.Now())
		return e
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return out, err
}

func loadScopedCarrierFollowupCounts(g *gorm.DB, scope WarehouseScope, now time.Time) (CarrierFollowupCounts, error) {
	var out CarrierFollowupCounts
	var orders []db.OrderModel
	if err := scope.Apply(g, "", "warehouse_id").Select("id", "account_id", "origin", "external_imported_at", "is_cod", "delivery_courier", "carrier_sync_state", "carrier_submitted_at", "carrier_merchant", "carrier_parcel_id", "delivery_tracking", "fulfillment_status", "payment_status", "carrier_tracking_status", "carrier_tracking_checked_at", "carrier_origin_received_at", "dispatch_handoff_at", "created_at").Where("is_cod=true AND delivery_courier=? AND carrier_sync_state=? AND carrier_submitted_at IS NOT NULL AND external_imported_at IS NULL AND fulfillment_status NOT IN ?", "Anousith Express", "synced", []string{"cancelled", "delivered", "returned"}).Find(&orders).Error; err != nil {
		return out, err
	}
	if err := attachCarrierFollowups(g, scope.account, orders, now); err != nil {
		return out, err
	}
	for _, o := range orders {
		if o.CarrierFollowup != nil {
			switch o.CarrierFollowup.Kind {
			case "urgent3":
				out.Days3++
			case "urgent5":
				out.Days5++
			case "urgent7":
				out.Days7++
			case "returning":
				out.Returning++
			case "awaiting_branch":
				out.AwaitingBranch++
			case "needs_review":
				out.NeedsReview++
			}
		}
	}
	return out, nil
}
