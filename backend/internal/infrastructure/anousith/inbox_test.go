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
				OperationName string
				Query         string
				Variables     struct {
					Where map[string]any
					Skip  int
				}
			}
			if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
				t.Fatal(e)
			}
			w := req.Variables.Where
			if w["customerId"] != float64(123) || req.Variables.Skip != 0 {
				t.Fatal("incorrect merchant/pagination")
			}
			status := "COMPLETED"
			track := "DONE"
			if w["itemStatus"] == "REQUESTED" {
				if req.OperationName != "ItemsFinalCustomers" || req.Query != requestedQuery || w["isDeleted"] != nil {
					t.Fatal("requested wire contract differs")
				}
				status = "REQUESTED"
				track = "PENDING"
				if w["createdDate_gte"] == nil {
					t.Fatal("no created range")
				}
			} else if w["originReceiveDate_gte"] == nil {
				t.Fatal("no received range")
			}
			merchant := "123"
			if foreign {
				merchant = "999"
			}
			body := fmt.Sprintf(`{"data":{"itemsFinalCustomers":{"total":1,"data":[{"_id":%d,"trackingId":%q,"itemStatus":%q,"isCod":"1","itemValueKIP":110000,"isSummary":1,"customerId":{"id_list":%q}}]}}}`, calls, track, status, merchant)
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
		if e != nil || len(rows) != 2 || calls != 2 || rows[0].TrackingID != "PENDING" || !rows[0].RequestedOnly || rows[0].Customer.ID != "" || rows[1].TrackingID != "DONE" || rows[1].RequestedOnly {
			t.Fatalf("inbox result: %d %d %v", len(rows), calls, e)
		}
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
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		body := ""
		switch req.Query {
		case requestedQuery:
			body = `{"data":{"itemsFinalCustomers":{"total":1,"data":[{"_id":1,"trackingId":"PENDING"}]}}}`
		case inboxQuery:
			body = `{"errors":[{"message":"Cannot query field"}]}`
		case inboxStatusQuery:
			body = `{"data":{"itemsFinalCustomers":{"total":1,"data":[{"_id":2,"trackingId":"DONE","itemStatus":"COMPLETED","customerId":{"id_list":"123"}}]}}}`
		default:
			t.Fatal("unexpected GraphQL request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	day := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	rows, err := c.MerchantParcels(context.Background(), "123", "fixture", day, day)
	if err == nil || calls != 3 || len(rows) != 2 || !rows[0].RequestedOnly || !rows[1].StatusOnly || rows[1].ItemValueKIP != nil {
		t.Fatalf("partial evidence: rows=%+v calls=%d error=%v", rows, calls, err)
	}
}
