package usecase

import db "github.com/meta-super-app/backend/internal/infrastructure/database"

type ProfitForecast struct {
	Orders                int            `json:"orders"`
	Gross                 int64          `json:"gross"`
	ProductCost           int64          `json:"productCost"`
	Shipping              int64          `json:"shipping"`
	AnousithShipping      int64          `json:"anousithShipping"`
	AnousithReturnFreight int64          `json:"anousithReturnFreight"`
	Fees                  int64          `json:"fees"`
	ReturnFreight         int64          `json:"returnFreight"`
	RedispatchFreight     int64          `json:"redispatchFreight"`
	Packaging             int64          `json:"packaging"`
	Missing               map[string]int `json:"missing"`
}

// Forecast is based on order-date snapshots; use actual freight when recorded,
// otherwise the saved store-freight estimate. Never silently invent an unknown fee.
func (f *ProfitForecast) add(o db.OrderModel, inspected map[string]statementInspection) {
	if f.Missing == nil {
		f.Missing = map[string]int{}
	}
	if o.Origin == "carrier_import" || o.ExternalImportedAt != nil {
		return
	}
	if o.CODMerchantAdvanceLAK > 0 || o.FulfillmentStatus == "cancelled" && o.DeliveryTracking != "" {
		var costs CollectedProfit
		costs.Missing = f.Missing
		costs.addNonSaleCosts(o, inspected)
		f.ProductCost += costs.ProductCost
		f.Shipping += costs.Shipping
		f.Fees += costs.Fees
		f.ReturnFreight += costs.ReturnFreight
		if o.DeliveryCourier == "Anousith Express" {
			f.AnousithShipping += costs.Shipping
			f.AnousithReturnFreight += costs.ReturnFreight
		}
		f.Packaging += costs.Packaging
		return
	}
	if o.FulfillmentStatus == "cancelled" {
		return
	}
	scale := float64(monetaryScale(o.Currency))
	amount := func(value float64) int64 {
		v, ok := attributionAmount(value, scale)
		if !ok {
			f.Missing["invalid_amount"]++
		}
		return v
	}
	f.Orders++
	if o.FulfillmentStatus == "review" {
		f.Missing["carrier_completion_review"]++
	} else if o.FulfillmentStatus != "returned" && o.PaymentStatus != "refunded" {
		f.Gross += amount(o.TotalAmount)
	}
	if !o.CostKnown {
		f.Missing["product_cost"]++
	} else {
		cost := amount(o.ProductCost)
		if o.FulfillmentStatus == "returned" {
			var recovered int64
			if len(o.Items) == 0 {
				f.Missing["return_inspection"]++
			}
			for _, line := range o.Items {
				r := inspected[line.ID]
				if r.Inspected != line.Quantity {
					f.Missing["return_inspection"]++
				}
				if r.Sellable >= 0 && r.Sellable <= line.Quantity && r.Inspected <= line.Quantity {
					recovered += amount(float64(r.Sellable) * line.CostPrice)
				}
			}
			if recovered <= cost {
				cost -= recovered
			} else {
				f.Missing["return_cost_conflict"]++
			}
		}
		f.ProductCost += cost
	}
	var shipping int64
	if o.ActualShipping != nil {
		shipping = amount(*o.ActualShipping)
	} else if o.DeliveryCourier != "Store Pickup" {
		shipping = amount(o.StoreShippingCost)
	}
	f.Shipping += shipping
	if o.DeliveryCourier == "Anousith Express" {
		f.AnousithShipping += shipping
		f.AnousithReturnFreight += amount(o.ReturnFee)
	}
	if o.Fees != nil {
		f.Fees += amount(*o.Fees)
	} else if o.IsCOD || o.PaymentMethod != "cash" {
		f.Missing["fees"]++
	}
	f.Packaging += amount(o.PackagingCost)
	f.ReturnFreight += amount(o.ReturnFee)
	if o.FulfillmentStatus == "returned" && o.ReturnFee == 0 && o.DeliveryCourier != "Store Pickup" {
		f.Missing["return_freight"]++
	}
}
