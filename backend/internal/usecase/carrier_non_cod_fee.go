package usecase

import (
	"math"
	"time"
)

// NonCODFeeReference breaks down original charges by COD/non-COD from the
// scoped accepted parcel register. Both are subsets of carrier freight, not
// additional expenses. Compare the same period with the provider total.
type NonCODFeeReference struct {
	CODCount           int        `json:"codCount"`
	CODKnownFeeCount   int        `json:"codKnownFeeCount"`
	CODPackageFeeKIP   int64      `json:"codPackageFeeKip"`
	Count              int        `json:"count"`
	KnownFeeCount      int        `json:"knownFeeCount"`
	UnknownFeeCount    int        `json:"unknownFeeCount"`
	PackageFeeKIP      int64      `json:"packageFeeKip"`
	OriginFeeKIP       int64      `json:"originFeeKip"`
	DestinationFeeKIP  int64      `json:"destinationFeeKip"`
	UnknownPayerFeeKIP int64      `json:"unknownPayerFeeKip"`
	Partial            bool       `json:"partial"`
	FetchedAt          *time.Time `json:"fetchedAt,omitempty"`
}

func summarizeNonCODFees(register CarrierRegisterResult, from, through time.Time) NonCODFeeReference {
	out := NonCODFeeReference{Partial: register.Partial, FetchedAt: register.FetchedAt}
	zone := time.FixedZone("ICT", 7*3600)
	start, _ := time.ParseInLocation(time.DateOnly, from.Format(time.DateOnly), zone)
	end, _ := time.ParseInLocation(time.DateOnly, through.Format(time.DateOnly), zone)
	end = end.AddDate(0, 0, 1)
	seen := map[string]bool{}
	for _, row := range register.Rows {
		p := row.MerchantParcel
		if p.RequestedOnly || p.StatusOnly || p.ItemStatus == "REQUESTED" {
			continue
		}
		switch p.ItemStatus {
		case "ORIGIN_BRANCH_RECEIVED_FORWARD", "TRANSIT_TO_DEST_BRANCH", "DEST_BRANCH_RECEIVED_FORWARD", "COMPLETED", "TRANSIT_TO_ORIGIN_BRANCH", "ORIGIN_BRANCH_RECEIVED_BACKWARD", "DEST_BRANCH_RECEIVED_BACKWARD", "RETURN_COMPLETED":
		default:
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
		cod := p.IsCOD.String() == "1"
		if !cod && p.IsCOD.String() != "0" {
			out.Partial = true
			continue
		}
		if p.TrackingID == "" || seen[p.TrackingID] {
			out.Partial = true
			continue
		}
		seen[p.TrackingID] = true
		if cod {
			out.CODCount++
		} else {
			out.Count++
		}
		if p.InvalidMonetaryFields || p.PackagePrice == nil {
			if !cod {
				out.UnknownFeeCount++
			}
			continue
		}
		fee := *p.PackagePrice
		if math.IsNaN(fee) || math.IsInf(fee, 0) || fee < 0 || fee > 1e12 || math.Trunc(fee) != fee {
			if !cod {
				out.UnknownFeeCount++
			}
			continue
		}
		n := int64(fee)
		if cod {
			out.CODKnownFeeCount++
			out.CODPackageFeeKIP += n
			continue
		}
		out.KnownFeeCount++
		out.PackageFeeKIP += n
		switch {
		case p.ChargeOnShop != nil && *p.ChargeOnShop == 1:
			out.OriginFeeKIP += n
		case p.ChargeOnShop != nil && *p.ChargeOnShop == 0:
			out.DestinationFeeKIP += n
		default:
			out.UnknownPayerFeeKIP += n
		}
	}
	return out
}
