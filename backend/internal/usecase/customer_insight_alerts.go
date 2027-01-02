package usecase

import (
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

type CustomerInsightAlerts struct {
	PotentialDuplicateTracking int64      `json:"potentialDuplicateTracking"`
	UnlinkedCarrierParcels     *int64     `json:"unlinkedCarrierParcels,omitempty"`
	CarrierSnapshotAt          *time.Time `json:"carrierSnapshotAt,omitempty"`
	CarrierFrom                string     `json:"carrierFrom,omitempty"`
	CarrierThrough             string     `json:"carrierThrough,omitempty"`
	CODWithoutRemittance       int64      `json:"codWithoutRemittance"`
	MissingAdAccountSpend      int64      `json:"missingAdAccountSpend"`
	MissingDirectReceipts      int64      `json:"missingDirectReceipts"`
	EstimatedNegativeBeforeAds int64      `json:"estimatedNegativeBeforeAds"`
	NegativeStockBalances      int64      `json:"negativeStockBalances"`
}

func loadCustomerInsightAlerts(tx *gorm.DB, account string, start, end time.Time, out *CustomerInsightAlerts) error {
	// Tracking and stock scans describe the current workspace. Neither result
	// is evidence of a duplicate carrier charge or an inventory loss.
	if err := tx.Raw(`
		SELECT COUNT(*) FROM (
			SELECT LOWER(TRIM(delivery_courier)), UPPER(TRIM(delivery_tracking)) FROM order_models
			WHERE account_id = ? AND TRIM(delivery_courier) <> '' AND TRIM(delivery_tracking) <> ''
			AND fulfillment_status <> 'cancelled' GROUP BY 1, 2 HAVING COUNT(*) > 1
		) duplicate_groups
	`, account).Scan(&out.PotentialDuplicateTracking).Error; err != nil {
		return err
	}
	if err := tx.Model(&db.WarehouseStockModel{}).Where("account_id = ? AND quantity < 0", account).
		Count(&out.NegativeStockBalances).Error; err != nil {
		return err
	}
	if err := tx.Model(&db.OrderModel{}).
		Where("account_id = ? AND created_at >= ? AND created_at < ? AND fulfillment_status = 'delivered' AND payment_status <> 'refunded' AND is_cod AND currency = 'LAK' AND cod_amount > 0", account, start, end).
		Where(customerInsightOwnedSQL).Where(verifiedDeliveredSQL("order_models")).Where("COALESCE(cod_recorded_gross_lak,0)<cod_amount").
		Count(&out.CODWithoutRemittance).Error; err != nil {
		return err
	}

	if err := tx.Model(&db.OrderModel{}).Where("account_id=? AND created_at>=? AND created_at<? AND fulfillment_status='delivered' AND is_cod=false AND payment_status='paid' AND total_amount>0", account, start, end).Where(customerInsightOwnedSQL).Where(verifiedDeliveredSQL("order_models")).Where("COALESCE((SELECT SUM(amount_minor) FROM money_events e WHERE e.account_id=order_models.account_id AND e.order_id=order_models.id AND e.kind='receipt'),0) < ROUND(total_amount * CASE WHEN currency='LAK' THEN 1 ELSE 100 END)").Count(&out.MissingDirectReceipts).Error; err != nil {
		return err
	}
	if err := tx.Model(&db.OrderModel{}).Where("account_id=? AND created_at>=? AND created_at<? AND fulfillment_status='delivered' AND cost_known=true AND actual_shipping IS NOT NULL AND fees IS NOT NULL AND net_profit_before_ads<0", account, start, end).Where(customerInsightOwnedSQL).Where(verifiedDeliveredSQL("order_models")).Count(&out.EstimatedNegativeBeforeAds).Error; err != nil {
		return err
	}
	period := start.In(ownerZone).Format(time.DateOnly) + "/" + end.In(ownerZone).AddDate(0, 0, -1).Format(time.DateOnly)
	if err := tx.Model(&db.AdAccountObservation{}).Where("account_id=?", account).Where("NOT EXISTS (SELECT 1 FROM insight_snapshots s WHERE s.account_id=? AND s.ad_account=ad_account_observations.ad_account AND s.period=?)", account, period).Count(&out.MissingAdAccountSpend).Error; err != nil {
		return err
	}

	var snapshot db.AnousithInbox
	q := tx.Table("anousith_inboxes i").Select(`i.account_id, i.revision, i."from", i."through", i.fetched_at`).
		Joins("JOIN anousith_connections c ON c.account_id = i.account_id AND c.revision = i.revision").
		Where("i.account_id = ? AND c.ciphertext IS NOT NULL", account).
		Limit(1).Scan(&snapshot)
	if q.Error != nil || q.RowsAffected == 0 {
		return q.Error
	}
	var unlinked int64
	if err := tx.Raw(`
		SELECT COUNT(*) FROM carrier_parcel_snapshots p
		JOIN anousith_connections c ON c.account_id = p.account_id AND c.revision = p.revision AND c.merchant = p.merchant
		WHERE p.account_id = ? AND p.provider = 'Anousith Express' AND p.revision = ? AND p.last_seen_at = ?
		AND NOT EXISTS (
			SELECT 1 FROM anousith_shipments s WHERE s.account_id = p.account_id AND s.merchant = p.merchant AND s.tracking = p.tracking
		)
	`, account, snapshot.Revision, snapshot.FetchedAt).Scan(&unlinked).Error; err != nil {
		return err
	}
	out.CarrierSnapshotAt = &snapshot.FetchedAt
	out.CarrierFrom, out.CarrierThrough = snapshot.From, snapshot.Through
	out.UnlinkedCarrierParcels = &unlinked
	return nil
}
