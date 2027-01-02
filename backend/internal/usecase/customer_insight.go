package usecase

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

var ErrCustomerInsightDates = errors.New("invalid customer insight date range")
var ErrCustomerInsightRange = errors.New("customer insight order limit exceeded")

const customerInsightOrderLimit = 5000

// External carrier history and merchant-funded COD are not Packdee customer sales.
const customerInsightOwnedSQL = "COALESCE(origin,'')<>'carrier_import' AND external_imported_at IS NULL AND COALESCE(cod_merchant_advance_lak,0)=0"

func ownCustomerInsightOrder(o db.OrderModel) bool {
	return o.Origin != "carrier_import" && o.ExternalImportedAt == nil && o.CODMerchantAdvanceLAK == 0
}

type CustomerSegments struct {
	FirstObservedOnce   int `json:"firstObservedOnce"`
	FirstObservedRepeat int `json:"firstObservedRepeat"`
	Returning           int `json:"returning"`
	UnidentifiedOrders  int `json:"unidentifiedOrders"`
}

type CustomerBasketPair struct {
	FirstID    string `json:"firstId"`
	FirstName  string `json:"firstName"`
	SecondID   string `json:"secondId"`
	SecondName string `json:"secondName"`
	Orders     int    `json:"orders"`
}

type CustomerFollowUp struct {
	OrderID     string    `json:"orderId"`
	Number      string    `json:"number"`
	Phone       string    `json:"phone,omitempty"`
	Status      string    `json:"status"`
	PriorReturn bool      `json:"priorReturn"`
	CreatedAt   time.Time `json:"createdAt"`
}

type CustomerInsight struct {
	From             string                `json:"from"`
	Through          string                `json:"through"`
	GeneratedAt      time.Time             `json:"generatedAt"`
	Segments         CustomerSegments      `json:"segments"`
	DeliveredOrders  int                   `json:"deliveredOrders"`
	BasketsEvaluated int                   `json:"basketsEvaluated"`
	BasketsSkipped   int                   `json:"basketsSkipped"`
	Pairs            []CustomerBasketPair  `json:"pairs"`
	PendingCount     int                   `json:"pendingCount"`
	ReturnsCount     int                   `json:"returnsCount"`
	ReviewCount      int                   `json:"reviewCount"`
	FollowUp         []CustomerFollowUp    `json:"followUp"`
	Alerts           CustomerInsightAlerts `json:"alerts"`
}

type customerIdentity struct{ Platform, Page, Sender string }
type customerPrior struct {
	CustomerPlatform, PageID, SenderID string
	Purchased, Returned                bool
}

func orderCustomerIdentity(order db.OrderModel) (customerIdentity, bool) {
	key := customerIdentity{order.CustomerPlatform, order.PageID, order.SenderID}
	if (order.Origin != "live_chat" && order.Origin != "customer_checkout") || key.Page == "" || key.Sender == "" {
		return key, false
	}
	switch key.Platform {
	case "facebook", "whatsapp", "instagram":
		return key, true
	default:
		return key, false
	}
}

func (u *Orders) CustomerInsight(ctx context.Context, account, from, through string) (CustomerInsight, error) {
	now := time.Now()
	out := CustomerInsight{
		From: from, Through: through, GeneratedAt: now,
		Pairs: []CustomerBasketPair{}, FollowUp: []CustomerFollowUp{},
	}
	start, end, err := ownerWindow(OwnerOverviewFilter{From: from, Through: through, Currency: "LAK"}, now)
	if err != nil {
		return out, ErrCustomerInsightDates
	}

	err = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var orders []db.OrderModel
		if err := tx.Select("id, account_id, order_number, customer_phone, customer_platform, origin, external_imported_at, cod_merchant_advance_lak, page_id, sender_id, fulfillment_status, payment_status, created_at, delivery_courier, delivery_tracking, carrier_sync_state, carrier_merchant, carrier_parcel_id, carrier_tracking_status").
			Where("account_id = ? AND created_at >= ? AND created_at < ?", account, start, end).Where(customerInsightOwnedSQL).
			Order("created_at DESC, id DESC").Limit(customerInsightOrderLimit + 1).Find(&orders).Error; err != nil {
			return err
		}
		if len(orders) > customerInsightOrderLimit {
			return ErrCustomerInsightRange
		}

		if err := attachCarrierFollowups(tx, account, orders, now); err != nil {
			return err
		}
		var deliveredIDs []string
		for _, order := range orders {
			if isInsightPurchase(order) {
				deliveredIDs = append(deliveredIDs, order.ID)
			}
		}
		var items []customerBasketItem
		if len(deliveredIDs) != 0 {
			// SQL bounds both total result size and the multiplicative pairing work
			// per basket. Twenty-one products are enough to mark it as excluded.
			if err := tx.Raw(`
				WITH products AS (
					SELECT i.order_id, i.product_id, MAX(i.product_name) AS product_name
					FROM order_item_models i JOIN order_models o ON o.id = i.order_id
					WHERE o.account_id = ? AND i.order_id IN ? AND i.quantity > 0
					GROUP BY i.order_id, i.product_id
				), ranked AS (
					SELECT *, ROW_NUMBER() OVER (PARTITION BY order_id ORDER BY product_id) AS position FROM products
				)
				SELECT order_id, product_id, product_name FROM ranked WHERE position <= 21
			`, account, deliveredIDs).Scan(&items).Error; err != nil {
				return err
			}
		}
		prior, err := loadCustomerPrior(tx, account, start, end)
		if err != nil {
			return err
		}
		summarizeCustomerInsight(&out, orders, items, prior)
		return loadCustomerInsightAlerts(tx, account, start, end, &out.Alerts)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})

	return out, err
}

