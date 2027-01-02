package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"time"
)

// Provider-reported statements are read-only evidence. Never set order payment
// or create a MoneyEvent from this response.
type CODReference struct {
	OrderID     string `json:"orderId"`
	OrderNumber string `json:"orderNumber"`
	Kind        string `json:"kind"`
}
type CarrierCODEvidence struct {
	Batches          carrier.CODBundlePage      `json:"batches"`
	Batch            *carrier.CODBundle         `json:"batch,omitempty"`
	Items            *carrier.CODBundleItemPage `json:"items,omitempty"`
	References       map[string]CODReference    `json:"references,omitempty"`
	DetailSource     string                     `json:"detailSource,omitempty"`
	DetailObservedAt *time.Time                 `json:"detailObservedAt,omitempty"`
	CheckedAt        time.Time                  `json:"checkedAt"`
	TransferMinutes  *CODTransferMinutes        `json:"transferMinutes,omitempty"`
}

func (u *Anousith) CODEvidence(ctx context.Context, a, mode, batchID string, from, through time.Time, offset int) (CarrierCODEvidence, error) {
	g := u.db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	c, token, err := u.session(g, a)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = carrier.Unauthorized
	}
	if err != nil {
		return CarrierCODEvidence{}, err
	}
	if through.Before(from) || through.After(from.AddDate(0, 0, 30)) || offset < 0 || offset > 100000 || offset%carrier.CODPageSize != 0 {
		return CarrierCODEvidence{}, carrier.Unavailable
	}
	key := fmt.Sprintf("cod-evidence:%s:%s:%s:%s:%s:%s:%d", a, c.Revision, mode, batchID, from.Format(time.DateOnly), through.Format(time.DateOnly), offset)
	v, err, _ := u.requests.Do(key, func() (any, error) {
		out := CarrierCODEvidence{}
		if e := checkCooldown(g, a); e != nil {
			return out, e
		}
		finish := func(e error) error {
			if errors.Is(e, carrier.Unauthorized) {
				g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, c.Revision).Update("ciphertext", nil)
			}
			if se := saveCooldown(g, a, e); se != nil {
				return se
			}
			return e
		}
		listOffset := offset
		if batchID != "" {
			listOffset = 0
		}
		batches, e := u.api.CODBundles(ctx, token, c.Merchant, mode, batchID, from, through, listOffset)
		if e = finish(e); e != nil {
			return out, e
		}
		out.Batches = batches
		if batchID == "" {
			v := summarizeCODTransferMinutes(batches.Rows, batches.Total)
			out.TransferMinutes = &v
		}
		if batchID != "" {
			if batches.Total != 1 || len(batches.Rows) != 1 || batches.Rows[0].ID != batchID {
				return out, carrier.Missing
			}
			if e = checkCooldown(g, a); e != nil {
				return out, e
			}
			var detail carrier.CODBundleItemPage
			var cached carrier.CODBundleItemPage
			var observed time.Time
			var cacheErr error
			if offset == 0 && batches.Rows[0].ItemCount != nil && *batches.Rows[0].ItemCount > 0 && *batches.Rows[0].ItemCount <= carrier.CODPageSize {
				cached, observed, cacheErr = codSnapshotItems(g, a, c.Merchant, c.Revision, batches.Rows[0], 0)
			} else {
				cacheErr = carrier.Missing
			}
			if cacheErr == nil {
				known := make(map[string]string, len(cached.Rows))
				for _, row := range cached.Rows {
					known[row.Tracking] = row.ID
				}
				detail, e = u.api.CODBundleItemsOfficial(ctx, token, c.Merchant, batchID, known)
			} else {
				detail, e = u.api.CODBundleItems(ctx, token, c.Merchant, batchID, offset)
			}
			if upstream := finish(e); upstream != nil {
				var detailFailure *carrier.InboxFailure
				if !errors.Is(upstream, carrier.QueryGraphQL) && !(errors.As(upstream, &detailFailure) && detailFailure.Stage == "cod_items_null") {
					return out, upstream
				}
				// When the carrier's detail resolver rejects the read, use only an exact
				// complete match from the merchant's already imported carrier evidence.
				if cacheErr != nil {
					cached, observed, cacheErr = codSnapshotItems(g, a, c.Merchant, c.Revision, batches.Rows[0], offset)
				}
				if cacheErr != nil {
					return out, upstream
				}
				detail = cached
				out.DetailSource = "carrier_snapshot"
				out.DetailObservedAt = &observed
				markCODSnapshotPayer(&detail, observed)
			} else {
				out.DetailSource = "live"
				if cacheErr == nil {
					mergeCODSnapshotPayer(&detail, cached, observed)
				}
			}
			out.Batch = &batches.Rows[0]
			out.Items = &detail
			out.References, e = codReferences(g, a, c.Merchant, detail.Rows)
			if e != nil {
				return out, e
			}
		}
		var current db.AnousithConnection
		if e = g.Where("account_id=? AND revision=? AND merchant=? AND ciphertext IS NOT NULL", a, c.Revision, c.Merchant).Take(&current).Error; e != nil {
			return CarrierCODEvidence{}, carrier.Unauthorized
		}
		out.CheckedAt = time.Now()
		return out, nil
	})
	if err != nil {
		return CarrierCODEvidence{}, err
	}
	return v.(CarrierCODEvidence), nil
}

