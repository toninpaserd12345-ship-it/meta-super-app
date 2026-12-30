package anousith

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Fields come from the existing merchant ItemsFinalCustomers contract. A
// summary flag is not bank-transfer evidence and a quoted fee is not payment.
type MerchantParcel struct {
	StatusOnly            bool        `json:"statusOnly,omitempty"`
	RequestedOnly         bool        `json:"requestedOnly,omitempty"`
	ID                    json.Number `json:"_id"`
	TrackingID            string      `json:"trackingId"`
	ItemName              string      `json:"itemName"`
	ReceiverName          string      `json:"receiverName"`
	ReceiverPhone         string      `json:"receiverPhone"`
	ItemStatus            string      `json:"itemStatus"`
	IsCOD                 json.Number `json:"isCod,omitempty"`
	ItemValueKIP          *int64      `json:"itemValueKIP"`
	ItemValueTHB          *float64    `json:"itemValueTHB"`
	ItemValueUSD          *float64    `json:"itemValueUSD"`
	RealItemValueKIP      *int64      `json:"realItemValueKIP"`
	PackagePrice          *float64    `json:"packagePrice"`
	ChargeOnShop          *int        `json:"charge_on_shop"`
	IsSummary             *int        `json:"isSummary"`
	IsBackward            *int        `json:"isBackward"`
	BillNumber            string      `json:"billNumber"`
	InvalidMonetaryFields bool        `json:"invalidMonetaryFields,omitempty"`
	BankStatus            *string     `json:"status_pay_by_bank"`
	OriginReceiveDate     *string     `json:"originReceiveDate"`
	SendCompleteDate      *string     `json:"sendCompleteDate"`
	OriginBranch          struct {
		Name string `json:"branch_name"`
	} `json:"originBranchId"`
	DestinationBranch struct {
		Name string `json:"branch_name"`
	} `json:"destBranchId"`
	Customer struct {
		ID json.Number `json:"id_list,omitempty"`
	} `json:"customerId"`
}

type InboxFailure struct {
	Stage string
	Cause error
}

func (e *InboxFailure) Error() string { return fmt.Sprintf("inbox %s: %v", e.Stage, e.Cause) }
func (e *InboxFailure) Unwrap() error { return e.Cause }
func (e *InboxFailure) Code() string {
	reason := "validation"
	switch {
	case errors.Is(e.Cause, context.DeadlineExceeded):
		reason = "timeout"
	case errors.Is(e.Cause, QueryTransport):
		reason = "transport"
	case errors.Is(e.Cause, QueryHTTP):
		reason = "http"
	case errors.Is(e.Cause, QueryGraphQL):
		reason = "graphql"
	case errors.Is(e.Cause, QueryDecode):
		reason = "decode"
	}
	return "inbox_" + e.Stage + "_" + reason
}

const inboxQuery = `query ItemsFinalCustomers($where: ItemFinalCustomerWhereInput) {
 itemsFinalCustomers(where: $where) {
 total data {_id trackingId itemName receiverName receiverPhone itemStatus isCod itemValueKIP itemValueTHB itemValueUSD realItemValueKIP packagePrice charge_on_shop isSummary isBackward billNumber status_pay_by_bank originReceiveDate sendCompleteDate originBranchId{branch_name} destBranchId{branch_name} customerId{id_list}}
 }
}`
const inboxStatusQuery = `query ItemsFinalCustomers($where: ItemFinalCustomerWhereInput) {
 itemsFinalCustomers(where: $where) {
 total data {_id trackingId itemStatus customerId{id_list}}
 }
}`

