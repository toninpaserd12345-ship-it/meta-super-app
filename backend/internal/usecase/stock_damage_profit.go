package usecase

import (
	"encoding/json"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"math"
	"time"
)

type stockDamageSnapshot struct {
	amount   *int64
	currency string
	unknown  bool
}

// Snapshot monetary cost at the physical damage event. Manual count/received
// and return-inspection are separate and must not produce a second loss.
func snapshotStockDamage(tx *gorm.DB, p db.ProductModel, prior db.WarehouseStockModel, lines []stockAuditLine) (stockDamageSnapshot, error) {
	currency := p.Currency
	if currency == "" {
		currency = "LAK"
	}
	result := stockDamageSnapshot{currency: currency}
	var sum int64
	known := false
	for _, line := range lines {
		if line.Delta == nil || *line.Delta >= 0 {
			continue
		}
		q := -*line.Delta
		var color, size string
		if line.SKU != "" {
			var parts []string
			if json.Unmarshal([]byte(line.SKU), &parts) != nil || len(parts) != 2 {
				result.unknown = true
				continue
			}
			color, size = parts[0], parts[1]
		}
		var tracked int64
		if e := purchaseCostQuery(tx, p.AccountID, prior.WarehouseID, p.ID, skuKey(color, size)).Model(&db.PurchaseSKUCost{}).Count(&tracked).Error; e != nil {
			return result, e
		}
		var amount *int64
		if tracked > 0 {
			v, e := ConsumePurchaseSKUCost(tx, p, prior, color, size, currency, q)
			if e != nil {
				return result, e
			}
			amount = v
		} else if p.Cost != nil && monetaryScale(currency) > 0 {
			n, ok := attributionAmount(*p.Cost*float64(q), float64(monetaryScale(currency)))
			if ok {
				amount = &n
			}
		}
		if amount == nil || *amount < 0 || sum > math.MaxInt64-*amount {
			result.unknown = true
			continue
		}
		known = true
		sum += *amount
	}
	if known {
		result.amount = &sum
	} else {
		result.unknown = true
	}
	return result, nil
}

type InventoryLossReport struct {
	Cost      int64 `json:"cost"`
	Units     int64 `json:"units"`
	Movements int64 `json:"movements"`
	Unknown   int64 `json:"unknown"`
}

func loadInventoryLoss(tx *gorm.DB, account, currency string, start, end time.Time) (InventoryLossReport, error) {
	var out InventoryLossReport
	// Legacy damage rows have no historical valuation: count as unknown in the
	// default LAK report; never apply today's product cost retroactively.
	q := tx.Model(&db.StockMovement{}).Where("account_id=? AND reason='damaged' AND delta<0 AND created_at>=? AND created_at<?", account, start, end)
	if currency == "LAK" {
		q = q.Where("loss_currency=? OR loss_currency IS NULL OR loss_currency=''", currency)
	} else {
		q = q.Where("loss_currency=?", currency)
	}
	err := q.Select("COALESCE(SUM(CASE WHEN loss_minor>=0 THEN loss_minor ELSE 0 END),0) AS cost, COALESCE(SUM(-delta),0) AS units, COUNT(*) AS movements, COUNT(*) FILTER (WHERE loss_minor IS NULL OR loss_minor<0 OR loss_unverified=true) AS unknown").Scan(&out).Error
	return out, err
}
