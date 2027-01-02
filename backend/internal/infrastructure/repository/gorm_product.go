package repository

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"gorm.io/gorm/clause"
	"strings"

	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

func (r *GormRepository) ListProducts(ctx context.Context, accountID string) ([]domain.Product, error) {
	var models []database.ProductModel
	if err := r.db.WithContext(ctx).Where("account_id = ?", accountID).Order("created_at desc").Find(&models).Error; err != nil {
		return nil, err
	}
	result := make([]domain.Product, len(models))
	for i, m := range models {
		result[i] = domain.Product{
			ID:                m.ID,
			Code:              m.Code,
			Name:              m.Name,
			Price:             m.Price,
			SalePrice:         m.SalePrice,
			Cost:              m.Cost,
			Quantity:          m.Quantity,
			Currency:          m.Currency,
			Description:       m.Description,
			ImageUrl:          m.ImageUrl,
			Barcode:           m.Barcode,
			Category:          m.Category,
			Unit:              m.Unit,
			Weight:            m.Weight,
			PackageLengthCM:   m.PackageLengthCM,
			PackageWidthCM:    m.PackageWidthCM,
			PackageHeightCM:   m.PackageHeightCM,
			GalleryURLs:       m.GalleryURLs,
			MinStock:          m.MinStock,
			Status:            m.Status,
			Colors:            m.Colors,
			Sizes:             m.Sizes,
			Variants:          m.Variants,
			PackagingCost:     m.PackagingCost,
			ShippingCostStore: m.ShippingCostStore,
			TargetProfit:      m.TargetProfit,
		}
	}
	return result, nil
}

func (r *GormRepository) SaveProduct(ctx context.Context, accountID string, product domain.Product) (*domain.Product, error) {
	isCreate := false
	if product.ID == "" {
		isCreate = true
		product.ID = uuid.NewString()
	}

	model := database.ProductModel{
		ID:                product.ID,
		AccountID:         accountID,
		Code:              product.Code,
		Name:              product.Name,
		Price:             product.Price,
		SalePrice:         product.SalePrice,
		Cost:              product.Cost,
		Quantity:          product.Quantity,
		Currency:          product.Currency,
		Description:       product.Description,
		ImageUrl:          product.ImageUrl,
		Barcode:           product.Barcode,
		Category:          product.Category,
		Unit:              product.Unit,
		Weight:            product.Weight,
		PackageLengthCM:   product.PackageLengthCM,
		PackageWidthCM:    product.PackageWidthCM,
		PackageHeightCM:   product.PackageHeightCM,
		GalleryURLs:       product.GalleryURLs,
		MinStock:          product.MinStock,
		Status:            product.Status,
		Colors:            product.Colors,
		Sizes:             product.Sizes,
		Variants:          product.Variants,
		PackagingCost:     product.PackagingCost,
		ShippingCostStore: product.ShippingCostStore,
		TargetProfit:      product.TargetProfit,
	}

	if err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var old database.ProductModel
		if !isCreate {
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND account_id=?", model.ID, accountID).First(&old).Error; e != nil {
				return e
			}
		}
		// Catalog edits do not change physical stock. New items start at zero;
		// receiving/counting goods uses inventory actions rather than metadata.
		zero := int64(0)
		model.Quantity = &zero
		if !isCreate {
			model.Quantity = old.Quantity
		}
		parse := func(text string) ([]map[string]any, error) {
			var rows []map[string]any
			if text != "" {
				if e := json.Unmarshal([]byte(text), &rows); e != nil {
					return nil, e
				}
			}
			return rows, nil
		}
		prior, e := parse(old.Variants)
		if e != nil {
			return e
		}
		next, e := parse(model.Variants)
		if e != nil {
			return e
		}
		identity := func(row map[string]any) string {
			c, _ := row["color"].(string)
			s, _ := row["size"].(string)
			if c == "-" {
				c = ""
			}
			if s == "-" {
				s = ""
			}
			id, _ := json.Marshal([]string{strings.TrimSpace(c), strings.TrimSpace(s)})
			return string(id)
		}
		qty := map[string]any{}
		for _, v := range prior {
			qty[identity(v)] = v["quantity"]
		}
		// Existing allocated keys are immutable. A fresh SKU may be appended at
		// zero without touching any existing physical balance.
		var allocated int64
		if !isCreate {
			if e := tx.Model(&database.WarehouseStockModel{}).Where("account_id=? AND product_id=? AND (quantity>0 OR COALESCE(sku_stock,'')<>'')", accountID, model.ID).Count(&allocated).Error; e != nil {
				return e
			}
		}
		locked := !isCreate && (allocated > 0 || old.Quantity != nil && *old.Quantity > 0)
		seen := map[string]bool{}
		added := []string{}
		for _, v := range next {
			if v == nil {
				return errors.New("invalid SKU")
			}
			c, cok := v["color"].(string)
			size, sok := v["size"].(string)
			if !cok || !sok || len(c) > 120 || len(size) > 120 {
				return errors.New("invalid SKU color or size")
			}
			v["color"], v["size"] = strings.TrimSpace(c), strings.TrimSpace(size)
			if disabled, ok := v["disabled"]; ok {
				if _, valid := disabled.(bool); !valid {
					return errors.New("invalid SKU sale status")
				}
			}

			k := identity(v)
			if seen[k] {
				return errors.New("duplicate SKU color and size")
			}
			seen[k] = true
			oldQty, exists := qty[k]
			if locked && !exists && len(prior) == 0 {
				return errors.New("allocate existing stock before converting to variant SKUs")
			}
			if exists {
				v["quantity"] = oldQty
			} else {
				v["quantity"] = 0
				added = append(added, k)
			}
		}
		// Removing or renaming an existing zero-stock option archives its old
		// key so returns and historical orders still refer to a valid SKU.
		// Nonzero keys cannot be relabelled without a separate inventory move.
		for _, oldVariant := range prior {
			k := identity(oldVariant)
			if seen[k] {
				continue
			}
			n, ok := qty[k].(float64)
			if !ok || n != 0 {
				return errors.New("close the old SKU instead of removing or renaming a stocked SKU")
			}
			oldVariant["disabled"] = true
			next = append(next, oldVariant)
			seen[k] = true
		}
		// Complete every already-counted warehouse allocation with zero for the
		// new SKU. Preserve all old counts; do not invent an allocation for
		// legacy warehouses that still need to be counted.
		if !isCreate && len(added) > 0 && len(prior) > 0 {
			var stocks []database.WarehouseStockModel
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND product_id=?", accountID, model.ID).Find(&stocks).Error; e != nil {
				return e
			}
			for _, stock := range stocks {
				if strings.TrimSpace(stock.SKUStock) == "" {
					continue
				}
				var counts map[string]int64
				if e := json.Unmarshal([]byte(stock.SKUStock), &counts); e != nil || len(counts) != len(qty) {
					return errors.New("count existing warehouse SKUs before adding a variant")
				}
				var total int64
				for k, n := range counts {
					if _, ok := qty[k]; !ok || n < 0 {
						return errors.New("invalid warehouse SKU allocation")
					}
					total += n
				}
				if total != stock.Quantity {
					return errors.New("warehouse SKU count mismatch")
				}
				for _, k := range added {
					counts[k] = 0
				}
				b, e := json.Marshal(counts)
				if e != nil {
					return e
				}
				if e = tx.Model(&database.WarehouseStockModel{}).Where("id=? AND account_id=?", stock.ID, accountID).Update("sku_stock", string(b)).Error; e != nil {
					return e
				}
			}
		}
		if len(next) > 0 {
			// Legacy selectors use the color/size summary. Derive it from
			// currently sellable options, never closed or removed rows.
			colors, sizes := []string{}, []string{}
			cSeen, sSeen := map[string]bool{}, map[string]bool{}
			for _, v := range next {
				closed, _ := v["disabled"].(bool)
				if closed {
					continue
				}
				c, _ := v["color"].(string)
				sz, _ := v["size"].(string)
				if c != "" && c != "-" && !cSeen[c] {
					colors = append(colors, c)
					cSeen[c] = true
				}
				if sz != "" && sz != "-" && !sSeen[sz] {
					sizes = append(sizes, sz)
					sSeen[sz] = true
				}
			}
			model.Colors = strings.Join(colors, ",")
			model.Sizes = strings.Join(sizes, ",")
			product.Colors, product.Sizes = model.Colors, model.Sizes
			raw, e := json.Marshal(next)
			if e != nil {
				return e
			}
			model.Variants = string(raw)
		}
		product.Quantity = model.Quantity
		product.Variants = model.Variants
		if isCreate {
			return tx.Create(&model).Error
		}
		return tx.Model(&database.ProductModel{}).Where("id=? AND account_id=?", model.ID, accountID).Select("*").Updates(model).Error
	}); err != nil {
		return nil, err
	}

	return &product, nil
}

