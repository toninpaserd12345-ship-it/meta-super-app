package usecase

import (
	"math"
	"time"
)

// DestinationFeeEvidence refers to accepted, completed COD parcel snapshots.
// It describes carrier-reported COD reductions, never bank receipts or a new expense.
// A matching reduction alone cannot distinguish freight from other deductions.
type DestinationFeeEvidence struct {
	CompletedCODCount      int        `json:"completedCodCount"`
	KnownDestinationCount  int        `json:"knownDestinationCount"`
	NoCODReductionCount    int        `json:"noCodReductionCount"`
	NoCODReductionKIP      int64      `json:"noCodReductionKip"`
	MatchingReductionCount int        `json:"matchingReductionCount"`
	MatchingReductionKIP   int64      `json:"matchingReductionKip"`
	OtherReductionCount    int        `json:"otherReductionCount"`
	OtherReductionFeeKIP   int64      `json:"otherReductionFeeKip"`
	UnknownCount           int        `json:"unknownCount"`
	Partial                bool       `json:"partial"`
	FetchedAt              *time.Time `json:"fetchedAt,omitempty"`
}

func summarizeDestinationFees(register CarrierRegisterResult, from, through time.Time) DestinationFeeEvidence {
	out := DestinationFeeEvidence{Partial: register.Partial, FetchedAt: register.FetchedAt}
	zone := time.FixedZone("ICT", 7*3600)
	start, _ := time.ParseInLocation(time.DateOnly, from.Format(time.DateOnly), zone)
	end, _ := time.ParseInLocation(time.DateOnly, through.Format(time.DateOnly), zone)
	end = end.AddDate(0, 0, 1)
	seen := map[string]bool{}
	for _, row := range register.Rows {
		p := row.MerchantParcel
		if p.ItemStatus != "COMPLETED" || p.IsCOD.String() != "1" {
			continue
		}
		if p.IsBackward == nil {
			out.Partial = true
			continue
		}
		if *p.IsBackward != 0 {
			continue
		}
		date, ok := parseCarrierDate(p.OriginReceiveDate)
		if !ok {
			out.Partial = true
			continue
		}
		if date.Before(start) || !date.Before(end) {
			continue
		}
		if p.RequestedOnly || p.StatusOnly || p.TrackingID == "" || seen[p.TrackingID] {
			out.Partial = true
			continue
		}
		seen[p.TrackingID] = true
		out.CompletedCODCount++
		if p.ChargeOnShop != nil && *p.ChargeOnShop == 1 {
			continue
		}
		if p.InvalidMonetaryFields || p.ChargeOnShop == nil || *p.ChargeOnShop != 0 || p.PackagePrice == nil || p.BillNumber == "" || p.ItemValueKIP == nil || p.RealItemValueKIP == nil || *p.ItemValueKIP <= 0 || *p.RealItemValueKIP <= 0 || *p.RealItemValueKIP > *p.ItemValueKIP {
			out.UnknownCount++
			continue
		}
		fee := *p.PackagePrice
		if math.IsNaN(fee) || math.IsInf(fee, 0) || fee < 0 || fee > 1e12 || math.Trunc(fee) != fee {
			out.UnknownCount++
			continue
		}
		// Do not infer LAK deductions for non-LAK or mixed currency COD.
		if (p.ItemValueTHB != nil && *p.ItemValueTHB != 0) || (p.ItemValueUSD != nil && *p.ItemValueUSD != 0) {
			out.UnknownCount++
			continue
		}
		out.KnownDestinationCount++
		gross, net := *p.ItemValueKIP, *p.RealItemValueKIP
		price := int64(fee)
		switch {
		case gross == net:
			out.NoCODReductionCount++
			out.NoCODReductionKIP += price
		case gross-net == price:
			out.MatchingReductionCount++
			out.MatchingReductionKIP += price
		default:
			out.OtherReductionCount++
			out.OtherReductionFeeKIP += price
		}
	}
	return out
}
