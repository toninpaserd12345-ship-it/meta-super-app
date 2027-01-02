package usecase

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"testing"
	"time"

	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestPurchaseAllocationAndPartialReceiptReconcile(t *testing.T) {
	items := []db.PurchaseItem{{UnitCost: 110, Quantity: 2}, {UnitCost: 90, Quantity: 3}}
	total, err := allocatePurchase(items, 17, 5, 4)
	if err != nil || total != 508 {
		t.Fatalf("total=%d err=%v", total, err)
	}
	for _, item := range items {
		var received int64
		for item.Received < item.Quantity {
			received += receiptCost(item, 1)
			item.Received++
		}
		if received != item.LandedTotal {
			t.Fatalf("received cost %d, want %d", received, item.LandedTotal)
		}
	}
	if _, err := allocatePurchase([]db.PurchaseItem{{UnitCost: 1, Quantity: 1}}, 0, 0, 2); err == nil {
		t.Fatal("negative landed cost accepted")
	}
}

func TestPurchaseCostPreservesUnknownOpeningStock(t *testing.T) {
	unknown, err := nextPurchaseCost(db.PurchaseSKUCost{}, 5, 3, 240, "LAK")
	if err != nil || unknown.Complete || unknown.Quantity != 8 {
		t.Fatalf("unexpected opening-stock evidence: %+v %v", unknown, err)
	}
	known, err := nextPurchaseCost(unknown, 0, 2, 200, "LAK")
	if err != nil || !known.Complete || known.CostMinor != 200 {
		t.Fatalf("unexpected empty-stock restart: %+v %v", known, err)
	}
	weighted, err := nextPurchaseCost(known, 2, 3, 450, "LAK")
	if err != nil || !weighted.Complete || weighted.Quantity != 5 || weighted.CostMinor != 650 {
		t.Fatalf("unexpected weighted evidence: %+v %v", weighted, err)
	}
	returned, err := nextPurchaseCost(weighted, 5, -2, 230, "LAK")
	if err != nil || !returned.Complete || returned.Quantity != 3 || returned.CostMinor != 390 {
		t.Fatalf("return must remove average valuation, not supplier credit: %+v %v", returned, err)
	}
	for _, tc := range []struct {
		qty      int64
		currency string
	}{{5, "USD"}, {6, "LAK"}} {
		unverified, err := nextPurchaseCost(weighted, tc.qty, 1, 100, tc.currency)
		if err != nil || unverified.Complete {
			t.Fatalf("mixed currency or unreconciled quantity accepted: %+v %v", unverified, err)
		}
	}
}

func TestPurchaseDateAndReturnRounding(t *testing.T) {
	if !validPurchaseDates("2026-12-31", "2027-01-01") || validPurchaseDates("2026-12-31", "2026-12-30") || validPurchaseDates("2026-02-30", "") {
		t.Fatal("invalid date rules")
	}
	item := db.PurchaseItem{Quantity: 3, LandedTotal: 100}
	first := receiptCost(item, 1)
	item.Received = 1
	later := receiptCost(item, 2)
	if first+later != 100 {
		t.Fatal("return rounding failed to reconcile")
	}
}

func TestPurchaseRestoreExactSnapshotAndUnknownCost(t *testing.T) {
	item := db.OrderItemModel{CostSource: "weighted_purchase", TotalCost: 100, Quantity: 3}
	first, ok := restoredSaleCost(item, "LAK", 0, 1)
	last, lastOK := restoredSaleCost(item, "LAK", 1, 2)
	if !ok || !lastOK || first != 33 || last != 67 {
		t.Fatalf("restored costs %d and %d", first, last)
	}
	base := db.PurchaseSKUCost{Currency: "LAK", Quantity: 2, CostMinor: 80, Complete: true}
	restored, err := nextRestoredSKUCost(base, 2, 1, first, "LAK", true)
	if err != nil || !restored.Complete || restored.Quantity != 3 || restored.CostMinor != 113 {
		t.Fatalf("restored pool: %+v, %v", restored, err)
	}
	item.CostSource = "catalog"
	if _, known := restoredSaleCost(item, "LAK", 0, 1); known {
		t.Fatal("catalog cost accepted as receipt evidence")
	}
	unknown, err := nextRestoredSKUCost(base, 2, 1, 0, "LAK", false)
	if err != nil || unknown.Complete || unknown.Quantity != 3 {
		t.Fatalf("unknown return: %+v, %v", unknown, err)
	}
	crossCurrency, err := nextRestoredSKUCost(base, 2, 1, 100, "USD", true)
	if err != nil || crossCurrency.Complete {
		t.Fatalf("cross-currency restoration: %+v, %v", crossCurrency, err)
	}
}