func (r *GormRepository) GetProduct(ctx context.Context, accountID, productID string) (*domain.Product, error) {
	var m database.ProductModel
	if err := r.db.WithContext(ctx).Where("id = ? AND account_id = ?", productID, accountID).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil // Not found
		}
		return nil, err
	}
	return &domain.Product{
		ID:                m.ID,
		Code:              m.Code,
		Name:              m.Name,
		Price:             m.Price,
		SalePrice:         m.SalePrice,
		Cost:              m.Cost,
		Quantity:          m.Quantity,
		Currency:          m.Currency,
		Description:       m.Description,
		ImageUrl:          m.ImageUrl,
		Barcode:           m.Barcode,
		Category:          m.Category,
		Unit:              m.Unit,
		Weight:            m.Weight,
		PackageLengthCM:   m.PackageLengthCM,
		PackageWidthCM:    m.PackageWidthCM,
		PackageHeightCM:   m.PackageHeightCM,
		GalleryURLs:       m.GalleryURLs,
		MinStock:          m.MinStock,
		Status:            m.Status,
		Colors:            m.Colors,
		Sizes:             m.Sizes,
		Variants:          m.Variants,
		PackagingCost:     m.PackagingCost,
		ShippingCostStore: m.ShippingCostStore,
		TargetProfit:      m.TargetProfit,
	}, nil
}

func (r *GormRepository) DeleteProduct(ctx context.Context, accountID, productID string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var product database.ProductModel
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND account_id=?", productID, accountID).Take(&product).Error; e != nil {
			return e
		}
		var n int64
		if e := tx.Table("stock_reservation_lines AS l").Joins("JOIN stock_reservations AS h ON h.id=l.reservation_id").Where("h.account_id=? AND l.product_id=? AND h.state='active' AND h.expires_at>CURRENT_TIMESTAMP", accountID, productID).Count(&n).Error; e != nil {
			return e
		}
		if n > 0 {
			return errors.New("product has active stock reservation")
		}
		return tx.Where("id=? AND account_id=?", productID, accountID).Delete(&database.ProductModel{}).Error
	})
}
