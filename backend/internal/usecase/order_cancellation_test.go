package usecase

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestCancelOrderReturnsOnlyVerifiedStockOnce(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.WorkspaceAuditEvent{}, &db.StaffCommissionRate{}, &db.AdEvidence{}, &db.LeadModel{}, &db.SpendSnapshot{}, &db.WarehouseScopePolicy{}, &db.MembershipModel{}, &db.AnousithShipment{}); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	a, actor := uuid.NewString(), uuid.NewString()
	w := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Synthetic", IsActive: true}
	other := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Other warehouse", IsActive: true}
	q, price, cost := int64(5), 100000., 45000.
	p := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Fixture", Currency: "LAK", Quantity: &q, SalePrice: &price, Cost: &cost, Variants: `[{"color":"black","size":"M","quantity":3,"price":100000},{"color":"black","size":"L","quantity":2,"price":100000}]`}
	raw, _ := json.Marshal(map[string]int64{skuKey("black", "M"): 3, skuKey("black", "L"): 2})
	stock := db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ProductID: p.ID, Quantity: 5, SKUStock: string(raw)}
	insertOwnerFixtures(t, g, &w, &other, &p, &stock)
	u := NewOrders(g, nil, nil, NewInventory(g))
	in := CreateOrderInput{Key: uuid.NewString(), CreatorID: actor, Confirmed: true, WarehouseID: w.ID, CustomerName: "Fixture", CustomerPhone: "02000000000", CustomerAddress: "Fixture", Currency: "LAK", PaymentMethod: "transfer", PaymentStatus: "paid", FulfillmentStatus: "confirmed", DeliveryCourier: "HAL Logistics", Items: []CreateOrderItemInput{{ProductID: p.ID, Color: "black", Size: "M", Quantity: 2, UnitPrice: price}, {ProductID: p.ID, Color: "black", Size: "L", Quantity: 1, UnitPrice: price}}}
	order, err := u.CreateOrder(ctx, a, in)
	if err != nil {
		t.Fatal(err)
	}
	assertStock := func(total, m, l int64) {
		t.Helper()
		var current db.WarehouseStockModel
		var product db.ProductModel
		if e := g.First(&current, "id=?", stock.ID).Error; e != nil {
			t.Fatal(e)
		}
		if e := g.First(&product, "id=?", p.ID).Error; e != nil {
			t.Fatal(e)
		}
		counts := map[string]int64{}
		if e := json.Unmarshal([]byte(current.SKUStock), &counts); e != nil {
			t.Fatal(e)
		}
		if current.Quantity != total || product.Quantity == nil || *product.Quantity != total || counts[skuKey("black", "M")] != m || counts[skuKey("black", "L")] != l {
			t.Fatalf("incorrect stock: warehouse=%+v product=%+v counts=%v", current, product, counts)
		}
	}
	assertStock(2, 1, 1)
	var before int64
	if err := g.Model(&db.MoneyEvent{}).Where("account_id=?", a).Count(&before).Error; err != nil {
		t.Fatal(err)
	}
	status := "cancelled"
	cancel := UpdateOrderStatusInput{ActorID: actor, FulfillmentStatus: &status}
	payment := "refunded"
	mixed := cancel
	mixed.PaymentStatus = &payment
	if _, err := u.UpdateOrderStatus(ctx, a, order.ID, mixed); !errors.Is(err, ErrCancellationSeparate) {
		t.Fatalf("mixed cancellation %v", err)
	}
	assertStock(2, 1, 1)
	if _, err := u.UpdateOrderStatus(ctx, uuid.NewString(), order.ID, cancel); err == nil {
		t.Fatal("cross-tenant cancellation")
	}
	// Two concurrent retries for the same order are serialized by the row lock.
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := u.UpdateOrderStatus(ctx, a, order.ID, cancel); results <- e }()
	}
	wg.Wait()
	close(results)
	for e := range results {
		if e != nil {
			t.Fatal(e)
		}
	}
	assertStock(5, 3, 2)
	saved, err := u.GetOrder(ctx, a, order.ID)
	if err != nil || saved.FulfillmentStatus != "cancelled" || saved.PaymentStatus != "paid" || saved.TotalAmount != order.TotalAmount || saved.PrepaidAmount != order.PrepaidAmount || len(saved.Items) != 2 {
		t.Fatalf("sale or payment evidence modified: %+v %v", saved, err)
	}
	var restores, audits, after int64
	if err := g.Model(&db.StockMovement{}).Where("account_id=? AND note=? AND reason=?", a, order.ID, "order_cancelled").Count(&restores).Error; err != nil || restores != 2 {
		t.Fatalf("restores %d %v", restores, err)
	}
	if err := g.Model(&db.WorkspaceAuditEvent{}).Where("account_id=? AND target_id=? AND action=?", a, order.ID, "order_cancelled").Count(&audits).Error; err != nil || audits != 1 {
		t.Fatalf("audit %d %v", audits, err)
	}
	if err := g.Model(&db.MoneyEvent{}).Where("account_id=?", a).Count(&after).Error; err != nil || after != before {
		t.Fatalf("money ledger changed %d -> %d, %v", before, after, err)
	}
	// Legacy row with no original deduction cannot inflate stock.
	legacy := testCarrierOrder(a)
	legacy.DeliveryCourier = "Own Delivery"
	legacy.WarehouseID = w.ID
	legacy.ShipmentDraft = nil
	legacy.BranchID = ""
	legacy.CarrierCategoryID = ""
	legacy.RequestKey = nil
	insertOwnerFixtures(t, g, &legacy, &db.OrderItemModel{ID: uuid.NewString(), OrderID: legacy.ID, ProductID: p.ID, Color: "black", Size: "M", Quantity: 1, UnitPrice: price})
	if _, err := u.UpdateOrderStatus(ctx, a, legacy.ID, cancel); !errors.Is(err, ErrCancellationStockEvidence) {
		t.Fatalf("missing deduction: %v", err)
	}
	assertStock(5, 3, 2)
	// Carrier-generated parcel must not be locally cancelled even if tracking is absent on the order.
	if err := g.Create(&db.AnousithShipment{AccountID: a, OrderID: legacy.ID, Tracking: "8260000000008", Merchant: "fixture", CarrierStatus: "REQUESTED"}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := u.UpdateOrderStatus(ctx, a, legacy.ID, cancel); !errors.Is(err, ErrCancellationCarrier) {
		t.Fatalf("verified carrier evidence: %v", err)
	}
	assertStock(5, 3, 2)
}
