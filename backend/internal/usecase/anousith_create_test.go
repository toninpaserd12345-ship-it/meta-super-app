package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func testCarrierDirectory() carrier.Directory {
	price := float64(15000)
	return carrier.Directory{Branches: []carrier.Location{{ID: "11", ProvinceID: "1"}, {ID: "12", ProvinceID: "2"}}, Categories: []carrier.Category{{ID: "46", Title: "Custom"}, {ID: "50", Title: "Document", PackagePrice: &price}}}
}
func testCarrierOrder(a string) db.OrderModel {
	return db.OrderModel{ID: uuid.NewString(), AccountID: a, WarehouseID: uuid.NewString(), OrderNumber: uuid.NewString(), Currency: "LAK", FulfillmentStatus: "confirmed", DeliveryCourier: "Anousith Express", BranchID: "12", CarrierCategoryID: "46", ShipmentDraft: &db.ShipmentDraft{OriginBranchID: "11", ParcelName: "Test fixture", Recipient: "Fixture recipient", Phone: "+8562012345678", WidthCM: 10, HeightCM: 10, LengthCM: 20, WeightKg: 1}}
}
func TestBuildCarrierItem(t *testing.T) {
	o := testCarrierOrder(uuid.NewString())
	d := testCarrierDirectory()
	item, e := buildCarrierItem(o, "123", d)
	if e != nil || item.Width != 40 || item.Weight != 1 || item.PackagePrice != 8000 || item.ReceiverPhone != "12345678" || item.OriginProvinceID != "1" || item.DestProvinceID != "2" || item.IsCOD != "0" {
		t.Fatalf("custom payload: %+v %v", item, e)
	}
	o.ShipmentDraft.Phone = "02000000000"
	if _, e = buildCarrierItem(o, "123", d); !errors.Is(e, ErrCarrierDraft) {
		t.Fatal("all-zero phone accepted")
	}
	o.ShipmentDraft.Phone = "+8562012345678"
	d.Branches[1].ProvinceID = "35"
	if _, e = buildCarrierItem(o, "123", d); !errors.Is(e, ErrCarrierDraft) {
		t.Fatal("Thailand destination accepted in domestic booking")
	}
	d.Branches[1].ProvinceID = "2"
	o.CarrierCategoryID = "50"
	o.ShipmentDraft.FeePaid = true
	o.ShipmentDraft.COD = true
	o.ShipmentDraft.CODAmount = 18000
	o.IsCOD = true
	o.CODAmount = 18000
	item, e = buildCarrierItem(o, "123", d)
	if e != nil || item.Width != 0 || item.Weight != 0 || item.IsExtraItem != 1 || item.IsCOD != "1" || item.PackagePrice != 15000 || item.ItemValueKIP != 18000 || item.ChargeOnShop != 1 {
		t.Fatalf("fixed payload: %+v %v", item, e)
	}
	o.ShipmentDraft.CODAmount = 18100
	if _, e = buildCarrierItem(o, "123", d); !errors.Is(e, ErrCarrierDraft) {
		t.Fatal("COD mismatch accepted")
	}
	o.ShipmentDraft.CODAmount = 18000
	o.BranchID = "forged"
	if _, e = buildCarrierItem(o, "123", d); !errors.Is(e, ErrCarrierDraft) {
		t.Fatal("foreign branch accepted")
	}
}

type createFixture struct {
	creates  atomic.Int32
	polls    atomic.Int32
	fail     atomic.Bool
	tracking atomic.Bool
}

