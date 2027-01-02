package repository

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"testing"
)

func TestProductAppendAndArchiveSKUs(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	db, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.AutoMigrate(&database.ProductModel{}, &database.WarehouseModel{}, &database.WarehouseStockModel{}); e != nil {
		t.Fatal(e)
	}
	a := uuid.NewString()
	id := uuid.NewString()
	q := int64(5)
	prior := `[{"color":"black","size":"M","quantity":5},{"color":"white","size":"M","quantity":0}]`
	p := database.ProductModel{ID: id, AccountID: a, Name: "Synthetic lifecycle", Price: "100 LAK", Quantity: &q, Variants: prior, Colors: "black,white", Sizes: "M"}
	if e = db.Create(&p).Error; e != nil {
		t.Fatal(e)
	}
	for _, n := range []int64{4, 1} {
		raw, _ := json.Marshal(map[string]int64{`["black","M"]`: n, `["white","M"]`: 0})
		row := database.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, ProductID: id, WarehouseID: uuid.NewString(), Quantity: n, SKUStock: string(raw)}
		if e = db.Create(&row).Error; e != nil {
			t.Fatal(e)
		}
	}
	repo := NewGorm(db)
	next := domain.Product{ID: id, Name: p.Name, Price: p.Price, Quantity: &q, Variants: `[{"color":"black","size":"M","quantity":99,"disabled":true},{"color":"black","size":"XL","quantity":99},{"color":"white","size":"L","quantity":99}]`}
	saved, e := repo.SaveProduct(context.Background(), a, next)
	if e != nil {
		t.Fatal(e)
	}
	if saved.Quantity == nil || *saved.Quantity != 5 || saved.Sizes != "XL,L" {
		t.Fatalf("quantity or sellable labels changed incorrectly: %+v", saved)
	}
	var variants []map[string]any
	_ = json.Unmarshal([]byte(saved.Variants), &variants)
	if len(variants) != 4 || variants[0]["quantity"] != float64(5) || variants[1]["quantity"] != float64(0) || variants[2]["quantity"] != float64(0) || variants[3]["disabled"] != true || variants[3]["size"] != "M" {
		t.Fatalf("stock or archive incorrect: %v", variants)
	}
	var rows []database.WarehouseStockModel
	if e = db.Where("account_id=? AND product_id=?", a, id).Find(&rows).Error; e != nil {
		t.Fatal(e)
	}
	for _, row := range rows {
		var counts map[string]int64
		_ = json.Unmarshal([]byte(row.SKUStock), &counts)
		if len(counts) != 4 || counts[`["black","M"]`] != row.Quantity || counts[`["black","XL"]`] != 0 || counts[`["white","L"]`] != 0 {
			t.Fatalf("location changed: %+v", counts)
		}
	}
	next.Variants = `[{"color":"black","size":"L","quantity":5}]`
	if _, e = repo.SaveProduct(context.Background(), a, next); e == nil {
		t.Fatal("nonzero old SKU was removed")
	}
	persisted, e := repo.GetProduct(context.Background(), a, id)
	if e != nil || persisted.Variants != saved.Variants {
		t.Fatal("rejected relabel modified catalog")
	}
}
