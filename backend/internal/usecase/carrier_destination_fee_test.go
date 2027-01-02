package usecase

import (
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	"testing"
	"time"
)

func TestDestinationFeeEvidenceNeverAssumesDeduction(t *testing.T) {
	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	date := "2026-12-20"
	zero, one := 0, 1
	price := float64(9000)
	gross, full, matched, other := int64(290000), int64(290000), int64(281000), int64(280000)
	row := func(track string, net *int64) CarrierRegisterRow {
		return CarrierRegisterRow{InboxParcel: InboxParcel{MerchantParcel: carrier.MerchantParcel{
			TrackingID: track, ItemStatus: "COMPLETED", IsCOD: "1", IsBackward: &zero, ChargeOnShop: &zero, OriginReceiveDate: &date, BillNumber: "statement", ItemValueKIP: &gross, RealItemValueKIP: net, PackagePrice: &price,
		}}}
	}
	a, b, c, d, e, f := row("1", &full), row("2", &matched), row("3", &other), row("4", nil), row("5", &full), row("6", &full)
	e.IsBackward = &one
	f.ChargeOnShop = &one
	g := row("7", &full)
	g.ItemStatus = "REQUESTED"
	result := summarizeDestinationFees(CarrierRegisterResult{Rows: []CarrierRegisterRow{a, b, c, d, e, f, g}}, day, day)
	if result.CompletedCODCount != 5 || result.KnownDestinationCount != 3 || result.NoCODReductionCount != 1 || result.NoCODReductionKIP != 9000 || result.MatchingReductionKIP != 9000 || result.MatchingReductionCount != 1 || result.OtherReductionCount != 1 || result.OtherReductionFeeKIP != 9000 || result.UnknownCount != 1 {
		t.Fatalf("misclassified provider fee evidence: %+v", result)
	}
}
