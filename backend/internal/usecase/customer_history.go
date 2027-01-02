package usecase

import (
	"context"
	"encoding/json"
	"errors"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	"gorm.io/gorm"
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
		if !hasNonZero.MatchString(number) {
			return nil
		}
		return []string{number, typ + number, "0" + typ + number, "856" + typ + number, "00856" + typ + number}
	}
	return []string{strings.TrimPrefix(n, "+")}
}

type CustomerHistoryOrder struct {
	IsCOD               bool    `json:"isCod"`
	ID                  string  `json:"id"`
	OrderNumber         string  `json:"orderNumber"`
	CustomerName        string  `json:"customerName"`
	CustomerPhone       string  `json:"customerPhone"`
	PageID              string  `json:"pageId"`
	Platform            string  `json:"platform"`
	Origin              string  `json:"origin"`
	FulfillmentStatus   string  `json:"fulfillmentStatus"`
	PaymentStatus       string  `json:"paymentStatus"`
	CODTransferStatus   string  `json:"codTransferStatus"`
	Tracking            string  `json:"tracking"`
	TotalAmount         float64 `json:"totalAmount"`
	Currency            string  `json:"currency"`
	CreatedAt           string  `json:"createdAt"`
	MissingReceiptMinor *int64  `json:"missingReceiptMinor,omitempty"`
}
type CustomerHistoryTotals struct {
	Currency            string `json:"currency"`
	Orders              int64  `json:"orders"`
	Delivered           int64  `json:"delivered"`
	Returned            int64  `json:"returned"`
	Active              int64  `json:"active"`
	Review              int64  `json:"review"`
	RecordedNetMinor    *int64 `json:"recordedNetMinor,omitempty"`
	MissingReceiptMinor *int64 `json:"missingReceiptMinor,omitempty"`
}
type CustomerHistoryResult struct {
	Summary             []CustomerHistoryTotals `json:"summary"`
	WarehouseRestricted bool                    `json:"-"`
	Orders              []CustomerHistoryOrder  `json:"orders"`
	Total               int64                   `json:"total"`
}

