package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const directoryTTL = 24 * time.Hour

func cachedDirectory(g *gorm.DB, a, revision string) (carrier.Directory, error) {
	var cache db.AnousithDirectory
	var d carrier.Directory
	err := g.Where("account_id=? AND revision=? AND expires>?", a, revision, time.Now()).Take(&cache).Error
	if err != nil {
		return d, err
	}
	err = json.Unmarshal(cache.Data, &d)
	if d.FetchedAt.IsZero() {
		d.FetchedAt = cache.Expires.Add(-6 * time.Hour) // historical rows without fetchedAt used the old six-hour TTL
	}
	return d, err
}
func (u *Anousith) Directory(ctx context.Context, a string, refresh bool) (carrier.Directory, error) {
	g := u.db.WithContext(ctx)
	c, token, e := u.session(g, a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		e = carrier.Unauthorized
	}
	if e != nil {
		return carrier.Directory{}, e
	}
	if !refresh {
		d, err := cachedDirectory(g, a, c.Revision)
		if err == nil {
			return d, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return carrier.Directory{}, err
		}
	}
	value, e, _ := u.requests.Do("directory:"+a+":"+c.Revision, func() (any, error) {
		if e := checkCooldown(g, a); e != nil {
			return nil, e
		}
		d, err := u.api.Directory(ctx, token)
		if err != nil {
			if errors.Is(err, carrier.Unauthorized) {
				g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, c.Revision).Update("ciphertext", nil)
			}
			if e := saveCooldown(g, a, err); e != nil {
				return nil, e
			}
			return nil, err
		}
		raw, err := json.Marshal(d)
		if err != nil {
			return nil, err
		}
		err = u.changeSession(ctx, a, func(tx *gorm.DB) error {
			active, _, e := u.session(tx, a)
			if e != nil || active.Revision != c.Revision {
				return carrier.Unauthorized
			}
			return tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&db.AnousithDirectory{AccountID: a, Revision: c.Revision, Data: raw, Expires: time.Now().Add(directoryTTL)}).Error
		})
		return d, err
	})
	if e != nil {
		return carrier.Directory{}, e
	}
	return value.(carrier.Directory), nil
}

// Resolve only a previously fetched, public branch. No network in stock transactions.
func branchFields(tx *gorm.DB, a, courier, id, category string) (map[string]any, error) {
	fields := map[string]any{"carrier_category_id": "", "carrier_category_title": "", "carrier_reference_price": nil, "branch_id": "", "branch_name": "", "branch_province_id": "", "branch_address": ""}
	if id == "" && category == "" {
		return fields, nil
	}
	if strings.TrimSpace(courier) != "Anousith Express" || len(id) > 100 || len(category) > 100 {
		return nil, carrier.Missing
	}
	var conn db.AnousithConnection
	if tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND ciphertext IS NOT NULL", a).First(&conn).Error != nil {
		return nil, carrier.Missing
	}
	d, e := cachedDirectory(tx, a, conn.Revision)
	if e != nil {
		return nil, carrier.Missing
	}
	if category != "" {
		found := false
		for _, item := range d.Categories {
			if item.ID == category {
				fields["carrier_category_id"] = item.ID
				fields["carrier_category_title"] = item.Title
				fields["carrier_reference_price"] = item.PackagePrice
				found = true
				break
			}
		}
		if !found {
			return nil, carrier.Missing
		}
	}
	if id == "" {
		return fields, nil
	}
	for _, b := range d.Branches {
		if b.ID != id || !carrier.IsDomesticProvince(b.ProvinceID, b.Province) {
			continue
		}
		parts := []string{}
		for _, s := range []string{b.Code, b.Province, b.District, b.Address} {
			if s != "" {
				parts = append(parts, s)
			}
		}
		fields["branch_id"] = b.ID
		fields["branch_name"] = b.Name
		fields["branch_province_id"] = b.ProvinceID
		fields["branch_address"] = strings.Join(parts, " · ")
		return fields, nil
	}
	return nil, carrier.Missing
}

