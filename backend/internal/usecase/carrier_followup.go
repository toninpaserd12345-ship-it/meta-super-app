package usecase

import (
	"context"
	"database/sql"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"strings"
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

// A pickup deadline starts at confirmed destination arrival, not shop handoff
// or origin acceptance. A confirmed branch change invalidates the old clock.
func expectedPickupBranch(o db.OrderModel) string {
	if strings.TrimSpace(o.CarrierCurrentBranch) != "" {
		return strings.TrimSpace(o.CarrierCurrentBranch)
	}
	return strings.TrimSpace(o.BranchName)
}

func verifiedPickupDate(o db.OrderModel, since *time.Time, branch string, now time.Time) bool {
	if since == nil || since.After(now) || since.Before(o.CreatedAt.Add(-24*time.Hour)) || strings.TrimSpace(branch) == "" {
		return false
	}
	if o.CarrierOriginReceivedAt != nil && since.Before(*o.CarrierOriginReceivedAt) {
		return false
	}
	if o.CarrierPickupResetAt != nil && since.Before(*o.CarrierPickupResetAt) {
		return false
	}
	expected := expectedPickupBranch(o)
	return expected == "" || strings.Join(strings.Fields(expected), " ") == strings.Join(strings.Fields(branch), " ")
}

func setCarrierDestinationReceiptDate(patch map[string]any, order db.OrderModel, raw, branch, status string, now time.Time) {
	if status != "DEST_BRANCH_RECEIVED_FORWARD" {
		if order.CarrierTrackingStatus == "DEST_BRANCH_RECEIVED_FORWARD" && (status == "TRANSIT_TO_DEST_BRANCH" || status == "ORIGIN_BRANCH_RECEIVED_FORWARD") {
			patch["carrier_destination_received_at"] = nil
			patch["carrier_destination_branch"] = ""
			patch["carrier_pickup_reset_at"] = now
		}
		return
	}
	if origin, ok := patch["carrier_origin_received_at"].(time.Time); ok {
		order.CarrierOriginReceivedAt = &origin
	}
	if name, ok := patch["branch_name"].(string); ok {
		order.BranchName = name
	}
	if raw == "" && strings.TrimSpace(branch) == strings.TrimSpace(order.CarrierDestinationBranch) && verifiedPickupDate(order, order.CarrierDestinationReceivedAt, branch, now) {
		return // A missing field alone does not negate prior matched arrival evidence.
	}
	at, ok := parseCarrierDate(&raw)
	if !ok || !verifiedPickupDate(order, &at, branch, now) {
		// Do not reuse a prior arrival against a changed or contradictory branch/date.
		if order.CarrierDestinationReceivedAt != nil {
			patch["carrier_destination_received_at"] = nil
			patch["carrier_destination_branch"] = ""
		}
		return
	}
	branch = strings.TrimSpace(branch)
	if order.CarrierDestinationReceivedAt == nil || !order.CarrierDestinationReceivedAt.Equal(at) || order.CarrierDestinationBranch != branch {
		patch["carrier_destination_received_at"] = at
		patch["carrier_destination_branch"] = branch
	}
}

func carrierDateText(p *string) string {
	if p == nil {
		return ""
	}
	return *p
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
	case "ORIGIN_BRANCH_RECEIVED_BACKWARD", "COMPLETED", "RETURN_COMPLETED":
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
			return &db.CarrierFollowup{Kind: "awaiting_branch", Days: int(now.Sub(*since) / (24 * time.Hour)), Since: since, Basis: "shop_handoff"}
		}
		return nil
	}
	since := o.CarrierOriginReceivedAt
	basis := "origin_transit"
	var deadline *time.Time
	if link.CarrierStatus == "DEST_BRANCH_RECEIVED_FORWARD" {
		since = o.CarrierDestinationReceivedAt
		basis = "destination_pickup"
		if !verifiedPickupDate(o, since, o.CarrierDestinationBranch, now) {
			return &db.CarrierFollowup{Kind: "needs_review", Basis: basis}
		}
		due := since.Add(7 * 24 * time.Hour)
		deadline = &due
	} else if since == nil || since.After(now) || since.Before(o.CreatedAt.Add(-24*time.Hour)) {
		return &db.CarrierFollowup{Kind: "needs_review", Basis: basis}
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
	return &db.CarrierFollowup{Kind: kind, Days: days, Since: since, Basis: basis, PickupDeadlineAt: deadline}
}

// Same exclusive saved-status buckets as owner dashboard. Unknown statuses
// are review tasks; a matching link can still identify the official parcel.
func classifyCarrierRegistry(o db.OrderModel, link db.AnousithShipment, ok bool) (bool, string) {
	if o.DeliveryCourier != "Anousith Express" {
		return false, ""
	}
	if o.CarrierSyncState != "synced" {
		if !isExternalCarrierHistory(o) && (o.FulfillmentStatus == "delivered" || o.FulfillmentStatus == "returned") {
			return false, "review"
		}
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
		if link.CompletionDirection != nil {
			if *link.CompletionDirection == 1 && o.FulfillmentStatus == "returned" {
				return true, "returning"
			}
			if *link.CompletionDirection == 0 && o.FulfillmentStatus == "delivered" {
				return true, "delivered"
			}
		}
		return true, "review"
	case "DEST_BRANCH_RECEIVED_BACKWARD", "TRANSIT_TO_ORIGIN_BRANCH", "ORIGIN_BRANCH_RECEIVED_BACKWARD", "RETURN_COMPLETED":
		return true, "returning"
	default:
		return true, "review"
	}
}

func attachCarrierFollowups(g *gorm.DB, account string, orders []db.OrderModel, now time.Time) error {
	ids := make([]string, 0)
	for _, o := range orders {
		if o.DeliveryCourier == "Anousith Express" && (o.CarrierSyncState == "synced" || o.FulfillmentStatus == "delivered" || o.FulfillmentStatus == "returned") {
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
	TransitOverdue int `json:"transitOverdue"`
	PickupOverdue  int `json:"pickupOverdue"`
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
	if err := scope.Apply(g, "", "warehouse_id").Select("id", "account_id", "origin", "external_imported_at", "is_cod", "delivery_courier", "carrier_sync_state", "carrier_submitted_at", "carrier_merchant", "carrier_parcel_id", "delivery_tracking", "fulfillment_status", "payment_status", "carrier_tracking_status", "carrier_tracking_checked_at", "carrier_origin_received_at", "carrier_destination_received_at", "carrier_destination_branch", "carrier_pickup_reset_at", "carrier_current_branch", "branch_name", "dispatch_handoff_at", "created_at").Where("is_cod=true AND delivery_courier=? AND carrier_sync_state=? AND carrier_submitted_at IS NOT NULL AND external_imported_at IS NULL AND fulfillment_status NOT IN ?", "Anousith Express", "synced", []string{"cancelled", "delivered", "returned"}).Find(&orders).Error; err != nil {
		return out, err
	}
	if err := attachCarrierFollowups(g, scope.account, orders, now); err != nil {
		return out, err
	}
	for _, o := range orders {
		if o.CarrierFollowup != nil {
			if o.CarrierFollowup.Kind == "urgent3" || o.CarrierFollowup.Kind == "urgent5" || o.CarrierFollowup.Kind == "urgent7" {
				if o.CarrierFollowup.Basis == "destination_pickup" {
					out.PickupOverdue++
				} else if o.CarrierFollowup.Basis == "origin_transit" {
					out.TransitOverdue++
				}
			}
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
