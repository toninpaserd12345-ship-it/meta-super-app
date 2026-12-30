package anousith

import (
	"context"
	"encoding/json"
	"strings"
)

// Matching the domestic web form CreateItemV2 operation; it returns a
// parcel identifier, not necessarily a tracking number.
const createItemQuery = `
    mutation CreateItemV2($data: ItemV2Input!) {
      createItemV2(data: $data) {
        _id
      }
    }
  `

type ItemInput struct {
	ItemName          string  `json:"itemName"`
	ReceiverName      string  `json:"receiverName"`
	ReceiverPhone     string  `json:"receiverPhone"`
	Width             int     `json:"width"`
	Weight            int     `json:"weight"`
	ItemValueKIP      int64   `json:"itemValueKIP"`
	ItemValueTHB      int     `json:"itemValueTHB"`
	ItemValueUSD      int     `json:"itemValueUSD"`
	ItemStatus        string  `json:"itemStatus"`
	IsDeposit         int     `json:"isDeposit"`
	Description       string  `json:"description"`
	IsCustomerCreated int     `json:"isCustomerCreated"`
	IsExtraItem       int     `json:"isExtraItem"`
	CategoryID        string  `json:"categoryId"`
	OriginProvinceID  string  `json:"originProvinceId"`
	DestProvinceID    string  `json:"destProvinceId"`
	DestBranchID      string  `json:"destBranchId"`
	OriginBranchID    string  `json:"originBranchId"`
	CustomerID        string  `json:"customerId"`
	Delivery          int     `json:"delivery"`
	ChargeOnShop      int     `json:"charge_on_shop"`
	IsCOD             string  `json:"isCod"`
	PackagePrice      float64 `json:"packagePrice"`
	DestDeliveryPrice int     `json:"dest_delivery_price"`
}

func (c Client) CreateItem(ctx context.Context, token string, input ItemInput) (string, error) {
	if token == "" || input.CustomerID == "" {
		return "", Unauthorized
	}
	var out struct {
		CreateItemV2 struct {
			ID json.RawMessage `json:"_id"`
		}
	}
	if err := c.call(ctx, "CreateItemV2", createItemQuery, token, struct {
		Data ItemInput `json:"data"`
	}{input}, &out); err != nil {
		return "", err
	}
	var val any
	dec := json.NewDecoder(strings.NewReader(string(out.CreateItemV2.ID)))
	dec.UseNumber()
	if dec.Decode(&val) != nil {
		return "", Unavailable
	}
	id := scalar(val)
	if id == "" || len(id) > 120 {
		return "", Unavailable
	}
	return id, nil
}
