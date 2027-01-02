package anousith

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// The official list omits Customer_Id in its projection; the server-side merchant
// filter and authenticated session scope are mandatory. If owner evidence is
// returned, validate it; every detail row independently validates merchant and bill.
// Read-only contracts observed in Anousith's public Web application
// main.99fe787e.js and actual COD list/detail screens, January 1 2027.
// The reported incoming balance is not an independently verified bank receipt.
const codListsQuery = `query ConsolidateLists($where: ConsolidateListWhereInput, $orderBy: OrderByInput, $skip: Int, $limit: Int, $noLimit: Boolean) {
    consolidateLists(where: $where, orderBy: $orderBy, skip: $skip, limit: $limit, noLimit: $noLimit) {
      total
      data {
        id_list
        ConsolidateNumber
        AmountOfItem
        Fee
        IncomingBalanceInKip
        confirmDate
        IncomingBalanceInBaht
        IncomingBalanceInDollar
        BalanceOfFeeFromCOD
        isCustomerConfirmed
        isBalanceTransfer
        transferDate
        percentCODKIP
        percentCODTHB
        percentCODUSD
        billDate
        conFirmDateNew
        transferDateNew
      }
    }
  }`
const codItemsQuery = `query ItemsV2($limit: Int, $noLimit: Boolean, $skip: Int, $orderBy: OrderByItem, $where: ItemV2WhereInput) {
 itemsV2(limit: $limit, noLimit: $noLimit, skip: $skip, orderBy: $orderBy, where: $where) {
 total
 data { _id trackingId itemName itemValueKIP itemValueTHB itemValueUSD packagePrice realItemValueKIP realItemValueTHB realItemValueUSD sendCompleteDate originReceiveDate isSummary billNumber customerId { id_list } }
 }
}`

// Exact projection used by the current customer COD detail screen. The receiver fields are discarded, never returned or logged.
const codOfficialItemsQuery = `query ItemsV2($limit: Int, $noLimit: Boolean, $skip: Int, $orderBy: OrderByItem, $where: ItemV2WhereInput) {
  itemsV2(limit: $limit, noLimit: $noLimit, skip: $skip, orderBy: $orderBy, where: $where) {
    total
    data {
      _id
      trackingId
      itemName
      itemValueKIP
      itemValueTHB
      itemValueUSD
      packagePrice
      realItemValueKIP
      realItemValueTHB
      realItemValueUSD
      receiverName
      receiverPhone
      sendCompleteDate
      originReceiveDate
      isSummary
    }
  }
}`
const CODPageSize = 100

// No provider mutation, no bank posting, no inferred funding source.
type CODBundle struct {
	ID               string   `json:"id"`
	Reference        string   `json:"reference"`
	ItemCount        *int64   `json:"itemCount"`
	ReportedKIP      *int64   `json:"reportedKip"`
	ReportedTHB      *float64 `json:"reportedThb"`
	ReportedUSD      *float64 `json:"reportedUsd"`
	ReportedFee      *float64 `json:"reportedFee"`
	ReportedCODFee   *float64 `json:"reportedCodFee"`
	Confirmed        *int     `json:"confirmed"`
	Transferred      *int     `json:"transferred"`
	ConsolidatedDate string   `json:"consolidatedDate"`
	ConfirmDate      string   `json:"confirmDate"`
	TransferDate     string   `json:"transferDate"`
}
type CODBundleItem struct {
	ID                   string     `json:"id"`
	Tracking             string     `json:"tracking"`
	ItemName             string     `json:"itemName"`
	ValueKIP             *int64     `json:"valueKip"`
	RealKIP              *int64     `json:"realKip"`
	ValueTHB             *float64   `json:"valueThb"`
	RealTHB              *float64   `json:"realThb"`
	ValueUSD             *float64   `json:"valueUsd"`
	RealUSD              *float64   `json:"realUsd"`
	PackagePrice         *float64   `json:"packagePrice"`
	ChargeOnShop         *int       `json:"chargeOnShop"`
	FeePayerSource       string     `json:"feePayerSource,omitempty"`
	FeePayerObservedAt   *time.Time `json:"feePayerObservedAt,omitempty"`
	ServicePaymentStatus string     `json:"servicePaymentStatus"`
	OriginReceiveDate    string     `json:"originReceiveDate"`
	SendCompleteDate     string     `json:"sendCompleteDate"`
}
type CODBundlePage struct {
	Total int         `json:"total"`
	Rows  []CODBundle `json:"rows"`
}
type CODBundleItemPage struct {
	Total int             `json:"total"`
	Rows  []CODBundleItem `json:"rows"`
}

// Prefer the timestamps used by the current carrier UI over legacy date fields.
func codDate(row map[string]json.RawMessage, keys ...string) string {
	for _, key := range keys {
		raw := strings.TrimSpace(inboxText(row[key]))
		if raw == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return t.Format(time.RFC3339Nano)
		}
		if t, err := time.Parse(time.DateOnly, raw); err == nil {
			return t.Format(time.DateOnly)
		}
	}
	return ""
}

