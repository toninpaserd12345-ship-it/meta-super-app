package usecase

import (
	"context"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
	"time"
)

type ownerFixtureChat struct{ confirmationChat }

func (ownerFixtureChat) CustomerPlatform(context.Context, string, string, string) string {
	return "facebook"
}
func (ownerFixtureChat) InboundContacts(_ context.Context, a string, start, end time.Time) ([]FunnelContact, error) {
	return []FunnelContact{{PageID: "page", SenderID: "fixture", Platform: "facebook"}, {PageID: "page", SenderID: "other", Platform: "facebook"}}, nil
}
func (ownerFixtureChat) UnansweredCount(context.Context, string, time.Time) (int64, error) {
	return 1, nil
}

func TestOwnerCapitalAndChannelFunnelDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.Purchase{}, &db.PurchaseItem{}, &db.LeadModel{}); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	a := uuid.NewString()
	now := time.Now().In(ownerZone)
	warehouse := db.WarehouseModel{ID: uuid.NewString(), AccountID: a, Name: "Fixture", IsActive: true}
	qty := int64(3)
	product := db.ProductModel{ID: uuid.NewString(), AccountID: a, Name: "Fixture SKU", Quantity: &qty, Currency: "LAK"}
	stock := db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, WarehouseID: warehouse.ID, ProductID: product.ID, Quantity: qty}
	cost := db.PurchaseSKUCost{AccountID: a, WarehouseID: warehouse.ID, ProductID: product.ID, SKU: skuKey("", ""), Currency: "LAK", Quantity: qty, CostMinor: 300, Complete: true}
	purchase := db.Purchase{ID: uuid.NewString(), AccountID: a, WarehouseID: warehouse.ID, SupplierID: uuid.NewString(), Currency: "LAK", Total: 200, Paid: 50, SupplierCredit: 20, DueDate: now.AddDate(0, 0, -1).Format(time.DateOnly)}
	order := testCarrierOrder(a)
	order.WarehouseID = warehouse.ID
	order.PageID = "page"
	order.SenderID = "fixture"
	order.CustomerPlatform = "facebook"
	order.IsCOD = true
	order.CODAmount = 100
	order.CODRecordedGrossLAK = 60
	order.FulfillmentStatus = "delivered"
	order.CarrierSyncState = "synced"
	order.CarrierTrackingStatus = "COMPLETED"
	order.CarrierMerchant = "123"
	order.CarrierParcelID = "fixture"
	order.DeliveryTracking = "8260000000215"
	order.CreatedAt = now
	insertOwnerFixtures(t, g, &warehouse, &product, &stock, &cost, &purchase, &order, &db.AnousithShipment{AccountID: a, OrderID: order.ID, Tracking: order.DeliveryTracking, Merchant: order.CarrierMerchant, CarrierStatus: "COMPLETED", CompletionDirection: completionDirection("COMPLETED", "delivered")})
	legacy := testCarrierOrder(a)
	legacy.WarehouseID = warehouse.ID
	legacy.IsCOD = true
	legacy.CODAmount = 120
	legacy.FulfillmentStatus = "delivered"
	legacy.CarrierSyncState = "synced"
	legacy.CarrierTrackingStatus = "COMPLETED"
	legacy.CarrierMerchant = "123"
	legacy.CarrierParcelID = "legacy"
	legacy.DeliveryTracking = "8260000000216"
	legacy.CreatedAt = now
	insertOwnerFixtures(t, g, &legacy, &db.AnousithShipment{AccountID: a, OrderID: legacy.ID, Tracking: legacy.DeliveryTracking, Merchant: legacy.CarrierMerchant, CarrierStatus: "COMPLETED"})
	worker := &Orders{db: g, stream: NewChatStream(ownerFixtureChat{})}
	from := now.AddDate(0, 0, -29).Format(time.DateOnly)
	through := now.Format(time.DateOnly)
	f := OwnerOverviewFilter{From: from, Through: through, Currency: "LAK", Warehouse: warehouse.ID}
	var capital OwnerCapital
	if e := loadOwnerCapital(ctx, worker, g, a, f, now, &capital); e != nil {
		t.Fatal(e)
	}
	if capital.StockMinor != 300 || capital.KnownStockUnits != 3 || capital.SupplierOutstandingMinor != 130 || capital.SupplierOverdueMinor != 130 || capital.CODOutstandingLAK != 40 || capital.CODReviewLAK != 120 {
		t.Fatalf("capital mismatch: %+v", capital)
	}
	funnel, e := worker.channelFunnel(ctx, a, f, now)
	if e != nil || funnel == nil || len(funnel.Rows) != 3 || funnel.Rows[0].Conversations != 2 || funnel.Rows[0].ConvertedConversations != 1 || funnel.Rows[0].Delivered != 1 || funnel.Rows[0].Settled != 0 {
		t.Fatalf("funnel mismatch %+v %v", funnel, e)
	}
	if e := g.Model(&order).Update("cod_recorded_gross_lak", 100).Error; e != nil {
		t.Fatal(e)
	}
	funnel, e = worker.channelFunnel(ctx, a, f, now)
	if e != nil || funnel.Rows[0].Settled != 1 {
		t.Fatalf("settled evidence %+v %v", funnel, e)
	}
	foreign, e := worker.channelFunnel(ctx, uuid.NewString(), f, now)
	if e != nil || foreign.Rows[0].Orders != 0 {
		t.Fatalf("foreign order leaked: %+v %v", foreign, e)
	}
}
func TestFollowUpConsentAndWindowDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.LeadModel{}, &db.LeadSettingsModel{}, &db.LeadFollowUpStepModel{}); e != nil {
		t.Fatal(e)
	}
	a := uuid.NewString()
	now := time.Now()
	due := now.Add(-time.Minute)
	insertOwnerFixtures(t, g, &db.LeadSettingsModel{AccountID: a, FollowUpEnabled: true}, &db.LeadFollowUpStepModel{ID: uuid.NewString(), AccountID: a, StepIndex: 0, Message: "Fixture only", IsEnabled: true})
	for _, who := range []string{"fixture", "closed", "failure", "unknown"} {
		x := db.LeadModel{ID: uuid.NewString(), AccountID: a, PageID: "page", SenderID: who, Status: "new", FollowUpEnabled: true, NextFollowUpAt: &due}
		if who != "unknown" {
			x.FollowUpConsentAt = &now
		}
		if e := g.Omit("ProductID", "AssignedUserID").Create(&x).Error; e != nil {
			t.Fatal(e)
		}
	}
	sender := confirmationSender{calls: map[string]int{}}
	leads := NewLeads(g, sender, NewChatStream(ownerFixtureChat{}), "fixture")
	leads.ProcessFollowUps(t.Context())
	leads.ProcessFollowUps(t.Context())
	if sender.calls["fixture"] != 1 || sender.calls["failure"] != 1 || sender.calls["closed"] != 0 || sender.calls["unknown"] != 0 {
		t.Fatalf("unexpected sends %+v", sender.calls)
	}
	for _, pair := range [][2]string{{"fixture", "complete"}, {"closed", "window_closed"}, {"failure", "needs_review"}} {
		var row db.LeadModel
		if e := g.Where("account_id=? AND sender_id=?", a, pair[0]).Take(&row).Error; e != nil || row.FollowUpState != pair[1] || row.FollowUpEnabled {
			t.Fatalf("follow-up row %+v %v", row, e)
		}
	}
}