// Exact merchant+tracking registry only, not name, phone or amounts.
func codReferences(g *gorm.DB, a, merchant string, rows []carrier.CODBundleItem) (map[string]CODReference, error) {
	out := map[string]CODReference{}
	ids := []string{}
	for _, r := range rows {
		ids = append(ids, r.Tracking)
	}
	if len(ids) == 0 {
		return out, nil
	}
	type match struct{ Tracking, OrderID, OrderNumber, Origin string }
	for _, source := range []struct{ table, kind string }{{"anousith_shipments", "linked"}, {"carrier_redispatches", "redispatch"}} {
		var matches []match
		e := g.Table(source.table+" AS s").Select("s.tracking,s.order_id,o.order_number,o.origin").Joins("JOIN order_models o ON o.id=s.order_id AND o.account_id=s.account_id").Where("s.account_id=? AND s.merchant=? AND s.tracking IN ?", a, merchant, ids).Scan(&matches).Error
		if e != nil {
			return nil, e
		}
		for _, r := range matches {
			if _, exists := out[r.Tracking]; exists {
				out[r.Tracking] = CODReference{Kind: "unresolved"}
				continue
			}
			kind := source.kind
			if r.Origin == "carrier_import" {
				kind = "external_reference"
			}
			out[r.Tracking] = CODReference{OrderID: r.OrderID, OrderNumber: r.OrderNumber, Kind: kind}
		}
	}
	return out, nil
}

// Read-only fallback for a carrier-owned batch already authorized through the
// live list. Never synthesize a parcel, post money, or return partial matches.
func codSnapshotItems(g *gorm.DB, account, merchant, revision string, batch carrier.CODBundle, offset int) (carrier.CODBundleItemPage, time.Time, error) {
	out := carrier.CODBundleItemPage{Rows: []carrier.CODBundleItem{}}
	if batch.ItemCount == nil || *batch.ItemCount <= 0 || *batch.ItemCount > 100000 || offset < 0 || offset%carrier.CODPageSize != 0 {
		return out, time.Time{}, carrier.Missing
	}
	var snapshots []db.CarrierParcelSnapshot
	q := g.Where("account_id=? AND provider=? AND merchant=? AND revision=?", account, "Anousith Express", merchant, revision).Where("convert_from(data,'UTF8')::jsonb->>'billNumber' = ?", batch.ID)
	if err := q.Order("parcel_id asc").Limit(int(*batch.ItemCount) + 1).Find(&snapshots).Error; err != nil {
		return out, time.Time{}, err
	}
	if len(snapshots) != int(*batch.ItemCount) {
		return out, time.Time{}, carrier.Missing
	}
	seen := map[string]bool{}
	var oldest time.Time
	text := func(value *string) string {
		if value == nil {
			return ""
		}
		return *value
	}
	for i, snap := range snapshots {
		var r carrier.MerchantParcel
		if json.Unmarshal(snap.Data, &r) != nil || r.Customer.ID.String() != merchant || r.ID.String() != snap.ParcelID || r.TrackingID == "" || r.TrackingID != snap.Tracking || seen[snap.Tracking] || r.BillNumber != batch.ID || r.RequestedOnly || r.StatusOnly || r.InvalidMonetaryFields || snap.LastSeenAt.IsZero() {
			return carrier.CODBundleItemPage{}, time.Time{}, carrier.QueryDecode
		}
		seen[snap.Tracking] = true
		if oldest.IsZero() || snap.LastSeenAt.Before(oldest) {
			oldest = snap.LastSeenAt
		}
		if i < offset || i >= offset+carrier.CODPageSize {
			continue
		}
		out.Rows = append(out.Rows, carrier.CODBundleItem{ID: snap.ParcelID, Tracking: snap.Tracking, ItemName: r.ItemName, ValueKIP: r.ItemValueKIP, RealKIP: r.RealItemValueKIP, ValueTHB: r.ItemValueTHB, ValueUSD: r.ItemValueUSD, PackagePrice: r.PackagePrice, ChargeOnShop: r.ChargeOnShop, OriginReceiveDate: text(r.OriginReceiveDate), SendCompleteDate: text(r.SendCompleteDate)})
	}
	out.Total = len(snapshots)
	return out, oldest, nil
}
