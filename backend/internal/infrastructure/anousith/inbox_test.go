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

func TestMerchantParcels(t *testing.T) {
	for _, foreign := range []bool{false, true} {
		calls := 0
		c := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			var req struct {
				OperationName, Query string
				Variables            struct {
					Where       map[string]any
					Skip, Limit int
					OrderBy     *string
				}
			}
			if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
				t.Fatal(e)
			}
			if req.Variables.Where["customerId"] != float64(123) || req.Variables.Skip != 0 {
				t.Fatal("incorrect merchant scope")
			}
			body := ""
			if req.OperationName == "ItemsFinalCustomers" {
				if req.Query != requestedQuery || req.Variables.Where["createdDate_gte"] != "2026-12-31" {
					t.Fatal("requested contract differs")
				}
				body = `{"data":{"itemsFinalCustomers":{"total":1,"data":[{"_id":1,"trackingId":"PENDING"}]}}}`
			} else if req.Query == inboxRangeQuery {
				if req.OperationName != "itemsFinalCustomers" || req.Variables.Limit != 100 || req.Variables.OrderBy == nil || *req.Variables.OrderBy != "originReceiveDate_DESC" || len(req.Variables.Where) != 4 || req.Variables.Where["isDeleted"] != float64(0) || req.Variables.Where["originReceiveDate_gte"] != "2026-12-31" || req.Variables.Where["originReceiveDate_lt"] != "2027-01-01" {
					t.Fatal("ranged activity contract differs")
				}
				merchant := "123"
				if foreign {
					merchant = "999"
				}
				body = fmt.Sprintf(`{"data":{"itemsFinalCustomers":{"total":1,"data":[{"_id":2,"trackingId":"DONE","itemStatus":"COMPLETED","isCod":"1","itemValueKIP":110000,"originReceiveDate":"2026-12-31T01:00:00.000Z","customerId":{"id_list":%q}}]}}}`, merchant)
			} else {
				if req.OperationName != "itemsFinalCustomers" || req.Query != inboxQuery || req.Variables.Limit != 100 || req.Variables.OrderBy != nil || len(req.Variables.Where) != 2 || req.Variables.Where["isDeleted"] != float64(0) {
					t.Fatal("unfiltered activity contract differs")
				}
				body = `{"data":{"itemsFinalCustomers":{"total":1,"data":[{"_id":1,"trackingId":"PENDING","itemStatus":"REQUESTED","isCod":"1","itemValueKIP":112000,"packagePrice":8000,"customerId":{"id_list":"123"}}]}}}`
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
		})}
		day := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
		rows, e := c.MerchantParcels(context.Background(), "123", "fixture", day, day)
		if foreign {
			if e == nil || len(rows) != 0 {
				t.Fatal("foreign merchant leaked")
			}
			continue
		}
		if e != nil || len(rows) != 2 || calls != 3 || rows[0].TrackingID != "PENDING" || rows[0].RequestedOnly || rows[0].Customer.ID.String() != "123" || rows[0].ItemValueKIP == nil || *rows[0].ItemValueKIP != 112000 || rows[1].TrackingID != "DONE" {
			t.Fatalf("inbox result: %d %d %v", len(rows), calls, e)
		}
	}
}

