package usecase

import (
	"context"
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
	Batches    carrier.CODBundlePage      `json:"batches"`
	Batch      *carrier.CODBundle         `json:"batch,omitempty"`
	Items      *carrier.CODBundleItemPage `json:"items,omitempty"`
	References map[string]CODReference    `json:"references,omitempty"`
	CheckedAt  time.Time                  `json:"checkedAt"`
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
		if batchID != "" {
			if batches.Total != 1 || len(batches.Rows) != 1 || batches.Rows[0].ID != batchID {
				return out, carrier.Missing
			}
			if e = checkCooldown(g, a); e != nil {
				return out, e
			}
			detail, e := u.api.CODBundleItems(ctx, token, c.Merchant, batchID, offset)
			if e = finish(e); e != nil {
				return out, e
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
