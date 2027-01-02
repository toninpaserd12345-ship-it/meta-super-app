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
	DestReceiveDate       *string     `json:"destReceiveDate"`
	SendCompleteDate      *string     `json:"sendCompleteDate"`
	OriginBranch          struct {
		Name string `json:"branch_name"`
	} `json:"originBranchId"`
	DestinationBranch struct {
		Name    string `json:"branch_name"`
		Address string `json:"branch_address"`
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

// Exact activity-list contract captured from the Anousith Web request on
// 2026-12-31. No speculative dates, enum filters, or orderBy value.
const inboxQuery = `query itemsFinalCustomers($limit: Int, $skip: Int, $where: ItemFinalCustomerWhereInput, $orderBy: OrderByItemFinal) {
  itemsFinalCustomers(
    limit: $limit
    skip: $skip
    where: $where
    orderBy: $orderBy
  ) {
    total
    data {
      _id
      trackingPlatform
      trackingId
      itemName
      itemValueKIP
      itemValueTHB
      itemValueUSD
      realItemValueKIP
      realItemValueTHB
      realItemValueUSD
      receiverName
      receiverPhone
      description
      isSummary
      destSendDate
      charge_on_shop
      itemStatus
      contactStatus
      originSendDate
      width
      weight
      isCod
      isExtraItem
      packagePrice
      isInsurance
      insuranceAmount
      originReceiveDate
      destReceiveDate
      sendCompleteDate
      isBackward
      billNumber
      fcm_token_staff
      status_pay_by_bank
      originProvinceId {
        provinceName
      }
      destProvinceId {
        provinceName
      }
      originBranchId {
        id_branch
        branch_name
        mainBranches
        merchant_id_kip
        merchant_id_thb
        merchant_id_usd
      }
      destBranchId {
        branch_name
        branch_address
        contactInfo
      }
      customerId {
        id_list
        full_name
        contact_info
      }
      createdBy {
        first_name
        phone_number
      }
      originReceiveBy {
        first_name
        phone_number
      }
      providedBy {
        _id
      }
    }
  }
}`

// Branch-received activity selection captured directly in the second request.
// Date and ordering fields were confirmed on the actual merchant page.
const inboxRangeQuery = `query itemsFinalCustomers($limit: Int, $skip: Int, $where: ItemFinalCustomerWhereInput, $orderBy: OrderByItemFinal) {
  itemsFinalCustomers(
    limit: $limit
    skip: $skip
    where: $where
    orderBy: $orderBy
  ) {
    total
    data {
      _id
      trackingId
      trackingPlatform
      itemName
      itemValueKIP
      itemValueTHB
      itemValueUSD
      realItemValueKIP
      realItemValueTHB
      realItemValueUSD
      receiverName
      receiverPhone
      description
      isSummary
      destSendDate
      charge_on_shop
      itemStatus
      contactStatus
      originSendDate
      width
      weight
      isCod
      isExtraItem
      isDeposit
      packagePrice
      isInsurance
      insuranceAmount
      originReceiveDate
      destReceiveDate
      sendCompleteDate
      isBackward
      billNumber
      dest_delivery_price
      payment_bank_pick_up_date
      payment_bank_pick_up_status
      originProvinceId {
        provinceName
      }
      destProvinceId {
        provinceName
      }
      originBranchId {
        id_branch
        branch_name
        mainBranches
        merchant_id_kip
        merchant_id_thb
        merchant_id_usd
      }
      destBranchId {
        id_branch
        branch_name
        branch_address
        contactInfo
      }
      customerId {
        id_list
        full_name
        contact_info
      }
      createdBy {
        first_name
        phone_number
      }
      originReceiveBy {
        first_name
        phone_number
      }
      providedBy {
        _id
      }
      fcm_token_staff
      status_pay_by_bank
      is_pay_service_or_cod
      original_shipper {
        _id
        full_name
      }
      destination_shipper {
        _id
        full_name
      }
      itemStatus
      location_id {
        _id
        map_lat
        map_long
      }
    }
  }
}`
const merchantPageSize = 100
const merchantInboxPageLimit = 25
const merchantTrackingPageLimit = 3

type merchantPageVariables struct {
	Where struct {
		CustomerID int64 `json:"customerId"`
		IsDeleted  int   `json:"isDeleted"`
	} `json:"where"`
	Skip  int `json:"skip"`
	Limit int `json:"limit"`
}
type merchantRangeVariables struct {
	Where struct {
		IsDeleted          int      `json:"isDeleted"`
		CustomerID         int64    `json:"customerId"`
		MultipleItemStatus []string `json:"multipleItemStatus,omitempty"`
		From               string   `json:"originReceiveDate_gte"`
		Through            string   `json:"originReceiveDate_lt"`
	} `json:"where"`
	OrderBy string `json:"orderBy"`
	Skip    int    `json:"skip"`
	Limit   int    `json:"limit"`
}
type merchantPage struct {
	Total *int
	Data  []MerchantParcel
}

func (c Client) merchantActivityPage(ctx context.Context, token string, id int64, skip int) (merchantPage, error) {
	vars := merchantPageVariables{Skip: skip, Limit: merchantPageSize}
	vars.Where.CustomerID = id
	return c.merchantQueryPage(ctx, token, inboxQuery, vars, skip)
}
func (c Client) merchantRangedPage(ctx context.Context, token string, id int64, skip int, from, through time.Time, statuses ...string) (merchantPage, error) {
	vars := merchantRangeVariables{Skip: skip, Limit: merchantPageSize, OrderBy: "originReceiveDate_DESC"}
	vars.Where.CustomerID = id
	vars.Where.From = from.Format(time.DateOnly)
	vars.Where.Through = through.AddDate(0, 0, 1).Format(time.DateOnly)
	vars.Where.MultipleItemStatus = statuses
	// No itemStatus filter for the All lane: retain all provider statuses.
	// The captured branch-specific request verifies these date/order fields.
	return c.merchantQueryPage(ctx, token, inboxRangeQuery, vars, skip)
}
func (c Client) merchantQueryPage(ctx context.Context, token, query string, vars any, skip int) (merchantPage, error) {
	var out struct {
		Page *merchantPage `json:"itemsFinalCustomers"`
	}
	if err := c.call(ctx, "itemsFinalCustomers", query, token, vars, &out); err != nil {
		return merchantPage{}, err
	}
	page := out.Page
	if page == nil || page.Total == nil || *page.Total < 0 || page.Data == nil || len(page.Data) > merchantPageSize || skip+len(page.Data) > *page.Total || (skip < *page.Total && len(page.Data) == 0) {
		return merchantPage{}, Unavailable
	}
	return *page, nil
}

func parcelReceivedInRange(raw *string, from, through time.Time) (bool, bool) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return false, false
	}
	zone := time.FixedZone("ICT", 7*3600)
	t, e := time.Parse(time.RFC3339Nano, *raw)
	if e != nil {
		t, e = time.ParseInLocation(time.DateOnly, *raw, zone)
	}
	if e != nil {
		return false, false
	}
	day := t.In(zone).Format(time.DateOnly)
	return day >= from.Format(time.DateOnly) && day <= through.Format(time.DateOnly), true
}