func (u *Anousith) Verified(ctx context.Context, a string) (bool, error) {
	g := u.db.WithContext(ctx)
	c, token, e := u.session(g, a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		e = carrier.Unauthorized
	}
	if e != nil {
		return false, e
	}
	v, e, _ := u.requests.Do("verify:"+a+":"+c.Revision, func() (any, error) {
		if err := checkCooldown(g, a); err != nil {
			return nil, err
		}
		ok, err := u.api.Verified(ctx, token, c.Merchant)
		if errors.Is(err, carrier.Unauthorized) {
			g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, c.Revision).Update("ciphertext", nil)
		}
		if e := saveCooldown(g, a, err); e != nil {
			return nil, e
		}
		return ok, err
	})
	if e != nil {
		return false, e
	}
	return v.(bool), nil
}

func (u *Anousith) Requested(ctx context.Context, a string, date time.Time) ([]carrier.Parcel, error) {
	g := u.db.WithContext(ctx)
	c, token, e := u.session(g, a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		e = carrier.Unauthorized
	}
	if e != nil {
		return nil, e
	}
	result, e, _ := u.requests.Do("requested:"+a+":"+c.Revision+":"+date.Format(time.DateOnly), func() (any, error) {
		if err := checkCooldown(g, a); err != nil {
			return nil, err
		}
		rows, err := u.api.Requested(ctx, token, c.Merchant, date)
		if errors.Is(err, carrier.Unauthorized) {
			g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, c.Revision).Update("ciphertext", nil)
		}
		if e := saveCooldown(g, a, err); e != nil {
			return nil, e
		}
		return rows, err
	})
	if e != nil {
		return nil, e
	}
	return result.([]carrier.Parcel), nil
}

// ProcessDirectoryRefresh claims at most one due connected workspace per tick.
// The durable attempt timestamp prevents request storms across restarts, and
// the provider cooldown is honored. A failed refresh leaves the prior snapshot
// untouched. No login or parcel creation is attempted by this worker.
func (u *Anousith) ProcessDirectoryRefresh(ctx context.Context) error {
	now := time.Now()
	var account db.AnousithConnection
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&db.AnousithConnection{}).Select("anousith_connections.*").
			Joins("LEFT JOIN anousith_directories d ON d.account_id=anousith_connections.account_id AND d.revision=anousith_connections.revision").
			Where("octet_length(anousith_connections.ciphertext)>0").
			Where("(d.account_id IS NULL OR d.expires<=?)", now.Add(20*time.Minute)).
			Where("(directory_refresh_attempt_at IS NULL OR directory_refresh_attempt_at<=?)", now.Add(-time.Hour)).
			Where("NOT EXISTS (SELECT 1 FROM anousith_cooldowns cd WHERE cd.account_id=anousith_connections.account_id AND cd.retry_at>?)", now).
			Order("directory_refresh_attempt_at ASC NULLS FIRST, anousith_connections.account_id").
			Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "anousith_connections"}, Options: "SKIP LOCKED"}).Limit(1)
		if e := q.Find(&account).Error; e != nil {
			return e
		}
		if account.AccountID == "" {
			return nil
		}
		return tx.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", account.AccountID, account.Revision).UpdateColumn("directory_refresh_attempt_at", now).Error
	})
	if err != nil || account.AccountID == "" {
		return err
	}
	// A foreground open may have already refreshed while we claimed this task.
	var count int64
	if err = u.db.WithContext(ctx).Model(&db.AnousithDirectory{}).Where("account_id=? AND revision=? AND expires>?", account.AccountID, account.Revision, now.Add(20*time.Minute)).Count(&count).Error; err != nil || count > 0 {
		return err
	}
	_, err = u.Directory(ctx, account.AccountID, true)
	return err
}
