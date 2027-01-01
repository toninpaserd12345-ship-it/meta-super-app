package usecase

import (
	"context"
	"testing"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

func TestStockInsightSeparatesUncountedCatalog(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	a, b := uuid.NewString(), uuid.NewString()
	w := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Fixture warehouse", IsActive: true}
	otherW := db.WarehouseModel{ID: uuid.NewString(), AccountID: b, Name: "Foreign warehouse", IsActive: true}
	q := int64(1)
	counted := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Counted zero", Price: "100", Currency: "LAK", Status: "active"}
	catalogOnly := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Catalog only", Price: "100", Currency: "LAK", Status: "active", Quantity: &q}
	unknown := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Unknown", Price: "100", Currency: "LAK", Status: "active"}
	inactive := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Inactive", Price: "100", Currency: "LAK", Status: "inactive"}
	foreign := db.ProductModel{ID: uuid.NewString(), AccountID: b, Name: "Foreign", Price: "100", Currency: "LAK", Status: "active"}
	insertOwnerFixtures(t, g, &w, &otherW, &counted, &catalogOnly, &unknown, &inactive, &foreign,
		&db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ProductID: counted.ID, Quantity: 0},
		&db.WarehouseStockModel{ID: uuid.NewString(), AccountID: b, WarehouseID: otherW.ID, ProductID: catalogOnly.ID, Quantity: 3})
	u := &Orders{db: g}
	result, e := u.StockInsights(context.Background(), a, "2026-12-01", "2026-12-31", 14)
	if e != nil {
		t.Fatal(e)
	}
	if result.UncountedTotal != 2 || len(result.UncountedProducts) != 2 || result.SetupWarehouseID != w.ID || len(result.Rows) != 1 || result.Rows[0].ProductID != counted.ID || result.Rows[0].Available != 0 {
		t.Fatalf("wrong coverage: %+v", result)
	}
	got := map[string]*int64{}
	for _, p := range result.UncountedProducts {
		got[p.ProductID] = p.CatalogQuantity
	}
	if got[catalogOnly.ID] == nil || *got[catalogOnly.ID] != 1 || got[unknown.ID] != nil {
		t.Fatalf("catalog quantity evidence lost: %+v", got)
	}
}