func TestPurchasePaymentRequiresConfirmedEvidence(t *testing.T) {
	input := PurchaseAction{AmountMinor: 1250, Reference: "synthetic-reference", Method: "transfer", Date: "2026-12-31", Confirmed: true}
	now := time.Date(2026, 12, 31, 1, 0, 0, 0, time.UTC)
	if _, err := validatePurchasePayment("account", "actor", input, now); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*PurchaseAction){
		func(in *PurchaseAction) { in.Confirmed = false }, func(in *PurchaseAction) { in.Method = "other" },
		func(in *PurchaseAction) { in.Date = "2027-01-01" }, func(in *PurchaseAction) { in.Reference = "" },
		func(in *PurchaseAction) { in.AmountMinor = 0 }, func(in *PurchaseAction) { in.Amount = 1250 },
	} {
		invalid := input
		change(&invalid)
		if _, err := validatePurchasePayment("account", "actor", invalid, now); err == nil {
			t.Fatal("invalid payment evidence accepted")
		}
	}
	ledgerID := "synthetic-ledger"
	prior := db.PurchaseEvent{Amount: 1250, PaymentDate: input.Date, PaymentMethod: "transfer", MoneyEventID: &ledgerID}
	if !samePurchasePayment(prior, input) {
		t.Fatal("identical linked evidence should be replayable")
	}
	prior.MoneyEventID = nil
	if samePurchasePayment(prior, input) {
		t.Fatal("historical unverified payment treated as linked")
	}
}

func TestPurchaseCreationIdempotencyDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.Supplier{}, &db.Purchase{}, &db.PurchaseItem{}, &db.PurchaseEvent{}); e != nil {
		t.Fatal(e)
	}
	account, foreign := uuid.NewString(), uuid.NewString()
	supplier := db.Supplier{ID: uuid.NewString(), AccountID: account, Name: "Fixture supplier"}
	warehouse := db.WarehouseModel{ID: uuid.NewString(), AccountID: account, Name: "Fixture warehouse", IsActive: true}
	product := db.ProductModel{ID: uuid.NewString(), AccountID: account, Name: "Fixture product", Price: "100"}
	insertOwnerFixtures(t, g, &supplier, &warehouse, &product)
	key := uuid.NewString()
	purchase := db.Purchase{SupplierID: supplier.ID, WarehouseID: warehouse.ID, Currency: "LAK", PurchaseDate: "2027-01-02", Freight: 10000, CreateRequestKey: &key, Items: []db.PurchaseItem{{ProductID: product.ID, Quantity: 2, UnitCost: 45000}}}
	u := NewInventory(g)
	ctx := context.Background()
	type answer struct {
		row db.Purchase
		err error
	}
	ch := make(chan answer, 2)
	for i := 0; i < 2; i++ {
		go func() { row, e := u.CreatePurchase(ctx, account, "fixture-owner", purchase); ch <- answer{row, e} }()
	}
	first, second := <-ch, <-ch
	if first.err != nil || second.err != nil || first.row.ID != second.row.ID || first.row.Total != 100000 {
		t.Fatalf("duplicate/retry mismatch: %v %v", first.err, second.err)
	}
	changed := purchase
	changed.Freight++
	if _, e := u.CreatePurchase(ctx, account, "fixture-owner", changed); !errors.Is(e, ErrPurchaseCreateConflict) {
		t.Fatalf("changed retry accepted %v", e)
	}
	if _, e := u.CreatePurchase(ctx, foreign, "fixture-owner", purchase); e == nil {
		t.Fatal("foreign purchase created")
	}
	var count int64
	if e := g.Model(&db.Purchase{}).Where("account_id=?", account).Count(&count).Error; e != nil || count != 1 {
		t.Fatalf("purchase duplicated %d %v", count, e)
	}
}

