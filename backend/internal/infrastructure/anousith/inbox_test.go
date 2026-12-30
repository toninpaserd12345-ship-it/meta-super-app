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
				Variables struct {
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
		if e != nil || len(rows) != 2 || calls != 2 || rows[0].TrackingID != "PENDING" || rows[1].TrackingID != "DONE" {
			t.Fatalf("inbox result: %d %d %v", len(rows), calls, e)
		}
	}
}