func TestMerchantActivityPagination(t *testing.T) {
	calls := 0
	c := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
		var req struct {
			OperationName string
			Query         string
			Variables     struct {
				Skip, Limit int
				Where       map[string]any
			}
		}
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Fatal(e)
		}
		if req.OperationName == "ItemsFinalCustomers" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":{"itemsFinalCustomers":{"total":0,"data":[]}}}`)), Header: make(http.Header)}, nil
		}
		if req.Query == inboxRangeQuery {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"errors":[{"message":"GraphQL validation rejected"}]}`)), Header: make(http.Header)}, nil
		}
		if req.Variables.Skip != calls*100 || req.Variables.Limit != 100 || len(req.Variables.Where) != 2 {
			t.Fatal("unexpected page")
		}
		calls++
		data := []map[string]any{}
		for i := req.Variables.Skip; i < req.Variables.Skip+100 && i < 2030; i++ {
			date := "2026-12-01T05:00:00Z"
			if i == 2029 {
				date = "2026-12-30T20:00:00Z"
			}
			data = append(data, map[string]any{"_id": i + 1, "trackingId": fmt.Sprintf("TRACK-%d", i+1), "itemStatus": "LOCKED", "originReceiveDate": date, "customerId": map[string]any{"id_list": "123"}})
		}
		b, _ := json.Marshal(map[string]any{"data": map[string]any{"itemsFinalCustomers": map[string]any{"total": 2030, "data": data}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b))), Header: make(http.Header)}, nil
	})}
	day := time.Date(2026, 12, 31, 0, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	rows, e := c.MerchantParcels(context.Background(), "123", "fixture", day, day)
	if e != nil || calls != 21 || len(rows) != 1 || rows[0].TrackingID != "TRACK-2030" || rows[0].ItemStatus != "LOCKED" {
		t.Fatalf("pagination/ICT boundary: calls=%d rows=%d err=%v", calls, len(rows), e)
	}
}

func TestMerchantParcelOptionalNumberEncoding(t *testing.T) {
	var p MerchantParcel
	body := `{"_id":"55","trackingId":"TRACK","itemStatus":"COMPLETED","isCod":"1","customerId":{"id_list":"123"},"itemValueKIP":"110000.0","itemValueTHB":12.25,"itemValueUSD":"9.99","realItemValueKIP":108000,"packagePrice":"8000","isSummary":"1","isBackward":0,"charge_on_shop":"0","billNumber":123,"status_pay_by_bank":"CONFIRMED"}`
	if e := json.Unmarshal([]byte(body), &p); e != nil {
		t.Fatal(e)
	}
	if p.ItemValueKIP == nil || *p.ItemValueKIP != 110000 || p.ItemValueTHB == nil || *p.ItemValueTHB != 12.25 || p.ItemValueUSD == nil || *p.ItemValueUSD != 9.99 || p.IsSummary == nil || *p.IsSummary != 1 || p.BankStatus == nil || *p.BankStatus != "CONFIRMED" || p.BillNumber != "123" || p.InvalidMonetaryFields {
		t.Fatalf("decoded %+v", p)
	}
	b, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	var again MerchantParcel
	if e = json.Unmarshal(b, &again); e != nil || again.ItemValueKIP == nil || *again.ItemValueKIP != 110000 {
		t.Fatalf("snapshot roundtrip: %v", e)
	}
	var bad MerchantParcel
	if e := json.Unmarshal([]byte(`{"itemValueKIP":1.25,"itemValueUSD":"unknown","itemValueTHB":0,"billNumber":"reference-only"}`), &bad); e != nil || !bad.InvalidMonetaryFields || bad.ItemValueKIP != nil || bad.ItemValueUSD != nil || bad.BillNumber != "reference-only" {
		t.Fatalf("must fail closed: %+v %v", bad, e)
	}
}

func TestMerchantParcelsPartialDetails(t *testing.T) {
	calls := 0
	c := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var req struct{ Query string }
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Fatal(e)
		}
		body := ""
		switch req.Query {
		case requestedQuery:
			body = `{"data":{"itemsFinalCustomers":{"total":1,"data":[{"_id":1,"trackingId":"PENDING"}]}}}`
		case inboxQuery, inboxRangeQuery:
			body = `{"errors":[{"message":"Cannot query field"}]}`
		default:
			t.Fatal("unexpected GraphQL request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	day := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	rows, err := c.MerchantParcels(context.Background(), "123", "fixture", day, day)
	if err == nil || calls != 3 || len(rows) != 1 || !rows[0].RequestedOnly || rows[0].ItemValueKIP != nil {
		t.Fatalf("partial evidence: rows=%+v calls=%d error=%v", rows, calls, err)
	}
}

func TestMerchantTrackingDirectionEvidence(t *testing.T) {
	calls := 0
	c := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var in struct{ OperationName, Query string }
		if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
			t.Fatal(e)
		}
		if in.OperationName != "itemsFinalCustomers" || in.Query != inboxQuery {
			t.Fatal("wrong tracking activity document")
		}
		body := `{"data":{"itemsFinalCustomers":{"total":4,"data":[{"_id":1,"trackingId":"RETURN","itemStatus":"COMPLETED","isBackward":1,"customerId":{"id_list":"123"}},{"_id":2,"trackingId":"PREPARE","itemStatus":"LOCKED","isBackward":0,"destReceiveDate":"2027-01-01T08:00:00+07:00","destBranchId":{"branch_name":"QA destination"},"customerId":{"id_list":"123"}},{"_id":3,"trackingId":"FOREIGN","itemStatus":"COMPLETED","customerId":{"id_list":"999"}},{"_id":4,"trackingId":"UNKNOWN","itemStatus":"COMPLETED","customerId":{"id_list":"123"}}]}}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	rows, e := c.TrackMany(context.Background(), "123", "fixture", []string{"RETURN", "PREPARE", "FOREIGN", "UNKNOWN"})
	if e != nil || calls != 1 || len(rows) != 3 || rows["UNKNOWN"].BackwardKnown || !rows["RETURN"].BackwardKnown || !rows["PREPARE"].BackwardKnown || rows["PREPARE"].DestinationReceived != "2027-01-01T08:00:00+07:00" || rows["PREPARE"].DestinationBranch != "QA destination" || rows["RETURN"].Status != "COMPLETED" || !rows["RETURN"].Backward || rows["PREPARE"].Status != "LOCKED" || rows["PREPARE"].Backward || rows["FOREIGN"].Status != "" {
		t.Fatal("incorrect tracking direction evidence", e)
	}
}

