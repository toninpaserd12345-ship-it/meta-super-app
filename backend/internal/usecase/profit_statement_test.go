package usecase

import (
	"testing"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestProfitStatementCODAndSellableRecovery(t *testing.T) {
	freight, fee := float64(10), float64(5)
	statement := ProfitStatement{Missing: map[string]int{}, OverheadByCategory: map[string]int64{}}
	order := db.OrderModel{Currency: "LAK", IsCOD: true, TotalAmount: 100, CODAmount: 100, FulfillmentStatus: "delivered", CostKnown: true, ProductCost: 40, ActualShipping: &freight, Fees: &fee}
	statement.addCohortOrder(order, attributionCash{}, statementCOD{Gross: 100, Net: 85, Freight: 10, Fee: 5}, nil)
	if c := statement.Cohort; c.Finalized != 1 || c.Shipping != 10 || c.Fees != 5 || c.CODNet != 85 || c.DeliveredProductCost != 40 || c.KnownProductCostOrders != 1 || len(statement.Missing) != 0 {
		t.Fatalf("COD reconciliation: %+v", statement)
	}
	order.IsCOD = false
	order.FulfillmentStatus = "returned"
	order.ReturnFee = 10
	order.Items = []db.OrderItemModel{{ID: "item", Quantity: 2, CostPrice: 20}}
	statement.addCohortOrder(order, attributionCash{receipt: 100, refund: 100}, statementCOD{}, map[string]statementInspection{"item": {Sellable: 1, Inspected: 2}})
	if c := statement.Cohort; c.RecoveredCOGS != 20 || c.Refunds != 100 || c.Finalized != 2 || c.ReturnedProductCost != 20 || c.KnownProductCostOrders != 2 {
		t.Fatalf("return reconciliation: %+v", statement)
	}
	order.ActualShipping = nil
	statement.addCohortOrder(order, attributionCash{}, statementCOD{}, nil)
	if statement.Cohort.Finalized != 2 || statement.Missing["return_inspection_missing"] != 1 || statement.Missing["actual_shipping_or_fee_missing"] != 1 {
		t.Fatalf("missing evidence: %+v", statement)
	}
}
func TestProfitStatementCashExpenseSeparation(t *testing.T) {
	statement := ProfitStatement{Missing: map[string]int{}, OverheadByCategory: map[string]int64{}}
	for _, category := range []string{"rent", "equipment", "purchase_payment", "ads_payment", "shipping_payment", "return_shipping_payment", "other", "office_supplies", "maintenance", "general_operating"} {
		statement.addCash(statementMoney{Kind: "expense", Category: category, Amount: 100})
	}
	c := statement.Cash
	if c.Overhead != 400 || c.Capex != 100 || c.Inventory != 100 || c.AdsPayments != 100 || c.ShippingPayments != 200 || c.ReturnShippingPayments != 100 || c.Unclassified != 100 || statement.Missing["unclassified_expense"] != 1 {
		t.Fatalf("cash categories: %+v", statement)
	}
}

func TestProfitProductCostBreakdown(t *testing.T) {
	statement := ProfitStatement{Missing: map[string]int{}}
	for _, row := range []struct {
		status string
		cost   float64
		known  bool
	}{
		{"delivered", 70, true}, {"shipped", 30, true}, {"pending", 20, true}, {"cancelled", 10, true}, {"confirmed", 0, false},
	} {
		o := db.OrderModel{Currency: "LAK", FulfillmentStatus: row.status, ProductCost: row.cost, CostKnown: row.known, DeliveryTracking: "fixture"}
		statement.addCohortOrder(o, attributionCash{}, statementCOD{}, nil)
	}
	c := statement.Cohort
	if c.DeliveredProductCost != 70 || c.OpenProductCost != 50 || c.OtherProductCost != 10 || c.ReturnedProductCost != 0 || c.KnownProductCostOrders != 4 || statement.Missing["cogs_missing"] != 1 || c.COGS-c.RecoveredCOGS != c.DeliveredProductCost+c.OpenProductCost+c.ReturnedProductCost+c.OtherProductCost {
		t.Fatalf("product cost breakdown: %+v", statement)
	}
}

func TestCashFlowSeparatesExternalCODAndUnallocatedBankMoney(t *testing.T) {
	flow := reconcileCashFlow(0, 300000, 200000, 50000, 550000, 210000)
	if flow.ShopNet != 290000 || flow.BankInclusiveNet != 340000 || flow.TotalMoneyIn != 550000 || flow.CODAllocationDifference != 0 {
		t.Fatalf("mixed cash: %+v", flow)
	}
	flow = reconcileCashFlow(1000, 300000, 200000, 50000, 560000, 210000)
	if flow.ShopNet != 291000 || flow.BankInclusiveNet != 351000 || flow.TotalMoneyIn != 561000 || flow.CODAllocationDifference != 10000 {
		t.Fatalf("unallocated bank funds: %+v", flow)
	}
	flow = reconcileCashFlow(100, 0, 0, 0, 0, 20)
	if flow.ShopNet != 80 || flow.BankInclusiveNet != 80 || flow.CODAllocationDifference != 0 {
		t.Fatalf("ordinary receipts: %+v", flow)
	}
}