// A lost response must not have a second financial or inventory effect when
// the operator retries the same request key, including after returning all stock.
func TestPurchaseReturnReplayLedgerDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.Supplier{}, &db.Purchase{}, &db.PurchaseItem{}, &db.PurchaseEvent{}); e != nil {
		t.Fatal(e)
	}
	a, owner := uuid.NewString(), uuid.NewString()
	supplier := db.Supplier{ID: uuid.NewString(), AccountID: a, Name: "Synthetic supplier"}
	warehouse := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Synthetic warehouse", IsActive: true}
	q := int64(0)
	product := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Synthetic return product", Price: "100000", Quantity: &q, Currency: "LAK"}
	insertOwnerFixtures(t, g, &supplier, &warehouse, &product)
	u := NewInventory(g)
	ctx := context.Background()
	key := uuid.NewString()
	p, e := u.CreatePurchase(ctx, a, owner, db.Purchase{SupplierID: supplier.ID, WarehouseID: warehouse.ID, Currency: "LAK", CreateRequestKey: &key, Items: []db.PurchaseItem{{ProductID: product.ID, Quantity: 2, UnitCost: 50000}}})
	if e != nil {
		t.Fatal(e)
	}
	item := p.Items[0].ID
	receive := PurchaseAction{RequestKey: uuid.NewString(), ItemID: item, Quantity: 2, Reference: "synthetic receive"}
	payment := PurchaseAction{RequestKey: uuid.NewString(), AmountMinor: 50000, Method: "cash", Date: time.Now().In(time.FixedZone("ICT", 7*3600)).Format(time.DateOnly), Confirmed: true, Reference: "synthetic payment"}
	returned := PurchaseAction{RequestKey: uuid.NewString(), ItemID: item, Quantity: 1, Amount: 50000, Reference: "synthetic return"}
	for _, step := range []struct {
		kind  string
		input PurchaseAction
	}{{"receipt", receive}, {"payment", payment}, {"return", returned}} {
		for i := 0; i < 2; i++ {
			p, e = u.ApplyPurchase(ctx, a, owner, p.ID, step.kind, step.input)
			if e != nil {
				t.Fatalf("%s replay %d: %v", step.kind, i, e)
			}
		}
	}
	if p.Total != 100000 || p.Paid != 50000 || p.SupplierCredit != 50000 || p.ReceivedCost != 50000 || p.Items[0].Received != 2 || p.Items[0].Returned != 1 || len(p.Events) != 3 {
		t.Fatalf("unexpected purchase after replay %+v", p)
	}
	changed := returned
	changed.Amount = 1
	if _, e = u.ApplyPurchase(ctx, a, owner, p.ID, "return", changed); !errors.Is(e, ErrProcurement) {
		t.Fatalf("changed replay accepted %v", e)
	}
	var stock db.WarehouseStockModel
	var cost db.PurchaseSKUCost
	if e = g.Where("account_id=? AND product_id=? AND warehouse_id=?", a, product.ID, warehouse.ID).Take(&stock).Error; e != nil || stock.Quantity != 1 {
		t.Fatalf("stock %+v %v", stock, e)
	}
	if e = g.Where("account_id=? AND product_id=? AND warehouse_id=?", a, product.ID, warehouse.ID).Take(&cost).Error; e != nil || cost.Quantity != 1 || cost.CostMinor != 50000 || !cost.Complete {
		t.Fatalf("cost %+v %v", cost, e)
	}
	var money []db.MoneyEvent
	var moves []db.StockMovement
	if e = g.Where("account_id=?", a).Find(&money).Error; e != nil || len(money) != 1 || money[0].Kind != "expense" || money[0].AmountMinor != 50000 {
		t.Fatalf("supplier credit became cash %+v %v", money, e)
	}
	if e = g.Where("account_id=?", a).Find(&moves).Error; e != nil || len(moves) != 2 {
		t.Fatalf("stock movements duplicated %+v %v", moves, e)
	}
}
