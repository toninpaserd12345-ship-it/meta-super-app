package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type OrderPackingInput struct {
	Action       string `json:"action"`
	DispatchDate string `json:"dispatchDate,omitempty"`
	ActorID      string `json:"-"`
}

func carrierHandedOff(o database.OrderModel) bool {
	if o.DispatchHandoffAt != nil {
		return true
	}
	if o.DeliveryCourier != "Anousith Express" {
		return o.DispatchHandoffAt != nil || o.FulfillmentStatus == "shipping" || o.FulfillmentStatus == "delivered"
	}
	if o.CarrierSyncState != "synced" {
		return false
	}
	switch o.CarrierTrackingStatus {
	case "ORIGIN_BRANCH_RECEIVED_FORWARD", "TRANSIT_TO_DEST_BRANCH", "DEST_BRANCH_RECEIVED_FORWARD", "COMPLETED", "DEST_BRANCH_RECEIVED_BACKWARD", "TRANSIT_TO_ORIGIN_BRANCH", "ORIGIN_BRANCH_RECEIVED_BACKWARD", "RETURN_COMPLETED":
		return true
	}
	return false
}

func (u *Orders) UpdateOrderPacking(ctx context.Context, accountID, id string, in OrderPackingInput) (*database.OrderModel, error) {
	if in.ActorID == "" {
		return nil, errors.New("actor required")
	}
	action := strings.TrimSpace(in.Action)
	if action != "schedule" && action != "pack" && action != "unpack" && action != "handoff" {
		return nil, errors.New("invalid action")
	}
	if action == "schedule" {
		date, err := time.Parse(time.DateOnly, in.DispatchDate)
		if err != nil || date.Format(time.DateOnly) != in.DispatchDate {
			return nil, errors.New("invalid dispatch date")
		}
	}
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope, err := requestWarehouseScope(ctx, tx, accountID, true)
		if err != nil {
			return err
		}
		var o database.OrderModel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND account_id=?", id, accountID).First(&o).Error; err != nil {
			return err
		}
		if err := scope.Require(o.WarehouseID); err != nil {
			return err
		}
		if o.Origin == "pos" {
			return errors.New("POS receipt is not a dispatch order")
		}
		if o.FulfillmentStatus == "cancelled" || o.FulfillmentStatus == "returned" || o.PaymentStatus == "refunded" {
			return errors.New("order is closed")
		}
		// An already-completed handoff is immutable. Retry is a no-op, never another audit or shipment.
		if carrierHandedOff(o) {
			if action == "handoff" && (o.DispatchHandoffAt != nil || o.DeliveryCourier != "Anousith Express") {
				return nil
			}
			return errors.New("already handed over")
		}
		now := time.Now()
		updates := map[string]any{}
		switch action {
		case "schedule":
			if o.DispatchDate == in.DispatchDate {
				return nil
			}
			updates["dispatch_date"] = in.DispatchDate
		case "pack":
			if o.PackedAt != nil {
				return nil
			}
			updates["packed_at"] = now
		case "unpack":
			if o.PackedAt == nil {
				return nil
			}
			updates["packed_at"] = nil
		case "handoff":
			if o.DeliveryCourier == "" {
				return errors.New("provider receipt or manual delivery method required")
			}
			if o.PackedAt == nil {
				return errors.New("pack first")
			}
			if o.CODRecordedGrossLAK > 0 {
				return ErrRemittanceConflict
			}
			// For a synced Anousith parcel, pickup from the shop is a local
			// timestamp only. Do not write the provider status or fulfillment.
			if o.DeliveryCourier == "Anousith Express" {
				if o.CarrierSyncState != "synced" || !numericHistoryTracking.MatchString(o.DeliveryTracking) || o.CarrierMerchant == "" || o.CarrierParcelID == "" {
					return errors.New("verified carrier bill required")
				}
				var linked database.AnousithShipment
				if err := tx.Where("account_id=? AND order_id=? AND merchant=? AND tracking=?", accountID, id, o.CarrierMerchant, o.DeliveryTracking).Take(&linked).Error; err != nil {
					return errors.New("verified carrier registry required")
				}
				updates["dispatch_handoff_at"] = now
				break
			}
			if o.CarrierSyncState != "" {
				return errors.New("provider shipment already exists")
			}
			// A legacy provider registry must not be bypassed by a manual carrier label.
			var registered int64
			if err := tx.Model(&database.AnousithShipment{}).Where("account_id=? AND order_id=?", accountID, id).Count(&registered).Error; err != nil {
				return err
			}
			if registered > 0 {
				return errors.New("provider shipment already exists")
			}
			updates["dispatch_handoff_at"] = now
			if o.DeliveryCourier == "Store Pickup" {
				updates["fulfillment_status"] = "delivered"
			} else {
				updates["fulfillment_status"] = "shipping"
			}
		}
		if err := tx.Model(&o).Updates(updates).Error; err != nil {
			return err
		}
		detail := action
		if action == "schedule" {
			detail += " " + in.DispatchDate
		}
		return tx.Create(&database.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: accountID, ActorID: in.ActorID, Action: "order_packing_updated", TargetID: o.ID, Detail: detail}).Error
	})
	if err != nil {
		return nil, err
	}
	return u.GetOrder(ctx, accountID, id)
}
