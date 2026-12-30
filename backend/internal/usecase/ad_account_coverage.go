package usecase

import (
	"context"
	"github.com/meta-super-app/backend/internal/domain"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

func (u *Orders) RecordObservedAdAccounts(ctx context.Context, a string, accounts []domain.MetaAdAccount) error {
	rows := []db.AdAccountObservation{}
	seen := map[string]bool{}
	now := time.Now()
	for _, x := range accounts {
		id := strings.TrimPrefix(strings.TrimSpace(x.ID), "act_")
		if id == "" || len(id) > 40 {
			continue
		}
		valid := true
		for _, r := range id {
			if r < '0' || r > '9' {
				valid = false
				break
			}
		}
		if !valid || seen[id] {
			continue
		}
		seen[id] = true
		rows = append(rows, db.AdAccountObservation{AccountID: a, AdAccount: "act_" + id, LastObservedAt: now})
	}
	if len(rows) == 0 {
		return nil
	}
	return u.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).CreateInBatches(rows, 100).Error
}
func observedAdAccounts(tx *gorm.DB, a string) ([]db.AdAccountObservation, error) {
	var rows []db.AdAccountObservation
	err := tx.Where("account_id=?", a).Find(&rows).Error
	return rows, err
}
