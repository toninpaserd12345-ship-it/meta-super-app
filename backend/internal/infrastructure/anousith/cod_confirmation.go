package anousith

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// Exact customer Web confirmation mutation. The use case must verify the
// merchant-owned bill, amounts, status and payout eligibility first.
const codConfirmQuery = `mutation UpdateConsolidateList($data: ConsolidateListInput!, $where: ConsolidateListWhereInput!) {
  updateConsolidateList(data: $data, where: $where) { id_list }
}`

const codConfirmCustomerQuery = `query Customers($where: CustomerWhereInput, $orderBy: OrderByInput, $skip: Int, $limit: Int) {
  customers(where: $where, orderBy: $orderBy, skip: $skip, limit: $limit) {
    data { id_list Bank_KIP BANK_THB BANK_USD BANK_NAME isActive isVerify full_name }
  }
}`

func (c Client) CODConfirmationReady(ctx context.Context, token, merchant string, batch CODBundle) (bool, error) {
	if !codID(merchant) || token == "" {
		return false, Unauthorized
	}
	var out struct {
		Customers *struct {
			Data []struct {
				ID     json.RawMessage `json:"id_list"`
				Verify string          `json:"isVerify"`
				KIP    string          `json:"Bank_KIP"`
				THB    string          `json:"BANK_THB"`
				USD    string          `json:"BANK_USD"`
			}
		}
	}
	id, _ := strconv.ParseInt(merchant, 10, 64)
	if err := c.call(ctx, "Customers", codConfirmCustomerQuery, token, map[string]any{"where": map[string]any{"id_list": id}}, &out); err != nil {
		return false, err
	}
	if out.Customers == nil || len(out.Customers.Data) != 1 || inboxText(out.Customers.Data[0].ID) != merchant {
		return false, Unavailable
	}
	v := out.Customers.Data[0]
	if v.Verify != "PASS" {
		return false, nil
	}
	// Do not suggest confirming a currency without its verified destination account.
	kip := batch.ReportedKIP != nil && *batch.ReportedKIP > 0
	thb := batch.ReportedTHB != nil && *batch.ReportedTHB > 0
	usd := batch.ReportedUSD != nil && *batch.ReportedUSD > 0
	return (kip || thb || usd) && (!kip || len(strings.TrimSpace(v.KIP)) > 12) && (!thb || len(strings.TrimSpace(v.THB)) > 12) && (!usd || len(strings.TrimSpace(v.USD)) > 12), nil
}

func (c Client) ConfirmCODBundle(ctx context.Context, token, batch string) error {
	if token == "" || !codID(batch) {
		return Unauthorized
	}
	id, _ := strconv.ParseInt(batch, 10, 64)
	var out struct {
		UpdateConsolidateList *struct {
			ID json.RawMessage `json:"id_list"`
		}
	}
	err := c.call(ctx, "UpdateConsolidateList", codConfirmQuery, token, map[string]any{"where": map[string]any{"id_list": id}, "data": map[string]any{"isCustomerConfirmed": 1}}, &out)
	if err != nil {
		return err
	}
	if out.UpdateConsolidateList == nil || inboxText(out.UpdateConsolidateList.ID) != batch {
		return Unavailable
	}
	return nil
}
