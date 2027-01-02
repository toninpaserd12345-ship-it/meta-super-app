package usecase

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

type rejectExternalAdoptTransport struct{ t *testing.T }

func (r rejectExternalAdoptTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.t.Errorf("external parcel operation attempted provider request %s", req.Method)
	return nil, errors.New("provider calls must not occur")
}

func TestExternalParcelAdoptionAndLinkIntegration(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if err := g.AutoMigrate(&db.AnousithConnection{}, &db.AnousithShipment{}, &db.CarrierParcelSnapshot{}, &db.WorkspaceAuditEvent{}, &db.ChatMessageModel{}, &db.MembershipModel{}, &db.WarehouseScopePolicy{}); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	account, foreign := uuid.NewString(), uuid.NewString()
	warehouse := db.WarehouseModel{ID: uuid.NewString(), AccountID: account, Name: "Synthetic warehouse", IsActive: true}
	q := int64(5)
	price := 10000.0
	product := db.ProductModel{ID: uuid.NewString(), AccountID: account, Name: "Synthetic product", Price: "10000", Currency: "LAK", Status: "active", Quantity: &q, SalePrice: &price, Variants: `[{"color":"black","size":"L","quantity":5}]`}
	sku := skuKey("black", "L")
	skuJSON, err := json.Marshal(map[string]int64{sku: q})
	if err != nil {
		t.Fatal(err)
	}
	stock := db.WarehouseStockModel{ID: uuid.NewString(), AccountID: account, WarehouseID: warehouse.ID, ProductID: product.ID, Quantity: q, SKUStock: string(skuJSON)}
	pool := db.PurchaseSKUCost{AccountID: account, WarehouseID: warehouse.ID, ProductID: product.ID, SKU: sku, Currency: "LAK", Quantity: q, CostMinor: 111, Complete: true}
	svc := NewAnousith(g, strings.Repeat("s", 32), carrier.Client{Transport: rejectExternalAdoptTransport{t}})
	connection := func(accountID, merchant string) db.AnousithConnection {
		c := db.AnousithConnection{AccountID: accountID, Merchant: merchant, Revision: uuid.NewString()}
		c.Ciphertext = svc.vault.Seal(nil, nil, []byte("synthetic-token"), identity(c))
		return c
	}
	merchant, other := connection(account, "12345"), connection(foreign, "54321")
	actor := uuid.NewString()
	insertOwnerFixtures(t, g, &db.MembershipModel{ID: uuid.NewString(), UserID: actor, AccountID: account, Role: "owner"}, &db.MembershipModel{ID: uuid.NewString(), UserID: actor, AccountID: foreign, Role: "owner"})
	insertOwnerFixtures(t, g, &merchant, &other, &warehouse, &product, &stock, &pool)
	fixtureParcel := func(id, tracking string, cod int64, direction *int) {
		t.Helper()
		parcel := carrier.MerchantParcel{ID: json.Number(id), TrackingID: tracking, ReceiverName: "Synthetic recipient", ReceiverPhone: "02012345678", ItemStatus: "COMPLETED", IsCOD: "1", IsBackward: direction, ItemValueKIP: &cod}
		parcel.Customer.ID = json.Number(merchant.Merchant)
		data, err := json.Marshal(parcel)
		if err != nil {
			t.Fatal(err)
		}
		insertOwnerFixtures(t, g, &db.CarrierParcelSnapshot{AccountID: account, Provider: "Anousith Express", Merchant: merchant.Merchant, Tracking: tracking, ParcelID: id, Data: data, Revision: merchant.Revision, LastSeenAt: time.Now()})
	}
	forward, backward := 0, 1
	fixtureParcel("101", "SYNTH-ADOPT", 21000, &forward)
	fixtureParcel("102", "SYNTH-ALREADY", 21000, &forward)
	fixtureParcel("103", "SYNTH-ROLLBACK", 21001, &forward)
	fixtureParcel("104", "SYNTH-LINK", 21000, &forward)
	fixtureParcel("105", "SYNTH-UNKNOWN", 21000, nil)
	fixtureParcel("106", "SYNTH-RETURNED", 21000, &backward)

	checkStock := func(want, cost int64) {
		t.Helper()
		var persisted db.WarehouseStockModel
		if err := g.Where("id=?", stock.ID).Take(&persisted).Error; err != nil {
			t.Fatal(err)
		}
		var counts map[string]int64
		if err := json.Unmarshal([]byte(persisted.SKUStock), &counts); err != nil || counts[sku] != want || persisted.Quantity != want {
			t.Fatalf("stock: %+v, %v", persisted, err)
		}
		var p db.ProductModel
		if err := g.Where("id=?", product.ID).Take(&p).Error; err != nil || p.Quantity == nil || *p.Quantity != want {
			t.Fatalf("product stock: %+v, %v", p.Quantity, err)
		}
		catalog, _, err := catalogCounts(p)
		if err != nil || catalog[sku] != want {
			t.Fatalf("catalog SKU: %+v, %v", catalog, err)
		}
		var actual db.PurchaseSKUCost
		if err := purchaseCostQuery(g, account, warehouse.ID, product.ID, sku).Take(&actual).Error; err != nil || actual.CostMinor != cost || !actual.Complete || actual.Quantity != want {
			t.Fatalf("weighted pool: %+v, %v", actual, err)
		}
	}
	assertCount := func(model any, count int64) {
		t.Helper()
		var actual int64
		if err := g.Model(model).Count(&actual).Error; err != nil || actual != count {
			t.Fatalf("%T count %d want %d, error %v", model, actual, count, err)
		}
	}
	input := ExternalAdoptInput{RequestKey: uuid.NewString(), Tracking: "SYNTH-ADOPT", WarehouseID: warehouse.ID, StockMode: "deduct_now", SaleDate: "2025-03-01", ShippingFee: 1500, Discount: 500, Confirmed: true, Items: []ExternalOrderLine{{ProductID: product.ID, Color: "black", Size: "L", Quantity: 2, UnitPrice: price}}}
	if _, err := svc.AdoptExternal(ctx, foreign, actor, input); !errors.Is(err, carrier.Missing) {
		t.Fatalf("cross-tenant snapshot: %v", err)
	}
	rollback := input
	rollback.Tracking = "SYNTH-ROLLBACK"
	if _, err := svc.AdoptExternal(ctx, account, actor, rollback); !errors.Is(err, ErrShipmentConflict) {
		t.Fatalf("wrong COD accepted: %v", err)
	}
	for _, tracking := range []string{"SYNTH-UNKNOWN", "SYNTH-RETURNED"} {
		rejected := input
		rejected.RequestKey = uuid.NewString()
		rejected.Tracking = tracking
		if _, err := svc.AdoptExternal(ctx, account, actor, rejected); !errors.Is(err, ErrShipmentConflict) {
			t.Fatalf("completion direction must not create a sale: %v", err)
		}
	}
	checkStock(5, 111)
	assertCount(&db.OrderModel{}, 0)
	assertCount(&db.StockMovement{}, 0)
	assertCount(&db.AnousithShipment{}, 0)
	assertCount(&db.WorkspaceAuditEvent{}, 0)
	adopted, err := svc.AdoptExternal(ctx, account, actor, input)
	if err != nil {
		t.Fatal(err)
	}
	if adopted.TotalAmount != 21000 || adopted.CODAmount != 21000 || adopted.PaymentStatus != "unpaid" || adopted.CODTransferStatus != "pending" ||
		adopted.CarrierBillNoticeState != "manual" || !adopted.CostKnown || len(adopted.Items) != 1 || adopted.Items[0].TotalCost != 44 ||
		adopted.Items[0].CostSource != "weighted_purchase" || adopted.CarrierParcelID != "101" {
		t.Fatalf("imported order: %+v", adopted)
	}
	if replay, err := svc.AdoptExternal(ctx, account, actor, input); err != nil || replay.ID != adopted.ID {
		t.Fatalf("adopt replay: %v", err)
	}
	ciphertext := append([]byte(nil), merchant.Ciphertext...)
	if err := g.Model(&merchant).Update("ciphertext", nil).Error; err != nil {
		t.Fatal(err)
	}
	if replay, err := svc.AdoptExternal(ctx, account, actor, input); err != nil || replay.ID != adopted.ID {
		t.Fatalf("committed adoption cannot be recovered without carrier session: %v", err)
	}
	checkStock(3, 67)
	if err := g.Model(&merchant).Update("ciphertext", ciphertext).Error; err != nil {
		t.Fatal(err)
	}

	changed := input
	changed.ShippingFee++
	if _, err := svc.AdoptExternal(ctx, account, actor, changed); !errors.Is(err, ErrShipmentConflict) {
		t.Fatalf("changed key accepted: %v", err)
	}
	changed = input
	changed.RequestKey = uuid.NewString()
	if _, err := svc.AdoptExternal(ctx, account, actor, changed); !errors.Is(err, ErrShipmentConflict) {
		t.Fatalf("duplicate parcel accepted: %v", err)
	}
	checkStock(3, 67)
	already := input
	already.RequestKey, already.Tracking, already.StockMode = uuid.NewString(), "SYNTH-ALREADY", "already_accounted"
	if imported, err := svc.AdoptExternal(ctx, account, actor, already); err != nil || imported.CostKnown || imported.ExternalStockMode != "already_accounted" {
		t.Fatalf("already accounted stock: %+v, %v", imported, err)
	}
	checkStock(3, 67)

	order := testCarrierOrder(account)
	order.WarehouseID, order.CustomerPhone, order.IsCOD, order.CODAmount, order.PaymentStatus = warehouse.ID, "+8562012345678", true, 21001, "unpaid"
	insertOwnerFixtures(t, g, &order)
	if _, err := svc.LinkExternalParcel(ctx, account, order.ID, "SYNTH-LINK", true); !errors.Is(err, ErrShipmentConflict) {
		t.Fatalf("wrong COD linked: %v", err)
	}
	assertCount(&db.AnousithShipment{}, 2)
	if err := g.Model(&order).Update("cod_amount", 21000).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		result, err := svc.LinkExternalParcel(ctx, account, order.ID, "SYNTH-LINK", true)
		if err != nil || result.Status != "COMPLETED" || result.Fulfillment != "delivered" {
			t.Fatalf("linked parcel: %+v, %v", result, err)
		}
	}
	if _, err := svc.LinkExternalParcel(ctx, foreign, order.ID, "SYNTH-LINK", true); !errors.Is(err, carrier.Missing) {
		t.Fatalf("cross-tenant link: %v", err)
	}
	if _, err := svc.LinkExternalParcel(ctx, account, order.ID, "SYNTH-ADOPT", true); !errors.Is(err, ErrShipmentConflict) {
		t.Fatalf("relink accepted: %v", err)
	}
	checkStock(3, 67)
	assertCount(&db.OrderModel{}, 3)
	assertCount(&db.AnousithShipment{}, 3)
	assertCount(&db.StockMovement{}, 1)
	assertCount(&db.WorkspaceAuditEvent{}, 2)
	assertCount(&db.MoneyEvent{}, 0)
	assertCount(&db.ChatMessageModel{}, 0)
}
