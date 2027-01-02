package usecase

import (
	"context"
	"database/sql"
	"encoding/json"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"math"
	"sort"
	"time"
)

type StockInsightRow struct {
	ProductID           string   `json:"productId"`
	Product             string   `json:"product"`
	WarehouseID         string   `json:"warehouseId"`
	Warehouse           string   `json:"warehouse"`
	SKU                 string   `json:"sku"`
	Available           int64    `json:"available"`
	OnHand              int64    `json:"onHand"`
	DraftHeld           int64    `json:"draftHeld"`
	ActiveForSale       bool     `json:"activeForSale"`
	Allocated           int64    `json:"allocated"`
	DeliveredUnits      int64    `json:"deliveredUnits"`
	Currency            string   `json:"currency"`
	VerifiedCostMinor   *int64   `json:"verifiedCostMinor,omitempty"`
	CatalogCostEstimate *float64 `json:"catalogCostEstimate,omitempty"`
	StockDays           *float64 `json:"stockDays,omitempty"`
	SuggestedReorder    *int64   `json:"suggestedReorder,omitempty"`
	BaseBreakEven       *float64 `json:"baseBreakEven,omitempty"`
	StockComplete       bool     `json:"stockComplete"`
	ReorderCashMinor    *int64   `json:"reorderCashMinor,omitempty"`
	NoRecordedDemand    bool     `json:"noRecordedDemand"`
}
type StockUncountedProduct struct {
	ProductID       string `json:"productId"`
	Product         string `json:"product"`
	CatalogQuantity *int64 `json:"catalogQuantity"`
}
type StockInsightResult struct {
	UncountedProducts []StockUncountedProduct `json:"uncountedProducts"`
	UncountedTotal    int64                   `json:"uncountedTotal"`
	SetupWarehouseID  string                  `json:"setupWarehouseId,omitempty"`
	Rows              []StockInsightRow       `json:"rows"`
	From              string                  `json:"from"`
	Through           string                  `json:"through"`
	TargetDays        int                     `json:"targetDays"`
}