// Exact six-state branch-received filter supplied by the merchant from Anousith.
// This is distinct from requested (creation date) and the all-activity query.
var branchReceivedStates = []string{"TRANSIT_TO_DEST_BRANCH", "TRANSIT_TO_ORIGIN_BRANCH", "DEST_BRANCH_RECEIVED_FORWARD", "ORIGIN_BRANCH_RECEIVED_BACKWARD", "DEST_BRANCH_RECEIVED_BACKWARD", "ORIGIN_BRANCH_RECEIVED_FORWARD"}

func isBranchReceivedState(s string) bool {
	for _, v := range branchReceivedStates {
		if s == v {
			return true
		}
	}
	return false
}

func (c Client) merchantBranchActivity(ctx context.Context, merchant, token string, id int64, from, through time.Time, all []MerchantParcel) ([]MerchantParcel, error) {
	// Build a fresh authoritative filtered result; never use cached all-history
	// counts as the source for this period's active parcels.
	rows := []MerchantParcel{}
	byID, byTracking := map[string]int{}, map[string]string{}
	for _, r := range all {
		if isBranchReceivedState(r.ItemStatus) {
			continue
		}
		byID[r.ID.String()] = len(rows)
		if r.TrackingID != "" {
			byTracking[r.TrackingID] = r.ID.String()
		}
		rows = append(rows, r)
	}
	seen := map[string]bool{}
	skip, total := 0, -1
	for i := 0; i < merchantInboxPageLimit; i++ {
		page, e := c.merchantRangedPage(ctx, token, id, skip, from, through, branchReceivedStates...)
		if e != nil {
			return all, e
		}
		if total < 0 {
			total = *page.Total
		} else if total != *page.Total {
			return all, Unavailable
		}
		for _, r := range page.Data {
			if r.Customer.ID.String() != merchant {
				return nil, Unauthorized
			}
			rid := r.ID.String()
			n, err := strconv.ParseInt(rid, 10, 64)
			inRange, known := parcelReceivedInRange(r.OriginReceiveDate, from, through)
			if err != nil || n <= 0 || r.TrackingID == "" || !isBranchReceivedState(r.ItemStatus) || !known || !inRange || seen[rid] || r.RequestedOnly || r.StatusOnly {
				return all, Unavailable
			}
			seen[rid] = true
			if other := byTracking[r.TrackingID]; other != "" && other != rid {
				return all, Unavailable
			}
			byTracking[r.TrackingID] = rid
			if pos, ok := byID[rid]; ok {
				if rows[pos].TrackingID != "" && rows[pos].TrackingID != r.TrackingID {
					return all, Unavailable
				}
				rows[pos] = r
			} else {
				byID[rid] = len(rows)
				rows = append(rows, r)
			}
		}
		skip += len(page.Data)
		if skip == total {
			return rows, nil
		}
	}
	return all, Unavailable
}

