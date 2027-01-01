package usecase

import (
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
	switch link.CarrierStatus {
	case "DEST_BRANCH_RECEIVED_BACKWARD", "TRANSIT_TO_ORIGIN_BRANCH":
		return &db.CarrierFollowup{Kind: "returning"}
	case "ORIGIN_BRANCH_RECEIVED_BACKWARD":
		return nil
	case "COMPLETED":
		return nil
	case "REQUESTED", "LOCKED", "ORIGIN_BRANCH_RECEIVED_FORWARD", "TRANSIT_TO_DEST_BRANCH", "DEST_BRANCH_RECEIVED_FORWARD":
	default:
		return nil
	}
	if o.FulfillmentStatus == "delivered" || o.FulfillmentStatus == "returned" {
		return nil
	}
	since := o.DispatchHandoffAt
	if since == nil {
		since = o.CarrierOriginReceivedAt
	}
	if since == nil || since.After(now) {
		return nil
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

func attachCarrierFollowups(g *gorm.DB, account string, orders []db.OrderModel, now time.Time) error {
	ids := make([]string, 0)
	for _, o := range orders {
		if eligibleCarrierFollowup(o) {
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
		if l, ok := links[orders[i].ID]; ok {
			orders[i].CarrierFollowup = carrierFollowup(orders[i], l, now)
		}
	}
	return nil
}

type CarrierFollowupCounts struct {
	Days3     int `json:"days3"`
	Days5     int `json:"days5"`
	Days7     int `json:"days7"`
	Returning int `json:"returning"`
}

func loadCarrierFollowupCounts(g *gorm.DB, account string, now time.Time) (CarrierFollowupCounts, error) {
	var out CarrierFollowupCounts
	var orders []db.OrderModel
	if err := g.Where("account_id=? AND is_cod=true AND delivery_courier=? AND carrier_sync_state=? AND carrier_submitted_at IS NOT NULL AND external_imported_at IS NULL AND fulfillment_status NOT IN ?", account, "Anousith Express", "synced", []string{"cancelled", "delivered"}).Find(&orders).Error; err != nil {
		return out, err
	}
	if err := attachCarrierFollowups(g, account, orders, now); err != nil {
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
			}
		}
	}
	return out, nil
}
