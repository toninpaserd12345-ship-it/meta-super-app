package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type historyFixture struct {
	total     int
	reads     int
	duplicate bool
}

func (f *historyFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	var in struct {
		OperationName string
		Variables     struct {
			Where       map[string]any
			Skip, Limit int
		}
	}
	if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
		return nil, e
	}
	body := `{"data":{"customerLogin":{"accessToken":"fixture-token","data":{"id_list":"123"}}}}`
	if in.OperationName == "itemsFinalCustomers" {
		f.reads++
		if in.Variables.Limit != 100 || in.Variables.Where["customerId"] != float64(123) || in.Variables.Where["isDeleted"] != float64(0) {
			return nil, fmt.Errorf("unexpected query")
		}
		rows := []map[string]any{}
		for i := in.Variables.Skip; i < min(f.total, in.Variables.Skip+100); i++ {
			n := i
			if f.duplicate && i == 100 {
				n = 0
			}
			rows = append(rows, map[string]any{"_id": fmt.Sprint(n + 1), "trackingId": fmt.Sprintf("826%010d", n), "itemStatus": "REQUESTED", "isCod": "1", "itemName": fmt.Sprintf("Fixture item %d", n), "receiverName": fmt.Sprintf("Receiver %d", n), "receiverPhone": "02012345678", "itemValueKIP": 290000, "packagePrice": 9000, "destBranchId": map[string]any{"branch_name": "Destination"}, "customerId": map[string]any{"id_list": "123"}})
		}
		b, _ := json.Marshal(map[string]any{"data": map[string]any{"itemsFinalCustomers": map[string]any{"total": f.total, "data": rows}}})
		body = string(b)
	} else if in.OperationName != "CustomerLogin" {
		return nil, fmt.Errorf("unexpected operation")
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}
func TestCarrierHistoryDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(g.AutoMigrate(&db.AnousithHistory{}, &db.AnousithConnection{}, &db.AnousithCooldown{}, &db.CarrierParcelSnapshot{}, &db.AnousithShipment{}, &db.CarrierRedispatch{}, &db.OrderModel{}))
	ctx := context.Background()
	a, b := uuid.NewString(), uuid.NewString()
	f := &historyFixture{total: 203}
	u := NewAnousith(g, strings.Repeat("h", 32), carrier.Client{Transport: f})
	_, e = u.Connect(ctx, a, "fixture", "fixture")
	check(e)
	_, e = u.Connect(ctx, b, "fixture", "fixture")
	check(e)
	// Known tracking association and legacy exact number candidate. Never auto-link.
	o := testCarrierOrder(a)
	o.DeliveryCourier = "Anousith Express"
	o.DeliveryTracking = "8260000000000"
	o.CarrierMerchant = "123"
	o.CarrierParcelID = "1"
	check(g.Create(&o).Error)
	check(g.Create(&db.AnousithShipment{AccountID: a, OrderID: o.ID, Tracking: o.DeliveryTracking, Merchant: "123"}).Error)
	legacy := testCarrierOrder(a)
	legacy.DeliveryCourier = "Anousith Express"
	legacy.DeliveryTracking = "8260000000001"
	check(g.Create(&legacy).Error)
	start, e := u.HistoryStep(ctx, a, HistoryStep{})
	check(e)
	if start.Offset != 100 || start.Total != 203 || start.State != "running" {
		t.Fatal(start)
	}
	stale, e := u.HistoryStep(ctx, a, HistoryStep{ScanID: start.ScanID, Offset: 0})
	check(e)
	if stale.Offset != 100 || f.reads != 1 {
		t.Fatal("stale request advanced", stale)
	}
	next, e := u.HistoryStep(ctx, a, HistoryStep{ScanID: start.ScanID, Offset: 100})
	check(e)
	if next.Offset != 200 {
		t.Fatal(next)
	}
	end, e := u.HistoryStep(ctx, a, HistoryStep{ScanID: start.ScanID, Offset: 200})
	check(e)
	if end.State != "complete" || end.Offset != 203 {
		t.Fatal(end)
	}
	all, e := u.History(ctx, a, "", "all", 1)
	check(e)
	if all.Linked != 1 || all.Candidate != 1 || all.Unlinked != 201 || len(all.Rows) != 100 {
		t.Fatal(all.Linked, all.Candidate, all.Unlinked, len(all.Rows))
	}
	if all.Rows[0].Details == nil || all.Rows[0].Details.ItemName != "Fixture item 0" || all.Rows[0].Details.PackagePrice == nil || *all.Rows[0].Details.PackagePrice != 9000 || all.Rows[0].BillURL == "" {
		t.Fatal("missing verified bill detail")
	}
	named, e := u.History(ctx, a, "Fixture item 202", "all", 1)
	check(e)
	if len(named.Rows) != 1 || named.Rows[0].Tracking != "8260000000202" {
		t.Fatal("detail search", named)
	}
	check(g.Create(&db.CarrierRedispatch{ID: uuid.NewString(), AccountID: a, Merchant: "123", Tracking: "8260000000002", ParcelID: "3", OrderID: o.ID, ParentTracking: o.DeliveryTracking}).Error)
	replacement, e := u.History(ctx, a, "", "replacement", 1)
	check(e)
	if replacement.Replacement != 1 || replacement.Unlinked != 200 || len(replacement.Rows) != 1 || replacement.Rows[0].OrderID != o.ID || replacement.Rows[0].ParentTracking != o.DeliveryTracking {
		t.Fatal("replacement source", replacement)
	}
	register, e := u.CarrierRegister(ctx, a)
	check(e)
	if register.Partial || len(register.Rows) != 203 {
		t.Fatal("register must show all actual carrier statuses without matching a date cache", len(register.Rows), register.Partial)
	}
	linked, children := 0, 0
	for _, row := range register.Rows {
		if row.Customer.ID.String() != "" || row.ItemStatus != "REQUESTED" {
			t.Fatal("wrong data source", row.ItemStatus)
		}
		if row.TrackingID == o.DeliveryTracking && row.LinkedOrderID == o.ID {
			linked++
		}
		if row.ParentTracking == o.DeliveryTracking && row.LinkedOrderID == o.ID {
			children++
		}
	}
	if linked != 1 || children != 1 {
		t.Fatal("wrong lineage", linked, children)
	}
	otherRegister, e := u.CarrierRegister(ctx, b)
	check(e)
	if len(otherRegister.Rows) != 0 {
		t.Fatal("register workspace leak")
	}
	last, e := u.History(ctx, a, "", "all", 3)
	check(e)
	if len(last.Rows) != 3 {
		t.Fatal(last)
	}
	exact, e := u.History(ctx, a, legacy.DeliveryTracking, "candidate", 1)
	check(e)
	if len(exact.Rows) != 1 || exact.Rows[0].Match != "candidate" {
		t.Fatal(exact)
	}
	other, e := u.History(ctx, b, "", "all", 1)
	check(e)
	if other.State != "idle" || len(other.Rows) != 0 {
		t.Fatal("workspace leak", other)
	}
	var n int64
	check(g.Model(&db.OrderModel{}).Where("account_id=?", a).Count(&n).Error)
	if n != 2 {
		t.Fatal("created sales", n)
	}
	check(g.Model(&db.CarrierParcelSnapshot{}).Where("account_id=?", a).Count(&n).Error)
	if n != 203 {
		t.Fatal("missing or duplicate parcels", n)
	}
	f.duplicate = true
	restart, e := u.HistoryStep(ctx, a, HistoryStep{ScanID: end.ScanID, Offset: end.Offset, Restart: true})
	check(e)
	stopped, e := u.HistoryStep(ctx, a, HistoryStep{ScanID: restart.ScanID, Offset: 100})
	check(e)
	if stopped.State != "changed" || stopped.Offset != 100 {
		t.Fatal("duplicate not detected", stopped)
	}
}