func codOwner(raw json.RawMessage) string {
	var owner map[string]json.RawMessage
	if json.Unmarshal(raw, &owner) != nil {
		return ""
	}
	return inboxText(owner["id_list"])
}
func codID(s string) bool {
	n, e := strconv.ParseInt(s, 10, 64)
	return e == nil && n > 0 && n <= 9007199254740991 && strconv.FormatInt(n, 10) == s
}
func (c Client) CODBundles(ctx context.Context, token, merchant, mode, searchID string, from, through time.Time, offset int) (CODBundlePage, error) {
	out := CODBundlePage{Rows: []CODBundle{}}
	if !codID(merchant) || token == "" || offset < 0 || offset > 100000 || offset%CODPageSize != 0 || through.Before(from) || through.After(from.AddDate(0, 0, 30)) || searchID != "" && !codID(searchID) {
		return out, Unavailable
	}
	where := map[string]any{"Customer_Id": merchant, "isDeleted": 0}
	dateFrom, dateTo := from.Format(time.DateOnly), through.AddDate(0, 0, 1).Format(time.DateOnly)
	switch mode {
	case "all", "unconfirmed":
		if mode == "unconfirmed" {
			where["isCustomerConfirmed"] = 0
			where["isBalanceTransfer"] = 0
		}
		where["consolidatedDate_gte"] = dateFrom
		where["consolidatedDate_lt"] = dateTo
	case "confirmed", "transferred":
		where["isCustomerConfirmed"] = 1
		where["isBalanceTransfer"] = 0
		if mode == "transferred" {
			where["isBalanceTransfer"] = 1
		}
		// The official screen filters by confirmation date, not bank transfer date.
		where["confirmDate_gte"] = dateFrom
		where["confirmDate_lt"] = dateTo
	default:
		return out, Unavailable
	}
	if searchID != "" {
		where["id_list"] = searchID
	}
	var response struct {
		ConsolidateLists *struct {
			Total int
			Data  []map[string]json.RawMessage
		}
	}
	err := c.call(ctx, "ConsolidateLists", codListsQuery, token, map[string]any{"where": where, "orderBy": "createdAt_DESC", "skip": offset, "limit": CODPageSize}, &response)
	if err != nil {
		return out, &InboxFailure{Stage: "cod_list", Cause: err}
	}
	if response.ConsolidateLists == nil {
		return out, &InboxFailure{Stage: "cod_list_null", Cause: QueryDecode}
	}
	if response.ConsolidateLists.Total < 0 {
		return out, &InboxFailure{Stage: "cod_list_total", Cause: QueryDecode}
	}
	if len(response.ConsolidateLists.Data) > CODPageSize {
		return out, &InboxFailure{Stage: "cod_list_page", Cause: QueryDecode}
	}
	out.Total = response.ConsolidateLists.Total
	ids := map[string]bool{}
	for _, r := range response.ConsolidateLists.Data {
		id, ref := inboxText(r["id_list"]), strings.TrimSpace(inboxText(r["ConsolidateNumber"]))
		if !codID(id) || ref == "" || ids[id] || len(r["Customer_Id"]) > 0 && codOwner(r["Customer_Id"]) != merchant || searchID != "" && id != searchID {
			return CODBundlePage{}, &InboxFailure{Stage: "cod_list_identity", Cause: QueryDecode}
		}
		ids[id] = true
		count, a := inboxInt(r["AmountOfItem"])
		kip, b := inboxInt(r["IncomingBalanceInKip"])
		thb, d := inboxDecimal(r["IncomingBalanceInBaht"])
		usd, e := inboxDecimal(r["IncomingBalanceInDollar"])
		fee, f := inboxDecimal(r["Fee"])
		codfee, g := inboxDecimal(r["BalanceOfFeeFromCOD"])
		if !a || !b || !d || !e || !f || !g {
			return CODBundlePage{}, &InboxFailure{Stage: "cod_list_amount", Cause: QueryDecode}
		}
		confirmed, transferred := inboxFlag(r["isCustomerConfirmed"]), inboxFlag(r["isBalanceTransfer"])
		if transferred != nil && *transferred == 1 && (confirmed == nil || *confirmed != 1) || mode == "unconfirmed" && (confirmed == nil || transferred == nil || *confirmed != 0 || *transferred != 0) || mode == "confirmed" && (confirmed == nil || transferred == nil || *confirmed != 1 || *transferred != 0) || mode == "transferred" && (confirmed == nil || transferred == nil || *confirmed != 1 || *transferred != 1) {
			return CODBundlePage{}, &InboxFailure{Stage: "cod_list_status", Cause: QueryDecode}
		}
		out.Rows = append(out.Rows, CODBundle{ID: id, Reference: ref, ItemCount: count, ReportedKIP: kip, ReportedTHB: thb, ReportedUSD: usd, ReportedFee: fee, ReportedCODFee: codfee, Confirmed: confirmed, Transferred: transferred, ConsolidatedDate: codDate(r, "billDate"), ConfirmDate: codDate(r, "conFirmDateNew", "confirmDate"), TransferDate: codDate(r, "transferDateNew", "transferDate")})
	}
	return out, nil
}