func (f *createFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	var in struct {
		OperationName, Query string
		Variables            struct{ Data carrier.ItemInput }
	}
	if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
		return nil, e
	}
	body := ""
	switch in.OperationName {
	case "CustomerLogin":
		body = `{"data":{"customerLogin":{"accessToken":"fixture-token","data":{"id_list":"123"}}}}`
	case "Customers":
		body = `{"data":{"customers":{"data":[{"id_list":"123","isVerify":"PASS","Bank_KIP":""}]}}}`
	case "CreateItemV2":
		f.creates.Add(1)
		if r.URL.String() != "https://pro.api.anousith.express/graphql" || r.Header.Get("Authorization") != "fixture-token" || r.Header.Get("Referer") != "https://app.anousith.express/" || !strings.Contains(in.Query, "createItemV2(data: $data)") || in.Variables.Data.CustomerID != "123" || in.Variables.Data.ItemStatus != "REQUESTED" {
			return nil, errors.New("invalid contract")
		}
		if f.fail.Load() {
			return nil, errors.New("network failure after write")
		}
		body = `{"data":{"createItemV2":{"_id":"parcel-123"}}}`
	case "itemsFinalCustomers":
		f.polls.Add(1)
		body = `{"data":{"itemsFinalCustomers":{"total":5,"data":[{"trackingId":"8260000080001","itemStatus":"TRANSIT_TO_DEST_BRANCH","customerId":{"id_list":"123"}},{"trackingId":"TRACK123","itemStatus":"TRANSIT_TO_DEST_BRANCH","customerId":{"id_list":"123"}},{"trackingId":"TRACK456","itemStatus":"COMPLETED","isBackward":0,"customerId":{"id_list":"123"}},{"trackingId":"TRACK789","itemStatus":"COMPLETED","customerId":{"id_list":"123"}},{"trackingId":"FOREIGN","itemStatus":"COMPLETED","customerId":{"id_list":"999"}}]}}}`
	case "ItemsFinalCustomers":
		body = `{"data":{"itemsFinalCustomers":{"total":0,"data":[]}}}`
		if f.tracking.Load() {
			body = `{"data":{"itemsFinalCustomers":{"total":2,"data":[{"_id":"unrelated","trackingId":"WRONG"},{"_id":"parcel-123","trackingId":"TRACK123"}]}}}`
		}
	default:
		return nil, errors.New("unexpected Go operation")
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}
func TestCarrierCreateDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = g.AutoMigrate(&db.OrderModel{}, &db.AnousithConnection{}, &db.AnousithDirectory{}, &db.AnousithCooldown{}, &db.AnousithShipment{}, &db.CarrierRedispatch{}); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	a := uuid.NewString()
	fake := &createFixture{}
	svc := NewAnousith(g, strings.Repeat("k", 32), carrier.Client{Transport: fake})
	if _, e = svc.Connect(ctx, a, "fixture", "fixture"); e != nil {
		t.Fatal(e)
	}
	var c db.AnousithConnection
	if e = g.Where("account_id=?", a).First(&c).Error; e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(testCarrierDirectory())
	if e = g.Create(&db.AnousithDirectory{AccountID: a, Revision: c.Revision, Data: raw, Expires: time.Now().Add(time.Hour)}).Error; e != nil {
		t.Fatal(e)
	}
	o := testCarrierOrder(a)
	o.Origin = "live_chat"
	o.PageID = "fixture-page"
	o.SenderID = "self"
	o.CustomerPlatform = "facebook"
	o.ShipmentDraft.AutoSendBill = true
	cod := testCarrierOrder(a)
	cod.IsCOD = true
	cod.CODAmount = 18000
	cod.ShipmentDraft.COD = true
	cod.ShipmentDraft.CODAmount = 18000
	if e = g.Create(&cod).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = svc.CreateShipment(ctx, a, cod.ID); !errors.Is(e, ErrCarrierCOD) || fake.creates.Load() != 0 {
		t.Fatal("COD without verified KIP account must not be submitted", e)
	}
	if e = g.Create(&o).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = svc.CreateShipment(ctx, uuid.NewString(), o.ID); !errors.Is(e, gorm.ErrRecordNotFound) {
		t.Fatal("tenant isolation", e)
	}
	if _, e = svc.CheckShipment(ctx, a, o.ID); !errors.Is(e, ErrShipmentConflict) || fake.creates.Load() != 0 {
		t.Fatal("check-only submitted a new shipment")
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := svc.CreateShipment(ctx, a, o.ID); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if fake.creates.Load() != 1 {
		t.Fatalf("duplicate writes: %d", fake.creates.Load())
	}
	got, e := svc.CreateShipment(ctx, a, o.ID)
	if e != nil || got.State != "accepted" || got.ParcelID != "parcel-123" || got.Tracking != "" {
		t.Fatalf("accepted: %+v %v", got, e)
	}
	var preTracking db.OrderModel
	if e = g.Where("account_id=? AND id=?", a, o.ID).Take(&preTracking).Error; e != nil || preTracking.CarrierBillNoticeState != "" {
		t.Fatalf("queued before verified tracking: %s %v", preTracking.CarrierBillNoticeState, e)
	}
	fake.tracking.Store(true)
	got, e = svc.CreateShipment(ctx, a, o.ID)
	if e != nil || got.State != "synced" || got.Tracking != "TRACK123" {
		t.Fatalf("reconcile: %+v %v", got, e)
	}
	if fake.creates.Load() != 1 {
		t.Fatal("reconcile re-created parcel")
	}
	var stored db.OrderModel
	if e = g.Where("id=?", o.ID).First(&stored).Error; e != nil || stored.FulfillmentStatus != "confirmed" || stored.DeliveryTracking != "TRACK123" {
		t.Fatalf("order tracking/state mismatch: %v", e)
	}
	if stored.CarrierBillNoticeState != "pending" || stored.CarrierBillURL != AnousithBillURL("TRACK123") {
		t.Fatalf("bill not queued after verified tracking: %s %s", stored.CarrierBillNoticeState, stored.CarrierBillURL)
	}
	billSender := &billTestSender{}
	for i := 0; i < 2; i++ {
		if e = svc.ProcessBillNotices(ctx, NewChatStream(confirmationChat{}), billSender); e != nil {
			t.Fatal(e)
		}
	}
	if len(billSender.calls) != 1 || billSender.fallback != 0 || billSender.calls[0].recipient != "self" || billSender.calls[0].account != a || billSender.calls[0].link != AnousithBillURL("TRACK123") {
		t.Fatalf("carrier creation to native bill send not exactly once: %+v", billSender.calls)
	}
	if e = g.Where("account_id=? AND id=?", a, o.ID).Take(&stored).Error; e != nil || stored.CarrierBillNoticeState != "sent" {
		t.Fatalf("bill state %s %v", stored.CarrierBillNoticeState, e)
	}
	// Verify one read-only batch covers both linked shipments, no duplicate carrier
	// mutation, no payment change, and no repoll until the lease expires.
	second := testCarrierOrder(a)
	second.CarrierSyncState = "synced"
	second.DeliveryTracking = "TRACK456"
	second.PaymentStatus = "unpaid"
	if e = g.Create(&second).Error; e != nil {
		t.Fatal(e)
	}
	if e = g.Create(&db.AnousithShipment{AccountID: a, OrderID: second.ID, Merchant: "123", Tracking: "TRACK456", CarrierStatus: "REQUESTED"}).Error; e != nil {
		t.Fatal(e)
	}
	ambiguous := testCarrierOrder(a)
	ambiguous.CarrierSyncState = "synced"
	ambiguous.DeliveryTracking = "TRACK789"
	ambiguous.PaymentStatus = "unpaid"
	ambiguous.CarrierTrackingStatus = "REQUESTED"
	if e = g.Create(&ambiguous).Error; e != nil {
		t.Fatal(e)
	}
	ambiguousLink := db.AnousithShipment{AccountID: a, OrderID: ambiguous.ID, Merchant: "123", Tracking: "TRACK789", CarrierStatus: "REQUESTED"}
	if e = g.Create(&ambiguousLink).Error; e != nil {
		t.Fatal(e)
	}
	child := db.CarrierRedispatch{ID: uuid.NewString(), AccountID: a, Merchant: "123", Tracking: "8260000080001", OrderID: o.ID, ParentTracking: "TRACK123", Status: "REQUESTED", ObservedAt: time.Now()}
	if e = g.Create(&child).Error; e != nil {
		t.Fatal(e)
	}
	if e = svc.ProcessTracking(ctx); e != nil {
		t.Fatal(e)
	}
	if e = g.Where("id=?", o.ID).First(&stored).Error; e != nil || stored.FulfillmentStatus != "shipping" || stored.CarrierTrackingStatus != "TRANSIT_TO_DEST_BRANCH" {
		t.Fatalf("tracking did not advance: %+v %v", stored.FulfillmentStatus, e)
	}
	var secondStored db.OrderModel
	if e = g.Where("id=?", second.ID).First(&secondStored).Error; e != nil || secondStored.FulfillmentStatus != "delivered" || secondStored.PaymentStatus != "unpaid" {
		t.Fatalf("second tracking/payment %+v %v", secondStored.FulfillmentStatus, e)
	}
	var unresolved db.OrderModel
	if e = g.Where("id=?", ambiguous.ID).First(&unresolved).Error; e != nil || unresolved.FulfillmentStatus != "confirmed" || unresolved.CarrierTrackingStatus != "REQUESTED" || unresolved.PaymentStatus != "unpaid" {
		t.Fatalf("ambiguous completion mutated order: %v %v", unresolved.FulfillmentStatus, e)
	}
	var merchantSession db.AnousithConnection
	if e = g.Where("account_id=?", a).Take(&merchantSession).Error; e != nil {
		t.Fatal(e)
	}
	if e = svc.applyTrackingBatch(ctx, merchantSession, ambiguousLink, carrier.TrackingEvidence{Status: "COMPLETED", Backward: true, BackwardKnown: true}, time.Now()); e != nil {
		t.Fatal(e)
	}
	if e = g.Where("id=?", ambiguous.ID).First(&unresolved).Error; e != nil || unresolved.FulfillmentStatus != "returned" || unresolved.CarrierTrackingStatus != "COMPLETED" || unresolved.PaymentStatus != "unpaid" {
		t.Fatalf("verified return was not preserved as return: %v %v", unresolved.FulfillmentStatus, e)
	}
	var storedLink db.AnousithShipment
	if e = g.Where("account_id=? AND order_id=?", a, ambiguous.ID).Take(&storedLink).Error; e != nil || storedLink.CompletionDirection == nil || *storedLink.CompletionDirection != 1 {
		t.Fatal("return direction missing", e)
	}
	// Recheck a legacy completed link without changing payment or creating money/stock.
	if e = g.Model(&db.AnousithShipment{}).Where("account_id=? AND order_id=?", a, second.ID).Update("completion_direction", nil).Error; e != nil {
		t.Fatal(e)
	}
	var legacy db.AnousithShipment
	if e = g.Where("account_id=? AND order_id=?", a, second.ID).Take(&legacy).Error; e != nil {
		t.Fatal(e)
	}
	if e = svc.applyTrackingBatch(ctx, merchantSession, legacy, carrier.TrackingEvidence{Status: "TRANSIT_TO_DEST_BRANCH"}, time.Now()); e != nil {
		t.Fatal(e)
	}
	if e = g.Where("id=?", second.ID).Take(&secondStored).Error; e != nil || secondStored.FulfillmentStatus != "delivered" {
		t.Fatal("terminal regressed", e)
	}
	if e = svc.applyTrackingBatch(ctx, merchantSession, legacy, carrier.TrackingEvidence{Status: "COMPLETED", Backward: true, BackwardKnown: true}, time.Now()); e != nil {
		t.Fatal(e)
	}
	if e = g.Where("id=?", second.ID).Take(&secondStored).Error; e != nil || secondStored.FulfillmentStatus != "returned" || secondStored.PaymentStatus != "unpaid" {
		t.Fatal("legacy return not corrected", e)
	}
	if e = g.Where("account_id=? AND order_id=?", a, second.ID).Take(&legacy).Error; e != nil || legacy.CompletionDirection == nil || *legacy.CompletionDirection != 1 {
		t.Fatal("legacy direction not stored", e)
	}
	var updatedChild db.CarrierRedispatch
	if e = g.Where("id=?", child.ID).Take(&updatedChild).Error; e != nil || updatedChild.Status != "REQUESTED" || updatedChild.CurrentStatus != "TRANSIT_TO_DEST_BRANCH" || updatedChild.LastCheckedAt == nil {
		t.Fatalf("child status %+v %v", updatedChild, e)
	}
	if e = svc.ProcessTracking(ctx); e != nil || fake.polls.Load() != 1 || fake.creates.Load() != 1 {
		t.Fatalf("unexpected request count: polls %d creates %d: %v", fake.polls.Load(), fake.creates.Load(), e)
	}
	o2 := testCarrierOrder(a)
	if e = g.Create(&o2).Error; e != nil {
		t.Fatal(e)
	}
	fake.fail.Store(true)
	got, e = svc.CreateShipment(ctx, a, o2.ID)
	if e != nil || got.State != "ambiguous" {
		t.Fatalf("ambiguous: %+v %v", got, e)
	}
	got, e = svc.CreateShipment(ctx, a, o2.ID)
	if e != nil || got.State != "ambiguous" || fake.creates.Load() != 2 {
		t.Fatal("ambiguous shipment was retried", got, e)
	}
}

