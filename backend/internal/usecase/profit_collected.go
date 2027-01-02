package usecase

import (
	"encoding/json"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

type CollectedProfit struct {
	Sources                      map[string]int64 `json:"sources"`
	ProductCost                  int64            `json:"productCost"`
	Shipping                     int64            `json:"shipping"`
	Fees                         int64            `json:"fees"`
	ReturnFreight                int64            `json:"returnFreight"`
	RedispatchFreight            int64            `json:"redispatchFreight"`
	Packaging                    int64            `json:"packaging"`
	Gross                        int64            `json:"gross"`
	Refunds                      int64            `json:"refunds"`
	DirectReceipts               int64            `json:"directReceipts"`
	BankCODGross                 int64            `json:"bankCodGross"`
	CarrierCollectedAwaitingBank int64            `json:"carrierCollectedAwaitingBank"`
	KnownOrderContribution       int64            `json:"knownOrderContribution"`
	CompletedOrders              int              `json:"completedOrders"`
	CollectedOrders              int              `json:"collectedOrders"`
	Missing                      map[string]int   `json:"missing"`
	NetProfit                    *int64           `json:"netProfit"`
}

// Independently verified carrier collection is not a bank receipt. Match the
// current workspace/merchant, exact tracking/parcel, actual forward completion,
// COD amount and consolidated statement before treating it as collected.
func verifiedCollectedCOD(o db.OrderModel, p carrier.MerchantParcel) (gross, net int64, ok bool) {
	if !o.IsCOD || o.Currency != "LAK" || o.CODMerchantAdvanceLAK > 0 || (o.FulfillmentStatus != "delivered" && o.FulfillmentStatus != "review") ||
		o.DeliveryCourier != "Anousith Express" || o.DeliveryTracking == "" || p.TrackingID != o.DeliveryTracking ||
		(o.CarrierParcelID != "" && p.ID.String() != o.CarrierParcelID) || p.RequestedOnly || p.StatusOnly || p.InvalidMonetaryFields ||
		p.ItemStatus != "COMPLETED" || p.IsBackward == nil || *p.IsBackward != 0 || p.IsCOD.String() != "1" ||
		p.BillNumber == "" || p.ItemValueKIP == nil || p.RealItemValueKIP == nil || *p.RealItemValueKIP <= 0 || *p.RealItemValueKIP > *p.ItemValueKIP {
		return 0, 0, false
	}
	want, yes := attributionAmount(o.CODAmount, 1)
	if !yes || want <= 0 || *p.ItemValueKIP != want {
		return 0, 0, false
	}
	return want, *p.RealItemValueKIP, true
}
func loadCollectedCarrierEvidence(tx *gorm.DB, account string, orders []db.OrderModel) (map[string]carrier.MerchantParcel, error) {
	out := map[string]carrier.MerchantParcel{}
	tracks := []string{}
	for _, o := range orders {
		if o.DeliveryCourier == "Anousith Express" && o.DeliveryTracking != "" {
			tracks = append(tracks, o.DeliveryTracking)
		}
	}
	if len(tracks) == 0 {
		return out, nil
	}
	var rows []db.CarrierParcelSnapshot
	if e := tx.Table("carrier_parcel_snapshots s").Select("s.*").Joins("JOIN anousith_connections c ON c.account_id=s.account_id AND c.revision=s.revision AND c.merchant=s.merchant AND c.ciphertext IS NOT NULL").Where("s.account_id=? AND s.provider=? AND s.tracking IN ?", account, "Anousith Express", tracks).Find(&rows).Error; e != nil {
		return nil, e
	}
	for _, r := range rows {
		var p carrier.MerchantParcel
		if r.LastSeenAt.IsZero() || json.Unmarshal(r.Data, &p) != nil || p.ID.String() != r.ParcelID || p.TrackingID != r.Tracking || p.Customer.ID.String() != r.Merchant {
			continue
		}
		out[r.Tracking] = p
	}
	return out, nil
}
func (out *CollectedProfit) add(o db.OrderModel, cash attributionCash, bank statementCOD, p carrier.MerchantParcel, inspected map[string]statementInspection) {
	if out.Missing == nil {
		out.Missing = map[string]int{}
	}
	if o.Origin == "carrier_import" || o.ExternalImportedAt != nil {
		if cash.receipt > 0 || cash.refund > 0 || bank.Gross > 0 {
			out.Missing["non_sale_money_review"]++
		}
		return
	}
	if o.CODMerchantAdvanceLAK > 0 {
		if cash.receipt > 0 || cash.refund > 0 || bank.Gross > 0 {
			out.Missing["non_sale_money_review"]++
		}
		out.addNonSaleCosts(o, inspected)
		return
	}
	effective := bank
	gross, net, verified := verifiedCollectedCOD(o, p)
	if verified && gross > bank.Gross {
		// The carrier's confirmed net and the order's fee evidence must agree
		// before allocating the deduction to shipping/fees; never invent a split.
		effective.Gross = gross
		effective.Net = net
		if o.ActualShipping != nil && o.Fees != nil {
			shipping, sok := attributionAmount(*o.ActualShipping, 1)
			fee, fok := attributionAmount(*o.Fees, 1)
			if sok && fok && shipping+fee == gross-net {
				effective.Freight = shipping
				effective.Fee = fee
			}
		}
	}
	if o.IsCOD && o.FulfillmentStatus == "delivered" && effective.Gross == 0 && !verified {
		out.Missing["carrier_collection_unverified"]++
	}
	if cash.receipt == 0 && effective.Gross == 0 && cash.refund == 0 {
		if o.FulfillmentStatus == "delivered" && !o.IsCOD && o.TotalAmount > 0 {
			out.Missing["delivered_payment_unverified"]++
		}
		if o.FulfillmentStatus == "returned" || o.FulfillmentStatus == "cancelled" && o.DeliveryTracking != "" {
			out.addNonSaleCosts(o, inspected)
		} else if o.ReturnFee != 0 {
			// A real recorded return charge can occur while a parcel is still moving back.
			// Include the known cost without inventing a sale or a completed return.
			if n, ok := attributionAmount(o.ReturnFee, float64(monetaryScale(o.Currency))); ok {
				out.ReturnFreight += n
				out.KnownOrderContribution -= n
				out.Missing["return_cost_open"]++
			} else {
				out.Missing["invalid_amount"]++
			}
		}
		return
	}
	sales, ok := attributionAmount(o.TotalAmount, float64(monetaryScale(o.Currency)))
	if !ok || cash.receipt+effective.Gross > sales || cash.refund > cash.receipt+effective.Gross {
		out.Missing["receipt_overlap"]++
		return
	}
	if verified && gross > bank.Gross {
		out.CarrierCollectedAwaitingBank += gross - bank.Gross
	}
	out.CollectedOrders++
	out.DirectReceipts += cash.receipt
	out.BankCODGross += bank.Gross
	out.Gross += cash.receipt + effective.Gross
	out.Refunds += cash.refund
	if out.Sources == nil {
		out.Sources = map[string]int64{}
	}
	out.Sources[financeRevenueSource(o.Origin, o.DeliveryCourier)] += cash.receipt + effective.Gross - cash.refund
	r := ProfitStatement{Missing: map[string]int{}}
	r.addCohortOrder(o, cash, effective, inspected)
	if r.Cohort.Finalized != 1 {
		// Preserve known recorded return freight even if other order evidence is
		// incomplete, unless the same charge may already be a COD deduction.
		if r.Cohort.ReturnFreight > 0 && r.Missing["return_freight_overlap"] == 0 {
			out.ReturnFreight += r.Cohort.ReturnFreight
			out.KnownOrderContribution -= r.Cohort.ReturnFreight
		}
		for code, count := range r.Missing {
			out.Missing[code] += count
		}
		return
	}
	c := r.Cohort
	out.CompletedOrders++
	out.ProductCost += c.COGS - c.RecoveredCOGS
	out.Shipping += c.Shipping
	out.Fees += c.Fees
	out.ReturnFreight += c.ReturnFreight
	out.Packaging += c.Packaging
	out.KnownOrderContribution += c.Sales - c.Refunds - c.COGS + c.RecoveredCOGS - c.Shipping - c.Fees - c.ReturnFreight - c.Packaging
}
func (out *ProfitStatement) finalizeCollectedProfit() {
	if out.Collected.Missing == nil {
		out.Collected.Missing = map[string]int{}
	}
	// Shared business costs must be complete and must not be double deducted.
	for _, k := range []string{"unclassified_expense", "cod_cash_allocation", "advance_deduction_review", "shared_spend_currency", "saved_spend_coverage", "ads_vat_fx_review", "ads_payment_review", "stock_damage_cost_missing"} {
		if n := out.Missing[k]; n > 0 {
			out.Collected.Missing[k] += n
		}
	}
	if out.Cash.ShippingPayments > 0 {
		out.Collected.Missing["shipping_payment_allocation"]++
	}
	if out.SavedSpend == nil {
		out.Collected.Missing["ads_cost_unverified"]++
	} else if *out.SavedSpend > 0 && out.Collected.Missing["ads_vat_fx_review"] == 0 {
		out.Collected.Missing["ads_vat_fx_review"]++
	}
	if len(out.Collected.Missing) == 0 && out.SavedSpend != nil {
		v := out.Collected.KnownOrderContribution - *out.SavedSpend - out.Cash.Overhead - out.InventoryLoss.Cost
		out.Collected.NetProfit = &v
	}
}
