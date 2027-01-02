package usecase

import (
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestOwnerStockAttentionUsesSellableAndTotalCount(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	a, b := uuid.NewString(), uuid.NewString()
	w := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Active", IsActive: true}
	closed := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Closed", IsActive: true}
	p := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Held", Price: "100", Currency: "LAK", Status: "active"}
	hold := db.StockReservation{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ActorID: "qa", Fingerprint: "qa", State: "active", ExpiresAt: time.Now().Add(time.Hour)}
	old := hold
	old.ID = uuid.NewString()
	old.ExpiresAt = time.Now().Add(-time.Hour)
	foreign := hold
	foreign.ID = uuid.NewString()
	foreign.AccountID = b
	insertOwnerFixtures(t, g, &w, &closed, &p, &hold, &old, &foreign,
		&db.StockReservationLine{ReservationID: hold.ID, ProductID: p.ID, SKU: skuKey("", ""), Quantity: 9},
		&db.StockReservationLine{ReservationID: old.ID, ProductID: p.ID, SKU: skuKey("", ""), Quantity: 4},
		&db.StockReservationLine{ReservationID: foreign.ID, ProductID: p.ID, SKU: skuKey("", ""), Quantity: 10},
		&db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ProductID: p.ID, Quantity: 10, AlertThreshold: 2},
		&db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: closed.ID, ProductID: p.ID, Quantity: 0, AlertThreshold: 2})
	if e := g.Model(&db.WarehouseModel{}).Where("id=?", closed.ID).UpdateColumn("is_active", false).Error; e != nil {
		t.Fatal(e)
	}
	out := OwnerOverview{Filter: OwnerOverviewFilter{Currency: "LAK"}}
	if e := loadOwnerStock(g, a, time.Now().In(ownerZone), &out); e != nil || out.LowStockTotal != 1 || len(out.LowStock) != 1 || out.LowStock[0].Quantity != 1 || out.LowStock[0].OnHand != 10 || out.LowStock[0].DraftHeld != 9 {
		t.Fatalf("%+v %v", out, e)
	}
	for i := 0; i < 21; i++ {
		x := p
		x.ID = uuid.NewString()
		x.Name = "Other low"
		insertOwnerFixtures(t, g, &x, &db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ProductID: x.ID, Quantity: 0, AlertThreshold: 2})
	}
	out = OwnerOverview{Filter: OwnerOverviewFilter{Currency: "LAK"}}
	if e := loadOwnerStock(g, a, time.Now().In(ownerZone), &out); e != nil || out.LowStockTotal != 22 || len(out.LowStock) != 20 {
		t.Fatalf("total %d rows %d err %v", out.LowStockTotal, len(out.LowStock), e)
	}
}
