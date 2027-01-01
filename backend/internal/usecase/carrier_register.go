package usecase

import (
	"context"
	"encoding/json"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

// CarrierRegister reads actual merchant-scoped carrier evidence independently of
// the local sales date window. An empty inbox cache cannot hide a verified parcel.
type CarrierRegisterRow struct {
	InboxParcel
	ObservedAt     time.Time `json:"observedAt"`
	ParentTracking string    `json:"parentTracking,omitempty"`
}
type CarrierRegisterResult struct {
	Rows      []CarrierRegisterRow `json:"rows"`
	Partial   bool                 `json:"partial"`
	FetchedAt *time.Time           `json:"fetchedAt,omitempty"`
}

func (u *Anousith) CarrierRegister(ctx context.Context, a string) (CarrierRegisterResult, error) {
	g := u.db.WithContext(ctx)
	c, _, e := u.session(g, a)
	if e != nil {
		return CarrierRegisterResult{}, e
	}
	out := CarrierRegisterResult{Rows: []CarrierRegisterRow{}}
	h, e := u.readHistory(g, a, c.Revision)
	if e != nil {
		return out, e
	}
	out.Partial = h.State != "complete"
	var snapshots []db.CarrierParcelSnapshot
	if e = g.Where("account_id=? AND provider=? AND merchant=? AND revision=?", a, "Anousith Express", c.Merchant, c.Revision).Order("last_seen_at DESC, parcel_id DESC").Limit(5001).Find(&snapshots).Error; e != nil {
		return out, e
	}
	if len(snapshots) > 5000 {
		snapshots = snapshots[:5000]
		out.Partial = true
	}
	var links []db.AnousithShipment
	if e = g.Where("account_id=? AND merchant=?", a, c.Merchant).Find(&links).Error; e != nil {
		return out, e
	}
	var refs []inboxOrderRef
	if e = g.Model(&db.OrderModel{}).Select("id", "order_number", "origin", "delivery_courier", "delivery_tracking", "carrier_parcel_id", "carrier_merchant", "carrier_submitted_at").Where("account_id=? AND carrier_merchant=? AND delivery_courier=?", a, c.Merchant, "Anousith Express").Scan(&refs).Error; e != nil {
		return out, e
	}
	refByID := map[string]*inboxOrderRef{}
	for i := range refs {
		refByID[refs[i].ID] = &refs[i]
	}
	byTracking := map[string]db.AnousithShipment{}
	for _, v := range links {
		byTracking[v.Tracking] = v
	}
	var children []db.CarrierRedispatch
	if e = g.Where("account_id=? AND merchant=?", a, c.Merchant).Find(&children).Error; e != nil {
		return out, e
	}
	childByTrack := map[string]db.CarrierRedispatch{}
	for _, v := range children {
		childByTrack[v.Tracking] = v
	}
	seen := map[string]bool{}
	for _, s := range snapshots {
		var p carrier.MerchantParcel
		if json.Unmarshal(s.Data, &p) != nil || p.Customer.ID.String() != c.Merchant || p.ID.String() != s.ParcelID || p.TrackingID != s.Tracking || p.RequestedOnly || p.StatusOnly || !numericHistoryTracking.MatchString(p.TrackingID) {
			out.Partial = true
			continue
		}
		row := CarrierRegisterRow{InboxParcel: InboxParcel{MerchantParcel: p, BillSource: "carrier_unlinked"}, ObservedAt: s.LastSeenAt}
		row.Customer.ID = ""
		if link := byTracking[p.TrackingID]; link.OrderID != "" {
			ref := refByID[link.OrderID]
			if ref != nil && ref.CarrierParcelID == s.ParcelID && ref.DeliveryTracking == p.TrackingID {
				row.LinkedOrderID = ref.ID
				row.LinkedOrderNumber = ref.OrderNumber
				row.BillSource = carrierBillSource(p, ref, c.Merchant, ref.ID)
				if link.CarrierStatus != "" && link.UpdatedAt.After(row.ObservedAt) {
					row.ItemStatus = link.CarrierStatus
					row.ObservedAt = link.UpdatedAt
				}
			}
		} else if child := childByTrack[p.TrackingID]; child.ID != "" && child.ParcelID == s.ParcelID {
			if ref := refByID[child.OrderID]; ref != nil {
				row.LinkedOrderID = ref.ID
				row.LinkedOrderNumber = ref.OrderNumber
				row.BillSource = "carrier_replacement"
				row.ParentTracking = child.ParentTracking
				if child.LastCheckedAt != nil && child.LastCheckedAt.After(row.ObservedAt) && child.CurrentStatus != "" {
					row.ItemStatus = child.CurrentStatus
					row.ObservedAt = *child.LastCheckedAt
				}
			}
		}
		// Never infer a return from the shop's fulfillment status.
		seen[p.TrackingID] = true
		out.Rows = append(out.Rows, row)
		if out.FetchedAt == nil || row.ObservedAt.After(*out.FetchedAt) {
			v := row.ObservedAt
			out.FetchedAt = &v
		}
	}
	// Newly booked genuine carrier IDs may precede the next full history refresh.
	// Display only exact registry status, not local order-derived parcel fields.
	for _, link := range links {
		ref := refByID[link.OrderID]
		if seen[link.Tracking] || ref == nil || ref.DeliveryTracking != link.Tracking || ref.CarrierParcelID == "" || !numericHistoryTracking.MatchString(link.Tracking) || link.CarrierStatus == "" {
			continue
		}
		p := carrier.MerchantParcel{ID: json.Number(ref.CarrierParcelID), TrackingID: link.Tracking, ItemStatus: link.CarrierStatus, StatusOnly: true}
		out.Rows = append(out.Rows, CarrierRegisterRow{InboxParcel: InboxParcel{MerchantParcel: p, LinkedOrderID: ref.ID, LinkedOrderNumber: ref.OrderNumber, BillSource: carrierBillSource(p, ref, c.Merchant, ref.ID)}, ObservedAt: link.UpdatedAt})
		out.Partial = true
	}
	var current db.AnousithConnection
	if e = g.Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, c.Revision, c.Merchant).Take(&current).Error; e != nil {
		return CarrierRegisterResult{}, carrier.Unauthorized
	}
	return out, nil
}