func (u *Orders) StockInsights(ctx context.Context, a, from, through string, targetDays int) (StockInsightResult, error) {
	var out StockInsightResult
	err := u.db.WithContext(ctx).Transaction(func(g *gorm.DB) error {
		var e error
		out, e = stockInsightSnapshot(g, a, from, through, targetDays)
		return e
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return out, err
}
func stockInsightSnapshot(g *gorm.DB, a, from, through string, targetDays int) (StockInsightResult, error) {
	out := StockInsightResult{Rows: []StockInsightRow{}, UncountedProducts: []StockUncountedProduct{}, From: from, Through: through, TargetDays: targetDays}
	zone := time.FixedZone("ICT", 7*3600)
	st, e := time.ParseInLocation(time.DateOnly, from, zone)
	if e != nil {
		return out, ErrHistoryPhone
	}
	end, e := time.ParseInLocation(time.DateOnly, through, zone)
	if e != nil || end.Before(st) || end.After(st.AddDate(0, 0, 365)) || through > time.Now().In(zone).Format(time.DateOnly) || targetDays < 1 || targetDays > 90 {
		return out, ErrHistoryPhone
	}
	end = end.AddDate(0, 0, 1)
	days := end.Sub(st).Hours() / 24
	// Catalog quantities are not counted warehouse quantities. Keep missing stock
	// assignments visible without treating them as zero, available, or on hand.
	missing := g.Table("product_models p").Where("p.account_id=? AND p.status='active' AND NOT EXISTS (SELECT 1 FROM warehouse_stock_models s JOIN warehouse_models w ON w.id=s.warehouse_id AND w.account_id=s.account_id AND w.is_active=TRUE WHERE s.account_id=p.account_id AND s.product_id=p.id)", a)
	if e = missing.Count(&out.UncountedTotal).Error; e != nil {
		return out, e
	}
	if out.UncountedTotal > 0 {
		if e = missing.Select("p.id AS product_id,p.name AS product,p.quantity AS catalog_quantity").Order("p.name,p.id").Limit(100).Scan(&out.UncountedProducts).Error; e != nil {
			return out, e
		}
		var locations []db.WarehouseModel
		if e = g.Select("id").Where("account_id=? AND is_active=TRUE", a).Limit(2).Find(&locations).Error; e != nil {
			return out, e
		}
		if len(locations) == 1 {
			out.SetupWarehouseID = locations[0].ID
		}
	}
	var stocks []db.WarehouseStockModel
	if e = g.Where("warehouse_stock_models.account_id=?", a).Preload("Product", "account_id=?", a).Preload("Warehouse", "account_id=?", a).Limit(1001).Find(&stocks).Error; e != nil {
		return out, e
	}
	if len(stocks) > 1000 {
		return out, ErrHistoryPhone
	}
	var costs []db.PurchaseSKUCost
	if e = g.Where("account_id=?", a).Find(&costs).Error; e != nil {
		return out, e
	}
	type k struct{ w, p, s string }
	values := map[k]db.PurchaseSKUCost{}
	var drafts []struct {
		WarehouseID, ProductID, SKU string
		Quantity                    int64
	}
	if e = activeHoldQuery(g, a, "", "").Select("h.warehouse_id,l.product_id,l.sku,SUM(l.quantity) AS quantity").Group("h.warehouse_id,l.product_id,l.sku").Scan(&drafts).Error; e != nil {
		return out, e
	}
	held := map[k]int64{}
	for _, d := range drafts {
		held[k{d.WarehouseID, d.ProductID, d.SKU}] = d.Quantity
	}
	for _, r := range costs {
		values[k{r.WarehouseID, r.ProductID, r.SKU}] = r
	}
	var movements []struct {
		WarehouseID, ProductID, Color, Size, FulfillmentStatus string
		Units                                                  int64
	}
	if e = g.Table("order_item_models i").Joins("JOIN order_models o ON o.id=i.order_id").Where("o.account_id=? AND ((o.fulfillment_status='delivered' AND "+verifiedDeliveredSQL("o")+" AND o.payment_status<>'refunded' AND COALESCE(o.origin,'')<>'carrier_import' AND o.external_imported_at IS NULL AND COALESCE(o.cod_merchant_advance_lak,0)=0 AND o.created_at>=? AND o.created_at<?) OR (o.fulfillment_status IN ('pending','confirmed') AND o.request_key IS NOT NULL))", a, st, end).Select("o.warehouse_id,i.product_id,i.color,i.size,o.fulfillment_status,SUM(i.quantity) AS units").Group("o.warehouse_id,i.product_id,i.color,i.size,o.fulfillment_status").Scan(&movements).Error; e != nil {
		return out, e
	}
	allocated, sold := map[k]int64{}, map[k]int64{}
	for _, m := range movements {
		key := k{m.WarehouseID, m.ProductID, skuKey(m.Color, m.Size)}
		if m.FulfillmentStatus == "delivered" {
			sold[key] += m.Units
		} else {
			allocated[key] += m.Units
		}
	}
	for _, stock := range stocks {
		if stock.Product == nil || stock.Warehouse == nil {
			continue
		}
		p := stock.Product
		active := p.Status == "active" && stock.Warehouse.IsActive
		catalog, _, e := catalogCounts(*p)
		if e != nil {
			return out, e
		}
		counts := map[string]int64{}
		complete := true
		if len(catalog) == 0 {
			counts[skuKey("", "")] = stock.Quantity
		} else if stock.SKUStock != "" {
			if e = json.Unmarshal([]byte(stock.SKUStock), &counts); e != nil {
				complete = false
			}
			if countSum(counts) != stock.Quantity {
				complete = false
			}
		} else {
			complete = false
		}
		if !complete {
			out.Rows = append(out.Rows, StockInsightRow{ProductID: p.ID, Product: p.Name, WarehouseID: stock.WarehouseID, Warehouse: stock.Warehouse.Name, SKU: "—", OnHand: stock.Quantity, ActiveForSale: active, Currency: p.Currency})
			continue
		}
		// Include zero SKUs recorded in catalog so stockout is visible.
		for sku := range catalog {
			if _, ok := counts[sku]; !ok {
				counts[sku] = 0
			}
		}
		for sku, q := range counts {
			key := k{stock.WarehouseID, p.ID, sku}
			available := int64(0)
			if active {
				available = max(0, q-held[key])
			}
			r := StockInsightRow{ProductID: p.ID, Product: p.Name, WarehouseID: stock.WarehouseID, Warehouse: stock.Warehouse.Name, SKU: sku, Available: available, OnHand: q, DraftHeld: held[key], ActiveForSale: active, Allocated: allocated[key], DeliveredUnits: sold[key], Currency: p.Currency, StockComplete: true}
			if r.Currency == "" {
				r.Currency = "LAK"
			}
			if cost, ok := values[key]; ok && cost.Complete && cost.Quantity == q && cost.Currency == r.Currency {
				amount := cost.CostMinor
				r.VerifiedCostMinor = &amount
				if q > 0 && monetaryScale(r.Currency) > 0 {
					x := float64(amount)/float64(monetaryScale(r.Currency))/float64(q) + p.PackagingCost + p.ShippingCostStore
					r.BaseBreakEven = &x
				}
			} else if p.Cost != nil && *p.Cost >= 0 {
				x := *p.Cost * float64(q)
				r.CatalogCostEstimate = &x
			}
			if active && days >= 14 && r.DeliveredUnits > 0 {
				daily := float64(r.DeliveredUnits) / days
				x := float64(q) / daily
				n := max(0, int64(math.Ceil(float64(targetDays)*daily))-q)
				r.StockDays = &x
				r.SuggestedReorder = &n
				if r.VerifiedCostMinor != nil && q > 0 && float64(*r.VerifiedCostMinor)/float64(q)*float64(n) < 1e15 {
					cash := int64(math.Ceil(float64(*r.VerifiedCostMinor) / float64(q) * float64(n)))
					r.ReorderCashMinor = &cash
				} else if p.Cost != nil && *p.Cost >= 0 && monetaryScale(r.Currency) > 0 && *p.Cost*float64(n)*float64(monetaryScale(r.Currency)) < 1e15 {
					cash := int64(math.Ceil(*p.Cost * float64(n) * float64(monetaryScale(r.Currency))))
					r.ReorderCashMinor = &cash
				}
			}
			r.NoRecordedDemand = active && days >= 30 && q > 0 && r.DeliveredUnits == 0
			out.Rows = append(out.Rows, r)
		}
	}
	sort.Slice(out.Rows, func(i, j int) bool {
		if out.Rows[i].Product == out.Rows[j].Product {
			return out.Rows[i].Warehouse+out.Rows[i].SKU < out.Rows[j].Warehouse+out.Rows[j].SKU
		}
		return out.Rows[i].Product < out.Rows[j].Product
	})
	return out, nil
}
