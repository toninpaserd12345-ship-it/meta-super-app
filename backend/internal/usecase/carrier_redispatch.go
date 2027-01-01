package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrRedispatch = errors.New("invalid or conflicting carrier redispatch evidence")

type RedispatchItemInput struct {
	OrderItemID string `json:"orderItemId"`
	Quantity    int    `json:"quantity"`
}
type RedispatchInput struct {
	Tracking   string                `json:"tracking"`
	Confirmed  bool                  `json:"confirmed"`
	ObservedAt time.Time             `json:"observedAt"`
	Items      []RedispatchItemInput `json:"items"`
}

func redispatchAllocated(tx *gorm.DB, account, item string) (int64, error) {
	var n int64
	err := tx.Model(&db.CarrierRedispatchItem{}).Where("account_id=? AND order_item_id=?", account, item).Select("COALESCE(SUM(quantity),0)").Scan(&n).Error
	return n, err
}
func carrierReturnEvidence(o db.OrderModel, link db.AnousithShipment) bool {
	if o.CarrierSubmittedAt == nil || o.Origin == "carrier_import" || o.ExternalImportedAt != nil || o.DeliveryCourier != "Anousith Express" || o.CarrierSyncState != "synced" || o.CarrierParcelID == "" || !numericHistoryTracking.MatchString(o.DeliveryTracking) || link.AccountID != o.AccountID || link.OrderID != o.ID || link.Tracking != o.DeliveryTracking || link.Merchant != o.CarrierMerchant || link.CarrierStatus != o.CarrierTrackingStatus {
		return false
	}
	switch link.CarrierStatus {
	case "DEST_BRANCH_RECEIVED_BACKWARD", "TRANSIT_TO_ORIGIN_BRANCH", "ORIGIN_BRANCH_RECEIVED_BACKWARD":
		return true
	case "COMPLETED":
		return o.FulfillmentStatus == "returned"
	}
	return false
}

// An actual carrier-held forward parcel may also be split by the carrier.
// Explicit staff attestation associates evidence only; no original order,
// stock or finance mutation happens here. Completed forward delivery is excluded.
func carrierRedispatchEvidence(o db.OrderModel, link db.AnousithShipment) bool {
	if carrierReturnEvidence(o, link) {
		return true
	}
	if o.CarrierSubmittedAt == nil || o.Origin == "carrier_import" || o.ExternalImportedAt != nil || o.DeliveryCourier != "Anousith Express" || o.CarrierSyncState != "synced" || o.CarrierParcelID == "" || !numericHistoryTracking.MatchString(o.DeliveryTracking) || link.AccountID != o.AccountID || link.OrderID != o.ID || link.Tracking != o.DeliveryTracking || link.Merchant != o.CarrierMerchant || link.CarrierStatus != o.CarrierTrackingStatus || o.FulfillmentStatus != "shipping" {
		return false
	}
	switch link.CarrierStatus {
	case "ORIGIN_BRANCH_RECEIVED_FORWARD", "TRANSIT_TO_DEST_BRANCH", "DEST_BRANCH_RECEIVED_FORWARD":
		return true
	}
	return false
}

