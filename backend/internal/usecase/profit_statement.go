package usecase

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"sort"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

type ProfitStatementFilter = AttributionFilter

type ProfitStatementCash struct {
	Receipts                int64 `json:"receipts"`
	Refunds                 int64 `json:"refunds"`
	CODGross                int64 `json:"codGross"`
	AdvancePaid             int64 `json:"advancePaid"`
	AdvanceRecovery         int64 `json:"advanceRecovery"`
	AdvanceGrossRecovered   int64 `json:"advanceGrossRecovered"`
	AdvanceCostAllocated    int64 `json:"advanceCostAllocated"`
	TotalMoneyIn            int64 `json:"totalMoneyIn"`
	AdvanceDeductions       int64 `json:"advanceDeductions"`
	ExternalCOD             int64 `json:"externalCod"`
	BankCOD                 int64 `json:"bankCod"`
	CODNet                  int64 `json:"codNet"`
	Overhead                int64 `json:"overhead"`
	Inventory               int64 `json:"inventory"`
	AdsPayments             int64 `json:"adsPayments"`
	ReturnShippingPayments  int64 `json:"returnShippingPayments"`
	ShippingPayments        int64 `json:"shippingPayments"`
	Capex                   int64 `json:"capex"`
	Unclassified            int64 `json:"unclassified"`
	Net                     int64 `json:"net"`
	BankInclusiveNet        int64 `json:"bankInclusiveNet"`
	CODAllocationDifference int64 `json:"codAllocationDifference"`
}

type ProfitStatementCohort struct {
	Orders                 int   `json:"orders"`
	Finalized              int   `json:"finalized"`
	Sales                  int64 `json:"sales"`
	Receipts               int64 `json:"receipts"`
	Refunds                int64 `json:"refunds"`
	CODGross               int64 `json:"codGross"`
	CODNet                 int64 `json:"codNet"`
	COGS                   int64 `json:"cogs"`
	RecoveredCOGS          int64 `json:"recoveredCogs"`
	DeliveredProductCost   int64 `json:"deliveredProductCost"`
	OpenProductCost        int64 `json:"openProductCost"`
	ReturnedProductCost    int64 `json:"returnedProductCost"`
	OtherProductCost       int64 `json:"otherProductCost"`
	KnownProductCostOrders int   `json:"knownProductCostOrders"`

	Shipping          int64 `json:"shipping"`
	Fees              int64 `json:"fees"`
	ReturnFreight     int64 `json:"returnFreight"`
	RedispatchFreight int64 `json:"redispatchFreight"`
	Packaging         int64 `json:"packaging"`
}

type ProfitStatement struct {
	CarrierFreight        ProfitCarrierFreight  `json:"carrierFreight"`
	InventoryLoss         InventoryLossReport   `json:"inventoryLoss"`
	Filter                ProfitStatementFilter `json:"filter"`
	Zone                  string                `json:"zone"`
	Cash                  ProfitStatementCash   `json:"cash"`
	Cohort                ProfitStatementCohort `json:"cohort"`
	Collected             CollectedProfit       `json:"collected"`
	Forecast              ProfitForecast        `json:"forecast"`
	OverheadByCategory    map[string]int64      `json:"overheadByCategory"`
	SavedSpend            *int64                `json:"savedSpend"`
	OperatingContribution *int64                `json:"operatingContribution"`
	Missing               map[string]int        `json:"missing"`
	UncoveredAdAccounts   []string              `json:"uncoveredAdAccounts"`
}

type statementCOD struct {
	OrderID                  string
	Gross, Net, Freight, Fee int64
}
type statementInspection struct {
	OrderItemID         string
	Sellable, Inspected int
}
type statementMoney struct {
	Kind, Category string
	Amount         int64
}

