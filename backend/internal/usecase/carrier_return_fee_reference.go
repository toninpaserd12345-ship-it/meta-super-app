package usecase

import (
	"math"
	"time"
)

// Package fee from returned/returning carrier bills is original bill evidence.
// It is not a verified return surcharge, paid expense or additional revenue.
type CarrierReturnFeeReference struct {
	Count               int        `json:"count"`
	KnownFeeCount       int        `json:"knownFeeCount"`
	UnknownFeeCount     int        `json:"unknownFeeCount"`
	PackageFeeKIP       int64      `json:"packageFeeKip"`
	ShopPayerFeeKIP     int64      `json:"shopPayerFeeKip"`
	ReceiverPayerFeeKIP int64      `json:"receiverPayerFeeKip"`
	UnknownPayerFeeKIP  int64      `json:"unknownPayerFeeKip"`
	Partial             bool       `json:"partial"`
	FetchedAt           *time.Time `json:"fetchedAt,omitempty"`
}

func summarizeCarrierReturnFees(register CarrierRegisterResult, from, through time.Time) CarrierReturnFeeReference {
	out := CarrierReturnFeeReference{Partial: register.Partial, FetchedAt: register.FetchedAt}
	zone := time.FixedZone("ICT", 7*3600)
	start, _ := time.ParseInLocation(time.DateOnly, from.Format(time.DateOnly), zone)
	end, _ := time.ParseInLocation(time.DateOnly, through.Format(time.DateOnly), zone)
	end = end.AddDate(0, 0, 1)
	seen := map[string]bool{}
	for _, row := range register.Rows {
		p := row.MerchantParcel
		switch p.ItemStatus {
		case "DEST_BRANCH_RECEIVED_BACKWARD", "TRANSIT_TO_ORIGIN_BRANCH", "ORIGIN_BRANCH_RECEIVED_BACKWARD", "RETURN_COMPLETED":
		case "COMPLETED":
			if p.IsBackward == nil || *p.IsBackward != 1 {
				continue
			}
		default:
			continue
		}
		if p.StatusOnly || p.RequestedOnly || p.TrackingID == "" {
			out.Partial = true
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
		if seen[p.TrackingID] {
			out.Partial = true
			continue
		}
		seen[p.TrackingID] = true
		out.Count++
		if p.InvalidMonetaryFields || p.PackagePrice == nil || math.IsNaN(*p.PackagePrice) || *p.PackagePrice < 0 || *p.PackagePrice > 1e12 || math.Trunc(*p.PackagePrice) != *p.PackagePrice {
			out.UnknownFeeCount++
			continue
		}
		fee := int64(*p.PackagePrice)
		out.KnownFeeCount++
		out.PackageFeeKIP += fee
		switch {
		case p.ChargeOnShop != nil && *p.ChargeOnShop == 1:
			out.ShopPayerFeeKIP += fee
		case p.ChargeOnShop != nil && *p.ChargeOnShop == 0:
			out.ReceiverPayerFeeKIP += fee
		default:
			out.UnknownPayerFeeKIP += fee
		}
	}
	return out
}
