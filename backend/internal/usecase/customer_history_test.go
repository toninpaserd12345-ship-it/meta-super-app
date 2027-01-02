package usecase

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHistoryPhoneAliases(t *testing.T) {
	for _, p := range []string{"12345678", "020 12345678", "+856 20 12345678", "00856-20-12345678"} {
		a := historyPhoneAliases(p)
		if len(a) != 5 || a[0] != "12345678" {
			t.Fatalf("aliases %q %+v", p, a)
		}
	}
	if len(historyPhoneAliases("12")) != 0 || len(historyPhoneAliases("00000000")) != 0 || len(historyPhoneAliases("02000000000")) != 0 || len(historyPhoneAliases("+8562000000000")) != 0 {
		t.Fatal("invalid phone accepted")
	}
}
func TestCustomerHistoryDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = g.AutoMigrate(&db.OrderModel{}, &db.AnousithShipment{}, &db.MoneyEvent{}); e != nil {
		t.Fatal(e)
	}
	a, b := uuid.NewString(), uuid.NewString()
	for i, f := range []struct{ tenant, phone string }{{a, "+856 20 12345678"}, {a, "020-12345678"}, {a, "12345679"}, {b, "12345678"}} {
		o := testCarrierOrder(f.tenant)
		o.CustomerPhone = f.phone
		o.OrderNumber = uuid.NewString()
		o.Currency = "LAK"
		o.CODRecordedNetLAK = 100
		o.IsCOD = true
		if i < 2 {
			o.FulfillmentStatus = "delivered"
			o.CarrierSyncState = "synced"
			o.CarrierTrackingStatus = "COMPLETED"
			o.CarrierMerchant = "123"
			o.CarrierParcelID = "fixture"
			o.DeliveryTracking = []string{"8260000000781", "8260000000782"}[i]
		}
		if e = g.Create(&o).Error; e != nil {
			t.Fatal(e)
		}
		if i < 2 {
			var direction *int
			if i == 1 {
				direction = completionDirection("COMPLETED", "delivered")
			}
			if e = g.Create(&db.AnousithShipment{AccountID: a, OrderID: o.ID, Tracking: o.DeliveryTracking, Merchant: "123", CarrierStatus: "COMPLETED", CompletionDirection: direction}).Error; e != nil {
				t.Fatal(e)
			}
		}
	}
	u := &Orders{db: g}
	result, e := u.CustomerHistory(context.Background(), a, "12345678", 0)
	if e != nil || result.Total != 2 || len(result.Orders) != 2 {
		t.Fatalf("phone history %v count %d", e, result.Total)
	}
	if len(result.Summary) != 1 || result.Summary[0].Orders != 2 || result.Summary[0].Delivered != 1 || result.Summary[0].Review != 1 || result.Summary[0].RecordedNetMinor != nil {
		t.Fatalf("unexpected history summary: %+v", result.Summary)
	}
	withMoney, e := u.CustomerHistory(context.Background(), a, "12345678", 0, true)
	if e != nil || len(withMoney.Summary) != 1 || withMoney.Summary[0].RecordedNetMinor == nil || *withMoney.Summary[0].RecordedNetMinor != 200 {
		t.Fatalf("money scope: %+v %v", withMoney, e)
	}
	if result.Orders[0].CustomerPhone == "12345679" {
		t.Fatal("similar phone included")
	}
	result, e = u.CustomerHistory(context.Background(), uuid.NewString(), "12345678", 0)
	if e != nil || result.Total != 0 {
		t.Fatal("tenant isolation", e)
	}
	day := time.Now().In(ownerZone).Format(time.DateOnly)
	contacts, e := u.CustomerOverview(context.Background(), a, day, day, false)
	if e != nil || len(contacts.Rows) != 2 {
		t.Fatalf("contacts %+v %v", contacts, e)
	}
	for _, r := range contacts.Rows {
		if r.RecordedReceiptsMinor != nil || r.RecordedCODNetLAK != nil {
			t.Fatal("unauthorized cash disclosed")
		}
	}
	contacts, e = u.CustomerOverview(context.Background(), a, day, day, true)
	if e != nil || len(contacts.Rows) != 2 {
		t.Fatalf("owner contacts %+v %v", contacts, e)
	}
	for _, r := range contacts.Rows {
		if r.Phone == "12345678" && (r.Delivered != 1 || r.Review != 1 || r.RecordedCODNetLAK == nil || *r.RecordedCODNetLAK != 200 || r.RecordedReceiptsMinor == nil || *r.RecordedReceiptsMinor != 0) {
			t.Fatalf("owner finance: %+v", r)
		}
	}
}

func TestHistoryPaidFlagMissingReceiptDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	a := uuid.NewString()
	o := testCarrierOrder(a)
	o.DeliveryCourier = "Store Pickup"
	o.Origin = "pos"
	o.CustomerPhone = "02000007879"
	o.FulfillmentStatus = "delivered"
	o.PaymentStatus = "paid"
	o.TotalAmount = 100000
	insertOwnerFixtures(t, g, &o)
	u := &Orders{db: g}
	get := func(finance bool) CustomerHistoryResult {
		r, e := u.CustomerHistory(t.Context(), a, o.CustomerPhone, 0, finance)
		if e != nil || len(r.Summary) != 1 || len(r.Orders) != 1 {
			t.Fatalf("%+v %v", r, e)
		}
		return r
	}
	r := get(false)
	if r.Orders[0].MissingReceiptMinor != nil || r.Summary[0].MissingReceiptMinor != nil {
		t.Fatal("financial gap leaked without permission")
	}
	r = get(true)
	if *r.Summary[0].MissingReceiptMinor != 100000 || *r.Orders[0].MissingReceiptMinor != 100000 || *r.Summary[0].RecordedNetMinor != 0 {
		t.Fatalf("legacy gap %+v", r)
	}
	for i, amount := range []int64{40000, 60000} {
		insertOwnerFixtures(t, g, &db.MoneyEvent{ID: uuid.NewString(), AccountID: a, OrderID: &o.ID, Kind: "receipt", Reference: uuid.NewString(), Currency: "LAK", AmountMinor: amount, OccurredAt: time.Now()})
		r = get(true)
		want := int64(60000)
		if i == 1 {
			want = 0
		}
		if *r.Summary[0].MissingReceiptMinor != want || *r.Summary[0].RecordedNetMinor != 100000-want || want > 0 && *r.Orders[0].MissingReceiptMinor != want || want == 0 && r.Orders[0].MissingReceiptMinor != nil {
			t.Fatalf("partial/full receipt %+v", r)
		}
	}
}
func TestCustomerCarrierHistoryValidatesCacheIdentity(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.AnousithConnection{}, &db.AnousithDirectory{}, &db.AnousithCooldown{}, &db.CarrierParcelSnapshot{}); e != nil {
		t.Fatal(e)
	}
	a := uuid.NewString()
	svc := NewAnousith(g, strings.Repeat("k", 32), carrier.Client{Transport: &inboxFixture{}})
	if _, e := svc.Connect(t.Context(), a, "fixture", "fixture"); e != nil {
		t.Fatal(e)
	}
	var session db.AnousithConnection
	if e := g.Where("account_id=?", a).Take(&session).Error; e != nil {
		t.Fatal(e)
	}
	for i, rawPhone := range []string{"+856 20 00007879", "02000007880", "02000007879"} {
		tracking := []string{"8260000079011", "8260000079012", "8260000079013"}[i]
		id := []string{"911", "912", "913"}[i]
		rawID := id
		if i == 2 {
			rawID = "999"
		}
		raw, _ := json.Marshal(map[string]any{"_id": json.Number(rawID), "trackingId": tracking, "receiverPhone": rawPhone, "customerId": map[string]any{"id_list": "123"}, "itemStatus": "COMPLETED", "isBackward": 1})
		insertOwnerFixtures(t, g, &db.CarrierParcelSnapshot{AccountID: a, Provider: "Anousith Express", Merchant: "123", ParcelID: id, Tracking: tracking, ReceiverPhone: "02000007879", Revision: session.Revision, Data: raw, LastSeenAt: time.Now()})
	}
	r, e := svc.CustomerCarrierHistory(t.Context(), a, "00007879")
	if e != nil || !r.Partial || len(r.Rows) != 1 || r.Rows[0].TrackingID != "8260000079011" || r.Rows[0].IsBackward == nil || *r.Rows[0].IsBackward != 1 {
		t.Fatalf("cache mismatch %+v %v", r, e)
	}
}
