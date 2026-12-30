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
	ID                    json.Number `json:"_id"`
	TrackingID            string      `json:"trackingId"`
	ItemName              string      `json:"itemName"`
	ReceiverName          string      `json:"receiverName"`
	ReceiverPhone         string      `json:"receiverPhone"`
	ItemStatus            string      `json:"itemStatus"`
	IsCOD                 json.Number `json:"isCod"`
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
		ID json.Number `json:"id_list"`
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
	rows := []MerchantParcel{}
	seen := map[string]bool{}
	// Separate created and origin-received dates so bills waiting for acceptance
	// are not lost. Never infer deletion from absence or incomplete pagination.
	for _, requested := range []bool{true, false} {
		stage := "accepted"
		if requested {
			stage = "requested"
		}
		fail := func(err error) error { return &InboxFailure{Stage: stage, Cause: err} }
		filter := map[string]any{"customerId": id}
		operation, query := "itemsFinalCustomers", inboxQuery
		vars := map[string]any{"where": filter, "limit": 100}
		if requested {
			operation = "ItemsFinalCustomers"
			query = strings.Replace(inboxQuery, "query itemsFinalCustomers", "query ItemsFinalCustomers", 1)
			filter["itemStatus"] = "REQUESTED"
			filter["createdDate_gte"] = from.Format(time.DateOnly)
			filter["createdDate_lt"] = end.Format(time.DateOnly)
		} else {
			filter["isDeleted"] = 0
			filter["originReceiveDate_gte"] = from.Format(time.DateOnly)
			filter["originReceiveDate_lt"] = end.Format(time.DateOnly)
			filter["searchMultipleCOD"] = []string{"0", "1"}
			filter["multipleItemStatus"] = []string{"TRANSIT_TO_DEST_BRANCH", "TRANSIT_TO_ORIGIN_BRANCH", "DEST_BRANCH_RECEIVED_FORWARD", "ORIGIN_BRANCH_RECEIVED_BACKWARD", "DEST_BRANCH_RECEIVED_BACKWARD", "ORIGIN_BRANCH_RECEIVED_FORWARD", "COMPLETED"}
			vars["orderBy"] = "originReceiveDate_DESC"
		}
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
			if e := c.call(ctx, operation, query, token, vars, &out); e != nil {
				return nil, fail(e)
			}
			p := out.Page
			if p == nil || p.Total == nil || *p.Total < 0 || p.Data == nil || len(p.Data) > 100 || skip+len(p.Data) > *p.Total || len(p.Data) == 0 && skip < *p.Total {
				return nil, fail(Unavailable)
			}
			for _, r := range p.Data {
				if r.Customer.ID.String() != merchant || r.ID.String() == "" || strings.TrimSpace(r.TrackingID) == "" || r.ItemStatus == "" {
					return nil, fail(Unavailable)
				}
				if seen[r.TrackingID] {
					return nil, fail(Unavailable)
				}
				seen[r.TrackingID] = true
				rows = append(rows, r)
			}
			skip += len(p.Data)
			if skip == *p.Total {
				break
			}
		}
	}
	return rows, nil
}
