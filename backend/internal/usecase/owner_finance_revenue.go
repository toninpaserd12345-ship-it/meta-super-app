package usecase

import (
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

// Separate order-date sales/projections from actual dated cash. A delivered
// parcel is a sale outcome, not proof of a bank transfer; returns are sale
// value at risk, not an automatic refund or a duplicate expense.
type FinanceRevenueSource struct {
	Source               string `json:"source"`
	DeliveredGrossMinor  int64  `json:"deliveredGrossMinor"`
	ShippedEstimateMinor int64  `json:"shippedEstimateMinor"`
	ReturnedGrossMinor   int64  `json:"returnedGrossMinor"`
	ReviewGrossMinor     int64  `json:"reviewGrossMinor"`
	DeliveredOrders      int    `json:"deliveredOrders"`
	ShippedOrders        int    `json:"shippedOrders"`
	ReturnedOrders       int    `json:"returnedOrders"`
	CODAwaitingLAK       int64  `json:"codAwaitingLak"`
	ReceiptMinor         int64  `json:"receiptMinor"`
	CODNetLAK            int64  `json:"codNetLak"`
	CODGrossLAK          int64  `json:"codGrossLak"`
	RefundMinor          int64  `json:"refundMinor"`
}
type OwnerFinanceRevenue struct {
	Sources              []FinanceRevenueSource `json:"sources"`
	DeliveredGrossMinor  int64                  `json:"deliveredGrossMinor"`
	ShippedEstimateMinor int64                  `json:"shippedEstimateMinor"`
	ReturnedGrossMinor   int64                  `json:"returnedGrossMinor"`
	ReviewGrossMinor     int64                  `json:"reviewGrossMinor"`
	DeliveredOrders      int                    `json:"deliveredOrders"`
	ShippedOrders        int                    `json:"shippedOrders"`
	ReturnedOrders       int                    `json:"returnedOrders"`
}

func financeRevenueSource(origin, courier string) string {
	switch {
	case origin == "pos":
		return "pos"
	case courier == "Store Pickup":
		return "pickup"
	case courier == "Anousith Express":
		return "anousith"
	case courier != "":
		return "other_carrier"
	default:
		return "other"
	}
}

var revenueSourceOrder = []string{"anousith", "other_carrier", "pos", "pickup", "other"}

func loadOwnerFinanceRevenue(tx *gorm.DB, account, currency string, orders []db.OrderModel, remittances map[string]ownerRemittance, start, end time.Time) (OwnerFinanceRevenue, error) {
	out := OwnerFinanceRevenue{Sources: []FinanceRevenueSource{}}
	rows := map[string]*FinanceRevenueSource{}
	for _, key := range revenueSourceOrder {
		rows[key] = &FinanceRevenueSource{Source: key}
	}
	for _, o := range orders {
		// Unadopted carrier history is not revenue; explicit Packdee sales only.
		if o.Origin == "carrier_import" || o.ExternalImportedAt != nil || o.FulfillmentStatus == "cancelled" || o.CODMerchantAdvanceLAK > 0 || o.Currency != currency {
			continue
		}
		amount, ok := attributionAmount(o.TotalAmount, float64(monetaryScale(currency)))
		if !ok {
			continue
		}
		r := rows[financeRevenueSource(o.Origin, o.DeliveryCourier)]
		status := carrierReportFulfillment(o)
		switch {
		case status == "review":
			r.ReviewGrossMinor += amount
			out.ReviewGrossMinor += amount
		case status == "returned":
			r.ReturnedGrossMinor += amount
			r.ReturnedOrders++
			out.ReturnedGrossMinor += amount
			out.ReturnedOrders++
		case o.PaymentStatus == "refunded":
			// A refund without a physical return is cash evidence, not a returned parcel.
			continue
		case status == "delivered":
			r.DeliveredGrossMinor += amount
			r.DeliveredOrders++
			out.DeliveredGrossMinor += amount
			out.DeliveredOrders++
			if o.IsCOD && currency == "LAK" && o.CODTransferStatus != "transferred" {
				if cod, ok := attributionAmount(o.CODAmount, 1); ok {
					r.CODAwaitingLAK += max(0, cod-remittances[o.ID].Gross)
				}
			}
		case o.FulfillmentStatus == "shipping" || o.DispatchHandoffAt != nil:
			r.ShippedEstimateMinor += amount
			r.ShippedOrders++
			out.ShippedEstimateMinor += amount
			out.ShippedOrders++
		}
	}
	// Actual cash uses the cash event date, not when an order was created.
	var direct []struct {
		Origin, Courier, Kind string
		Amount                int64
	}
	if e := tx.Table("money_events e").Select("COALESCE(o.origin,'') AS origin,COALESCE(o.delivery_courier,'') AS courier,e.kind,SUM(e.amount_minor) AS amount").
		Joins("LEFT JOIN order_models o ON o.id=e.order_id AND o.account_id=e.account_id").
		Where("e.account_id=? AND e.currency=? AND e.occurred_at>=? AND e.occurred_at<? AND e.kind IN ?", account, currency, start, end, []string{"receipt", "refund"}).
		Group("o.origin,o.delivery_courier,e.kind").Scan(&direct).Error; e != nil {
		return OwnerFinanceRevenue{}, e
	}
	for _, d := range direct {
		r := rows[financeRevenueSource(d.Origin, d.Courier)]
		if d.Kind == "receipt" {
			r.ReceiptMinor += d.Amount
		} else if d.Kind == "refund" {
			r.RefundMinor += d.Amount
		}
	}
	if currency == "LAK" {
		var cod []struct {
			Origin, Courier string
			Gross, Net      int64
		}
		if e := tx.Table("cod_remittance_lines l").Select("COALESCE(o.origin,'') AS origin,COALESCE(o.delivery_courier,'') AS courier,SUM(l.gross_lak) AS gross,SUM(l.net_lak) AS net").
			Joins("JOIN cod_remittance_batches b ON b.id=l.batch_id AND b.account_id=l.account_id").
			Joins("LEFT JOIN order_models o ON o.id=l.order_id AND o.account_id=l.account_id").
			Where("l.account_id=? AND b.transferred_at>=? AND b.transferred_at<?", account, start, end).Group("o.origin,o.delivery_courier").Scan(&cod).Error; e != nil {
			return OwnerFinanceRevenue{}, e
		}
		for _, d := range cod {
			r := rows[financeRevenueSource(d.Origin, d.Courier)]
			r.CODGrossLAK += d.Gross
			r.CODNetLAK += d.Net
		}
	}
	for _, key := range revenueSourceOrder {
		out.Sources = append(out.Sources, *rows[key])
	}
	return out, nil
}
