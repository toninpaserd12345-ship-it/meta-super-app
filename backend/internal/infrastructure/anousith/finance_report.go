package anousith

import (
	"context"
	"encoding/json"
	"strconv"
	"time"
)

// Account report contract observed on /nextday/account_item, January 1 2027.
// This is the carrier's complete merchant scope, not Packdee sales or bank cash.
const financeReportQuery = `query SummaryItemOfCustomers($where: summaryItemOfCustomerWhereInput!) {
 summaryItemOfCustomers(where: $where) {
 sumPackagePriceDest sumPackagePriceOrigin
 summaryRealValueKIP summaryRealValueTHB summaryRealValueUSD
 summaryValueKIP summaryValueTHB summaryValueUSD
 totalCompleted totalDest totalOrigin totalTransit
 }
}`

type FinanceReport struct {
	Origin            *int64   `json:"origin"`
	Transit           *int64   `json:"transit"`
	Destination       *int64   `json:"destination"`
	Completed         *int64   `json:"completed"`
	OriginFeeKIP      *int64   `json:"originFeeKip"`
	DestinationFeeKIP *int64   `json:"destinationFeeKip"`
	OutstandingKIP    *int64   `json:"outstandingKip"`
	OutstandingTHB    *float64 `json:"outstandingThb"`
	OutstandingUSD    *float64 `json:"outstandingUsd"`
	CollectedKIP      *int64   `json:"collectedKip"`
	CollectedTHB      *float64 `json:"collectedThb"`
	CollectedUSD      *float64 `json:"collectedUsd"`
}

func (c Client) FinanceReport(ctx context.Context, token, merchant string, from, through time.Time) (FinanceReport, error) {
	out := FinanceReport{}
	if !codID(merchant) || token == "" || through.Before(from) || through.After(from.AddDate(0, 0, 30)) {
		return out, Unavailable
	}
	id, _ := strconv.ParseInt(merchant, 10, 64)
	var response struct{ SummaryItemOfCustomers map[string]json.RawMessage }
	e := c.call(ctx, "SummaryItemOfCustomers", financeReportQuery, token, map[string]any{"where": map[string]any{"customerId": id, "startDate": from.Format(time.DateOnly), "endDate": through.AddDate(0, 0, 1).Format(time.DateOnly)}}, &response)
	if e != nil {
		return out, &InboxFailure{Stage: "finance_report", Cause: e}
	}
	r := response.SummaryItemOfCustomers
	if r == nil {
		return out, &InboxFailure{Stage: "finance_report_response", Cause: QueryDecode}
	}
	for _, f := range []struct {
		key string
		dst **int64
	}{
		{"totalOrigin", &out.Origin}, {"totalTransit", &out.Transit}, {"totalDest", &out.Destination}, {"totalCompleted", &out.Completed}, {"sumPackagePriceOrigin", &out.OriginFeeKIP}, {"sumPackagePriceDest", &out.DestinationFeeKIP}, {"summaryValueKIP", &out.OutstandingKIP}, {"summaryRealValueKIP", &out.CollectedKIP},
	} {
		raw, exists := r[f.key]
		if !exists {
			return FinanceReport{}, &InboxFailure{Stage: "finance_report_fields", Cause: QueryDecode}
		}
		v, ok := inboxInt(raw)
		if !ok {
			return FinanceReport{}, &InboxFailure{Stage: "finance_report_fields", Cause: QueryDecode}
		}
		*f.dst = v
	}
	for _, f := range []struct {
		key string
		dst **float64
	}{
		{"summaryValueTHB", &out.OutstandingTHB}, {"summaryValueUSD", &out.OutstandingUSD}, {"summaryRealValueTHB", &out.CollectedTHB}, {"summaryRealValueUSD", &out.CollectedUSD},
	} {
		raw, exists := r[f.key]
		if !exists {
			return FinanceReport{}, &InboxFailure{Stage: "finance_report_fields", Cause: QueryDecode}
		}
		v, ok := inboxDecimal(raw)
		if !ok {
			return FinanceReport{}, &InboxFailure{Stage: "finance_report_fields", Cause: QueryDecode}
		}
		*f.dst = v
	}
	return out, nil
}
