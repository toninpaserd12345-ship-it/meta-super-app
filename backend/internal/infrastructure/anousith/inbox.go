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

const inboxQuery = `query itemsFinalCustomers($where:ItemFinalCustomerWhereInput,$limit:Int,$skip:Int,$orderBy:OrderByItemFinal){
 itemsFinalCustomers(where:$where,limit:$limit,skip:$skip,orderBy:$orderBy){
 total data {_id trackingId itemName receiverName receiverPhone itemStatus isCod itemValueKIP itemValueTHB itemValueUSD realItemValueKIP packagePrice charge_on_shop isSummary isBackward billNumber status_pay_by_bank originReceiveDate sendCompleteDate originBranchId{branch_name} destBranchId{branch_name} customerId{id_list}}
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
	// Accepted items use the known, paginated merchant report from the reference project.
	filter := map[string]any{"customerId": id, "isDeleted": 0, "originReceiveDate_gte": from.Format(time.DateOnly), "originReceiveDate_lt": end.Format(time.DateOnly), "searchMultipleCOD": []string{"0", "1"}, "multipleItemStatus": []string{"TRANSIT_TO_DEST_BRANCH", "TRANSIT_TO_ORIGIN_BRANCH", "DEST_BRANCH_RECEIVED_FORWARD", "ORIGIN_BRANCH_RECEIVED_BACKWARD", "DEST_BRANCH_RECEIVED_BACKWARD", "ORIGIN_BRANCH_RECEIVED_FORWARD", "COMPLETED"}}
	vars := map[string]any{"where": filter, "limit": 100, "orderBy": "originReceiveDate_DESC"}
	fail := func(e error) error { return &InboxFailure{Stage: "accepted", Cause: e} }
	acceptedSeen := map[string]bool{}
	for skip := 0; ; {
		if skip >= 5000 {
			return nil, fail(Unavailable)
		}
		vars["skip"] = skip
		var out struct {
			Page *struct {
				Total *int
				Data  []MerchantParcel
			} `json:"itemsFinalCustomers"`
		}
		if e := c.call(ctx, "itemsFinalCustomers", inboxQuery, token, vars, &out); e != nil {
			return nil, fail(e)
		}
		p := out.Page
		if p == nil || p.Total == nil || *p.Total < 0 || p.Data == nil || len(p.Data) > 100 || skip+len(p.Data) > *p.Total || len(p.Data) == 0 && skip < *p.Total {
			return nil, fail(Unavailable)
		}
		for _, r := range p.Data {
			rid := r.ID.String()
			if r.Customer.ID.String() != merchant || rid == "" || strings.TrimSpace(r.TrackingID) == "" || r.ItemStatus == "" || r.RequestedOnly || acceptedSeen[rid] {
				return nil, fail(Unavailable)
			}
			acceptedSeen[rid] = true
			if other := byTracking[r.TrackingID]; other != "" && other != rid {
				return nil, fail(Unavailable)
			}
			byTracking[r.TrackingID] = rid
			if at, ok := byID[rid]; ok {
				// Parcel may have transitioned between the two reads. Replace the minimal
				// record only if the same provider ID and non-conflicting tracking match.
				if !rows[at].RequestedOnly || rows[at].TrackingID != "" && rows[at].TrackingID != r.TrackingID {
					return nil, fail(Unavailable)
				}
				rows[at] = r
			} else {
				byID[rid] = len(rows)
				rows = append(rows, r)
			}
		}
		skip += len(p.Data)
		if skip == *p.Total {
			break
		}
	}
	return rows, nil
}
