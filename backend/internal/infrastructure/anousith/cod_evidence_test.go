package anousith

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestCODReadOnlyWire(t *testing.T) {
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, mode := range []string{"all", "unconfirmed", "confirmed", "transferred"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			c := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				var req struct {
					OperationName, Query string
					Variables            struct {
						Where       map[string]any
						Skip, Limit int
						OrderBy     string
					}
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatal(err)
				}
				if req.OperationName != "ConsolidateLists" || req.Query != codListsQuery || req.Variables.Skip != 100 || req.Variables.Limit != 100 || req.Variables.OrderBy != "createdAt_DESC" {
					t.Fatal("wrong list contract")
				}
				if !strings.Contains(req.Query, "billDate") || !strings.Contains(req.Query, "transferDateNew") || strings.Contains(req.Query, "ConsolidatedDate") {
					t.Fatal("must use current official COD projection")
				}
				w := req.Variables.Where
				if w["Customer_Id"] != "123" || w["isDeleted"] != float64(0) || w["id_list"] != "456" {
					t.Fatal("wrong owner scope")
				}
				confirmed, transferred := 1, 0
				field := "confirmDate"
				if mode == "all" || mode == "unconfirmed" {
					field = "consolidatedDate"
					confirmed = 0
				}
				if mode == "transferred" {
					transferred = 1
				}
				if w[field+"_gte"] != "2026-12-01" || w[field+"_lt"] != "2027-01-03" {
					t.Fatal("wrong exclusive date")
				}
				if mode != "all" && (w["isCustomerConfirmed"] != float64(confirmed) || w["isBalanceTransfer"] != float64(transferred)) {
					t.Fatal("wrong status filter")
				}
				body := fmt.Sprintf(`{"data":{"consolidateLists":{"total":101,"data":[{"id_list":"456","ConsolidateNumber":"QA-BATCH","billDate":"2027-01-01","AmountOfItem":1,"IncomingBalanceInKip":"290000","Fee":9000,"BalanceOfFeeFromCOD":null,"isCustomerConfirmed":%d,"isBalanceTransfer":%d}]}}}`, confirmed, transferred)
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			p, e := c.CODBundles(context.Background(), "fixture", "123", mode, "456", day.AddDate(0, -1, 0), day.AddDate(0, 0, 1), 100)
			if e != nil || calls != 1 || p.Total != 101 || len(p.Rows) != 1 || p.Rows[0].ReportedKIP == nil || *p.Rows[0].ReportedKIP != 290000 || p.Rows[0].ReportedFee == nil || *p.Rows[0].ReportedFee != 9000 || p.Rows[0].ReportedCODFee != nil || p.Rows[0].ConsolidatedDate != "2027-01-01" {
				t.Fatalf("list: %+v %v", p, e)
			}
		})
	}
}
func TestCODDetailScopeAndMoney(t *testing.T) {
	for _, tc := range []struct {
		name, owner, batch, amount string
		duplicate, fail            bool
	}{
		{"valid", "123", "456", "290000", false, false},
		{"foreign", "999", "456", "290000", false, true},
		{"wrong_batch", "123", "789", "290000", false, true},
		{"invalid_amount", "123", "456", "1.5", false, true},
		{"duplicate", "123", "456", "290000", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
				var req struct {
					OperationName, Query string
					Variables            struct {
						Where       map[string]any
						Skip, Limit int
						OrderBy     string
					}
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatal(err)
				}
				if req.OperationName != "ItemsV2" || req.Query != codItemsQuery || req.Variables.Where["billNumber"] != float64(456) || req.Variables.Where["isDeleted"] != float64(0) || req.Variables.OrderBy != "sendCompleteDate_DESC" || req.Variables.Limit != 100 {
					t.Fatal("wrong detail contract")
				}
				row := fmt.Sprintf(`{"_id":"1","trackingId":"QA-TRACK","billNumber":%q,"customerId":{"id_list":%q},"realItemValueKIP":%q,"packagePrice":9000}`, tc.batch, tc.owner, tc.amount)
				rows := row
				if tc.duplicate {
					rows += "," + row
				}
				body := `{"data":{"itemsV2":{"total":1,"data":[` + rows + `]}}}`
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			p, e := c.CODBundleItems(context.Background(), "fixture", "123", "456", 0)
			if tc.fail {
				if e == nil || len(p.Rows) != 0 {
					t.Fatal("unverified evidence returned")
				}
				return
			}
			if e != nil || len(p.Rows) != 1 || p.Rows[0].RealKIP == nil || *p.Rows[0].RealKIP != 290000 || p.Rows[0].ValueKIP != nil {
				t.Fatalf("detail: %+v %v", p, e)
			}
		})
	}
}
func TestCODForeignListRejected(t *testing.T) {
	c := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"data":{"consolidateLists":{"total":1,"data":[{"id_list":"456","ConsolidateNumber":"QA-BATCH","Customer_Id":{"id_list":999},"isCustomerConfirmed":1,"isBalanceTransfer":1}]}}}`))}, nil
	})}
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	p, e := c.CODBundles(context.Background(), "fixture", "123", "all", "", day, day, 0)
	if e == nil || len(p.Rows) != 0 {
		t.Fatal("foreign evidence returned")
	}
}

func TestCODCurrentDates(t *testing.T) {
	var row map[string]json.RawMessage
	if err := json.Unmarshal([]byte(`{"transferDate":null,"transferDateNew":"2026-12-28T02:08:00Z","conFirmDateNew":"2026-12-25T10:26:00Z","confirmDate":"2026-12-23","billDate":"2026-12-22"}`), &row); err != nil {
		t.Fatal(err)
	}
	if got := codDate(row, "transferDateNew", "transferDate"); got != "2026-12-28T02:08:00Z" {
		t.Fatal(got)
	}
	if got := codDate(row, "conFirmDateNew", "confirmDate"); got != "2026-12-25T10:26:00Z" {
		t.Fatal(got)
	}
	if got := codDate(row, "billDate"); got != "2026-12-22" {
		t.Fatal(got)
	}
}

func TestCODOfficialProjectionRequiresCompleteKnownIdentity(t *testing.T) {
	for _, tc := range []struct {
		name, id, track string
		total           int
		fail            bool
	}{
		{"valid", "1", "TRACK", 1, false}, {"wrong parcel", "2", "TRACK", 1, true}, {"foreign tracking", "1", "OTHER", 1, true}, {"count mismatch", "1", "TRACK", 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
				var req struct {
					OperationName, Query string
					Variables            struct{ Where map[string]any }
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatal(err)
				}
				if req.OperationName != "ItemsV2" || req.Query != codOfficialItemsQuery || req.Variables.Where["billNumber"] != float64(456) || req.Variables.Where["isDeleted"] != float64(0) {
					t.Fatal("incorrect official contract")
				}
				body := fmt.Sprintf(`{"data":{"itemsV2":{"total":%d,"data":[{"_id":%q,"trackingId":%q,"itemValueKIP":290000,"realItemValueKIP":290000,"receiverName":"synthetic","receiverPhone":"synthetic"}]}}}`, tc.total, tc.id, tc.track)
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			p, e := c.CODBundleItemsOfficial(context.Background(), "fixture", "123", "456", map[string]string{"TRACK": "1"})
			if tc.fail {
				if e == nil || len(p.Rows) != 0 {
					t.Fatal("unverified identity returned")
				}
				return
			}
			if e != nil || len(p.Rows) != 1 || p.Rows[0].ValueKIP == nil || *p.Rows[0].ValueKIP != 290000 {
				t.Fatalf("unexpected evidence: %+v %v", p, e)
			}
			raw, _ := json.Marshal(p)
			if strings.Contains(string(raw), "synthetic") {
				t.Fatal("receiver details leaked")
			}
		})
	}
}