func (u *Orders) CustomerHistory(ctx context.Context, a, phone string, offset int, includeFinance ...bool) (CustomerHistoryResult, error) {
	result := CustomerHistoryResult{Orders: []CustomerHistoryOrder{}, Summary: []CustomerHistoryTotals{}}
	aliases := historyPhoneAliases(phone)
	if len(aliases) == 0 || offset < 0 || offset > 10000 {
		return result, ErrHistoryPhone
	}
	// Scope first; exact normalized variants only. No wildcard matching.
	scope, err := requestWarehouseScope(ctx, u.db, a, false)
	if err != nil {
		return result, err
	}
	result.WarehouseRestricted = scope.Restricted
	g := scope.Apply(u.db.WithContext(ctx).Model(&db.OrderModel{}), "", "warehouse_id").Where("regexp_replace(customer_phone, '[^0-9]', '', 'g') IN ?", aliases)
	if e := g.Count(&result.Total).Error; e != nil {
		return result, e
	}
	var orders []db.OrderModel
	if e := g.Select("id, account_id, order_number, customer_name, customer_phone, page_id, customer_platform, origin, external_imported_at, fulfillment_status, payment_status, cod_transfer_status, is_cod, delivery_tracking, delivery_courier, carrier_sync_state, carrier_merchant, carrier_parcel_id, carrier_tracking_status, total_amount, currency, created_at").Order("created_at DESC, id DESC").Limit(50).Offset(offset).Find(&orders).Error; e != nil {
		return result, e
	}
	if e := attachCarrierFollowups(u.db.WithContext(ctx), a, orders, time.Now()); e != nil {
		return result, e
	}
	for _, o := range orders {
		result.Orders = append(result.Orders, CustomerHistoryOrder{IsCOD: o.IsCOD, ID: o.ID, OrderNumber: o.OrderNumber, CustomerName: o.CustomerName, CustomerPhone: o.CustomerPhone, PageID: o.PageID, Platform: o.CustomerPlatform, Origin: o.Origin, FulfillmentStatus: carrierReportFulfillment(o), PaymentStatus: o.PaymentStatus, CODTransferStatus: o.CODTransferStatus, Tracking: o.DeliveryTracking, TotalAmount: o.TotalAmount, Currency: o.Currency, CreatedAt: o.CreatedAt.Format("2006-01-02T15:04:05Z07:00")})
	}
	cohort := scope.Apply(u.db.WithContext(ctx).Model(&db.OrderModel{}), "", "warehouse_id").Where("regexp_replace(customer_phone, '[^0-9]', '', 'g') IN ?", aliases)
	if e := cohort.Session(&gorm.Session{}).Select("currency,COUNT(*) AS orders, COUNT(*) FILTER(WHERE fulfillment_status='delivered' AND " + verifiedDeliveredSQL("order_models") + ") AS delivered,COUNT(*) FILTER(WHERE fulfillment_status='returned' AND " + verifiedReturnedSQL("order_models") + ") AS returned,COUNT(*) FILTER(WHERE fulfillment_status NOT IN ('delivered','returned','cancelled')) AS active,COUNT(*) FILTER(WHERE (fulfillment_status='delivered' AND NOT COALESCE(" + verifiedDeliveredSQL("order_models") + ",false)) OR (fulfillment_status='returned' AND NOT COALESCE(" + verifiedReturnedSQL("order_models") + ",false))) AS review").Group("currency").Order("currency").Scan(&result.Summary).Error; e != nil {
		return result, e
	}
	if len(includeFinance) > 0 && includeFinance[0] && !scope.Restricted {
		type funds struct {
			Currency string
			Net      int64
		}
		var recorded []funds
		ids := cohort.Session(&gorm.Session{}).Select("id")
		if e := u.db.WithContext(ctx).Model(&db.MoneyEvent{}).Where("account_id=? AND order_id IN (?) AND kind IN ('receipt','refund')", a, ids).Select("currency, SUM(CASE WHEN kind='receipt' THEN amount_minor ELSE -amount_minor END) AS net").Group("currency").Scan(&recorded).Error; e != nil {
			return result, e
		}
		net := map[string]int64{}
		for _, r := range recorded {
			net[r.Currency] += r.Net
		}
		var cod int64
		if e := cohort.Session(&gorm.Session{}).Where("currency='LAK' AND is_cod=true").Select("COALESCE(SUM(cod_recorded_net_lak),0)").Scan(&cod).Error; e != nil {
			return result, e
		}
		net["LAK"] += cod
		// A paid legacy flag is a review item, not a receipt. Count only
		// actual recorded gross receipts, never fabricate a historical cash event.
		type gap struct {
			ID, Currency string
			Missing      int64
		}
		var gaps []gap
		receiptGap := "CAST(GREATEST(0, ROUND(total_amount * CASE WHEN currency='LAK' THEN 1 ELSE 100 END)-COALESCE((SELECT SUM(e.amount_minor) FROM money_events e WHERE e.account_id=order_models.account_id AND e.order_id=order_models.id AND e.currency=order_models.currency AND e.kind='receipt'),0)) AS BIGINT)"
		gapQuery := cohort.Session(&gorm.Session{}).Where("is_cod=false AND payment_status='paid' AND fulfillment_status<>'cancelled' AND total_amount>0").Where(ownerPackdeeOrderSQL).Where("COALESCE(cod_merchant_advance_lak,0)=0")
		if e := gapQuery.Select("id,currency," + receiptGap + " AS missing").Scan(&gaps).Error; e != nil {
			return result, e
		}
		byID := map[string]int64{}
		byCurrency := map[string]int64{}
		for _, v := range gaps {
			if v.Missing > 0 {
				byID[v.ID] = v.Missing
				byCurrency[v.Currency] += v.Missing
			}
		}
		for i := range result.Orders {
			if v := byID[result.Orders[i].ID]; v > 0 {
				amount := v
				result.Orders[i].MissingReceiptMinor = &amount
			}
		}
		for i := range result.Summary {
			missing := byCurrency[result.Summary[i].Currency]
			result.Summary[i].MissingReceiptMinor = &missing
			v := net[result.Summary[i].Currency]
			result.Summary[i].RecordedNetMinor = &v
		}
	}
	return result, nil
}

// Search only actual stored parcel observations from the connected merchant.
// This never calls the provider, never merges identities, and never treats a
// parcel record as revenue or stock movement.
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
	var rows []db.CarrierParcelSnapshot
	if e = g.Where("account_id=? AND provider=? AND merchant=? AND regexp_replace(receiver_phone, '[^0-9]', '', 'g') IN ?", a, "Anousith Express", session.Merchant, aliases).Order("last_seen_at DESC").Limit(500).Find(&rows).Error; e != nil {
		return result, e
	}
	if len(rows) == 500 {
		result.Partial = true
		result.WarningCode = "history_limit"
	}
	var links []db.AnousithShipment
	if e = g.Where("account_id=? AND merchant=?", a, session.Merchant).Find(&links).Error; e != nil {
		return result, e
	}
	byTracking := map[string]string{}
	for _, v := range links {
		byTracking[v.Tracking] = v.OrderID
	}
	for _, p := range rows {
		var row carrier.MerchantParcel
		if e = json.Unmarshal(p.Data, &row); e != nil || row.Customer.ID.String() != session.Merchant || row.ID.String() != p.ParcelID || row.TrackingID != p.Tracking || row.RequestedOnly || row.StatusOnly {
			result.Partial = true
			result.WarningCode = "history_evidence_review"
			continue
		}
		rowAliases := historyPhoneAliases(row.ReceiverPhone)
		if len(rowAliases) == 0 || rowAliases[0] != aliases[0] {
			result.Partial = true
			result.WarningCode = "history_evidence_review"
			continue
		}
		row.Customer.ID = ""
		if result.FetchedAt == nil || p.LastSeenAt.After(*result.FetchedAt) {
			t := p.LastSeenAt
			result.FetchedAt = &t
		}
		result.Rows = append(result.Rows, InboxParcel{MerchantParcel: row, LinkedOrderID: byTracking[row.TrackingID]})
	}
	return result, nil
}