func TestMerchantBranchFilterUsesCapturedContract(t *testing.T) {
	calls := 0
	day := time.Date(2026, 12, 31, 0, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	c := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var in struct {
			OperationName, Query string
			Variables            struct {
				Where       map[string]any
				Skip, Limit int
				OrderBy     string
			}
		}
		if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
			t.Fatal(e)
		}
		if in.OperationName != "itemsFinalCustomers" || in.Query != inboxRangeQuery || in.Variables.OrderBy != "originReceiveDate_DESC" || in.Variables.Where["customerId"] != float64(123) || in.Variables.Where["isDeleted"] != float64(0) || in.Variables.Where["originReceiveDate_gte"] != "2026-12-31" || in.Variables.Where["originReceiveDate_lt"] != "2027-01-01" || in.Variables.Limit != 100 || in.Variables.Skip != 0 {
			t.Fatal("wrong activity query", in.Variables)
		}
		states, ok := in.Variables.Where["multipleItemStatus"].([]any)
		if !ok || len(states) != len(branchReceivedStates) {
			t.Fatal("missing carrier filter")
		}
		for i, v := range states {
			if v != branchReceivedStates[i] {
				t.Fatal("wrong carrier status", v)
			}
		}
		body := `{"data":{"itemsFinalCustomers":{"total":1,"data":[{"_id":2,"trackingId":"8260000000002","itemStatus":"TRANSIT_TO_DEST_BRANCH","originReceiveDate":"2026-12-31T03:00:00Z","customerId":{"id_list":"123"}}]}}}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	old := []MerchantParcel{{ID: "1", TrackingID: "8260000000001", ItemStatus: "LOCKED"}, {ID: "2", TrackingID: "8260000000002", ItemStatus: "COMPLETED"}, {ID: "3", TrackingID: "8260000000003", ItemStatus: "TRANSIT_TO_DEST_BRANCH"}}
	rows, e := c.merchantBranchActivity(context.Background(), "123", "fixture", 123, day, day, old)
	if e != nil || calls != 1 || len(rows) != 2 || rows[1].TrackingID != "8260000000002" || rows[1].ItemStatus != "TRANSIT_TO_DEST_BRANCH" {
		t.Fatalf("provider filter not authoritative: %v %v", rows, e)
	}
}
