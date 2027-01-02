package usecase

import (
	"context"
	"math"
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

type FunnelContact struct{ PageID, SenderID, Platform string }
type ChannelFunnel struct {
	Channel                string `json:"channel"`
	Conversations          int    `json:"conversations"`
	ConvertedConversations int    `json:"convertedConversations"`
	Orders                 int    `json:"orders"`
	Delivered              int    `json:"delivered"`
	Settled                int    `json:"settled"`
}
type FunnelEvidence struct {
	Rows             []ChannelFunnel `json:"rows"`
	Unanswered30Days *int64          `json:"unanswered30Days,omitempty"`
}
type localFunnelSource interface {
	InboundContacts(context.Context, string, time.Time, time.Time) ([]FunnelContact, error)
	UnansweredCount(context.Context, string, time.Time) (int64, error)
}

// Match only exact workspace/page/sender/channel evidence. Date window is
// the message AND order-creation cohort; settlement status is evidence to date.
func (u *Orders) channelFunnel(ctx context.Context, account string, f OwnerOverviewFilter, now time.Time) (*FunnelEvidence, error) {
	if u.stream == nil {
		return nil, nil
	}
	source, ok := u.stream.repo.(localFunnelSource)
	if !ok {
		return nil, nil
	}
	start, end, err := ownerWindow(f, now)
	if err != nil {
		return nil, err
	}
	contacts, err := source.InboundContacts(ctx, account, start, end)
	if err != nil {
		return nil, err
	}
	result := &FunnelEvidence{Rows: []ChannelFunnel{}}
	unanswered, err := source.UnansweredCount(ctx, account, now.AddDate(0, 0, -30))
	if err == nil {
		result.Unanswered30Days = &unanswered
	}
	if len(contacts) > 10000 {
		return result, ErrOwnerOverviewRange
	}
	known := map[FunnelContact]bool{}
	rows := map[string]*ChannelFunnel{}
	for _, ch := range []string{"facebook", "instagram", "whatsapp"} {
		if f.Channel == "" || f.Channel == ch {
			rows[ch] = &ChannelFunnel{Channel: ch}
		}
	}
	for _, contact := range contacts {
		if r := rows[contact.Platform]; r != nil && !known[contact] {
			known[contact] = true
			r.Conversations++
		}
	}
	q := u.db.WithContext(ctx).Where("account_id=? AND created_at>=? AND created_at<? AND currency=? AND fulfillment_status<>'cancelled'", account, start, end, f.Currency)
	if f.Warehouse != "" {
		q = q.Where("warehouse_id=?", f.Warehouse)
	}
	if f.Channel != "" {
		q = q.Where("customer_platform=?", f.Channel)
	}
	var orders []db.OrderModel
	if err = q.Limit(10001).Find(&orders).Error; err != nil {
		return nil, err
	}
	if len(orders) > 10000 {
		return nil, ErrOwnerOverviewRange
	}
	if err := attachCarrierFollowups(u.db.WithContext(ctx), account, orders, now); err != nil {
		return nil, err
	}
	converted := map[FunnelContact]bool{}
	ids := []string{}
	for _, o := range orders {
		if known[FunnelContact{o.PageID, o.SenderID, o.CustomerPlatform}] {
			ids = append(ids, o.ID)
		}
	}
	type cash struct {
		OrderID string
		Net     int64
	}
	funds := map[string]int64{}
	if len(ids) > 0 {
		var values []cash
		if err = u.db.WithContext(ctx).Model(&db.MoneyEvent{}).Where("account_id=? AND order_id IN ? AND kind IN ('receipt','refund')", account, ids).Select("order_id, SUM(CASE WHEN kind='receipt' THEN amount_minor ELSE -amount_minor END) AS net").Group("order_id").Scan(&values).Error; err != nil {
			return nil, err
		}
		for _, v := range values {
			funds[v.OrderID] = v.Net
		}
	}
	for _, o := range orders {
		k := FunnelContact{o.PageID, o.SenderID, o.CustomerPlatform}
		if !known[k] {
			continue
		}
		r := rows[k.Platform]
		r.Orders++
		if !converted[k] {
			r.ConvertedConversations++
			converted[k] = true
		}
		if carrierReportFulfillment(o) != "delivered" || o.PaymentStatus == "refunded" || o.CODMerchantAdvanceLAK > 0 {
			continue
		}
		r.Delivered++
		paid := false
		if o.IsCOD {
			paid = o.Currency == "LAK" && o.CODAmount > 0 && float64(o.CODRecordedGrossLAK) >= o.CODAmount
		} else {
			paid = o.TotalAmount > 0 && funds[o.ID] >= int64(math.Round(o.TotalAmount*float64(monetaryScale(o.Currency))))
		}
		if paid {
			r.Settled++
		}
	}
	for _, ch := range []string{"facebook", "instagram", "whatsapp"} {
		if row := rows[ch]; row != nil {
			result.Rows = append(result.Rows, *row)
		}
	}
	return result, nil
}
