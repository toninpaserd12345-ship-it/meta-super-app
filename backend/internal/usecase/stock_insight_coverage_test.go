package usecase

import (
	"context"
	"testing"
	"time"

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

func TestStockInsightDraftHoldsAndInactiveForecast(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	a := uuid.NewString()
	w := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Active", IsActive: true}
	paused := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Closed", IsActive: false}
	p := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Stock", Price: "100", Currency: "LAK", Status: "active"}
	hold := db.StockReservation{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ActorID: "qa", Fingerprint: "qa", State: "active", ExpiresAt: time.Now().Add(time.Hour)}
	expired := hold
	expired.ID = uuid.NewString()
	expired.ExpiresAt = time.Now().Add(-time.Hour)
	insertOwnerFixtures(t, g, &w, &paused, &p, &hold, &expired,
		&db.StockReservationLine{ReservationID: hold.ID, ProductID: p.ID, SKU: skuKey("", ""), Quantity: 3},
		&db.StockReservationLine{ReservationID: expired.ID, ProductID: p.ID, SKU: skuKey("", ""), Quantity: 4},
		&db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: w.ID, ProductID: p.ID, Quantity: 10},
		&db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: paused.ID, ProductID: p.ID, Quantity: 5})
	if e := g.Model(&db.WarehouseModel{}).Where("id=?", paused.ID).UpdateColumn("is_active", false).Error; e != nil {
		t.Fatal(e)
	}
	from, through := "2026-12-01", "2026-12-31"
	for _, tc := range []struct {
		w, origin, payment string
		quantity           int64
	}{{w.ID, "manual", "paid", 31}, {w.ID, "manual", "refunded", 12}, {w.ID, "carrier_import", "paid", 99}, {paused.ID, "manual", "paid", 31}} {
		o := testCarrierOrder(a)
		o.DeliveryCourier = "Store Pickup"
		o.WarehouseID = tc.w
		o.Origin = tc.origin
		o.PaymentStatus = tc.payment
		o.FulfillmentStatus = "delivered"
		o.CreatedAt = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
		o.OrderNumber = uuid.NewString()
		insertOwnerFixtures(t, g, &o, &db.OrderItemModel{ID: uuid.NewString(), OrderID: o.ID, ProductID: p.ID, ProductName: p.Name, Quantity: int(tc.quantity)})
	}
	legacy := testCarrierOrder(a)
	legacy.WarehouseID = w.ID
	legacy.FulfillmentStatus = "delivered"
	legacy.PaymentStatus = "paid"
	legacy.CreatedAt = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	legacy.CarrierSyncState = "synced"
	legacy.CarrierTrackingStatus = "COMPLETED"
	legacy.CarrierMerchant = "123"
	legacy.CarrierParcelID = "legacy"
	legacy.DeliveryTracking = "8260000000774"
	insertOwnerFixtures(t, g, &legacy, &db.OrderItemModel{ID: uuid.NewString(), OrderID: legacy.ID, ProductID: p.ID, ProductName: p.Name, Quantity: 50}, &db.AnousithShipment{AccountID: a, OrderID: legacy.ID, Merchant: "123", Tracking: legacy.DeliveryTracking, CarrierStatus: "COMPLETED"})
	u := &Orders{db: g}
	got, e := u.StockInsights(context.Background(), a, from, through, 14)
	if e != nil || len(got.Rows) != 2 {
		t.Fatalf("%+v %v", got, e)
	}
	for _, r := range got.Rows {
		if r.WarehouseID == w.ID {
			if r.Available != 7 || r.OnHand != 10 || r.DraftHeld != 3 || !r.ActiveForSale || r.DeliveredUnits != 31 || r.SuggestedReorder == nil || *r.SuggestedReorder != 4 {
				t.Fatalf("active %+v", r)
			}
		} else if r.Available != 0 || r.OnHand != 5 || r.ActiveForSale || r.SuggestedReorder != nil {
			t.Fatalf("closed %+v", r)
		}
	}
}
