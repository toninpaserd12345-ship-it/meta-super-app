package usecase

import (
	"gorm.io/gorm"
	"time"
)

// Daily shop events are date-stamped and independent of carrier status.
// Carrier status counters are current linked-order snapshots, not today's events.
type OwnerDailyDispatch struct {
	Date                  string `json:"date"`
	NewOrders             int64  `json:"newOrders"`
	PackedToday           int64  `json:"packedToday"`
	SentToday             int64  `json:"sentToday"`
	PickupToday           int64  `json:"pickupToday"`
	AwaitPacking          int64  `json:"awaitPacking"`
	PackedAwaitingHandoff int64  `json:"packedAwaitingHandoff"`
	CarrierAwaiting       int64  `json:"carrierAwaiting"`
	CarrierBranchReceived int64  `json:"carrierBranchReceived"`
	CarrierOrigin         int64  `json:"carrierOrigin"`
	CarrierTransit        int64  `json:"carrierTransit"`
	CarrierDestination    int64  `json:"carrierDestination"`
	CarrierDelivered      int64  `json:"carrierDelivered"`
	CarrierReturning      int64  `json:"carrierReturning"`
	CarrierReview         int64  `json:"carrierReview"`
}

func loadOwnerDailyDispatch(tx *gorm.DB, account string, now time.Time, out *OwnerDailyDispatch) error {
	day := now.In(ownerZone)
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, ownerZone)
	end := start.AddDate(0, 0, 1)
	out.Date = start.Format(time.DateOnly)
	// Exact event times only. Old shipments without timestamps remain visible in carrier history.
	err := tx.Raw(`
 WITH evidence AS (
 SELECT o.*, (o.delivery_courier='Anousith Express' AND o.carrier_sync_state='synced'
  AND o.delivery_tracking ~ '^[0-9]{8,30}$' AND COALESCE(o.carrier_merchant,'')<>''
  AND COALESCE(o.carrier_parcel_id,'')<>'' AND EXISTS(
  SELECT 1 FROM anousith_shipments s WHERE s.account_id=o.account_id AND s.order_id=o.id
  AND s.merchant=o.carrier_merchant AND s.tracking=o.delivery_tracking AND s.carrier_status=o.carrier_tracking_status
 )) AS carrier_link_valid,
 (SELECT s.completion_direction FROM anousith_shipments s WHERE s.account_id=o.account_id AND s.order_id=o.id
  AND s.merchant=o.carrier_merchant AND s.tracking=o.delivery_tracking AND s.carrier_status=o.carrier_tracking_status) AS completion_direction
 FROM order_models o WHERE o.account_id=@account
 )
 SELECT
 COUNT(*) FILTER(WHERE created_at>=@start AND created_at<@end AND COALESCE(origin,'')<>'carrier_import' AND external_imported_at IS NULL) AS new_orders,
 COUNT(*) FILTER(WHERE packed_at>=@start AND packed_at<@end AND COALESCE(origin,'')<>'pos') AS packed_today,
 COUNT(*) FILTER(WHERE dispatch_handoff_at>=@start AND dispatch_handoff_at<@end AND COALESCE(origin,'')<>'pos' AND COALESCE(delivery_courier,'')<>'Store Pickup') AS sent_today,
 COUNT(*) FILTER(WHERE dispatch_handoff_at>=@start AND dispatch_handoff_at<@end AND delivery_courier='Store Pickup' AND COALESCE(origin,'')<>'pos') AS pickup_today,
 COUNT(*) FILTER(WHERE COALESCE(origin,'')<>'pos' AND fulfillment_status NOT IN ('cancelled','returned','delivered','shipping') AND payment_status<>'refunded' AND dispatch_handoff_at IS NULL AND packed_at IS NULL AND NOT (delivery_courier='Anousith Express' AND COALESCE(carrier_sync_state,'')='synced' AND COALESCE(carrier_tracking_status,'') IN ('ORIGIN_BRANCH_RECEIVED_FORWARD','TRANSIT_TO_DEST_BRANCH','DEST_BRANCH_RECEIVED_FORWARD','COMPLETED','DEST_BRANCH_RECEIVED_BACKWARD','TRANSIT_TO_ORIGIN_BRANCH','ORIGIN_BRANCH_RECEIVED_BACKWARD','RETURN_COMPLETED'))) AS await_packing,
 COUNT(*) FILTER(WHERE COALESCE(origin,'')<>'pos' AND fulfillment_status NOT IN ('cancelled','returned','delivered','shipping') AND payment_status<>'refunded' AND dispatch_handoff_at IS NULL AND packed_at IS NOT NULL AND NOT (delivery_courier='Anousith Express' AND COALESCE(carrier_sync_state,'')='synced' AND COALESCE(carrier_tracking_status,'') IN ('ORIGIN_BRANCH_RECEIVED_FORWARD','TRANSIT_TO_DEST_BRANCH','DEST_BRANCH_RECEIVED_FORWARD','COMPLETED','DEST_BRANCH_RECEIVED_BACKWARD','TRANSIT_TO_ORIGIN_BRANCH','ORIGIN_BRANCH_RECEIVED_BACKWARD','RETURN_COMPLETED'))) AS packed_awaiting_handoff,
 COUNT(*) FILTER(WHERE carrier_link_valid AND carrier_tracking_status='REQUESTED') AS carrier_awaiting,
 COUNT(*) FILTER(WHERE carrier_link_valid AND carrier_tracking_status IN ('TRANSIT_TO_DEST_BRANCH','TRANSIT_TO_ORIGIN_BRANCH','DEST_BRANCH_RECEIVED_FORWARD','ORIGIN_BRANCH_RECEIVED_BACKWARD','DEST_BRANCH_RECEIVED_BACKWARD','ORIGIN_BRANCH_RECEIVED_FORWARD')) AS carrier_branch_received,
 COUNT(*) FILTER(WHERE carrier_link_valid AND carrier_tracking_status='ORIGIN_BRANCH_RECEIVED_FORWARD') AS carrier_origin,
 COUNT(*) FILTER(WHERE carrier_link_valid AND carrier_tracking_status='TRANSIT_TO_DEST_BRANCH') AS carrier_transit,
 COUNT(*) FILTER(WHERE carrier_link_valid AND carrier_tracking_status='DEST_BRANCH_RECEIVED_FORWARD') AS carrier_destination,
 COUNT(*) FILTER(WHERE carrier_link_valid AND carrier_tracking_status='COMPLETED' AND completion_direction=0 AND fulfillment_status='delivered') AS carrier_delivered,
 COUNT(*) FILTER(WHERE carrier_link_valid AND (carrier_tracking_status IN ('DEST_BRANCH_RECEIVED_BACKWARD','TRANSIT_TO_ORIGIN_BRANCH','ORIGIN_BRANCH_RECEIVED_BACKWARD','RETURN_COMPLETED') OR (carrier_tracking_status='COMPLETED' AND completion_direction=1 AND fulfillment_status='returned'))) AS carrier_returning,
 COUNT(*) FILTER(WHERE delivery_courier='Anousith Express' AND (carrier_sync_state='synced' OR (fulfillment_status IN ('delivered','returned') AND COALESCE(origin,'')<>'carrier_import' AND external_imported_at IS NULL))
  AND (NOT COALESCE(carrier_link_valid,false) OR (carrier_tracking_status='COMPLETED' AND NOT COALESCE((completion_direction=0 AND fulfillment_status='delivered') OR (completion_direction=1 AND fulfillment_status='returned'),false)) OR COALESCE(carrier_tracking_status,'') NOT IN ('REQUESTED','ORIGIN_BRANCH_RECEIVED_FORWARD','TRANSIT_TO_DEST_BRANCH','DEST_BRANCH_RECEIVED_FORWARD','COMPLETED','DEST_BRANCH_RECEIVED_BACKWARD','TRANSIT_TO_ORIGIN_BRANCH','ORIGIN_BRANCH_RECEIVED_BACKWARD','RETURN_COMPLETED'))) AS carrier_review
 FROM evidence
 `, map[string]any{"account": account, "start": start, "end": end}).Scan(out).Error
	out.Date = start.Format(time.DateOnly)
	return err
}