func (c Client) MerchantParcels(ctx context.Context, merchant, token string, from, through time.Time) ([]MerchantParcel, error) {
	id, e := strconv.ParseInt(merchant, 10, 64)
	if e != nil || id <= 0 || token == "" {
		return nil, Unauthorized
	}
	if through.Before(from) || through.After(from.AddDate(0, 0, 30)) {
		return nil, Unavailable
	}
	end := through.AddDate(0, 0, 1)
	// Requested items have a different verified wire contract. The provider rejects
	// the expanded accepted-parcel selection on the requested query. Only show
	// IDs and tracking from the merchant-scoped request; never infer money or buyer.
	requested, e := c.requestedRange(ctx, token, merchant, from, through)
	if e != nil {
		return nil, &InboxFailure{Stage: "requested", Cause: e}
	}
	rows := make([]MerchantParcel, 0, len(requested))
	byID, byTracking := map[string]int{}, map[string]string{}
	failRequested := func(e error) error { return &InboxFailure{Stage: "requested", Cause: e} }
	for _, r := range requested {
		n, e := strconv.ParseInt(r.ID, 10, 64)
		if e != nil || n <= 0 {
			return nil, failRequested(Unavailable)
		}
		if _, ok := byID[r.ID]; ok {
			return nil, failRequested(Unavailable)
		}
		tracking := strings.TrimSpace(r.Tracking)
		if tracking != "" {
			if other := byTracking[tracking]; other != "" && other != r.ID {
				return nil, failRequested(Unavailable)
			}
			byTracking[tracking] = r.ID
		}
		byID[r.ID] = len(rows)
		rows = append(rows, MerchantParcel{RequestedOnly: true, ID: json.Number(r.ID), TrackingID: tracking, ItemStatus: "REQUESTED"})
	}
	// Accepted records use the verified where-only operation envelope. Date and
	// tenant scope remain explicit. Do not guess pagination/sort arguments that
	// the live provider has rejected; require a complete result or narrow dates.
	filter := map[string]any{"customerId": id, "isDeleted": 0, "originReceiveDate_gte": from.Format(time.DateOnly), "originReceiveDate_lt": end.Format(time.DateOnly)}
	vars := map[string]any{"where": filter}
	fail := func(e error) error { return &InboxFailure{Stage: "accepted", Cause: e} }
	type acceptedPage struct {
		Page *struct {
			Total *int
			Data  []MerchantParcel
		} `json:"itemsFinalCustomers"`
	}
	var out acceptedPage
	limited := false
	if e := c.call(ctx, "ItemsFinalCustomers", inboxQuery, token, vars, &out); e != nil {
		// At most one fallback, only for a GraphQL rejection. Never retry provider
		// limits, auth, transport or timeout. A minimal status row has no COD evidence.
		if !errors.Is(e, QueryGraphQL) {
			return rows, fail(e)
		}
		out = acceptedPage{}
		if e = c.call(ctx, "ItemsFinalCustomers", inboxStatusQuery, token, vars, &out); e != nil {
			return rows, fail(e)
		}
		limited = true
	}
	page := out.Page
	if page == nil || page.Total == nil || *page.Total < 0 || page.Data == nil || len(page.Data) > 5000 || len(page.Data) != *page.Total {
		return rows, fail(Unavailable)
	}
	// Validate every accepted identity before exposing or storing any accepted data.
	acceptedSeen := map[string]bool{}
	for _, r := range page.Data {
		rid := r.ID.String()
		if r.Customer.ID.String() != merchant {
			return nil, Unauthorized
		}
		if rid == "" || strings.TrimSpace(r.TrackingID) == "" || r.ItemStatus == "" || r.RequestedOnly || acceptedSeen[rid] {
			return rows, fail(Unavailable)
		}
		acceptedSeen[rid] = true
		if other := byTracking[r.TrackingID]; other != "" && other != rid {
			return rows, fail(Unavailable)
		}
		byTracking[r.TrackingID] = rid
		if at, ok := byID[rid]; ok && (!rows[at].RequestedOnly || rows[at].TrackingID != "" && rows[at].TrackingID != r.TrackingID) {
			return rows, fail(Unavailable)
		}
	}
	for _, r := range page.Data {
		rid := r.ID.String()
		if limited {
			// Keep only the exact fields returned by the fallback query.
			limitedRow := MerchantParcel{StatusOnly: true, ID: r.ID, TrackingID: r.TrackingID, ItemStatus: r.ItemStatus}
			limitedRow.Customer.ID = r.Customer.ID
			r = limitedRow
		}
		if at, ok := byID[rid]; ok {
			rows[at] = r
		} else {
			byID[rid] = len(rows)
			rows = append(rows, r)
		}
	}
	if limited {
		return rows, &InboxFailure{Stage: "accepted_details", Cause: QueryGraphQL}
	}
	return rows, nil
}
