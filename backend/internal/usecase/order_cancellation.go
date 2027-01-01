package usecase

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrCancellationSeparate = errors.New("cancel order separately from payment and shipment changes")
var ErrCancellationStockEvidence = errors.New("original stock deduction cannot be verified; review stock history before cancelling")
var ErrCancellationHandoff = errors.New("physical fulfillment already started; record return and refund separately")
var ErrCancellationCarrier = errors.New("carrier bill exists or submission is unresolved; reconcile with carrier first")

// Caller holds the order row lock and has verified tenant and warehouse scope.
// This is a local cancellation, not a carrier cancellation or customer refund.
func cancelOrderWithEvidence(tx *gorm.DB, accountID string, order database.OrderModel, actor string) error {
	if carrierHandedOff(order) || order.CarrierOriginReceivedAt != nil || (order.FulfillmentStatus != "pending" && order.FulfillmentStatus != "confirmed") {
		return ErrCancellationHandoff
	}
	if order.CarrierSyncState != "" || order.CarrierSubmittedAt != nil || order.CarrierParcelID != "" || order.DeliveryTracking != "" {
		return ErrCancellationCarrier
	}
	var shipments int64
	if err := tx.Model(&database.AnousithShipment{}).Where("account_id=? AND order_id=?", accountID, order.ID).Count(&shipments).Error; err != nil {
		return err
	}
	if shipments > 0 {
		return ErrCancellationCarrier
	}
	if order.CODMerchantAdvanceLAK > 0 || order.CODRecordedGrossLAK > 0 || order.CODRecordedNetLAK > 0 {
		return ErrRemittanceConflict
	}
	if order.ExternalStockMode != "already_accounted" {
		if err := verifyOrderStockEvidence(tx, accountID, order); err != nil {
			return err
		}

		for _, item := range order.Items {
			var product database.ProductModel
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", accountID, item.ProductID).First(&product).Error; err != nil {
				return err
			}
			var row database.WarehouseStockModel
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND product_id=? AND warehouse_id=?", accountID, item.ProductID, order.WarehouseID).First(&row).Error; err != nil {
				return err
			}
			if err := RestorePurchaseSKUCost(tx, product, row, item, order.Currency, 0, int64(item.Quantity)); err != nil {
				return err
			}
			sku, err := moveLocationSKU(tx, product, row, item.Color, item.Size, int64(item.Quantity))
			if err != nil {
				return err
			}
			if _, err := adjustVariant(tx, product, item.Color, item.Size, item.Quantity); err != nil {
				return err
			}
			fields := map[string]any{"quantity": gorm.Expr("quantity + ?", item.Quantity)}
			if sku != "" {
				fields["sku_stock"] = sku
			}
			if err := tx.Model(&row).Updates(fields).Error; err != nil {
				return err
			}
			if err := tx.Model(&product).Where("quantity IS NOT NULL").Update("quantity", gorm.Expr("quantity + ?", item.Quantity)).Error; err != nil {
				return err
			}
			if err := movement(tx, accountID, item.ProductID, order.WarehouseID, actor, uuid.NewString(), "order_cancelled", order.ID, skuKey(item.Color, item.Size), int64(item.Quantity), row.Quantity+int64(item.Quantity)); err != nil {
				return err
			}
		}
	}
	// Preserve immutable sale/payment/cost history, including paid amounts.
	// Physical returns and real refunds require separate evidence.
	if err := tx.Model(&order).Updates(map[string]any{"fulfillment_status": "cancelled", "updated_at": time.Now()}).Error; err != nil {
		return err
	}
	if actor != "" {
		return tx.Create(&database.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: accountID, ActorID: actor, Action: "order_cancelled", TargetID: order.ID, Detail: "local cancellation; payment and carrier untouched"}).Error
	}
	return nil
}

// Verify the net historical deduction against the current sale lines, including
// zero-net removed SKUs and all immutable amendments. Never restore unsupported stock.
func verifyOrderStockEvidence(tx *gorm.DB, accountID string, order database.OrderModel) error {
	type key struct{ product, sku string }
	expected := map[key]int64{}
	for _, item := range order.Items {
		if item.Quantity <= 0 {
			return ErrCancellationStockEvidence
		}
		expected[key{item.ProductID, skuKey(item.Color, item.Size)}] += int64(item.Quantity)
	}
	if len(expected) == 0 {
		return ErrCancellationStockEvidence
	}
	var original []database.StockMovement
	if err := tx.Where("account_id=? AND note=? AND reason IN ?", accountID, order.ID, []string{"order_created", "order_amended", "order_cancelled"}).Find(&original).Error; err != nil {
		return err
	}
	deducted := map[key]int64{}
	for _, row := range original {
		if row.WarehouseID != order.WarehouseID || row.Reason == "order_cancelled" || row.Delta == 0 || row.Reason == "order_created" && row.Delta >= 0 {
			return ErrCancellationStockEvidence
		}
		deducted[key{row.ProductID, row.SKU}] -= row.Delta
	}
	for k, n := range expected {
		if deducted[k] != n {
			return ErrCancellationStockEvidence
		}
	}
	for k, n := range deducted {
		if expected[k] != n {
			return ErrCancellationStockEvidence
		}
	}
	return nil
}
