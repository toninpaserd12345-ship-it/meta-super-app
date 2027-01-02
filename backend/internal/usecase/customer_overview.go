package usecase

import (
	"context"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"sort"
	"time"
)

type CustomerContactSummary struct {
	Phone                 string    `json:"phone"`
	LatestName            string    `json:"latestName"`
	Currency              string    `json:"currency"`
	Orders                int       `json:"orders"`
	Delivered             int       `json:"delivered"`
	Returned              int       `json:"returned"`
	Pending               int       `json:"pending"`
	Review                int       `json:"review"`
	OrderedTotal          float64   `json:"orderedTotal"`
	RecordedReceiptsMinor *int64    `json:"recordedReceiptsMinor,omitempty"`
	RecordedCODNetLAK     *int64    `json:"recordedCodNetLak,omitempty"`
	LastOrderAt           time.Time `json:"lastOrderAt"`
	Channels              []string  `json:"channels"`
}
type CustomerOverview struct {
	Rows     []CustomerContactSummary `json:"rows"`
	From     string                   `json:"from"`
	Through  string                   `json:"through"`
	Complete bool                     `json:"complete"`
}

// Contact groups by exact normalized phone and currency, not an identity merge.
// The date range is an order cohort, not actual payment dates.
func (u *Orders) CustomerOverview(ctx context.Context, a, from, through string, includeFinance ...bool) (CustomerOverview, error) {
	result := CustomerOverview{Rows: []CustomerContactSummary{}, From: from, Through: through, Complete: true}
	zone := time.FixedZone("ICT", 7*3600)
	st, e := time.ParseInLocation(time.DateOnly, from, zone)
	if e != nil {
		return result, ErrHistoryPhone
	}
	end, e := time.ParseInLocation(time.DateOnly, through, zone)
	if e != nil || end.Before(st) || end.After(st.AddDate(0, 0, 365)) {
		return result, ErrHistoryPhone
	}
	end = end.AddDate(0, 0, 1)
	scope, e := requestWarehouseScope(ctx, u.db, a, false)
	if e != nil {
		return result, e
	}
	finance := len(includeFinance) > 0 && includeFinance[0] && !scope.Restricted
	g := u.db.WithContext(ctx)
	var orders []db.OrderModel
	if e = scope.Apply(g.Model(&db.OrderModel{}), "", "warehouse_id").Select("id,account_id,customer_name,customer_phone,customer_platform,origin,external_imported_at,currency,total_amount,fulfillment_status,payment_status,cod_recorded_net_lak,delivery_courier,delivery_tracking,carrier_sync_state,carrier_merchant,carrier_parcel_id,carrier_tracking_status,created_at").Where("account_id=? AND created_at>=? AND created_at<?", a, st, end).Order("created_at DESC,id DESC").Limit(10001).Find(&orders).Error; e != nil {
		return result, e
	}
	if len(orders) > 10000 {
		orders = orders[:10000]
		result.Complete = false
	}
	if e := attachCarrierFollowups(g, a, orders, time.Now()); e != nil {
		return result, e
	}
	ids := make([]string, 0, len(orders))
	for _, o := range orders {
		ids = append(ids, o.ID)
	}
	paid := map[string]int64{}
	if finance && len(ids) > 0 {
		var money []struct {
			OrderID string
			Kind    string
			Amount  int64
		}
		if e = g.Model(&db.MoneyEvent{}).Where("account_id=? AND order_id IN ?", a, ids).Select("order_id,kind,SUM(amount_minor) AS amount").Group("order_id,kind").Scan(&money).Error; e != nil {
			return result, e
		}
		for _, r := range money {
			if r.Kind == "receipt" {
				paid[r.OrderID] += r.Amount
			} else if r.Kind == "refund" {
				paid[r.OrderID] -= r.Amount
			}
		}
	}
	groups := map[[2]string]*CustomerContactSummary{}
	for _, o := range orders {
		aliases := historyPhoneAliases(o.CustomerPhone)
		if len(aliases) == 0 {
			continue
		}
		key := [2]string{aliases[0], o.Currency}
		if groups[key] == nil {
			groups[key] = &CustomerContactSummary{Phone: aliases[0], LatestName: o.CustomerName, Currency: o.Currency, LastOrderAt: o.CreatedAt, Channels: []string{}}
		}
		r := groups[key]
		r.Orders++
		status := carrierReportFulfillment(o)
		switch status {
		case "review":
			r.Review++
		case "delivered":
			r.Delivered++
		case "returned":
			r.Returned++
		case "cancelled":
		default:
			r.Pending++
		}
		if status != "review" && o.FulfillmentStatus != "cancelled" && o.FulfillmentStatus != "returned" && o.PaymentStatus != "refunded" {
			r.OrderedTotal += o.TotalAmount
		}
		if finance {
			if r.RecordedReceiptsMinor == nil {
				v := int64(0)
				r.RecordedReceiptsMinor = &v
			}
			*r.RecordedReceiptsMinor += paid[o.ID]
			if o.Currency == "LAK" {
				if r.RecordedCODNetLAK == nil {
					v := int64(0)
					r.RecordedCODNetLAK = &v
				}
				*r.RecordedCODNetLAK += o.CODRecordedNetLAK
			}
		}
		channel := o.CustomerPlatform
		if channel == "" {
			channel = o.Origin
		}
		if channel != "" {
			exists := false
			for _, x := range r.Channels {
				if x == channel {
					exists = true
					break
				}
			}
			if !exists {
				r.Channels = append(r.Channels, channel)
			}
		}
	}
	for _, r := range groups {
		result.Rows = append(result.Rows, *r)
	}
	sort.Slice(result.Rows, func(i, j int) bool {
		if result.Rows[i].LastOrderAt.Equal(result.Rows[j].LastOrderAt) {
			return result.Rows[i].Phone < result.Rows[j].Phone
		}
		return result.Rows[i].LastOrderAt.After(result.Rows[j].LastOrderAt)
	})
	return result, nil
}
