package anousith

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestFinanceReportContract(t *testing.T) {
	for _, broken := range []bool{false, true} {
		calls := 0
		c := Client{Transport: loginTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			var req struct {
				OperationName, Query string
				Variables            struct{ Where map[string]any }
			}
			if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
				t.Fatal(e)
			}
			w := req.Variables.Where
			if req.OperationName != "SummaryItemOfCustomers" || req.Query != financeReportQuery || w["customerId"] != float64(123) || w["startDate"] != "2026-12-02" || w["endDate"] != "2027-01-02" || len(w) != 3 {
				t.Fatal("wrong merchant/date contract")
			}
			body := `{"data":{"summaryItemOfCustomers":{"totalOrigin":0,"totalTransit":1,"totalDest":0,"totalCompleted":18,"sumPackagePriceOrigin":0,"sumPackagePriceDest":99000,"summaryValueKIP":1000,"summaryValueTHB":null,"summaryValueUSD":0,"summaryRealValueKIP":"2456000","summaryRealValueTHB":0.25,"summaryRealValueUSD":0}}}`
			if broken {
				body = strings.Replace(body, `"2456000"`, `"bad"`, 1)
			}
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		start := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 0, 30)
		result, e := c.FinanceReport(context.Background(), "fixture", "123", start, end)
		if broken {
			if e == nil || result.CollectedKIP != nil {
				t.Fatal("malformed amount returned as known")
			}
			continue
		}
		if e != nil || calls != 1 || result.Completed == nil || *result.Completed != 18 || result.CollectedKIP == nil || *result.CollectedKIP != 2456000 || result.DestinationFeeKIP == nil || *result.DestinationFeeKIP != 99000 || result.OutstandingTHB != nil {
			t.Fatalf("report: %+v %v", result, e)
		}
		if _, e = c.FinanceReport(context.Background(), "fixture", "123", start, end.AddDate(0, 0, 1)); e == nil || calls != 1 {
			t.Fatal("unvalidated range reached upstream")
		}
	}
}