// Caller first authorizes this exact batch through CODBundles scoped to its merchant.
func (c Client) CODBundleItems(ctx context.Context, token, merchant, batchID string, offset int) (CODBundleItemPage, error) {
	return c.codBundleItems(ctx, token, merchant, batchID, offset, nil)
}

// Official detail projection has no customer or batch ID fields. The caller must
// first verify the live merchant batch and provide a complete, independently
// scoped registry of tracking -> parcel ID from previously synced carrier data.
func (c Client) CODBundleItemsOfficial(ctx context.Context, token, merchant, batchID string, known map[string]string) (CODBundleItemPage, error) {
	if len(known) == 0 || len(known) > CODPageSize {
		return CODBundleItemPage{}, Unavailable
	}
	return c.codBundleItems(ctx, token, merchant, batchID, 0, known)
}
func (c Client) codBundleItems(ctx context.Context, token, merchant, batchID string, offset int, known map[string]string) (CODBundleItemPage, error) {
	out := CODBundleItemPage{Rows: []CODBundleItem{}}
	if token == "" || !codID(merchant) || !codID(batchID) || offset < 0 || offset > 100000 || offset%CODPageSize != 0 {
		return out, Unavailable
	}
	id, _ := strconv.ParseInt(batchID, 10, 64)
	var response struct {
		ItemsV2 *struct {
			Total int
			Data  []map[string]json.RawMessage
		}
	}
	query := codItemsQuery
	if known != nil {
		query = codOfficialItemsQuery
	}
	err := c.call(ctx, "ItemsV2", query, token, map[string]any{"where": map[string]any{"billNumber": id, "isDeleted": 0}, "orderBy": "sendCompleteDate_DESC", "skip": offset, "limit": CODPageSize}, &response)
	if err != nil {
		return out, &InboxFailure{Stage: "cod_items", Cause: err}
	}
	if response.ItemsV2 == nil {
		return out, &InboxFailure{Stage: "cod_items_null", Cause: QueryDecode}
	}
	if response.ItemsV2.Total < 0 || len(response.ItemsV2.Data) > CODPageSize {
		return out, &InboxFailure{Stage: "cod_items_response", Cause: QueryDecode}
	}
	if known != nil && (response.ItemsV2.Total != len(known) || len(response.ItemsV2.Data) != len(known)) {
		return out, &InboxFailure{Stage: "cod_items_count", Cause: QueryDecode}
	}
	out.Total = response.ItemsV2.Total
	ids, tracking := map[string]bool{}, map[string]bool{}
	for _, r := range response.ItemsV2.Data {
		id, track := inboxText(r["_id"]), strings.TrimSpace(inboxText(r["trackingId"]))
		if id == "" || track == "" || ids[id] || tracking[track] || (known == nil && (codOwner(r["customerId"]) != merchant || inboxText(r["billNumber"]) != batchID)) || (known != nil && known[track] != id) {
			return CODBundleItemPage{}, &InboxFailure{Stage: "cod_items_identity", Cause: QueryDecode}
		}
		ids[id] = true
		tracking[track] = true
		kip, a := inboxInt(r["itemValueKIP"])
		realKIP, b := inboxInt(r["realItemValueKIP"])
		thb, d := inboxDecimal(r["itemValueTHB"])
		realTHB, e := inboxDecimal(r["realItemValueTHB"])
		usd, f := inboxDecimal(r["itemValueUSD"])
		realUSD, g := inboxDecimal(r["realItemValueUSD"])
		fee, h := inboxDecimal(r["packagePrice"])
		if !a || !b || !d || !e || !f || !g || !h {
			return CODBundleItemPage{}, &InboxFailure{Stage: "cod_items_amount", Cause: QueryDecode}
		}
		out.Rows = append(out.Rows, CODBundleItem{ID: id, Tracking: track, ItemName: inboxText(r["itemName"]), ValueKIP: kip, RealKIP: realKIP, ValueTHB: thb, RealTHB: realTHB, ValueUSD: usd, RealUSD: realUSD, PackagePrice: fee, ChargeOnShop: inboxFlag(r["charge_on_shop"]), ServicePaymentStatus: inboxText(r["is_pay_service_or_cod"]), OriginReceiveDate: inboxText(r["originReceiveDate"]), SendCompleteDate: inboxText(r["sendCompleteDate"])})
	}
	return out, nil
}