type dummyBooking struct{ creates, checks int }

func (d *dummyBooking) CreateShipment(_ context.Context, a, id string) (CarrierCreateResult, error) {
	d.creates++
	return CarrierCreateResult{State: "accepted", ParcelID: id}, nil
}
func (d *dummyBooking) CheckShipment(_ context.Context, a, id string) (CarrierCreateResult, error) {
	d.checks++
	return CarrierCreateResult{State: "synced", Tracking: "fixture"}, nil
}
func TestShipmentRegistry(t *testing.T) {
	a, b := &dummyBooking{}, &dummyBooking{}
	registry := ShipmentBookings{"Anousith Express": a, "Future Carrier": b}
	o := testCarrierOrder(uuid.NewString())
	o.DeliveryCourier = "Future Carrier"
	if _, e := registry.Book(context.Background(), o, false); e != nil {
		t.Fatal(e)
	}
	if _, e := registry.Book(context.Background(), o, true); e != nil {
		t.Fatal(e)
	}
	if a.creates != 0 || a.checks != 0 || b.creates != 1 || b.checks != 1 {
		t.Fatal("carrier routing incorrect")
	}
	o.DeliveryCourier = "Manual"
	if _, e := registry.Book(context.Background(), o, false); !errors.Is(e, ErrCarrierUnsupported) {
		t.Fatal("manual carrier must not be auto booked")
	}
}
