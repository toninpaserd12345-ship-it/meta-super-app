package usecase

import (
	"testing"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
)

func TestCarrierReturnFeeReference(t *testing.T) {
	from, _ := time.Parse(time.DateOnly, "2027-01-01")
	through, _ := time.Parse(time.DateOnly, "2027-01-02")
	date := "2027-01-02"
	outside := "2027-01-03"
	shop, receiver, backward := 1, 0, 1
	fee, other, invalid := 9000.0, 8000.0, -1.0
	row := func(id, status string, d *string, f *float64, payer *int) CarrierRegisterRow {
		return CarrierRegisterRow{InboxParcel: InboxParcel{MerchantParcel: carrier.MerchantParcel{TrackingID: id, ItemStatus: status, OriginReceiveDate: d, PackagePrice: f, ChargeOnShop: payer}}}
	}
	completed := row("2", "COMPLETED", &date, &other, &receiver)
	completed.IsBackward = &backward
	out := summarizeCarrierReturnFees(CarrierRegisterResult{Rows: []CarrierRegisterRow{
		row("1", "TRANSIT_TO_ORIGIN_BRANCH", &date, &fee, &shop),
		completed,
		row("3", "ORIGIN_BRANCH_RECEIVED_BACKWARD", &date, nil, nil),
		row("4", "RETURN_COMPLETED", &date, &invalid, nil),
		row("5", "ORIGIN_BRANCH_RECEIVED_BACKWARD", &outside, &fee, &shop),
		row("6", "COMPLETED", &date, &fee, &shop),
		row("7", "DEST_BRANCH_RECEIVED_BACKWARD", &date, &fee, nil),
		row("1", "RETURN_COMPLETED", &date, &fee, &shop),
	}}, from, through)
	if out.Count != 5 || out.KnownFeeCount != 3 || out.UnknownFeeCount != 2 || out.PackageFeeKIP != 26000 || out.ShopPayerFeeKIP != 9000 || out.ReceiverPayerFeeKIP != 8000 || out.UnknownPayerFeeKIP != 9000 || !out.Partial {
		t.Fatalf("unexpected return evidence: %+v", out)
	}
}
