package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

var ErrHistoryPhone = errors.New("enter a complete phone number")

// Explicit Lao aliases, not a suffix search. Never treat a shared number as a
// verified identity or automatically link orders to a recipient.
func historyPhoneAliases(phone string) []string {
	n := compactPhone(phone)
	if !usableContactPhone(n) {
		return nil
	}
	typ, number := "", ""
	switch {
	case strings.HasPrefix(n, "+856"):
		n = n[4:]
	case strings.HasPrefix(n, "00856"):
		n = n[5:]
	case strings.HasPrefix(n, "856") && len(n) > 10:
		n = n[3:]
	}
	switch {
	case len(n) == 11 && strings.HasPrefix(n, "020"):
		typ, number = "20", n[3:]
	case len(n) == 10 && strings.HasPrefix(n, "20"):
		typ, number = "20", n[2:]
	case len(n) == 10 && strings.HasPrefix(n, "030"):
		typ, number = "30", n[3:]
	case len(n) == 9 && strings.HasPrefix(n, "30"):
		typ, number = "30", n[2:]
	case len(n) == 8:
		typ, number = "20", n
	case len(n) == 7:
		typ, number = "30", n
	}
	if typ != "" && subscriberPhone.MatchString(number) {
		return []string{number, typ + number, "0" + typ + number, "856" + typ + number, "00856" + typ + number}
	}
	return []string{strings.TrimPrefix(n, "+")}
}

type CustomerHistoryOrder struct {
	ID                string  `json:"id"`
	OrderNumber       string  `json:"orderNumber"`
	CustomerName      string  `json:"customerName"`
	CustomerPhone     string  `json:"customerPhone"`
	PageID            string  `json:"pageId"`
	Platform          string  `json:"platform"`
	Origin            string  `json:"origin"`
	FulfillmentStatus string  `json:"fulfillmentStatus"`
	PaymentStatus     string  `json:"paymentStatus"`
	CODTransferStatus string  `json:"codTransferStatus"`
	Tracking          string  `json:"tracking"`
	TotalAmount       float64 `json:"totalAmount"`
	Currency          string  `json:"currency"`
	CreatedAt         string  `json:"createdAt"`
}
type CustomerHistoryResult struct {
	Orders []CustomerHistoryOrder `json:"orders"`
	Total  int64                  `json:"total"`
}

func (u *Orders) CustomerHistory(ctx context.Context, a, phone string, offset int) (CustomerHistoryResult, error) {
	result := CustomerHistoryResult{Orders: []CustomerHistoryOrder{}}
	aliases := historyPhoneAliases(phone)
	if len(aliases) == 0 || offset < 0 || offset > 10000 {
		return result, ErrHistoryPhone
	}
	// Scope first; exact normalized variants only. No wildcard matching.
	g := u.db.WithContext(ctx).Model(&db.OrderModel{}).Where("account_id=? AND regexp_replace(customer_phone, '[^0-9]', '', 'g') IN ?", a, aliases)
	if e := g.Count(&result.Total).Error; e != nil {
		return result, e
	}
	var orders []db.OrderModel
	if e := g.Select("id, order_number, customer_name, customer_phone, page_id, customer_platform, origin, fulfillment_status, payment_status, cod_transfer_status, delivery_tracking, total_amount, currency, created_at").Order("created_at DESC, id DESC").Limit(50).Offset(offset).Find(&orders).Error; e != nil {
		return result, e
	}
	for _, o := range orders {
		result.Orders = append(result.Orders, CustomerHistoryOrder{ID: o.ID, OrderNumber: o.OrderNumber, CustomerName: o.CustomerName, CustomerPhone: o.CustomerPhone, PageID: o.PageID, Platform: o.CustomerPlatform, Origin: o.Origin, FulfillmentStatus: o.FulfillmentStatus, PaymentStatus: o.PaymentStatus, CODTransferStatus: o.CODTransferStatus, Tracking: o.DeliveryTracking, TotalAmount: o.TotalAmount, Currency: o.Currency, CreatedAt: o.CreatedAt.Format("2006-01-02T15:04:05Z07:00")})
	}
	return result, nil
}

// Carrier history is derived only from the last complete merchant snapshot.
// It is never a remote cross-shop phone lookup and never creates a local order.
func (u *Anousith) CustomerCarrierHistory(ctx context.Context, a, phone string) (CarrierInboxResult, error) {
	result := CarrierInboxResult{Rows: []InboxParcel{}}
	aliases := historyPhoneAliases(phone)
	if len(aliases) == 0 {
		return result, ErrHistoryPhone
	}
	g := u.db.WithContext(ctx)
	session, _, e := u.session(g, a)
	if e != nil {
		return result, e
	}
	var saved db.AnousithInbox
	if e = g.Where("account_id=? AND revision=?", a, session.Revision).Take(&saved).Error; e != nil {
		return result, e
	}
	from, e := time.Parse(time.DateOnly, saved.From)
	if e != nil {
		return result, e
	}
	through, e := time.Parse(time.DateOnly, saved.Through)
	if e != nil {
		return result, e
	}
	result, e = u.Inbox(ctx, a, from, through, false)
	if e != nil {
		return result, e
	}
	aSet := map[string]bool{}
	for _, v := range aliases {
		aSet[v] = true
	}
	matches := []InboxParcel{}
	for _, row := range result.Rows {
		found := false
		for _, v := range historyPhoneAliases(row.ReceiverPhone) {
			if aSet[v] {
				found = true
				break
			}
		}
		if found {
			matches = append(matches, row)
		}
	}
	result.Rows = matches
	return result, nil
}
