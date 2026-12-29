package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

func binding(tx *gorm.DB, lead database.LeadModel) (string, error) {
	if lead.SourceType != "ad" || lead.SourceID == "" {
		return "", nil
	}
	var ids []string
	err := tx.Model(&database.AutomationRuleModel{}).Where("account_id=? AND page_id=? AND trigger_type='ad' AND trigger_value=? AND is_active AND product_id IS NOT NULL", lead.AccountID, lead.PageID, lead.SourceID).Distinct("product_id").Pluck("product_id", &ids).Error
	if err != nil || len(ids) != 1 {
		return "", err
	}
	return ids[0], nil
}
func (u *Orders) Bound(ctx context.Context, a, id string) (string, error) {
	var lead database.LeadModel
	tx := u.db.WithContext(ctx)
	if err := tx.Where("account_id=? AND id=?", a, id).First(&lead).Error; err != nil {
		return "", err
	}
	return binding(tx, lead)
}

func adjustVariant(tx *gorm.DB, p database.ProductModel, color, size string, delta int) (*float64, error) {
	invalid := errors.New("invalid variant or insufficient variant stock")
	var rows []map[string]any
	if p.Variants != "" && json.Unmarshal([]byte(p.Variants), &rows) != nil {
		return nil, invalid
	}
	if len(rows) == 0 {
		for values, v := range []string{p.Colors, p.Sizes} {
			choice := []string{color, size}[values]
			ok := false
			for _, s := range strings.Split(v, ",") {
				if strings.TrimSpace(s) == choice {
					ok = true
				}
			}
			if !ok {
				return nil, invalid
			}
		}
		return p.SalePrice, nil
	}
	for _, v := range rows {
		if v["color"] != color && !(color == "" && v["color"] == "-") {
			continue
		}
		if v["size"] != size && !(size == "" && v["size"] == "-") {
			continue
		}
		q, ok := v["quantity"].(float64)
		if !ok || q+float64(delta) < 0 {
			return nil, invalid
		}
		v["quantity"] = q + float64(delta)
		price := p.SalePrice
		if x, ok := v["price"].(float64); ok {
			price = &x
		}
		b, err := json.Marshal(rows)
		if err != nil {
			return nil, err
		}
		return price, tx.Model(&p).Update("variants", string(b)).Error
	}
	return nil, invalid
}

func (u *Orders) SaveSpend(ctx context.Context, a string, s database.SpendSnapshot) error {
	if strings.TrimSpace(s.AdAccount) == "" || strings.TrimSpace(s.AdID) == "" || len(s.Currency) != 3 || s.FX <= 0 || s.Spend < 0 || (s.Currency == "LAK" && s.FX != 1) {
		return errors.New("invalid spend")
	}
	s.AccountID = a
	s.UpdatedAt = time.Now()
	result := u.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "account_id"}, {Name: "ad_id"}}, DoUpdates: clause.AssignmentColumns([]string{"spend", "fx", "currency", "updated_at"}), Where: clause.Where{Exprs: []clause.Expression{gorm.Expr("spend_snapshots.ad_account = excluded.ad_account AND spend_snapshots.campaign = excluded.campaign AND spend_snapshots.ad_set = excluded.ad_set")}}}).Create(&s)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("conflicting ad identity")
	}
	return nil
}

type Profit struct {
	Account, Currency                                                                     string
	Orders, Incomplete, Unsettled                                                         int
	Sales, COGS, Shipping, Fees, Returns, Packaging, Spend, Estimated, Delivered, Settled float64
}

func summarize(orders []database.OrderModel, spend []database.SpendSnapshot) []*Profit {
	rows := map[[2]string]*Profit{}
	var result = []*Profit{}
	row := func(a, c string) *Profit {
		k := [2]string{a, c}
		if rows[k] == nil {
			rows[k] = &Profit{Account: a, Currency: c}
			result = append(result, rows[k])
		}
		return rows[k]
	}
	byAd := map[string]string{}
	for _, s := range spend {
		r := row(s.AdAccount, "LAK")
		cost := s.Spend * s.FX
		r.Spend += cost
		r.Delivered -= cost
		r.Estimated -= cost
		r.Settled -= cost
		byAd[s.AdID] = s.AdAccount
	}
	for _, o := range orders {
		if o.FulfillmentStatus == "cancelled" {
			continue
		}
		a := byAd[o.VerifiedAd]
		r := row(a, o.Currency)
		r.Orders++
		if a == "" || o.Currency != "LAK" || !o.CostKnown || o.ActualShipping == nil || o.Fees == nil {
			r.Incomplete++
		}
		revenue := o.TotalAmount
		reversed := o.PaymentStatus == "refunded" || o.FulfillmentStatus == "returned"
		if reversed {
			revenue = 0
		}
		shipping, fee := o.StoreShippingCost, 0.0
		if o.ActualShipping != nil {
			shipping = *o.ActualShipping
		}
		if o.Fees != nil {
			fee = *o.Fees
		}
		r.Sales += revenue
		r.COGS += o.ProductCost
		r.Shipping += shipping
		r.Fees += fee
		r.Returns += o.ReturnFee
		r.Packaging += o.PackagingCost
		net := revenue - o.ProductCost - shipping - fee - o.ReturnFee - o.PackagingCost
		r.Estimated += net
		if reversed || o.FulfillmentStatus == "delivered" {
			r.Delivered += net
		}
		if reversed || o.FulfillmentStatus == "delivered" && ((!o.IsCOD && o.PaymentStatus == "paid") || (o.IsCOD && (o.CODTransferStatus == "settled" || o.CODTransferStatus == "transferred"))) {
			r.Settled += net
		} else {
			r.Unsettled++
		}
	}
	return result
}
func (u *Orders) Profit(ctx context.Context, a string) ([]*Profit, error) {
	var orders []database.OrderModel
	var spends []database.SpendSnapshot
	db := u.db.WithContext(ctx)
	if err := db.Where("account_id=?", a).Find(&orders).Error; err != nil {
		return nil, err
	}
	if err := db.Where("account_id=?", a).Find(&spends).Error; err != nil {
		return nil, err
	}
	return summarize(orders, spends), nil
}
func (u *Orders) Status(ctx context.Context, token string) (string, error) {
	var o database.OrderModel
	err := u.db.WithContext(ctx).Select("fulfillment_status").Where("status_token=?", token).First(&o).Error
	switch o.FulfillmentStatus {
	case "pending", "confirmed", "shipping", "delivered", "returned", "cancelled":
		return o.FulfillmentStatus, err
	}
	return "", errors.New("unknown")
}
