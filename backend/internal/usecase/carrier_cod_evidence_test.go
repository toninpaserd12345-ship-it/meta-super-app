package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

type codEvidenceFixture struct {
	listCalls, detailCalls int
	foreign                bool
}

func (f *codEvidenceFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	var req struct {
		OperationName string
		Variables     struct{ Where map[string]any }
	}
	if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
		return nil, e
	}
	body := ""
	switch req.OperationName {
	case "CustomerLogin":
		body = `{"data":{"customerLogin":{"accessToken":"fixture-token","data":{"id_list":"123"}}}}`
	case "ConsolidateLists":
		f.listCalls++
		if req.Variables.Where["Customer_Id"] != "123" {
			return nil, fmt.Errorf("unscoped list")
		}
		owner := "123"
		if f.foreign {
			owner = "999"
		}
		body = fmt.Sprintf(`{"data":{"consolidateLists":{"total":1,"data":[{"id_list":"456","ConsolidateNumber":"QA-BATCH","Customer_Id":{"id_list":%q},"isCustomerConfirmed":1,"isBalanceTransfer":1,"IncomingBalanceInKip":290000}]}}}`, owner)
	case "ItemsV2":
		f.detailCalls++
		if req.Variables.Where["billNumber"] != float64(456) {
			return nil, fmt.Errorf("unscoped detail")
		}
		body = `{"data":{"itemsV2":{"total":3,"data":[{"_id":"1","trackingId":"QA-PARENT","billNumber":456,"customerId":{"id_list":123}},{"_id":"2","trackingId":"QA-CHILD","billNumber":456,"customerId":{"id_list":123}},{"_id":"3","trackingId":"QA-EXTERNAL","billNumber":456,"customerId":{"id_list":123}}]}}}`
	default:
		return nil, fmt.Errorf("unapproved carrier operation %s", req.OperationName)
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}
func TestCarrierCODEvidenceReadOnlyDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.AnousithConnection{}, &db.AnousithCooldown{}, &db.AnousithShipment{}); e != nil {
		t.Fatal(e)
	}
	a, b := uuid.NewString(), uuid.NewString()
	f := &codEvidenceFixture{}
	u := NewAnousith(g, strings.Repeat("h", 32), carrier.Client{Transport: f})
	ctx := context.Background()
	if _, e := u.Connect(ctx, a, "fixture", "fixture"); e != nil {
		t.Fatal(e)
	}
	own, other := testCarrierOrder(a), testCarrierOrder(b)
	insertOwnerFixtures(t, g, &own, &other,
		&db.AnousithShipment{AccountID: a, OrderID: own.ID, Tracking: "QA-PARENT", Merchant: "123"},
		&db.CarrierRedispatch{ID: uuid.NewString(), AccountID: a, OrderID: own.ID, Tracking: "QA-CHILD", Merchant: "123", ParentTracking: "QA-PARENT"},
		&db.AnousithShipment{AccountID: b, OrderID: other.ID, Tracking: "QA-EXTERNAL", Merchant: "123"})
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	p, e := u.CODEvidence(ctx, a, "all", "", day, day, 0)
	if e != nil || p.Batches.Total != 1 || f.listCalls != 1 || f.detailCalls != 0 {
		t.Fatalf("list: %+v %v", p, e)
	}
	p, e = u.CODEvidence(ctx, a, "all", "456", day, day, 0)
	if e != nil || p.Items == nil || p.Items.Total != 3 || f.detailCalls != 1 || len(p.References) != 2 || p.References["QA-PARENT"].OrderID != own.ID || p.References["QA-CHILD"].Kind != "redispatch" {
		t.Fatalf("detail: %+v %v", p, e)
	}
	f.foreign = true
	if _, e = u.CODEvidence(ctx, a, "all", "456", day, day, 0); e == nil || f.detailCalls != 1 {
		t.Fatal("foreign batch detail queried")
	}
	var count int64
	if e = g.Model(&db.MoneyEvent{}).Count(&count).Error; e != nil || count != 0 {
		t.Fatal("read-only evidence created money")
	}
}
