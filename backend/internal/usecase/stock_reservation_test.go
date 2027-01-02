package usecase

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

func TestDraftStockReservationDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.WorkspaceAuditEvent{}, &db.StaffCommissionRate{}, &db.AdEvidence{}, &db.LeadModel{}, &db.SpendSnapshot{}, &db.WarehouseScopePolicy{}, &db.MembershipModel{}); e != nil {
		t.Fatal(e)
	}
	a, other, actor, staff := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	w := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Synthetic", IsActive: true}
	q := int64(2)
	price := 100000.
	cost := 45000.
	p := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Fixture", Currency: "LAK", Quantity: &q, SalePrice: &price, Cost: &cost, Variants: `[{"color":"black","size":"M","quantity":2,"price":100000}]`}
	raw, _ := json.Marshal(map[string]int64{skuKey("black", "M"): 2})
	stock := db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ProductID: p.ID, Quantity: 2, SKUStock: string(raw)}
	insertOwnerFixtures(t, g, &w, &p, &stock)
	ctx := t.Context()
	u := NewInventory(g)
	orders := NewOrders(g, nil, nil, u)
	newHold := func(n int64) StockHoldInput {
		return StockHoldInput{RequestKey: uuid.NewString(), WarehouseID: w.ID, Items: []StockHoldItem{{ProductID: p.ID, Color: "black", Size: "M", Quantity: n}}}
	}
	var wg sync.WaitGroup
	holds := make(chan db.StockReservation, 2)
	errs := make(chan error, 2)
	for _, who := range []string{actor, staff} {
		wg.Add(1)
		go func(who string) {
			defer wg.Done()
			h, e := u.HoldStock(ctx, a, who, newHold(2))
			if e == nil {
				holds <- h
			} else {
				errs <- e
			}
		}(who)
	}
	wg.Wait()
	close(holds)
	close(errs)
	if len(holds) != 1 || len(errs) != 1 {
		t.Fatalf("concurrent draft results: holds %d errors %d", len(holds), len(errs))
	}
	if e := <-errs; !errors.Is(e, ErrStockHeld) {
		t.Fatal(e)
	}
	h := <-holds
	owner := h.ActorID
	count := func(model any) int64 {
		t.Helper()
		var n int64
		if e := g.Model(model).Count(&n).Error; e != nil {
			t.Fatal(e)
		}
		return n
	}
	if count(&db.OrderModel{}) != 0 || count(&db.MoneyEvent{}) != 0 || count(&db.StockMovement{}) != 0 {
		t.Fatal("draft posted a sale or inventory movement")
	}
	rows, e := u.LocationStocks(ctx, a, w.ID)
	if e != nil || len(rows) != 1 || rows[0].Quantity != 2 || rows[0].AvailableQuantity == nil || *rows[0].AvailableQuantity != 0 {
		t.Fatalf("draft availability: %+v %v", rows, e)
	}
	same := newHold(2)
	same.RequestKey = h.ID
	retry, e := u.HoldStock(ctx, a, owner, same)
	if e != nil || retry.ID != h.ID || !retry.ExpiresAt.Equal(h.ExpiresAt) {
		t.Fatalf("hold retry %v %+v", e, retry)
	}
	if _, e = u.HoldStock(ctx, other, owner, same); e == nil {
		t.Fatal("tenant hold leak")
	}
	if e = u.ReleaseStock(ctx, a, "other-actor", h.ID); e == nil {
		t.Fatal("foreign actor released")
	}
	if e = u.AdjustStock(ctx, a, p.ID, owner, StockAdjustment{WarehouseID: w.ID, Reason: "damaged", Note: "fixture", Quantity: 1, Color: "black", Size: "M", RequestKey: uuid.NewString()}); !errors.Is(e, ErrStockHeld) {
		t.Fatalf("adjustment guard: %v", e)
	}
	in := CreateOrderInput{Key: uuid.NewString(), CreatorID: owner, Confirmed: true, WarehouseID: w.ID, CustomerName: "Fixture", CustomerPhone: "02000000000", CustomerAddress: "Fixture", Currency: "LAK", PaymentMethod: "COD", PaymentStatus: "unpaid", FulfillmentStatus: "confirmed", DeliveryCourier: "HAL Logistics", Items: []CreateOrderItemInput{{ProductID: p.ID, Color: "black", Size: "M", Quantity: 1, UnitPrice: price}}}
	if _, e = orders.CreateOrder(ctx, a, in); !errors.Is(e, ErrStockHeld) {
		t.Fatalf("unheld checkout oversold: %v", e)
	}
	in.ReservationID = h.ID
	if _, e = orders.CreateOrder(ctx, a, in); !errors.Is(e, ErrReservation) {
		t.Fatalf("wrong cart consumed hold: %v", e)
	}
	in.Items[0].Quantity = 2
	wrong := in
	wrong.CreatorID = "foreign"
	if _, e = orders.CreateOrder(ctx, a, wrong); !errors.Is(e, ErrReservation) {
		t.Fatalf("foreign actor consumed hold: %v", e)
	}
	// Fail only the post-commit receipt read, never the transaction.
	const failRead = "qa_postcommit_order_read"
	if e = g.Callback().Query().Before("gorm:query").Register(failRead, func(tx *gorm.DB) {
		if tx.Statement.Schema != nil && tx.Statement.Schema.Name == "OrderModel" && len(tx.Statement.Preloads) > 0 {
			_ = tx.AddError(errors.New("synthetic lost receipt response"))
		}
	}); e != nil {
		t.Fatal(e)
	}
	_, e = orders.CreateOrder(ctx, a, in)
	_ = g.Callback().Query().Remove(failRead)
	if !errors.Is(e, ErrOrderOutcomeUnknown) {
		t.Fatalf("expected unknown outcome after commit: %v", e)
	}
	if count(&db.OrderModel{}) != 1 || count(&db.StockMovement{}) != 1 {
		t.Fatal("postcommit read failure did not preserve one order")
	}
	o, e := orders.CreateOrder(ctx, a, in)
	if e != nil {
		t.Fatal(e)
	}
	again, e := orders.CreateOrder(ctx, a, in)
	if e != nil || again.ID != o.ID {
		t.Fatalf("order replay %+v %v", again, e)
	}
	if count(&db.OrderModel{}) != 1 || count(&db.StockMovement{}) != 1 {
		t.Fatal("duplicate order or stock movement")
	}
	rows, e = u.LocationStocks(ctx, a, w.ID)
	if e != nil || rows[0].Quantity != 0 {
		t.Fatalf("consumed stock %+v %v", rows, e)
	}
	if e = u.ReleaseStock(ctx, a, owner, h.ID); e != nil {
		t.Fatal(e)
	}
	if e = g.Model(&stock).Updates(map[string]any{"quantity": 2, "sku_stock": stock.SKUStock}).Error; e != nil {
		t.Fatal(e)
	}
	if e = g.Model(&p).Update("quantity", 2).Error; e != nil {
		t.Fatal(e)
	}
	next, e := u.HoldStock(ctx, a, actor, newHold(1))
	if e != nil {
		t.Fatal(e)
	}
	if e = u.ReleaseStock(ctx, a, actor, next.ID); e != nil {
		t.Fatal(e)
	}
	closed := in
	closed.Key = uuid.NewString()
	closed.CreatorID = actor
	closed.ReservationID = next.ID
	closed.Items = append([]CreateOrderItemInput(nil), in.Items...)
	closed.Items[0].Quantity = 1
	for i := 0; i < 2; i++ {
		if _, e = orders.CreateOrder(ctx, a, closed); !errors.Is(e, ErrReservation) {
			t.Fatalf("closed reservation accepted: %v", e)
		}
	}
	if count(&db.OrderModel{}) != 1 || count(&db.StockMovement{}) != 1 {
		t.Fatal("closed reservation created order")
	}
	next, e = u.HoldStock(ctx, a, actor, newHold(2))
	if e != nil {
		t.Fatal(e)
	}
	if e = g.Model(&next).Update("expires_at", time.Now().Add(-time.Minute)).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = u.HoldStock(ctx, a, staff, newHold(2)); e != nil {
		t.Fatalf("expired hold blocked stock: %v", e)
	}
}

