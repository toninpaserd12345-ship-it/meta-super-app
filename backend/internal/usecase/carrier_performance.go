package usecase

import (
	"context"
	"encoding/json"
	"sort"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

type CarrierPerformanceRow struct {
	Provider           string   `json:"provider"`
	Currency           string   `json:"currency"`
	Orders             int      `json:"orders"`
	Delivered          int      `json:"delivered"`
	Returned           int      `json:"returned"`
	Open               int      `json:"open"`
	ActualFreight      float64  `json:"actualFreight"`
	ActualFreightKnown int      `json:"actualFreightKnown"`
	EstimatedFreight   float64  `json:"estimatedFreight"`
	CODOutstanding     float64  `json:"codOutstanding"`
	CODRecordedNetLAK  int64    `json:"codRecordedNetLak"`
	ReturnRate         *float64 `json:"returnRate,omitempty"`
}
type CarrierObservationSummary struct {
	Provider            string     `json:"provider"`
	Observations        int        `json:"observations"`
	Delivered           int        `json:"delivered"`
	Returned            int        `json:"returned"`
	Unlinked            int        `json:"unlinked"`
	AverageDeliveryDays *float64   `json:"averageDeliveryDays,omitempty"`
	DeliveryTimesKnown  int        `json:"deliveryTimesKnown"`
	LastSync            *time.Time `json:"lastSync,omitempty"`
}
type CarrierPerformanceResult struct {
	Rows         []CarrierPerformanceRow     `json:"rows"`
	Observations []CarrierObservationSummary `json:"observations"`
	From         string                      `json:"from"`
	Through      string                      `json:"through"`
}

func parseCarrierDate(p *string) (time.Time, bool) {
	if p == nil {
		return time.Time{}, false
	}
	zone := time.FixedZone("ICT", 7*3600)
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", time.DateOnly} {
		if t, e := time.ParseInLocation(layout, *p, zone); e == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// Local sale cohort and provider observations use different dates; report
// separately and never sum carrier observations as additional sales.
func (u *Orders) CarrierPerformance(ctx context.Context, a, from, through string) (CarrierPerformanceResult, error) {
	out := CarrierPerformanceResult{Rows: []CarrierPerformanceRow{}, Observations: []CarrierObservationSummary{}, From: from, Through: through}
	zone := time.FixedZone("ICT", 7*3600)
	st, e := time.ParseInLocation(time.DateOnly, from, zone)
	if e != nil {
		return out, ErrMoneyEvidence
	}
	end, e := time.ParseInLocation(time.DateOnly, through, zone)
	if e != nil || end.Before(st) || end.After(st.AddDate(0, 0, 365)) {
		return out, ErrMoneyEvidence
	}
	end = end.AddDate(0, 0, 1)
	g := u.db.WithContext(ctx)
	var orders []db.OrderModel
	if e = g.Where("account_id=? AND created_at>=? AND created_at<?", a, st, end).Limit(10001).Find(&orders).Error; e != nil {
		return out, e
	}
	if len(orders) > 10000 {
		return out, ErrMoneyEvidence
	}
	rows := map[[2]string]*CarrierPerformanceRow{}
	for _, o := range orders {
		if o.FulfillmentStatus == "cancelled" || o.DeliveryCourier == "" || o.DeliveryCourier == "Store Pickup" {
			continue
		}
		key := [2]string{o.DeliveryCourier, o.Currency}
		if rows[key] == nil {
			rows[key] = &CarrierPerformanceRow{Provider: o.DeliveryCourier, Currency: o.Currency}
		}
		r := rows[key]
		r.Orders++
		switch o.FulfillmentStatus {
		case "delivered":
			r.Delivered++
		case "returned":
			r.Returned++
		default:
			r.Open++
		}
		if o.ActualShipping != nil {
			r.ActualFreight += *o.ActualShipping
			r.ActualFreightKnown++
		} else {
			r.EstimatedFreight += o.StoreShippingCost
		}
		if o.IsCOD && o.Currency == "LAK" {
			if o.FulfillmentStatus == "delivered" {
				r.CODOutstanding += max(0, o.CODAmount-float64(o.CODRecordedGrossLAK))
			}
			r.CODRecordedNetLAK += o.CODRecordedNetLAK
		}
	}
	for _, r := range rows {
		if n := r.Delivered + r.Returned; n > 0 {
			x := float64(r.Returned) / float64(n)
			r.ReturnRate = &x
		}
		out.Rows = append(out.Rows, *r)
	}
	sort.Slice(out.Rows, func(i, j int) bool {
		if out.Rows[i].Provider == out.Rows[j].Provider {
			return out.Rows[i].Currency < out.Rows[j].Currency
		}
		return out.Rows[i].Provider < out.Rows[j].Provider
	})
	// Carrier snapshots can include past synced windows. Merchant isolation is
	// based on current valid connection, not all historical merchant records.
	var session db.AnousithConnection
	if err := g.Where("account_id=? AND ciphertext IS NOT NULL", a).Take(&session).Error; err == nil && (session.ExpiresAt.IsZero() || session.ExpiresAt.After(time.Now())) {
		var parcels []db.CarrierParcelSnapshot
		if e = g.Where("account_id=? AND provider=? AND merchant=?", a, "Anousith Express", session.Merchant).Limit(10001).Find(&parcels).Error; e != nil {
			return out, e
		}
		if len(parcels) > 10000 {
			return out, ErrMoneyEvidence
		}
		var links []db.AnousithShipment
		if e = g.Where("account_id=? AND merchant=?", a, session.Merchant).Find(&links).Error; e != nil {
			return out, e
		}
		linked := map[string]bool{}
		for _, l := range links {
			linked[l.Tracking] = true
		}
		obs := CarrierObservationSummary{Provider: "Anousith Express"}
		var totalDays float64
		for _, p := range parcels {
			var row carrier.MerchantParcel
			if e = json.Unmarshal(p.Data, &row); e != nil || row.Customer.ID.String() != session.Merchant {
				return out, carrier.Unavailable
			}
			origin, ok := parseCarrierDate(row.OriginReceiveDate)
			if !ok || origin.Before(st) || !origin.Before(end) {
				continue
			}
			obs.Observations++
			if !linked[row.TrackingID] {
				obs.Unlinked++
			}
			if obs.LastSync == nil || p.LastSeenAt.After(*obs.LastSync) {
				v := p.LastSeenAt
				obs.LastSync = &v
			}
			switch carrierFulfillmentEvidence(row.ItemStatus, row.IsBackward != nil && *row.IsBackward == 1, "") {
			case "returned":
				obs.Returned++
			case "delivered":
				obs.Delivered++
				if d, ok := parseCarrierDate(row.SendCompleteDate); ok && !d.Before(origin) {
					totalDays += d.Sub(origin).Hours() / 24
					obs.DeliveryTimesKnown++
				}
			}
		}
		if obs.DeliveryTimesKnown > 0 {
			v := totalDays / float64(obs.DeliveryTimesKnown)
			obs.AverageDeliveryDays = &v
		}
		out.Observations = append(out.Observations, obs)
	}
	return out, nil
}
