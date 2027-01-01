package usecase

import (
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"time"
)

// Failed deliveries can cost money even when the customer never pays. A shop
// advance is recoverable principal, not a sale or a shipping expense. Include
// recorded charges only once, and flag incomplete return/redispatch evidence.
func (out *CollectedProfit) addNonSaleCosts(o db.OrderModel, inspected map[string]statementInspection) {
	if out.Missing == nil {
		out.Missing = map[string]int{}
	}
	scale := float64(monetaryScale(o.Currency))
	amount := func(v float64) int64 {
		n, ok := attributionAmount(v, scale)
		if !ok {
			out.Missing["invalid_amount"]++
			return 0
		}
		return n
	}
	known := func(v *float64, reason string) int64 {
		if v == nil {
			out.Missing[reason]++
			return 0
		}
		return amount(*v)
	}
	var shipping, fees, returned, cogs int64
	if o.DeliveryCourier != "Store Pickup" {
		shipping = known(o.ActualShipping, "non_sale_shipping_missing")
	}
	if o.IsCOD || o.PaymentMethod != "cash" {
		fees = known(o.Fees, "non_sale_fee_missing")
	} else if o.Fees != nil {
		fees = amount(*o.Fees)
	}
	returned = amount(o.ReturnFee)
	if o.FulfillmentStatus == "returned" && o.DeliveryCourier != "Store Pickup" && o.ReturnFee == 0 {
		out.Missing["return_freight_unconfirmed"]++
	}
	if o.CODMerchantAdvanceLAK > 0 || o.FulfillmentStatus != "returned" {
		out.Missing["non_sale_product_allocation"]++
	} else if !o.CostKnown || len(o.Items) == 0 {
		out.Missing["non_sale_product_allocation"]++
	} else {
		cost := amount(o.ProductCost)
		var recovered int64
		complete := true
		for _, item := range o.Items {
			r := inspected[item.ID]
			if r.Inspected != item.Quantity || r.Sellable < 0 || r.Sellable > r.Inspected {
				complete = false
				continue
			}
			recovered += amount(float64(r.Sellable) * item.CostPrice)
		}
		if complete && recovered <= cost {
			cogs = cost - recovered
		} else {
			out.Missing["non_sale_product_allocation"]++
		}
	}
	packaging := amount(o.PackagingCost)
	out.ProductCost += cogs
	out.Shipping += shipping
	out.Fees += fees
	out.ReturnFreight += returned
	out.Packaging += packaging
	out.KnownOrderContribution -= cogs + shipping + fees + returned + packaging
}

// The merchant's recovered principal is not profit. Confirmed deductions are
// a period expense, except when they may overlap already recorded order or
// standalone shipping charges. A conflict stays visible and blocks exact profit.
func allocateAdvanceCosts(tx *gorm.DB, account string, start, end time.Time, out *ProfitStatement) error {
	var rows []struct {
		Freight, Fee int64
		Overlap      bool
	}
	e := tx.Table("cod_supplement_lines s").Select("s.freight_lak AS freight,s.fee_lak AS fee,(o.id IS NULL OR COALESCE(o.actual_shipping,0)>0 OR COALESCE(o.fees,0)>0 OR COALESCE(o.return_fee,0)>0) AS overlap").Joins("JOIN cod_remittance_batches b ON b.id=s.batch_id AND b.account_id=s.account_id").Joins("JOIN cod_advances a ON a.id=s.advance_id AND a.account_id=s.account_id").Joins("LEFT JOIN order_models o ON o.id=a.order_id AND o.account_id=s.account_id").Where("s.account_id=? AND s.source=? AND b.transferred_at>=? AND b.transferred_at<?", account, CODAdvanceRecovery, start, end).Scan(&rows).Error
	if e != nil {
		return e
	}
	var total, allocated int64
	for _, r := range rows {
		if r.Freight < 0 || r.Fee < 0 {
			out.Missing["advance_deduction_review"]++
			continue
		}
		total += r.Freight + r.Fee
		if !r.Overlap && out.Cash.ShippingPayments == 0 {
			allocated += r.Freight + r.Fee
		}
	}
	if total != out.Cash.AdvanceDeductions {
		out.Missing["advance_deduction_review"]++
		return nil
	}
	out.Cash.AdvanceCostAllocated = allocated
	out.Collected.KnownOrderContribution -= allocated
	if allocated != total {
		out.Missing["advance_deduction_review"]++
	}
	return nil
}
