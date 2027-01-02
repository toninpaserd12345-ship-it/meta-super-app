package usecase

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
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
	Review             int      `json:"review"`
	ActualFreight      float64  `json:"actualFreight"`
	ActualFreightKnown int      `json:"actualFreightKnown"`
	EstimatedFreight   float64  `json:"estimatedFreight"`
	CODOutstanding     float64  `json:"codOutstanding"`
	CODReview          float64  `json:"codReview"`
	CODRecordedNetLAK  int64    `json:"codRecordedNetLak"`
	ReturnRate         *float64 `json:"returnRate,omitempty"`
}
type CarrierObservationSummary struct {
	Provider              string     `json:"provider"`
	Observations          int        `json:"observations"`
	Delivered             int        `json:"delivered"`
	Returned              int        `json:"returned"`
	Unlinked              int        `json:"unlinked"`
	AverageDeliveryDays   *float64   `json:"averageDeliveryDays,omitempty"`
	DeliveryTimesKnown    int        `json:"deliveryTimesKnown"`
	LastSync              *time.Time `json:"lastSync,omitempty"`
	MissingAcceptanceDate int        `json:"missingAcceptanceDate"`
	InvalidRows           int        `json:"invalidRows"`
}
type CarrierPerformanceResult struct {
	Rows              []CarrierPerformanceRow     `json:"rows"`
	Observations      []CarrierObservationSummary `json:"observations"`
	From              string                      `json:"from"`
	Through           string                      `json:"through"`
	ObservationStatus string                      `json:"observationStatus"`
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
	var out CarrierPerformanceResult
	err := u.db.WithContext(ctx).Transaction(func(g *gorm.DB) error {
		var e error
		out, e = carrierPerformanceSnapshot(g, a, from, through, time.Now())
		return e
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return out, err
}
func carrierPerformanceSnapshot(g *gorm.DB, a, from, through string, now time.Time) (CarrierPerformanceResult, error) {
	out := CarrierPerformanceResult{Rows: []CarrierPerformanceRow{}, Observations: []CarrierObservationSummary{}, From: from, Through: through, ObservationStatus: "not_connected"}
	zone := time.FixedZone("ICT", 7*3600)
	st, e := time.ParseInLocation(time.DateOnly, from, zone)
	if e != nil {
		return out, ErrMoneyEvidence
	}
	end, e := time.ParseInLocation(time.DateOnly, through, zone)
	if e != nil || end.Before(st) || end.After(st.AddDate(0, 0, 365)) || through > now.In(zone).Format(time.DateOnly) {
		return out, ErrMoneyEvidence
	}
	end = end.AddDate(0, 0, 1)
	var orders []db.OrderModel
	if e = g.Where("account_id=? AND created_at>=? AND created_at<?", a, st, end).Where(customerInsightOwnedSQL).Limit(10001).Find(&orders).Error; e != nil {
		return out, e
	}
	if len(orders) > 10000 {
		return out, ErrMoneyEvidence
	}
	if e := attachCarrierFollowups(g, a, orders, now); e != nil {
		return out, e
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
		status := carrierReportFulfillment(o)
		switch status {
		case "review":
			r.Review++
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
			if status == "review" {
				r.CODReview += max(0, o.CODAmount-float64(o.CODRecordedGrossLAK))
			}
			if status == "delivered" {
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
	err := g.Where("account_id=? AND ciphertext IS NOT NULL", a).Take(&session).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return out, err
	}
	if err == nil && !session.ExpiresAt.IsZero() && !session.ExpiresAt.After(now) {
		out.ObservationStatus = "expired"
	}
	if err == nil && (session.ExpiresAt.IsZero() || session.ExpiresAt.After(now)) {
		out.ObservationStatus = "observed"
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
			if e = json.Unmarshal(p.Data, &row); e != nil || row.Customer.ID.String() != session.Merchant || row.TrackingID != p.Tracking {
				obs.InvalidRows++
				continue
			}
			origin, ok := parseCarrierDate(row.OriginReceiveDate)
			if !ok || origin.After(now) {
				obs.MissingAcceptanceDate++
				continue
			}
			if origin.Before(st) || !origin.Before(end) {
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
			switch carrierParcelFulfillment(row, "") {
			case "":
				obs.InvalidRows++
			case "returned":
				obs.Returned++
			case "delivered":
				obs.Delivered++
				if d, ok := parseCarrierDate(row.SendCompleteDate); ok && !d.Before(origin) && !d.After(now) {
					totalDays += d.Sub(origin).Hours() / 24
					obs.DeliveryTimesKnown++
				}
			}
		}
		if obs.DeliveryTimesKnown > 0 {
			v := totalDays / float64(obs.DeliveryTimesKnown)
			obs.AverageDeliveryDays = &v
		}
		if obs.InvalidRows > 0 || obs.MissingAcceptanceDate > 0 {
			out.ObservationStatus = "partial"
		}
		out.Observations = append(out.Observations, obs)
	}
	return out, nil
}
