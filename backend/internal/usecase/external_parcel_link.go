package usecase

import (
	"context"
	"encoding/json"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Explicit association of an Anousith-originated parcel to an EXISTING sale.
// It cannot submit a new parcel, create a sale, cut stock or collect money.
func (u *Anousith) LinkExternalParcel(ctx context.Context, a, orderID, tracking string, confirmed bool) (TrackingResult, error) {
	result := TrackingResult{}
	if !confirmed || a == "" || orderID == "" || tracking == "" || len(tracking) > 100 {
		return result, ErrShipmentConflict
	}
	g := u.db.WithContext(ctx)
	session, _, e := u.session(g, a)
	if e != nil {
		return result, e
	}
	e = g.Transaction(func(tx *gorm.DB) error {
		var current db.AnousithConnection
		if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, session.Revision, session.Merchant).Take(&current).Error; e != nil {
			return carrier.Unauthorized
		}
		var parcel db.CarrierParcelSnapshot
		if e := tx.Where("account_id=? AND provider=? AND merchant=? AND tracking=? AND revision=? AND last_seen_at>?", a, "Anousith Express", session.Merchant, tracking, session.Revision, time.Now().Add(-24*time.Hour)).Take(&parcel).Error; e != nil {
			return carrier.Missing
		}
		var row carrier.MerchantParcel
		if e := json.Unmarshal(parcel.Data, &row); e != nil || row.Customer.ID.String() != session.Merchant || row.ID.String() != parcel.ParcelID || row.TrackingID != tracking {
			return carrier.Missing
		}
		next := carrierParcelFulfillment(row, "")
		if next == "" {
			return carrier.Missing
		}
		var o db.OrderModel
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, orderID).Take(&o).Error; e != nil {
			return ErrShipmentConflict
		}
		if row.RequestedOnly || row.StatusOnly || row.InvalidMonetaryFields || o.DeliveryCourier != "Anousith Express" || o.FulfillmentStatus == "cancelled" || o.PaymentStatus == "refunded" || o.DeliveryTracking != "" && o.DeliveryTracking != tracking || o.CarrierMerchant != "" && o.CarrierMerchant != session.Merchant || o.CarrierParcelID != "" && o.CarrierParcelID != parcel.ParcelID || o.CarrierSyncState != "" && o.CarrierSyncState != "synced" {
			return ErrShipmentConflict
		}
		if anousithSubscriber(row.ReceiverPhone) == "" || anousithSubscriber(row.ReceiverPhone) != anousithSubscriber(o.CustomerPhone) {
			return ErrShipmentConflict
		}
		if row.IsCOD.String() == "1" {
			if !o.IsCOD || o.Currency != "LAK" || row.ItemValueKIP == nil || float64(*row.ItemValueKIP) != o.CODAmount || row.ItemValueTHB != nil && *row.ItemValueTHB != 0 || row.ItemValueUSD != nil && *row.ItemValueUSD != 0 {
				return ErrShipmentConflict
			}
		} else if row.IsCOD.String() != "0" || o.IsCOD {
			return ErrShipmentConflict
		}
		var linked db.AnousithShipment
		existing := tx.Where("account_id=? AND (order_id=? OR tracking=?)", a, o.ID, tracking).Take(&linked)
		if existing.Error == nil {
			if linked.OrderID != o.ID || linked.Tracking != tracking || linked.Merchant != session.Merchant {
				return ErrShipmentConflict
			}
			result = TrackingResult{Status: linked.CarrierStatus, Fulfillment: o.FulfillmentStatus}
			return nil
		}
		if existing.Error != gorm.ErrRecordNotFound {
			return existing.Error
		}
		if o.FulfillmentStatus == "delivered" && next != "delivered" || o.FulfillmentStatus == "returned" && next != "returned" {
			return ErrShipmentConflict
		}
		if e := tx.Create(&db.AnousithShipment{AccountID: a, OrderID: o.ID, Merchant: session.Merchant, Tracking: tracking, CarrierStatus: row.ItemStatus, CompletionDirection: completionDirection(row.ItemStatus, next)}).Error; e != nil {
			return ErrShipmentConflict
		}
		patch := map[string]any{"carrier_parcel_id": parcel.ParcelID, "carrier_merchant": session.Merchant, "carrier_sync_state": "synced", "delivery_tracking": tracking, "carrier_tracking_status": row.ItemStatus, "carrier_tracking_checked_at": time.Now(), "carrier_bill_url": AnousithBillURL(tracking), "fulfillment_status": next}
		setCarrierReceiptDate(patch, o, carrierDateText(row.OriginReceiveDate), time.Now())
		setCarrierDestinationReceiptDate(patch, o, carrierDateText(row.DestReceiveDate), row.DestinationBranch.Name, row.ItemStatus, time.Now())
		if o.CarrierBillNoticeState == "" {
			patch["carrier_bill_notice_state"] = "manual"
		}
		result = TrackingResult{Status: row.ItemStatus, Fulfillment: next}
		return tx.Model(&o).Updates(patch).Error
	})
	return result, e
}
