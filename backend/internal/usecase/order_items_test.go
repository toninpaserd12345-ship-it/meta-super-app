package usecase

import (
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"strings"
	"testing"
)

func TestAmendOrderItemsStockEvidence(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.WorkspaceAuditEvent{}, &db.OrderItemAmendment{}, &db.StaffCommissionRate{}, &db.AdEvidence{}, &db.LeadModel{}, &db.SpendSnapshot{}, &db.WarehouseScopePolicy{}, &db.MembershipModel{}, &db.AnousithShipment{}); e != nil {
		t.Fatal(e)
	}
	a, actor := uuid.NewString(), uuid.NewString()
	w := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Synthetic", IsActive: true}
	qty, price, cost := int64(5), 100000., 45000.
	p := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Fixture", Currency: "LAK", Quantity: &qty, SalePrice: &price, Cost: &cost, Status: "active", Variants: `[{"color":"black","size":"M","quantity":3,"price":100000},{"color":"black","size":"L","quantity":2,"price":100000}]`}
	stock := db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ProductID: p.ID, Quantity: 5, SKUStock: `{"black|M":3,"black|L":2}`}
	raw, _ := json.Marshal(map[string]int64{skuKey("black", "M"): 3, skuKey("black", "L"): 2})
	stock.SKUStock = string(raw)
	insertOwnerFixtures(t, g, &w, &p, &stock)
	u := NewOrders(g, nil, nil, NewInventory(g))
	o, err := u.CreateOrder(t.Context(), a, CreateOrderInput{Key: uuid.NewString(), CreatorID: actor, Confirmed: true, WarehouseID: w.ID, CustomerName: "Fixture", CustomerPhone: "02012345678", Currency: "LAK", PaymentStatus: "unpaid", PaymentMethod: "cod", FulfillmentStatus: "confirmed", DeliveryCourier: "HAL Logistics", Items: []CreateOrderItemInput{{ProductID: p.ID, Color: "black", Size: "M", Quantity: 2, UnitPrice: price}, {ProductID: p.ID, Color: "black", Size: "L", Quantity: 1, UnitPrice: price}}})
	if err != nil {
		t.Fatal(err)
	}
	o, err = u.GetOrder(t.Context(), a, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	bySize := map[string]db.OrderItemModel{}
	for _, item := range o.Items {
		bySize[item.Size] = item
	}
	m, l := bySize["M"], bySize["L"]
	stockCheck := func(total, m, l int64) {
		t.Helper()
		var s db.WarehouseStockModel
		var p2 db.ProductModel
		if e := g.First(&s, "id=?", stock.ID).Error; e != nil {
			t.Fatal(e)
		}
		if e := g.First(&p2, "id=?", p.ID).Error; e != nil {
			t.Fatal(e)
		}
		counts := map[string]int64{}
		if e := json.Unmarshal([]byte(s.SKUStock), &counts); e != nil {
			t.Fatal(e)
		}
		if s.Quantity != total || *p2.Quantity != total || counts[skuKey("black", "M")] != m || counts[skuKey("black", "L")] != l {
			t.Fatalf("stock %+v %v", s, counts)
		}
	}
	stockCheck(2, 1, 1)
	input := AmendOrderItemsInput{ActorID: actor, UpdatedAt: o.UpdatedAt, Items: []AmendOrderLine{{ItemID: m.ID, ProductID: p.ID, Color: "black", Size: "M", Quantity: 1, UnitPrice: price}, {ItemID: l.ID, ProductID: p.ID, Color: "black", Size: "L", Quantity: 2, UnitPrice: price}}}
	invalid := input
	invalid.Items = append([]AmendOrderLine(nil), input.Items...)
	invalid.Items[1].Quantity = 3
	if _, err = u.AmendOrderItems(t.Context(), a, o.ID, invalid); err == nil {
		t.Fatal("oversold stock")
	}
	stockCheck(2, 1, 1)
	saved, err := u.AmendOrderItems(t.Context(), a, o.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	stockCheck(2, 2, 0)
	if saved.TotalAmount != 300000 || saved.CODAmount != 300000 || saved.ProductCost != 135000 || saved.PaymentStatus != "unpaid" {
		t.Fatalf("sale changed incorrectly %+v", saved)
	}
	if _, err = u.AmendOrderItems(t.Context(), a, o.ID, input); !errors.Is(err, ErrOrderRevision) {
		t.Fatalf("stale edit %v", err)
	}
	var amendments int64
	if e := g.Model(&db.OrderItemAmendment{}).Where("account_id=? AND order_id=?", a, o.ID).Count(&amendments).Error; e != nil || amendments != 1 {
		t.Fatalf("history %d %v", amendments, e)
	}
	if _, err = u.AmendOrderItems(t.Context(), uuid.NewString(), o.ID, input); err == nil {
		t.Fatal("cross tenant amend")
	}
	// Select a new SKU line and reduce the order. An invalid catalog price
	// rolls back removals as well as any attempted addition.
	if err := g.Model(&db.OrderModel{}).Where("id=?", o.ID).Updates(map[string]any{"order_notice_state": "pending", "order_notice_text": "old draft"}).Error; err != nil {
		t.Fatal(err)
	}
	saved, err = u.GetOrder(t.Context(), a, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	var retained db.OrderItemModel
	for _, line := range saved.Items {
		if line.Size == "M" {
			retained = line
		}
	}
	next := AmendOrderItemsInput{ActorID: actor, UpdatedAt: saved.UpdatedAt, Items: []AmendOrderLine{{ItemID: retained.ID, ProductID: p.ID, Color: "black", Size: "M", Quantity: 1, UnitPrice: price}, {ProductID: p.ID, Color: "black", Size: "M", Quantity: 1, UnitPrice: price - 1}}}
	if _, err := u.AmendOrderItems(t.Context(), a, o.ID, next); err == nil {
		t.Fatal("forged catalog price accepted")
	}
	stockCheck(2, 2, 0)
	next.Items[1].UnitPrice = price
	paid := db.MoneyEvent{ID: uuid.NewString(), AccountID: a, Kind: "receipt", Reference: "fixture-payment", OrderID: &o.ID, Currency: "LAK", AmountMinor: 50000, Method: "cash"}
	if err := g.Create(&paid).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := u.AmendOrderItems(t.Context(), a, o.ID, next); !errors.Is(err, ErrItemsLocked) {
		t.Fatalf("ledger lock %v", err)
	}
	if err := g.Delete(&paid).Error; err != nil {
		t.Fatal(err)
	}
	if err := g.Model(&db.OrderModel{}).Where("id=?", o.ID).Update("payment_status", "paid").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := u.AmendOrderItems(t.Context(), a, o.ID, next); !errors.Is(err, ErrItemsLocked) {
		t.Fatalf("paid lock %v", err)
	}
	if err := g.Model(&db.OrderModel{}).Where("id=?", o.ID).Update("payment_status", "unpaid").Error; err != nil {
		t.Fatal(err)
	}
	saved, err = u.GetOrder(t.Context(), a, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	next.UpdatedAt = saved.UpdatedAt
	saved, err = u.AmendOrderItems(t.Context(), a, o.ID, next)
	if err != nil {
		t.Fatal(err)
	}
	stockCheck(3, 1, 2)
	if saved.TotalAmount != 200000 || saved.CODAmount != 200000 || saved.PackedAt != nil || !strings.Contains(saved.OrderNoticeText, "200000 LAK") {
		t.Fatalf("updated order or confirmation wrong %+v", saved)
	}
	totalUnits := 0
	for _, line := range saved.Items {
		if line.Size != "M" {
			t.Fatalf("deleted SKU returned: %+v", line)
		}
		totalUnits += line.Quantity
	}
	if totalUnits != 2 {
		t.Fatalf("saved unit count %d", totalUnits)
	}
	var audit db.OrderItemAmendment
	if err := g.Where("account_id=? AND order_id=? AND after_total=?", a, o.ID, 200000).First(&audit).Error; err != nil || audit.BeforeTotal != 300000 {
		t.Fatalf("incorrect immutable audit before/after %+v %v", audit, err)
	}
	cancelled := "cancelled"
	if _, err = u.UpdateOrderStatus(t.Context(), a, o.ID, UpdateOrderStatusInput{ActorID: actor, FulfillmentStatus: &cancelled}); err != nil {
		t.Fatal(err)
	}
	stockCheck(5, 3, 2)
}
