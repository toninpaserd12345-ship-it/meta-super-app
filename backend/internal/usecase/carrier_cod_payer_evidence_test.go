package usecase

import (
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	"testing"
	"time"
)

func TestCODPayerEvidenceRequiresExactSnapshot(t *testing.T) {
	fee, changed := 9000.0, 12000.0
	gross, net := int64(290000), int64(290000)
	zero, one := 0, 1
	old := carrier.CODBundleItem{ID: "1", Tracking: "8263541297789", PackagePrice: &fee, ValueKIP: &gross, RealKIP: &net, ChargeOnShop: &zero}
	live := old
	live.ChargeOnShop = nil
	conflict := live
	conflict.PackagePrice = &changed
	different := live
	different.Tracking = "other"
	explicit := live
	explicit.ChargeOnShop = &one
	now := time.Now()
	d := carrier.CODBundleItemPage{Rows: []carrier.CODBundleItem{live, conflict, different, explicit}}
	mergeCODSnapshotPayer(&d, carrier.CODBundleItemPage{Rows: []carrier.CODBundleItem{old}}, now)
	if d.Rows[0].ChargeOnShop == nil || *d.Rows[0].ChargeOnShop != 0 || d.Rows[0].FeePayerSource != "carrier_snapshot" || !d.Rows[0].FeePayerObservedAt.Equal(now) || d.Rows[1].ChargeOnShop != nil || d.Rows[2].ChargeOnShop != nil || *d.Rows[3].ChargeOnShop != 1 {
		t.Fatalf("invalid payer merge: %+v", d.Rows)
	}
}