func loadCustomerPrior(tx *gorm.DB, account string, start, end time.Time) (map[customerIdentity]customerPrior, error) {
	var history []customerPrior
	err := tx.Raw(`
		WITH current_identities AS (
			SELECT DISTINCT customer_platform, page_id, sender_id FROM order_models
			WHERE account_id = ? AND created_at >= ? AND created_at < ?
			AND origin IN ('live_chat', 'customer_checkout') AND external_imported_at IS NULL AND COALESCE(cod_merchant_advance_lak,0)=0
			AND customer_platform IN ('facebook', 'whatsapp', 'instagram')
			AND page_id <> '' AND sender_id <> ''
		)
		SELECT o.customer_platform, o.page_id, o.sender_id,
			BOOL_OR(o.fulfillment_status = 'delivered' AND o.payment_status <> 'refunded' AND `+verifiedDeliveredSQL("o")+`) AS purchased,
			BOOL_OR(o.fulfillment_status = 'returned' AND `+verifiedReturnedSQL("o")+`) AS returned
		FROM order_models o JOIN current_identities i
			ON i.customer_platform = o.customer_platform AND i.page_id = o.page_id AND i.sender_id = o.sender_id
		WHERE o.account_id = ? AND o.created_at < ?
			AND o.origin IN ('live_chat', 'customer_checkout') AND o.external_imported_at IS NULL AND COALESCE(o.cod_merchant_advance_lak,0)=0
			AND o.fulfillment_status IN ('delivered', 'returned')
		GROUP BY o.customer_platform, o.page_id, o.sender_id
	`, account, start, end, account, start).Scan(&history).Error
	prior := make(map[customerIdentity]customerPrior, len(history))
	for _, row := range history {
		prior[customerIdentity{row.CustomerPlatform, row.PageID, row.SenderID}] = row
	}
	return prior, err
}

func isInsightPurchase(o db.OrderModel) bool {
	return ownCustomerInsightOrder(o) && carrierReportFulfillment(o) == "delivered" && o.PaymentStatus != "refunded"
}

type customerBasketItem struct{ OrderID, ProductID, ProductName string }

func summarizeCustomerInsight(out *CustomerInsight, orders []db.OrderModel, items []customerBasketItem, prior map[customerIdentity]customerPrior) {
	purchases := map[customerIdentity]int{}
	baskets := map[string]map[string]string{}
	pairs := map[[2]string]*CustomerBasketPair{}
	for _, item := range items {
		if item.ProductID == "" {
			continue
		}
		if baskets[item.OrderID] == nil {
			baskets[item.OrderID] = map[string]string{}
		}
		baskets[item.OrderID][item.ProductID] = item.ProductName
	}
	for _, order := range orders {
		if !ownCustomerInsightOrder(order) || (order.PaymentStatus == "refunded" && order.FulfillmentStatus != "returned") {
			continue
		}
		key, identified := orderCustomerIdentity(order)
		status := carrierReportFulfillment(order)
		switch status {
		case "pending", "confirmed", "shipping", "returned", "review":
			if status == "review" {
				out.ReviewCount++
			} else if status == "returned" {
				out.ReturnsCount++
			} else {
				out.PendingCount++
			}
			if len(out.FollowUp) < 20 {
				phone := ""
				if aliases := historyPhoneAliases(order.CustomerPhone); len(aliases) != 0 {
					phone = aliases[0]
				}
				out.FollowUp = append(out.FollowUp, CustomerFollowUp{
					OrderID: order.ID, Number: order.OrderNumber, Phone: phone,
					Status: status, PriorReturn: identified && prior[key].Returned, CreatedAt: order.CreatedAt,
				})
			}
		}
		if !isInsightPurchase(order) {
			continue
		}
		out.DeliveredOrders++
		if identified {
			purchases[key]++
		} else {
			out.Segments.UnidentifiedOrders++
		}
		products := baskets[order.ID]
		if len(products) == 0 || len(products) > 20 {
			out.BasketsSkipped++
			continue
		}
		out.BasketsEvaluated++
		ids := make([]string, 0, len(products))
		for id := range products {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for i, first := range ids {
			for _, second := range ids[i+1:] {
				key := [2]string{first, second}
				if pairs[key] == nil {
					pairs[key] = &CustomerBasketPair{FirstID: first, FirstName: products[first], SecondID: second, SecondName: products[second]}
				}
				pairs[key].Orders++
			}
		}
	}
	for key, num := range purchases {
		switch {
		case prior[key].Purchased:
			out.Segments.Returning++
		case num > 1:
			out.Segments.FirstObservedRepeat++
		default:
			out.Segments.FirstObservedOnce++
		}
	}
	for _, pair := range pairs {
		if pair.Orders >= 2 {
			out.Pairs = append(out.Pairs, *pair)
		}
	}
	sort.Slice(out.Pairs, func(i, j int) bool {
		a, b := out.Pairs[i], out.Pairs[j]
		if a.Orders != b.Orders {
			return a.Orders > b.Orders
		}
		if a.FirstID != b.FirstID {
			return a.FirstID < b.FirstID
		}
		return a.SecondID < b.SecondID
	})
	if len(out.Pairs) > 10 {
		out.Pairs = out.Pairs[:10]
	}
}