func (u *Orders) ProfitStatement(ctx context.Context, account string, f ProfitStatementFilter) (ProfitStatement, error) {
	out := ProfitStatement{Filter: f, Zone: ownerZone.String(), Missing: map[string]int{}, OverheadByCategory: map[string]int64{}, UncoveredAdAccounts: []string{}}
	start, end, err := ownerWindow(OwnerOverviewFilter{From: f.From, Through: f.Through, Currency: f.Currency}, time.Now())
	if err != nil {
		return out, err
	}
	err = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var orders []db.OrderModel
		if err := tx.Where("account_id=? AND currency=? AND created_at>=? AND created_at<?", account, f.Currency, start, end).Preload("Items").Limit(2001).Find(&orders).Error; err != nil {
			return err
		}
		if len(orders) > 2000 {
			return ErrOwnerOverviewRange
		}
		var events []statementMoney
		if err := tx.Model(&db.MoneyEvent{}).Where("account_id=? AND currency=? AND occurred_at>=? AND occurred_at<?", account, f.Currency, start, end).
			Select("kind,category,SUM(amount_minor) AS amount").Group("kind,category").Scan(&events).Error; err != nil {
			return err
		}
		if f.Currency == "LAK" {
			var period statementCOD
			if err := tx.Model(&db.CODRemittanceBatch{}).Where("account_id=? AND transferred_at>=? AND transferred_at<?", account, start, end).
				Select("COALESCE(SUM(gross_lak),0) AS gross, COALESCE(SUM(net_lak),0) AS net").Scan(&period).Error; err != nil {
				return err
			}
			out.Cash.CODGross, out.Cash.CODNet = period.Gross, period.Net
			mixed, e := codAdvanceSummary(tx, account, start, end)
			if e != nil {
				return e
			}
			out.Cash.AdvancePaid = mixed.AdvancePaidLAK
			out.Cash.AdvanceRecovery = mixed.AdvanceNetLAK
			out.Cash.AdvanceDeductions = mixed.AdvanceDeductionsLAK
			out.Cash.AdvanceGrossRecovered = mixed.AdvanceNetLAK + mixed.AdvanceDeductionsLAK
			out.Cash.ExternalCOD = mixed.ExternalNetLAK
			out.Cash.BankCOD = mixed.BankNetLAK

		}
		for _, event := range events {
			out.addCash(event)
		}
		outgo := out.Cash.AdvancePaid + out.Cash.Refunds + out.Cash.Overhead + out.Cash.Capex + out.Cash.Inventory + out.Cash.AdsPayments + out.Cash.ShippingPayments + out.Cash.Unclassified
		flow := reconcileCashFlow(out.Cash.Receipts, out.Cash.CODNet, out.Cash.AdvanceRecovery, out.Cash.ExternalCOD, out.Cash.BankCOD, outgo)
		out.Cash.TotalMoneyIn, out.Cash.Net, out.Cash.BankInclusiveNet, out.Cash.CODAllocationDifference = flow.TotalMoneyIn, flow.ShopNet, flow.BankInclusiveNet, flow.CODAllocationDifference
		if flow.CODAllocationDifference != 0 {
			out.Missing["cod_cash_allocation"]++
		}
		loss, e := loadInventoryLoss(tx, account, f.Currency, start, end)
		if e != nil {
			return e
		}
		out.InventoryLoss = loss
		if loss.Unknown > 0 {
			out.Missing["stock_damage_cost_missing"] += int(loss.Unknown)
		}
		if err := loadStatementCohort(tx, account, orders, &out); err != nil {
			return err
		}
		if loss.Unknown > 0 {
			if out.Forecast.Missing == nil {
				out.Forecast.Missing = map[string]int{}
			}
			out.Forecast.Missing["stock_damage_cost_missing"] += int(loss.Unknown)
		}
		if out.Cash.AdvanceDeductions > 0 {
			if err := allocateAdvanceCosts(tx, account, start, end, &out); err != nil {
				return err
			}
		}
		if err := loadStatementSpend(tx, account, start, end, &out); err != nil {
			return err
		}
		var otherCurrencyOrders int64
		if err := tx.Model(&db.OrderModel{}).Where("account_id=? AND currency<>? AND created_at>=? AND created_at<?", account, f.Currency, start, end).Count(&otherCurrencyOrders).Error; err != nil {
			return err
		}
		if otherCurrencyOrders > 0 && out.SavedSpend != nil && *out.SavedSpend > 0 {
			out.Missing["shared_spend_currency"]++
		}

		if end.After(time.Now()) {
			out.Missing["open_period"]++
		}
		out.finalizeCollectedProfit()
		if len(out.Missing) == 0 && out.SavedSpend != nil {
			c := out.Cohort
			contribution := c.Sales - c.Refunds - c.COGS + c.RecoveredCOGS - c.Shipping - c.Fees - c.ReturnFreight - c.RedispatchFreight - c.Packaging - out.Cash.AdvanceCostAllocated - out.InventoryLoss.Cost - *out.SavedSpend - out.Cash.Overhead
			out.OperatingContribution = &contribution
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return out, err
}

func (out *ProfitStatement) addCash(event statementMoney) {
	switch event.Kind {
	case "receipt":
		out.Cash.Receipts += event.Amount
	case "refund":
		out.Cash.Refunds += event.Amount
	case "expense":
		switch event.Category {
		case "rent", "salary", "utilities", "office_supplies", "maintenance", "general_operating":
			out.Cash.Overhead += event.Amount
			out.OverheadByCategory[event.Category] += event.Amount
		case "equipment":
			out.Cash.Capex += event.Amount
		case "purchase_payment", "packaging_purchase":
			out.Cash.Inventory += event.Amount
		case "ads_payment":
			out.Cash.AdsPayments += event.Amount
		case "return_shipping_payment":
			out.Cash.ReturnShippingPayments += event.Amount
			out.Cash.ShippingPayments += event.Amount
		case "shipping_payment", "insurance_payment":
			out.Cash.ShippingPayments += event.Amount
		default:
			out.Cash.Unclassified += event.Amount
			out.Missing["unclassified_expense"]++
		}
	}
}

func loadStatementCohort(tx *gorm.DB, account string, orders []db.OrderModel, out *ProfitStatement) error {
	if len(orders) == 0 {
		return nil
	}
	if err := attachCarrierFollowups(tx, account, orders, time.Now()); err != nil {
		return err
	}
	ids := make([]string, 0, len(orders))
	for _, o := range orders {
		ids = append(ids, o.ID)
	}
	var events []struct {
		OrderID, Kind string
		Amount        int64
	}
	if err := tx.Model(&db.MoneyEvent{}).Where("account_id=? AND order_id IN ? AND currency=? AND kind IN ?", account, ids, out.Filter.Currency, []string{"receipt", "refund"}).
		Select("order_id,kind,SUM(amount_minor) AS amount").Group("order_id,kind").Scan(&events).Error; err != nil {
		return err
	}
	cash := map[string]attributionCash{}
	for _, event := range events {
		value := cash[event.OrderID]
		if event.Kind == "receipt" {
			value.receipt = event.Amount
		} else {
			value.refund = event.Amount
		}
		cash[event.OrderID] = value
	}
	var lines []statementCOD
	if err := tx.Model(&db.CODRemittanceLine{}).Where("account_id=? AND order_id IN ?", account, ids).
		Select("order_id,SUM(gross_lak) AS gross,SUM(net_lak) AS net,SUM(freight_lak) AS freight,SUM(fee_lak) AS fee").Group("order_id").Scan(&lines).Error; err != nil {
		return err
	}
	cod := map[string]statementCOD{}
	for _, line := range lines {
		cod[line.OrderID] = line
	}
	var inspections []statementInspection
	if err := tx.Table("return_inspection_items i").Joins("JOIN return_inspections r ON r.id=i.inspection_id AND r.account_id=i.account_id").
		Joins("JOIN order_item_models oi ON oi.id=i.order_item_id AND oi.order_id=r.order_id").
		Where("r.account_id=? AND r.order_id IN ?", account, ids).
		Select("i.order_item_id,SUM(i.sellable) AS sellable,SUM(i.sellable+i.damaged+i.lost) AS inspected").Group("i.order_item_id").Scan(&inspections).Error; err != nil {
		return err
	}
	recovered := map[string]statementInspection{}
	for _, item := range inspections {
		recovered[item.OrderItemID] = item
	}
	children, err := carrierProfitChildren(tx, account, orders)
	if err != nil {
		return err
	}
	tracks := append([]db.OrderModel(nil), orders...)
	for _, links := range children {
		for _, child := range links {
			tracks = append(tracks, db.OrderModel{DeliveryCourier: "Anousith Express", DeliveryTracking: child.Tracking})
		}
	}
	carrierEvidence, err := loadCollectedCarrierEvidence(tx, account, tracks)
	if err != nil {
		return err
	}
	conflicts, err := redispatchCostConflicts(tx, account, children)
	if err != nil {
		return err
	}
	for _, o := range orders {
		// Parent-level fees can include redispatch costs. Do not assume they
		// are distinct from the child fee. No actual cost is persisted here.
		bank := cod[o.ID]
		overlap := conflicts[o.ID] || out.Cash.ShippingPayments > 0 || o.ReturnFee > 0 || (o.ActualShipping != nil && *o.ActualShipping > 0) || (o.Fees != nil && *o.Fees > 0) || bank.Freight > 0 || bank.Fee > 0
		for _, child := range children[o.ID] {
			cost := out.CarrierFreight.observeRedispatch(o, child, carrierEvidence[child.Tracking], overlap)
			out.Cohort.RedispatchFreight += cost
			out.Collected.RedispatchFreight += cost
			out.Collected.KnownOrderContribution -= cost
			out.Forecast.RedispatchFreight += cost
		}
		if carrierReportFulfillment(o) == "review" {
			// Report-only state: no order or money mutation. The exact current
			// carrier receipt and independent cash/bank ledger remain available.
			o.FulfillmentStatus = "review"
			before := out.Collected.Missing["carrier_completion_review"]
			out.addOrderWithCarrierFreight(o, cash[o.ID], bank, carrierEvidence[o.DeliveryTracking], len(children[o.ID]) > 0, recovered)
			if out.Collected.Missing == nil {
				out.Collected.Missing = map[string]int{}
			}
			if out.Collected.Missing["carrier_completion_review"] == before {
				out.Collected.Missing["carrier_completion_review"]++
			}
			continue
		}
		out.addOrderWithCarrierFreight(o, cash[o.ID], bank, carrierEvidence[o.DeliveryTracking], len(children[o.ID]) > 0, recovered)
	}
	if out.CarrierFreight.RedispatchPending > 0 {
		out.Missing["redispatch_fee_allocation"] += out.CarrierFreight.RedispatchPending
		out.Collected.Missing["redispatch_fee_allocation"] += out.CarrierFreight.RedispatchPending
		out.Forecast.Missing["redispatch_fee_allocation"] += out.CarrierFreight.RedispatchPending
	}
	return nil
}

// An accepted carrier charge with unresolved payer or conflicting recorded
// expense is not proof of reconciled cost. Preserve the known reference amounts
// while preventing a misleading final profit even if local fields are populated.
func (out *ProfitStatement) addOrderWithCarrierFreight(o db.OrderModel, cash attributionCash, bank statementCOD, parcel carrier.MerchantParcel, hasChildren bool, inspected map[string]statementInspection) {
	known, unknown := out.CarrierFreight.KnownParcels, out.CarrierFreight.UnknownOrders
	o = out.CarrierFreight.apply(o, parcel, bank, hasChildren)
	review := out.CarrierFreight.KnownParcels > known && out.CarrierFreight.UnknownOrders > unknown
	finalized, completed := out.Cohort.Finalized, out.Collected.CompletedOrders
	verifiedContribution := out.Collected.KnownOrderContribution
	out.addCohortOrder(o, cash, bank, inspected)
	out.Collected.add(o, cash, bank, parcel, inspected)
	out.Forecast.add(o, inspected)
	if review {
		out.Missing["carrier_freight_allocation"]++
		out.Collected.Missing["carrier_freight_allocation"]++
		out.Forecast.Missing["carrier_freight_allocation"]++
		// Keep amounts as recorded references, but exclude an unresolved bill
		// from the UI’s verified-order contribution subtotal.
		if out.Collected.CompletedOrders > completed {
			out.Collected.KnownOrderContribution = verifiedContribution
		}
		out.Cohort.Finalized = finalized
		out.Collected.CompletedOrders = completed
	}
}

func (out *ProfitStatement) addCohortOrder(o db.OrderModel, cash attributionCash, cod statementCOD, inspected map[string]statementInspection) {
	c := &out.Cohort
	c.Orders++
	c.Receipts += cash.receipt
	c.Refunds += cash.refund
	if o.Currency == "LAK" {
		c.CODGross += cod.Gross
		c.CODNet += cod.Net
	}
	complete := true
	flag := func(code string) { out.Missing[code]++; complete = false }
	scale := float64(monetaryScale(o.Currency))
	amount := func(value float64) int64 {
		n, ok := attributionAmount(value, scale)
		if !ok {
			flag("invalid_amount")
		}
		return n
	}
	sales := amount(o.TotalAmount)
	if o.FulfillmentStatus == "cancelled" {
		if cash.receipt == 0 && cash.refund == 0 && cod.Gross == 0 && o.DeliveryTracking == "" {
			return
		}
		flag("cancelled_with_activity")
	}
	if o.FulfillmentStatus == "review" {
		flag("carrier_completion_review")
	} else if o.FulfillmentStatus != "delivered" && o.FulfillmentStatus != "returned" {
		flag("fulfillment_open")
	}
	if o.CODMerchantAdvanceLAK > 0 {
		flag("merchant_advance_pending_sale")
	} else if o.FulfillmentStatus != "review" {
		c.Sales += sales
	}
	if !o.CostKnown {
		flag("cogs_missing")
	} else {
		orderCOGS := amount(o.ProductCost)
		c.COGS += orderCOGS
		c.KnownProductCostOrders++
		var recoveredCost int64
		for _, item := range o.Items {
			result := inspected[item.ID]
			if o.FulfillmentStatus == "returned" && result.Inspected != item.Quantity {
				flag("return_inspection_missing")
			}
			if result.Sellable > 0 && result.Sellable <= item.Quantity && result.Inspected <= item.Quantity {
				recoveredCost += amount(float64(result.Sellable) * item.CostPrice)
			}
		}
		netCost := orderCOGS
		if recoveredCost > orderCOGS {
			flag("return_cost_conflict")
		} else {
			c.RecoveredCOGS += recoveredCost
			netCost -= recoveredCost
		}
		switch o.FulfillmentStatus {
		case "delivered":
			c.DeliveredProductCost += netCost
		case "returned":
			c.ReturnedProductCost += netCost
		case "pending", "confirmed", "packing", "packed", "shipping", "shipped", "in_transit", "arrived":
			c.OpenProductCost += netCost
		default:
			c.OtherProductCost += netCost
		}
		if o.FulfillmentStatus == "returned" && len(o.Items) == 0 {
			flag("return_inspection_missing")
		}
	}
	c.Packaging += amount(o.PackagingCost)
	c.ReturnFreight += amount(o.ReturnFee)
	if o.ReturnFee != 0 && cod.Freight != 0 {
		flag("return_freight_overlap")
	}
	if o.FulfillmentStatus == "returned" && o.ReturnFee == 0 && o.DeliveryCourier != "Store Pickup" {
		flag("return_freight_unconfirmed")
	}
	mergeCost := func(recorded *float64, deducted int64) int64 {
		if recorded == nil {
			if deducted == 0 {
				flag("actual_shipping_or_fee_missing")
			}
			return deducted
		}
		n := amount(*recorded)
		if deducted != 0 && n != 0 && n != deducted {
			flag("cod_deduction_overlap")
		}
		return max(n, deducted)
	}
	shipping, fees := o.ActualShipping, o.Fees
	zero := 0.0
	if o.DeliveryCourier == "Store Pickup" && shipping == nil {
		shipping = &zero
	}
	if o.DeliveryCourier == "Store Pickup" && o.PaymentMethod == "cash" && fees == nil {
		fees = &zero
	}
	c.Shipping += mergeCost(shipping, cod.Freight)
	c.Fees += mergeCost(fees, cod.Fee)
	received := cash.receipt + cod.Gross
	if o.IsCOD && (o.Currency != "LAK" || cod.Gross != amount(o.CODAmount) || cod.Net != cod.Gross-cod.Freight-cod.Fee) {
		flag("cod_unreconciled")
	}
	if !o.IsCOD && cod.Gross != 0 {
		flag("cod_unreconciled")
	}
	if received != sales || cash.refund > received || ((o.PaymentStatus == "refunded" || o.FulfillmentStatus == "returned") && cash.refund != sales) {
		flag("receipts_or_refunds_unreconciled")
	}
	if complete {
		c.Finalized++
	}
}

func loadStatementSpend(tx *gorm.DB, account string, start, end time.Time, out *ProfitStatement) error {
	selection, err := readFinanceAdPreferences(tx, account)
	if err != nil {
		return err
	}
	inclusion := map[string]bool{}
	for _, a := range selection.Selected {
		inclusion[a] = true
	}
	included := func(a string) bool { return !selection.Configured || inclusion[a] }

	var snapshots []db.InsightSnapshot
	if err := tx.Where("account_id=? AND period=?", account, out.Filter.From+"/"+out.Filter.Through).Find(&snapshots).Error; err != nil {
		return err
	}
	var evidence []db.AdEvidence
	if err := tx.Where("account_id=?", account).Find(&evidence).Error; err != nil {
		return err
	}
	byAd := map[string]db.AdEvidence{}
	known := map[string]bool{}
	for _, ad := range evidence {
		byAd[ad.AdID] = ad
		if ad.AdAccount != "" && included(ad.AdAccount) {
			known[ad.AdAccount] = true
		}
	}
	observed, e := observedAdAccounts(tx, account)
	if e != nil {
		return e
	}
	for _, row := range observed {
		if included(row.AdAccount) {
			known[row.AdAccount] = true
		}
	}
	if selection.Configured {
		for _, a := range selection.Selected {
			known[a] = true
		}
	}
	covered := map[string]bool{}
	var spend int64
	for _, snapshot := range snapshots {
		if !included(snapshot.AdAccount) {
			continue
		}
		known[snapshot.AdAccount] = true
		zone, err := time.LoadLocation(snapshot.Zone)
		var lines []db.SpendSnapshot
		if err != nil || !start.Equal(time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, zone)) ||
			!end.Equal(time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, zone)) ||
			json.Unmarshal([]byte(snapshot.Data), &lines) != nil || len(lines) == 0 && (!snapshot.VerifiedZero || snapshot.Currency == "" || snapshot.FX <= 0) {
			continue
		}
		if len(lines) == 0 && snapshot.VerifiedZero && snapshot.Currency != out.Filter.Currency && out.Filter.Currency != "LAK" {
			continue
		}
		seen := map[string]bool{}
		total := 0.0
		valid := true
		for _, line := range lines {
			ad := byAd[line.AdID]
			fx := line.FX
			if line.Currency == out.Filter.Currency {
				fx = 1
			} else if out.Filter.Currency != "LAK" {
				fx = 0
			}
			if ad.AdID == "" || ad.AdAccount != snapshot.AdAccount || line.AdAccount != ad.AdAccount || line.Campaign != ad.Campaign || line.AdSet != ad.AdSet ||
				seen[line.AdID] || fx <= 0 || line.Currency == "" || line.Spend < 0 {
				valid = false
				break
			}
			seen[line.AdID] = true
			total += line.Spend * fx
		}
		amount, ok := attributionAmount(total, float64(monetaryScale(out.Filter.Currency)))
		if valid && ok && !covered[snapshot.AdAccount] && spend <= math.MaxInt64-amount {
			covered[snapshot.AdAccount] = true
			spend += amount
		}
	}
	for adAccount := range known {
		if !covered[adAccount] {
			out.UncoveredAdAccounts = append(out.UncoveredAdAccounts, adAccount)
		}
	}
	sort.Strings(out.UncoveredAdAccounts)
	if len(covered) > 0 {
		out.SavedSpend = &spend
	}
	// A positive saved Meta insight is pre-VAT, even without account preferences.
	if spend > 0 {
		out.Missing["ads_vat_fx_review"]++
	}
	// Cash ad payments can settle a different billing period. Do not subtract
	// both them and insight spend, or claim they reconcile without evidence.
	if out.Cash.AdsPayments > 0 {
		out.Missing["ads_payment_review"]++
	}
	if len(known) == 0 || len(out.UncoveredAdAccounts) > 0 {
		out.Missing["saved_spend_coverage"]++
	}
	return nil
}