// A shop handoff can be acknowledged by a newly keyed carrier bill instead
// of the original tracking. This permits evidence association only, never
// confirms receipt or changes the old tracking, stock, or COD settlement.
func carrierRekeyEvidence(o db.OrderModel, link db.AnousithShipment) bool {
	return o.DispatchHandoffAt != nil && o.CarrierOriginReceivedAt == nil && o.CarrierSubmittedAt != nil && o.Origin != "carrier_import" && o.ExternalImportedAt == nil && o.DeliveryCourier == "Anousith Express" && o.CarrierSyncState == "synced" && o.CarrierParcelID != "" && numericHistoryTracking.MatchString(o.DeliveryTracking) && link.AccountID == o.AccountID && link.OrderID == o.ID && link.Tracking == o.DeliveryTracking && link.Merchant == o.CarrierMerchant && link.CarrierStatus == o.CarrierTrackingStatus && (link.CarrierStatus == "REQUESTED" || link.CarrierStatus == "LOCKED") && o.FulfillmentStatus != "cancelled" && o.FulfillmentStatus != "delivered" && o.FulfillmentStatus != "returned" && o.CODRecordedGrossLAK == 0
}
func associationKind(o db.OrderModel, link db.AnousithShipment) string {
	if carrierRekeyEvidence(o, link) {
		return "carrier_rekey"
	}
	return "redispatch"
}
func redispatchEligible(tx *gorm.DB, o db.OrderModel, link db.AnousithShipment) bool {
	if carrierRedispatchEvidence(o, link) || carrierRekeyEvidence(o, link) {
		return true
	}
	if o.CarrierSubmittedAt == nil || o.Origin == "carrier_import" || o.ExternalImportedAt != nil || o.DeliveryCourier != "Anousith Express" || o.CarrierSyncState != "synced" || o.CarrierParcelID == "" || !numericHistoryTracking.MatchString(o.DeliveryTracking) || link.AccountID != o.AccountID || link.OrderID != o.ID || link.Tracking != o.DeliveryTracking || link.Merchant != o.CarrierMerchant || link.CarrierStatus != "COMPLETED" || o.CarrierTrackingStatus != "COMPLETED" || o.CODRecordedGrossLAK != 0 {
		return false
	}
	var advances int64
	return tx.Model(&db.CODAdvance{}).Where("account_id=? AND order_id=? AND merchant=? AND tracking=? AND gross_lak>0", o.AccountID, o.ID, o.CarrierMerchant, o.DeliveryTracking).Count(&advances).Error == nil && advances > 0
}
func (u *Anousith) AssociateRedispatch(ctx context.Context, account, actor, orderID string, in RedispatchInput) (db.CarrierRedispatch, error) {
	var out db.CarrierRedispatch
	in.Tracking = strings.TrimSpace(in.Tracking)
	if account == "" || actor == "" || !in.Confirmed || in.ObservedAt.IsZero() || !numericHistoryTracking.MatchString(in.Tracking) || len(in.Items) == 0 || len(in.Items) > 100 {
		return out, ErrRedispatch
	}
	if _, err := uuid.Parse(orderID); err != nil {
		return out, ErrRedispatch
	}
	sort.Slice(in.Items, func(i, j int) bool { return in.Items[i].OrderItemID < in.Items[j].OrderItemID })
	for i, line := range in.Items {
		if _, err := uuid.Parse(line.OrderItemID); err != nil || line.Quantity <= 0 || line.Quantity > 1000000 || i > 0 && line.OrderItemID == in.Items[i-1].OrderItemID {
			return out, ErrRedispatch
		}
	}
	raw, _ := json.Marshal(in)
	hash := sha256.Sum256(raw)
	fp := hex.EncodeToString(hash[:])
	g := u.db.WithContext(ctx)
	err := g.Transaction(func(tx *gorm.DB) error {
		scope, e := requestWarehouseScope(ctx, tx, account, true)
		if e != nil {
			return e
		}
		var order db.OrderModel
		if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", account, orderID).Take(&order).Error; e != nil {
			return ErrRedispatch
		}
		if e = scope.Require(order.WarehouseID); e != nil {
			return e
		}
		if order.DeliveryTracking == in.Tracking || order.CarrierMerchant == "" {
			return ErrRedispatch
		}
		if e = tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "carrier-child:"+account+":"+in.Tracking).Error; e != nil {
			return e
		}
		var existing db.CarrierRedispatch
		e = tx.Preload("Items", "account_id=?", account).Where("account_id=? AND merchant=? AND tracking=?", account, order.CarrierMerchant, in.Tracking).Take(&existing).Error
		if e == nil {
			if existing.OrderID != orderID || existing.Fingerprint != fp {
				return ErrRedispatch
			}
			out = existing
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		var session db.AnousithConnection
		if e = tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND merchant=? AND ciphertext IS NOT NULL", account, order.CarrierMerchant).Take(&session).Error; e != nil {
			return ErrRedispatch
		}
		if !session.ExpiresAt.IsZero() && !session.ExpiresAt.After(time.Now()) {
			return ErrRedispatch
		}
		var parent db.AnousithShipment
		if e = tx.Where("account_id=? AND order_id=?", account, orderID).Take(&parent).Error; e != nil || !redispatchEligible(tx, order, parent) {
			return ErrRedispatch
		}
		// A child already used as a Packdee shipment cannot be allocated again.
		var linked int64
		if e = tx.Model(&db.AnousithShipment{}).Where("account_id=? AND tracking=?", account, in.Tracking).Count(&linked).Error; e != nil {
			return e
		}
		if linked != 0 {
			return ErrRedispatch
		}
		var snapshot db.CarrierParcelSnapshot
		if e = tx.Where("account_id=? AND provider=? AND merchant=? AND tracking=?", account, "Anousith Express", session.Merchant, in.Tracking).Take(&snapshot).Error; e != nil {
			return ErrRedispatch
		}
		if snapshot.Revision != session.Revision || !snapshot.LastSeenAt.Equal(in.ObservedAt) || snapshot.LastSeenAt.Before(time.Now().Add(-24*time.Hour)) || snapshot.LastSeenAt.After(time.Now()) {
			return ErrRedispatch
		}
		var row carrier.MerchantParcel
		if e = json.Unmarshal(snapshot.Data, &row); e != nil || row.Customer.ID.String() != session.Merchant || row.ID.String() != snapshot.ParcelID || row.TrackingID != in.Tracking || snapshot.ParcelID == order.CarrierParcelID || row.RequestedOnly || row.StatusOnly || row.ReceiverName == "" || row.DestinationBranch.Name == "" || carrierFulfillmentEvidence(row.ItemStatus, row.IsBackward != nil && *row.IsBackward == 1, "") == "" {
			return ErrRedispatch
		}
		// Only immutable evidence; no order status or stock mutation on association.
		out = db.CarrierRedispatch{AssociationKind: associationKind(order, parent), ID: uuid.NewString(), AccountID: account, Merchant: session.Merchant, Tracking: in.Tracking, ParcelID: snapshot.ParcelID, OrderID: orderID, ParentTracking: order.DeliveryTracking, ReceiverName: row.ReceiverName, ReceiverPhone: row.ReceiverPhone, DestinationBranch: row.DestinationBranch.Name, DestinationAddress: row.DestinationBranch.Address, Status: row.ItemStatus, ObservedAt: snapshot.LastSeenAt, ActorID: actor, Fingerprint: fp, Items: []db.CarrierRedispatchItem{}}
		for _, line := range in.Items {
			var item db.OrderItemModel
			if e = tx.Where("order_id=? AND id=?", orderID, line.OrderItemID).Take(&item).Error; e != nil {
				return ErrRedispatch
			}
			used, e := redispatchAllocated(tx, account, item.ID)
			if e != nil {
				return e
			}
			var inspected int64
			if e = tx.Model(&db.ReturnInspectionItem{}).Where("account_id=? AND order_item_id=?", account, item.ID).Select("COALESCE(SUM(sellable+damaged+lost),0)").Scan(&inspected).Error; e != nil {
				return e
			}
			if used+inspected+int64(line.Quantity) > int64(item.Quantity) {
				return ErrRedispatch
			}
			out.Items = append(out.Items, db.CarrierRedispatchItem{RedispatchID: out.ID, AccountID: account, OrderItemID: item.ID, Quantity: line.Quantity})
		}
		return tx.Create(&out).Error
	})
	return out, err
}
func (u *Anousith) Redispatches(ctx context.Context, account, orderID string) ([]db.CarrierRedispatch, error) {
	g := u.db.WithContext(ctx)
	scope, e := requestWarehouseScope(ctx, g, account, false)
	if e != nil {
		return nil, e
	}
	var order db.OrderModel
	if e = scope.Apply(g, "", "warehouse_id").Where("id=?", orderID).Take(&order).Error; e != nil {
		return nil, e
	}
	out := []db.CarrierRedispatch{}
	e = g.Preload("Items", "account_id=?", account).Where("account_id=? AND order_id=?", account, orderID).Order("created_at,id").Find(&out).Error
	return out, e
}