func (c Client) MerchantParcels(ctx context.Context, merchant, token string, from, through time.Time, verifyBranch ...bool) ([]MerchantParcel, error) {
	id, e := strconv.ParseInt(merchant, 10, 64)
	if e != nil || id <= 0 || token == "" {
		return nil, Unauthorized
	}
	if through.Before(from) || through.After(from.AddDate(0, 0, 30)) {
		return nil, Unavailable
	}
	// Requested bills have no originReceiveDate. Use the independently verified
	// creation-date query to identify them, then enrich from the activity list.
	requested, e := c.requestedRange(ctx, token, merchant, from, through)
	if e != nil {
		return nil, &InboxFailure{Stage: "requested", Cause: e}
	}
	rows := make([]MerchantParcel, 0, len(requested))
	byID, byTracking := map[string]int{}, map[string]string{}
	for _, r := range requested {
		rid, err := strconv.ParseInt(r.ID, 10, 64)
		if err != nil || rid <= 0 {
			return nil, &InboxFailure{Stage: "requested", Cause: Unavailable}
		}
		if _, exists := byID[r.ID]; exists {
			return nil, &InboxFailure{Stage: "requested", Cause: Unavailable}
		}
		tracking := strings.TrimSpace(r.Tracking)
		if tracking != "" {
			if other := byTracking[tracking]; other != "" && other != r.ID {
				return nil, &InboxFailure{Stage: "requested", Cause: Unavailable}
			}
			byTracking[tracking] = r.ID
		}
		byID[r.ID] = len(rows)
		rows = append(rows, MerchantParcel{RequestedOnly: true, ID: json.Number(r.ID), TrackingID: tracking, ItemStatus: "REQUESTED"})
	}
	// Date-scoped provider query avoids scanning every historical bill. It
	// uses the newly captured date fields, ordering and complete selection.
	// If the All variant is rejected, fall back once to the exact unfiltered
	// captured contract; never retry auth, transport or rate-limit failures.
	scan, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	seen := map[string]bool{}
	expected := -1
	skipped := 0
	ranged := true
	incompleteDate := false
	fail := func(err error) ([]MerchantParcel, error) { return rows, &InboxFailure{Stage: "accepted", Cause: err} }
	for i := 0; i < merchantInboxPageLimit; i++ {
		var page merchantPage
		var err error
		if ranged {
			page, err = c.merchantRangedPage(scan, token, id, skipped, from, through)
			if i == 0 && errors.Is(err, QueryGraphQL) {
				ranged = false
				page, err = c.merchantActivityPage(scan, token, id, 0)
			}
		} else {
			page, err = c.merchantActivityPage(scan, token, id, skipped)
		}
		if err != nil {
			return fail(err)
		}
		if expected < 0 {
			expected = *page.Total
		} else if expected != *page.Total {
			return fail(Unavailable)
		}
		// Validate every identity in a page before exposing any of its rows.
		for _, r := range page.Data {
			rid := r.ID.String()
			if r.Customer.ID.String() != merchant {
				return nil, Unauthorized
			}
			if n, err := strconv.ParseInt(rid, 10, 64); err != nil || n <= 0 || strings.TrimSpace(r.TrackingID) == "" || r.ItemStatus == "" || r.RequestedOnly || seen[rid] {
				return fail(Unavailable)
			}
			seen[rid] = true
			if other := byTracking[r.TrackingID]; other != "" && other != rid {
				return fail(Unavailable)
			}
			byTracking[r.TrackingID] = rid
			if at, ok := byID[rid]; ok && (!rows[at].RequestedOnly || rows[at].TrackingID != "" && rows[at].TrackingID != r.TrackingID) {
				return fail(Unavailable)
			}
		}
		for _, r := range page.Data {
			rid := r.ID.String()
			if at, ok := byID[rid]; ok {
				rows[at] = r
				continue
			}
			if r.ItemStatus == "REQUESTED" {
				continue
			}
			inRange, known := parcelReceivedInRange(r.OriginReceiveDate, from, through)
			if !known {
				incompleteDate = true
				continue
			}
			if inRange {
				byID[rid] = len(rows)
				rows = append(rows, r)
			}
		}
		skipped += len(page.Data)
		if skipped == expected {
			if incompleteDate {
				return fail(Unavailable)
			}
			// A requested lookup proves identity/date but not financial fields;
			// enrich requested rows from the exact All query's recent page once,
			// without redownloading 2,030 historical parcels. If older requested
			// rows are absent, preserve the verified ID-only evidence.
			if ranged && len(requested) > 0 {
				pending := false
				for _, r := range rows {
					if r.RequestedOnly {
						pending = true
						break
					}
				}
				if pending {
					page, err := c.merchantActivityPage(scan, token, id, 0)
					if err != nil {
						var rate *RateLimit
						if errors.As(err, &rate) || errors.Is(err, Unauthorized) {
							return fail(err)
						}
						return rows, nil
					}
					for _, r := range page.Data {
						if r.Customer.ID.String() != merchant {
							return nil, Unauthorized
						}
					}
					for _, r := range page.Data {
						if at, ok := byID[r.ID.String()]; ok && rows[at].RequestedOnly && r.TrackingID != "" && r.ItemStatus != "" && (!r.RequestedOnly) && (rows[at].TrackingID == "" || rows[at].TrackingID == r.TrackingID) {
							rows[at] = r
						}
					}
				}
			}
			if len(verifyBranch) > 0 && verifyBranch[0] {
				filtered, err := c.merchantBranchActivity(scan, merchant, token, id, from, through, rows)
				if err != nil {
					return filtered, &InboxFailure{Stage: "accepted", Cause: err}
				}
				return filtered, nil
			}
			return rows, nil
		}
	}
	return fail(Unavailable)
}

// MerchantHistoryPage uses the exact unfiltered merchant activity contract.
// It never books a parcel or guesses a date/status filter.
func (c Client) MerchantHistoryPage(ctx context.Context, merchant, token string, skip int) ([]MerchantParcel, int, error) {
	id, e := strconv.ParseInt(merchant, 10, 64)
	if e != nil || id <= 0 || token == "" || skip < 0 {
		return nil, 0, Unauthorized
	}
	p, e := c.merchantActivityPage(ctx, token, id, skip)
	if e != nil {
		return nil, 0, e
	}
	for _, r := range p.Data {
		if r.Customer.ID.String() != merchant {
			return nil, 0, Unauthorized
		}
		if n, e := strconv.ParseInt(r.ID.String(), 10, 64); e != nil || n <= 0 || r.ItemStatus == "" || r.RequestedOnly || r.StatusOnly {
			return nil, 0, Unavailable
		}
	}
	return p.Data, *p.Total, nil
}
