package usecase

import (
	"encoding/json"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"strconv"
	"testing"
	"time"
)

func TestCheckoutWindow(t *testing.T) {
	now := time.Unix(1800000000, 0)
	for _, platform := range []string{"facebook", "whatsapp"} {
		for _, age := range []time.Duration{-time.Minute, time.Hour, 24 * time.Hour} {
			sent := now.Add(-age)
			timestamp := sent.Unix()
			if platform == "facebook" {
				timestamp = sent.UnixMilli()
			}
			m := ChatEvent{MID: "synthetic", Inbound: true, Platform: platform, Message: "Order", Type: "text", Timestamp: strconv.FormatInt(timestamp, 10)}
			if _, ok := window(m, now); ok != (age == time.Hour) {
				t.Fatal(platform, age)
			}
			m.Inbound = false
			if _, ok := window(m, now); ok {
				t.Fatal("outbound echo")
			}
		}
	}
}

func TestPublicCheckoutUsesSelectedWarehouseAvailableStock(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.CheckoutInvite{}, &db.WorkspaceAuditEvent{}); e != nil {
		t.Fatal(e)
	}
	a := uuid.NewString()
	w := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Selected", IsActive: true}
	other := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Other", IsActive: true}
	q := int64(7)
	price := 100000.
	p := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Synthetic", Status: "active", Currency: "LAK", Quantity: &q, SalePrice: &price, Variants: `[{"color":"black","size":"M","quantity":5,"price":100000},{"color":"white","size":"L","quantity":2,"price":120000}]`}
	b, _ := json.Marshal(map[string]int64{skuKey("black", "M"): 0, skuKey("white", "L"): 2})
	b2, _ := json.Marshal(map[string]int64{skuKey("black", "M"): 5, skuKey("white", "L"): 0})
	inv := db.CheckoutInvite{Token: uuid.NewString(), Source: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ProductID: p.ID, Expires: time.Now().Add(time.Hour)}
	insertOwnerFixtures(t, g, &w, &other, &p, &inv, &db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ProductID: p.ID, Quantity: 2, SKUStock: string(b)}, &db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: other.ID, ProductID: p.ID, Quantity: 5, SKUStock: string(b2)})
	u := NewOrders(g, nil, nil, NewInventory(g))
	ctx := t.Context()
	_, options, e := u.CheckoutOptions(ctx, inv.Token)
	if e != nil || len(options) != 1 || options[0].Color != "white" || options[0].Quantity != 2 || *options[0].Price != 120000 {
		t.Fatalf("warehouse availability %+v %v", options, e)
	}
	h := db.StockReservation{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ActorID: uuid.NewString(), State: "active", ExpiresAt: time.Now().Add(time.Hour)}
	insertOwnerFixtures(t, g, &h, &db.StockReservationLine{ReservationID: h.ID, ProductID: p.ID, SKU: skuKey("white", "L"), Quantity: 1})
	_, options, e = u.CheckoutOptions(ctx, inv.Token)
	if e != nil || len(options) != 1 || options[0].Quantity != 1 {
		t.Fatalf("held stock %+v %v", options, e)
	}
	if e = g.Model(&w).Update("is_active", false).Error; e != nil {
		t.Fatal(e)
	}
	if _, _, e = u.CheckoutOptions(ctx, inv.Token); e == nil {
		t.Fatal("inactive warehouse is sellable")
	}
	if _, _, e = u.CheckoutOptions(ctx, uuid.NewString()); e == nil {
		t.Fatal("unknown token accepted")
	}
}