// Preview resolves the exact fresh snapshot only. No carrier mutation and no
// phone/name guessing. The write path independently revalidates all evidence.
type RedispatchPreview struct {
	db.CarrierRedispatch
	Details     carrier.MerchantParcel `json:"details"`
	Allocatable map[string]int64       `json:"allocatable"`
}

func (u *Anousith) PreviewRedispatch(ctx context.Context, account, orderID, tracking string) (RedispatchPreview, error) {
	var out RedispatchPreview
	if !numericHistoryTracking.MatchString(tracking) {
		return out, ErrRedispatch
	}
	g := u.db.WithContext(ctx)
	scope, e := requestWarehouseScope(ctx, g, account, false)
	if e != nil {
		return out, e
	}
	var order db.OrderModel
	if e = scope.Apply(g, "", "warehouse_id").Where("id=?", orderID).Take(&order).Error; e != nil {
		return out, e
	}
	if order.DeliveryTracking == tracking {
		return out, ErrRedispatch
	}
	var link db.AnousithShipment
	if e = g.Where("account_id=? AND order_id=?", account, orderID).Take(&link).Error; e != nil || !redispatchEligible(g, order, link) {
		return out, ErrRedispatch
	}
	var session db.AnousithConnection
	if e = g.Where("account_id=? AND merchant=? AND ciphertext IS NOT NULL", account, order.CarrierMerchant).Take(&session).Error; e != nil || !session.ExpiresAt.IsZero() && !session.ExpiresAt.After(time.Now()) {
		return out, ErrRedispatch
	}
	var parcel db.CarrierParcelSnapshot
	if e = g.Where("account_id=? AND provider=? AND merchant=? AND tracking=?", account, "Anousith Express", session.Merchant, tracking).Take(&parcel).Error; e != nil {
		return out, ErrRedispatch
	}
	var row carrier.MerchantParcel
	if parcel.Revision != session.Revision || parcel.LastSeenAt.Before(time.Now().Add(-24*time.Hour)) || parcel.LastSeenAt.After(time.Now()) || json.Unmarshal(parcel.Data, &row) != nil || row.Customer.ID.String() != session.Merchant || row.ID.String() != parcel.ParcelID || row.TrackingID != tracking || row.RequestedOnly || row.StatusOnly || row.ReceiverName == "" || row.DestinationBranch.Name == "" || carrierFulfillmentEvidence(row.ItemStatus, row.IsBackward != nil && *row.IsBackward == 1, "") == "" || parcel.ParcelID == order.CarrierParcelID {
		return out, ErrRedispatch
	}
	var count int64
	if e = g.Model(&db.AnousithShipment{}).Where("account_id=? AND tracking=?", account, tracking).Count(&count).Error; e != nil {
		return out, e
	}
	if count != 0 {
		return out, ErrRedispatch
	}
	if e = g.Model(&db.CarrierRedispatch{}).Where("account_id=? AND merchant=? AND tracking=?", account, session.Merchant, tracking).Count(&count).Error; e != nil {
		return out, e
	}
	if count != 0 {
		return out, ErrRedispatch
	}
	out = RedispatchPreview{CarrierRedispatch: db.CarrierRedispatch{AssociationKind: associationKind(order, link), OrderID: orderID, Tracking: tracking, ParentTracking: order.DeliveryTracking, ParcelID: parcel.ParcelID, ReceiverName: row.ReceiverName, ReceiverPhone: row.ReceiverPhone, DestinationBranch: row.DestinationBranch.Name, DestinationAddress: row.DestinationBranch.Address, Status: row.ItemStatus, ObservedAt: parcel.LastSeenAt}, Details: row, Allocatable: map[string]int64{}}
	var items []db.OrderItemModel
	if e = g.Where("order_id=?", orderID).Find(&items).Error; e != nil {
		return RedispatchPreview{}, e
	}
	for _, item := range items {
		used, e := redispatchAllocated(g, account, item.ID)
		if e != nil {
			return RedispatchPreview{}, e
		}
		var inspected int64
		if e = g.Model(&db.ReturnInspectionItem{}).Where("account_id=? AND order_item_id=?", account, item.ID).Select("COALESCE(SUM(sellable+damaged+lost),0)").Scan(&inspected).Error; e != nil {
			return RedispatchPreview{}, e
		}
		out.Allocatable[item.ID] = max(0, int64(item.Quantity)-used-inspected)
	}
	return out, nil
}
