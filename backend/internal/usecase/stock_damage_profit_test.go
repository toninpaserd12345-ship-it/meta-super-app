package usecase

import (
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
	"time"
)

func TestDamageCostSnapshotReconciliation(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	a, owner := uuid.NewString(), uuid.NewString()
	w := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "QA", IsActive: true}
	q := int64(5)
	price, cost := 100000., 60000.
	p := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "catalog item", Currency: "LAK", Quantity: &q, SalePrice: &price, Cost: &cost}
	p2 := p
	p2.ID = uuid.NewString()
	p2.Name = "weighted item"
	w1 := db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ProductID: p.ID, Quantity: q}
	w2 := w1
	w2.ID = uuid.NewString()
	w2.ProductID = p2.ID
	pool := db.PurchaseSKUCost{AccountID: a, WarehouseID: w.ID, ProductID: p2.ID, SKU: skuKey("", ""), Currency: "LAK", Quantity: q, CostMinor: 250000, Complete: true}
	insertOwnerFixtures(t, g, &w, &p, &p2, &w1, &w2, &pool)
	u := NewInventory(g)
	in := StockAdjustment{WarehouseID: w.ID, Reason: "damaged", Note: "QA", Quantity: 2, RequestKey: uuid.NewString()}
	if e := u.AdjustStock(t.Context(), a, p.ID, owner, in); e != nil {
		t.Fatal(e)
	}
	if e := u.AdjustStock(t.Context(), a, p.ID, owner, in); e != nil {
		t.Fatal("idempotent retry", e)
	}
	in.RequestKey = uuid.NewString()
	in.Quantity = 1
	if e := u.AdjustStock(t.Context(), a, p2.ID, owner, in); e != nil {
		t.Fatal(e)
	}
	var persisted db.PurchaseSKUCost
	if e := g.Where("account_id=? AND warehouse_id=? AND product_id=? AND sku=?", a, w.ID, p2.ID, skuKey("", "")).Take(&persisted).Error; e != nil || persisted.Quantity != 4 || persisted.CostMinor != 200000 || !persisted.Complete {
		t.Fatalf("remaining weighted pool %+v %v", persisted, e)
	}
	if e := g.Model(&p).Update("cost", 999999).Error; e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	insertOwnerFixtures(t, g, &db.StockMovement{ID: uuid.NewString(), AccountID: a, ProductID: p.ID, WarehouseID: w.ID, Reason: "damaged", Delta: -1, CreatedAt: now}, &db.StockMovement{ID: uuid.NewString(), AccountID: a, ProductID: p.ID, WarehouseID: w.ID, Reason: "return_damaged", Delta: -1, CreatedAt: now})
	report, e := loadInventoryLoss(g, a, "LAK", now.Add(-time.Hour), now.Add(time.Hour))
	if e != nil || report.Cost != 170000 || report.Units != 4 || report.Movements != 3 || report.Unknown != 1 {
		t.Fatalf("damage report %+v %v", report, e)
	}
	other, e := loadInventoryLoss(g, uuid.NewString(), "LAK", now.Add(-time.Hour), now.Add(time.Hour))
	if e != nil || other.Cost != 0 || other.Movements != 0 {
		t.Fatalf("tenant leak %+v %v", other, e)
	}
	var cashCount int64
	if e = g.Model(&db.MoneyEvent{}).Where("account_id=?", a).Count(&cashCount).Error; e != nil || cashCount != 0 {
		t.Fatalf("damage is not cash payment: %d %v", cashCount, e)
	}
	zero := int64(0)
	statement := ProfitStatement{InventoryLoss: InventoryLossReport{Cost: 170000}, SavedSpend: &zero, Missing: map[string]int{}}
	statement.Collected.KnownOrderContribution = 200000
	statement.finalizeCollectedProfit()
	if statement.Collected.NetProfit == nil || *statement.Collected.NetProfit != 30000 {
		t.Fatalf("profit includes stock loss once %+v", statement.Collected)
	}
}
