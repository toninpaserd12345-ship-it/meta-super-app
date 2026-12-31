package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type inboxFixture struct {
	reads int
	fail  bool
}

func (f *inboxFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	var req struct {
		OperationName string
		Variables     struct{ Where map[string]any }
	}
	if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
		return nil, e
	}
	var body string
	switch req.OperationName {
	case "CustomerLogin":
		body = `{"data":{"customerLogin":{"accessToken":"fixture-token","data":{"id_list":"123"}}}}`
	case "itemsFinalCustomers", "ItemsFinalCustomers":
		f.reads++
		if f.fail {
			return nil, errors.New("offline fixture")
		}
		if req.Variables.Where["itemStatus"] == "REQUESTED" {
			body = `{"data":{"itemsFinalCustomers":{"total":1,"data":[{"_id":"111","trackingId":"INBOX-LINK"}]}}}`
		} else {
			body = `{"data":{"itemsFinalCustomers":{"total":2,"data":[{"_id":"111","trackingId":"INBOX-LINK","itemStatus":"REQUESTED","isCod":"1","itemValueKIP":112000,"customerId":{"id_list":"123"}},{"_id":"222","trackingId":"INBOX-EXT","itemStatus":"COMPLETED","isCod":"1","isSummary":1,"itemValueKIP":110000,"originReceiveDate":"` + time.Now().UTC().Format(time.RFC3339) + `","customerId":{"id_list":"123"}}]}}}`
		}
	default:
		return nil, errors.New("unexpected operation")
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}
func TestCarrierInboxIsolationDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = g.AutoMigrate(&db.OrderModel{}, &db.AnousithConnection{}, &db.AnousithDirectory{}, &db.AnousithCooldown{}, &db.AnousithInbox{}, &db.CarrierParcelSnapshot{}, &db.AnousithShipment{}); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	a, b := uuid.NewString(), uuid.NewString()
	f := &inboxFixture{}
	svc := NewAnousith(g, strings.Repeat("k", 32), carrier.Client{Transport: f})
	if _, e = svc.Connect(ctx, a, "fixture", "fixture"); e != nil {
		t.Fatal(e)
	}
	if _, e = svc.Connect(ctx, b, "fixture", "fixture"); e != nil {
		t.Fatal(e)
	}
	o := testCarrierOrder(a)
	if e = g.Create(&o).Error; e != nil {
		t.Fatal(e)
	}
	if e = g.Create(&db.AnousithShipment{AccountID: a, OrderID: o.ID, Tracking: "INBOX-LINK", Merchant: "123"}).Error; e != nil {
		t.Fatal(e)
	}
	day := time.Now().In(time.FixedZone("ICT", 7*3600))
	before, e := svc.Inbox(ctx, a, day, day, false)
	if e != nil || len(before.Rows) != 0 || f.reads != 0 {
		t.Fatal("unexpected initial fetch", e)
	}
	result, e := svc.Inbox(ctx, a, day, day, true)
	if e != nil || len(result.Rows) != 2 || f.reads != 2 || result.Rows[0].RequestedOnly || result.Rows[0].LinkedOrderID != o.ID || result.Rows[1].LinkedOrderID != "" || result.Rows[1].Customer.ID != "" {
		t.Fatalf("bad inbox %v", e)
	}
	result, e = svc.Inbox(ctx, a, day, day, true)
	if e != nil || len(result.Rows) != 2 || f.reads != 2 {
		t.Fatal("repeat fetched carrier again")
	}
	none, e := svc.Inbox(ctx, b, day, day, false)
	if e != nil || len(none.Rows) != 0 {
		t.Fatal("cross workspace leak", e)
	}
	// Full merchant-verified requested details are now durable evidence, alongside the accepted parcel.
	var snapshots int64
	if e = g.Model(&db.CarrierParcelSnapshot{}).Where("account_id=?", a).Count(&snapshots).Error; e != nil || snapshots != 2 {
		t.Fatalf("unexpected verified snapshot count: %d %v", snapshots, e)
	}
	// External carrier snapshots never create fake sales.
	var count int64
	if e = g.Model(&db.OrderModel{}).Where("account_id=?", a).Count(&count).Error; e != nil || count != 1 {
		t.Fatal("inbox wrote an order", e)
	}
	// A failed refresh cannot replace previously retrieved evidence.
	if e = g.Model(&db.AnousithInbox{}).Where("account_id=?", a).Update("fetched_at", time.Now().Add(-time.Hour)).Error; e != nil {
		t.Fatal(e)
	}
	f.fail = true
	if _, e = svc.Inbox(ctx, a, day, day, true); e == nil {
		t.Fatal("failure swallowed")
	}
	result, e = svc.Inbox(ctx, a, day, day, false)
	if e != nil || len(result.Rows) != 2 {
		t.Fatal("prior snapshot lost", e)
	}
}
