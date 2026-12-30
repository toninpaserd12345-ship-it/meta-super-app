package usecase

import (
	"context"
	"errors"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"net/url"
	"strings"
)

// ShipmentAdapter imports carrier evidence for a locked, workspace-scoped order.
// This interface performs no network I/O inside the order transaction.
type ShipmentAdapter interface {
	Apply(database.OrderModel, UpdateOrderStatusInput, map[string]any) error
}
type manualCarrier struct{}

func applyShipment(adapter ShipmentAdapter, order database.OrderModel, in UpdateOrderStatusInput, updates map[string]any) error {
	if adapter == nil {
		return errors.New("carrier unavailable")
	}
	return adapter.Apply(order, in, updates)
}
func (manualCarrier) Apply(order database.OrderModel, in UpdateOrderStatusInput, updates map[string]any) error {
	if in.LabelURL != nil {
		link, e := url.Parse(*in.LabelURL)
		if *in.LabelURL != "" && (e != nil || link.Scheme != "https" || link.Hostname() == "" || link.User != nil) {
			return errors.New("invalid label")
		}
		updates["label_url"] = *in.LabelURL
	}
	if in.CODTransferStatus != nil && (*in.CODTransferStatus == "settled" || *in.CODTransferStatus == "transferred") {
		status := order.FulfillmentStatus
		if in.FulfillmentStatus != nil {
			status = *in.FulfillmentStatus
		}
		if status != "delivered" && order.CODTransferStatus != "settled" && order.CODTransferStatus != "transferred" {
			return errors.New("settlement requires delivery")
		}
	}
	if in.CODTransferStatus != nil && (!order.IsCOD || (*in.CODTransferStatus != "pending" && *in.CODTransferStatus != "settled" && *in.CODTransferStatus != "transferred")) {
		return errors.New("invalid settlement")
	}
	if in.DeliveryCourier != nil {
		updates["delivery_courier"] = strings.TrimSpace(*in.DeliveryCourier)
	}
	if in.DeliveryTracking != nil {
		updates["delivery_tracking"] = strings.TrimSpace(*in.DeliveryTracking)
	}

	carrier, tracking := order.DeliveryCourier, order.DeliveryTracking
	if in.DeliveryCourier != nil {
		carrier = strings.TrimSpace(*in.DeliveryCourier)
	}
	if in.DeliveryTracking != nil {
		tracking = strings.TrimSpace(*in.DeliveryTracking)
	}
	// A carrier tracking number is written by verified synchronization only.
	// Existing unverified legacy values may be explicitly cleared, never replaced.
	if carrier == "Anousith Express" && tracking != "" && (tracking != order.DeliveryTracking || order.DeliveryCourier != carrier) {
		return errors.New("verify Anousith tracking before saving")
	}
	if in.FulfillmentStatus != nil && *in.FulfillmentStatus == "shipping" && (carrier == "" || tracking == "") {
		return errors.New("carrier and tracking required")
	}
	if len(carrier) > 100 || len(tracking) > 255 {
		return errors.New("invalid shipment")
	}
	return nil
}

// ShipmentBookingAdapter defines the external carrier booking contract.
// Implementations own their provider sessions, payload and durable idempotency.
type ShipmentBookingAdapter interface {
	CreateShipment(context.Context, string, string) (CarrierCreateResult, error)
	CheckShipment(context.Context, string, string) (CarrierCreateResult, error)
}

var ErrCarrierUnsupported = errors.New("carrier does not support automatic booking")

type ShipmentBookings map[string]ShipmentBookingAdapter

func (r ShipmentBookings) Book(ctx context.Context, order database.OrderModel, checkOnly bool) (CarrierCreateResult, error) {
	adapter := r[strings.TrimSpace(order.DeliveryCourier)]
	if adapter == nil {
		return CarrierCreateResult{}, ErrCarrierUnsupported
	}
	if checkOnly {
		return adapter.CheckShipment(ctx, order.AccountID, order.ID)
	}
	return adapter.CreateShipment(ctx, order.AccountID, order.ID)
}

type CarrierCreateResult struct {
	State    string `json:"state"`
	ParcelID string `json:"parcelId,omitempty"`
	Tracking string `json:"trackingId,omitempty"`
}