func TestClosedSKUCannotBeReservedButPhysicalStockRemains(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.WarehouseScopePolicy{}, &db.MembershipModel{}, &db.WorkspaceAuditEvent{}); e != nil {
		t.Fatal(e)
	}
	a, actor := uuid.NewString(), uuid.NewString()
	w := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Synthetic", IsActive: true}
	q := int64(3)
	price := 100.
	p := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Synthetic closed SKU", Quantity: &q, SalePrice: &price, Status: "active", Variants: `[{"color":"black","size":"M","quantity":2,"disabled":true},{"color":"black","size":"L","quantity":1,"disabled":false}]`}
	raw, _ := json.Marshal(map[string]int64{skuKey("black", "M"): 2, skuKey("black", "L"): 1})
	row := db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ProductID: p.ID, Quantity: q, SKUStock: string(raw)}
	insertOwnerFixtures(t, g, &w, &p, &row)
	u := NewInventory(g)
	hold := func(size string) error {
		_, e := u.HoldStock(t.Context(), a, actor, StockHoldInput{RequestKey: uuid.NewString(), WarehouseID: w.ID, Items: []StockHoldItem{{ProductID: p.ID, Color: "black", Size: size, Quantity: 1}}})
		return e
	}
	if e := hold("M"); !errors.Is(e, ErrStockHeld) {
		t.Fatalf("closed variant reserved: %v", e)
	}
	if e := hold("L"); e != nil {
		t.Fatalf("open variant blocked: %v", e)
	}
	counts, _, e := catalogCounts(p)
	if e != nil || counts[skuKey("black", "M")] != 2 || countSum(counts) != 3 {
		t.Fatal("physical count lost closed stock")
	}
}
