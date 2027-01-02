package usecase

import (
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	"testing"
	"time"
)

func TestNonCODFeeSeparateFromCODAndUnknown(t *testing.T) {
	day := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	date := "2027-01-02"
	zero, one := 0, 1
	fee := 9000.0
	parcel := func(track string, payer *int) CarrierRegisterRow {
		return CarrierRegisterRow{InboxParcel: InboxParcel{MerchantParcel: carrier.MerchantParcel{TrackingID: track, ItemStatus: "COMPLETED", IsCOD: "0", ChargeOnShop: payer, OriginReceiveDate: &date, PackagePrice: &fee}}}
	}
	a, b, c, d, e, f := parcel("a", &one), parcel("b", &zero), parcel("c", nil), parcel("d", &zero), parcel("e", &zero), parcel("f", &zero)
	d.IsCOD = "1"
	e.PackagePrice = nil
	f.ItemStatus = "REQUESTED"
	r := summarizeNonCODFees(CarrierRegisterResult{Rows: []CarrierRegisterRow{a, b, c, d, e, f}}, day, day)
	if r.CODCount != 1 || r.CODKnownFeeCount != 1 || r.CODPackageFeeKIP != 9000 || r.Count != 4 || r.KnownFeeCount != 3 || r.UnknownFeeCount != 1 || r.PackageFeeKIP != 27000 || r.OriginFeeKIP != 9000 || r.DestinationFeeKIP != 9000 || r.UnknownPayerFeeKIP != 9000 {
		t.Fatalf("unexpected report: %+v", r)
	}
}
