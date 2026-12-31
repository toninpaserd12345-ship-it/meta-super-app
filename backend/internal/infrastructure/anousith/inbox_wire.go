package anousith

import (
	"encoding/json"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// Optional carrier amounts can arrive as a JSON number or numeric string.
// Preserve exact LAK integer evidence; never turn malformed data into zero.
func inboxNumber(raw json.RawMessage) (json.Number, bool, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", false, true
	}
	var n json.Number
	if len(raw) > 64 || json.Unmarshal(raw, &n) != nil || n.String() == "" {
		return "", true, false
	}
	return n, true, true
}
func inboxInt(raw json.RawMessage) (*int64, bool) {
	n, p, ok := inboxNumber(raw)
	if !p {
		return nil, true
	}
	if !ok {
		return nil, false
	}
	s := n.String()
	if len(s) > 40 {
		return nil, false
	}
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		e, err := strconv.Atoi(s[i+1:])
		if err != nil || e > 20 || e < -20 {
			return nil, false
		}
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || !r.IsInt() || !r.Num().IsInt64() {
		return nil, false
	}
	v := r.Num().Int64()
	if v < 0 || v > 9007199254740991 {
		return nil, false
	}
	return &v, true
}
func inboxDecimal(raw json.RawMessage) (*float64, bool) {
	n, p, ok := inboxNumber(raw)
	if !p {
		return nil, true
	}
	if !ok {
		return nil, false
	}
	v, e := n.Float64()
	if e != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 9007199254740991 {
		return nil, false
	}
	return &v, true
}
func inboxFlag(raw json.RawMessage) *int {
	n, ok := inboxInt(raw)
	if !ok || n == nil || *n > 1 {
		return nil
	}
	v := int(*n)
	return &v
}
func inboxText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" || len(raw) > 512 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	n, p, ok := inboxNumber(raw)
	if p && ok {
		return n.String()
	}
	return ""
}
func (p *MerchantParcel) UnmarshalJSON(raw []byte) error {
	type alias MerchantParcel
	var wire struct {
		*alias
		KIP      json.RawMessage `json:"itemValueKIP"`
		THB      json.RawMessage `json:"itemValueTHB"`
		USD      json.RawMessage `json:"itemValueUSD"`
		RealKIP  json.RawMessage `json:"realItemValueKIP"`
		Price    json.RawMessage `json:"packagePrice"`
		Charge   json.RawMessage `json:"charge_on_shop"`
		Summary  json.RawMessage `json:"isSummary"`
		Backward json.RawMessage `json:"isBackward"`
		Bill     json.RawMessage `json:"billNumber"`
		Bank     json.RawMessage `json:"status_pay_by_bank"`
	}
	wire.alias = (*alias)(p)
	if e := json.Unmarshal(raw, &wire); e != nil {
		return e
	}
	var kipOK, thbOK, usdOK bool
	p.ItemValueKIP, kipOK = inboxInt(wire.KIP)
	p.ItemValueTHB, thbOK = inboxDecimal(wire.THB)
	p.ItemValueUSD, usdOK = inboxDecimal(wire.USD)
	p.InvalidMonetaryFields = p.InvalidMonetaryFields || !kipOK || !thbOK || !usdOK
	p.RealItemValueKIP, _ = inboxInt(wire.RealKIP)
	p.PackagePrice, _ = inboxDecimal(wire.Price)
	p.ChargeOnShop = inboxFlag(wire.Charge)
	p.IsSummary = inboxFlag(wire.Summary)
	p.IsBackward = inboxFlag(wire.Backward)
	p.BillNumber = inboxText(wire.Bill)
	if p.BillNumber == "0" {
		p.BillNumber = ""
	}
	if v := inboxText(wire.Bank); v != "" {
		p.BankStatus = &v
	} else {
		p.BankStatus = nil
	}
	return nil
}
