package usecase

import (
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	"time"
)

func codOptionalEqual[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
func validCODPayer(v *int) bool { return v != nil && (*v == 0 || *v == 1) }

func markCODSnapshotPayer(detail *carrier.CODBundleItemPage, observed time.Time) {
	for i := range detail.Rows {
		r := &detail.Rows[i]
		if validCODPayer(r.ChargeOnShop) && !observed.IsZero() {
			r.FeePayerSource = "carrier_snapshot"
			r.FeePayerObservedAt = &observed
		}
	}
}

// The official COD line projection omits payer. Reuse only the exact
// merchant-scoped snapshot already validated for the same statement and
// parcel. Never overwrite a live value or attach stale/conflicting amounts.
func mergeCODSnapshotPayer(detail *carrier.CODBundleItemPage, cached carrier.CODBundleItemPage, observed time.Time) {
	if observed.IsZero() {
		return
	}
	byID := map[string]carrier.CODBundleItem{}
	for _, r := range cached.Rows {
		byID[r.ID] = r
	}
	for i := range detail.Rows {
		live := &detail.Rows[i]
		if live.ChargeOnShop != nil {
			continue
		}
		old, ok := byID[live.ID]
		if !ok || old.Tracking != live.Tracking || !validCODPayer(old.ChargeOnShop) || live.PackagePrice == nil || live.ValueKIP == nil || live.RealKIP == nil ||
			!codOptionalEqual(old.PackagePrice, live.PackagePrice) || !codOptionalEqual(old.ValueKIP, live.ValueKIP) || !codOptionalEqual(old.RealKIP, live.RealKIP) ||
			!codOptionalEqual(old.ValueTHB, live.ValueTHB) || !codOptionalEqual(old.ValueUSD, live.ValueUSD) {
			continue
		}
		live.ChargeOnShop = old.ChargeOnShop
		live.FeePayerSource = "carrier_snapshot"
		live.FeePayerObservedAt = &observed
	}
}
