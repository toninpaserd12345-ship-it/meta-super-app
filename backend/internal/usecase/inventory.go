package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Inventory struct {
	db *gorm.DB
}

func NewInventory(db *gorm.DB) *Inventory {
	return &Inventory{db: db}
}

type CreateWarehouseInput struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	Type           string `json:"type"` // "warehouse" or "shop"
	Address        string `json:"address"`
	Phone          string `json:"phone"`
	IsDefault      bool   `json:"isDefault"`
	DefaultCourier string `json:"defaultCourier"`
}

type UpdateWarehouseInput struct {
	Code           *string `json:"code"`
	Name           *string `json:"name"`
	Type           *string `json:"type"`
	Address        *string `json:"address"`
	Phone          *string `json:"phone"`
	IsDefault      *bool   `json:"isDefault"`
	IsActive       *bool   `json:"isActive"`
	DefaultCourier *string `json:"defaultCourier"`
}

type SetStockInput struct {
	WarehouseID    string `json:"warehouseId"`
	Quantity       int64  `json:"quantity"`
	AlertThreshold *int64 `json:"alertThreshold"`
}

func (u *Inventory) EnsureDefaultWarehouse(ctx context.Context, accountID string) (*database.WarehouseModel, error) {
	var wh database.WarehouseModel
	err := u.db.WithContext(ctx).Where("account_id = ? AND is_default = ?", accountID, true).First(&wh).Error
	if err == nil {
		return &wh, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// If no default, check if any warehouse exists
	err = u.db.WithContext(ctx).Where("account_id = ?", accountID).Order("created_at asc").First(&wh).Error
	if err == nil {
		wh.IsDefault = true
		_ = u.db.WithContext(ctx).Model(&wh).Update("is_default", true)
		return &wh, nil
	}

	// Create default warehouse
	wh = database.WarehouseModel{
		ID:        uuid.NewString(),
		AccountID: accountID,
		Code:      "WH-01",
		Name:      "ສາງໃຫຍ່ຫຼັກ (Main Warehouse)",
		Type:      "warehouse",
		IsDefault: true,
		IsActive:  true,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if createErr := u.db.WithContext(ctx).Create(&wh).Error; createErr != nil {
		return nil, createErr
	}
	return &wh, nil
}

func (u *Inventory) ListWarehouses(ctx context.Context, accountID string) ([]database.WarehouseModel, error) {
	list, _, err := u.ListWarehousesWithScope(ctx, accountID)
	return list, err
}

func (u *Inventory) ListWarehousesWithScope(ctx context.Context, accountID string) ([]database.WarehouseModel, bool, error) {
	scope, err := requestWarehouseScope(ctx, u.db, accountID, false)
	if err != nil {
		return nil, true, err
	}
	if !scope.Restricted {
		_, _ = u.EnsureDefaultWarehouse(ctx, accountID)
	}
	var list []database.WarehouseModel
	err = scope.Apply(u.db.WithContext(ctx), "", "id").Order("is_default desc, type asc, created_at asc").Find(&list).Error
	return list, scope.Restricted, err
}

func validDefaultCourier(value string) bool {
	switch value {
	case "", "Anousith Express", "HAL Logistics", "Houngaloun", "Flash Express", "Kerry Express", "J&T Express", "Lao Post", "Store Pickup", "Other":
		return true
	}
	return false
}
func (u *Inventory) CreateWarehouse(ctx context.Context, accountID string, in CreateWarehouseInput) (*database.WarehouseModel, error) {
	if !validDefaultCourier(in.DefaultCourier) {
		return nil, errors.New("invalid default courier")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, errors.New("warehouse name is required")
	}
	code := strings.TrimSpace(in.Code)
	if code == "" {
		code = fmt.Sprintf("WH-%s", strings.ToUpper(uuid.NewString()[:6]))
	}
	whType := strings.TrimSpace(in.Type)
	if whType != "shop" {
		whType = "warehouse"
	}

	wh := database.WarehouseModel{
		ID:             uuid.NewString(),
		AccountID:      accountID,
		Code:           code,
		Name:           name,
		Type:           whType,
		Address:        strings.TrimSpace(in.Address),
		Phone:          strings.TrimSpace(in.Phone),
		IsDefault:      in.IsDefault,
		DefaultCourier: in.DefaultCourier,
		IsActive:       true,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}

	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {

		if in.IsDefault {
			if err := tx.Model(&database.WarehouseModel{}).Where("account_id = ?", accountID).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(&wh).Error
	})
	if err != nil {
		return nil, err
	}
	return &wh, nil
}

func (u *Inventory) UpdateWarehouse(ctx context.Context, accountID, id string, in UpdateWarehouseInput) (*database.WarehouseModel, error) {
	var wh database.WarehouseModel
	if err := u.db.WithContext(ctx).Where("id = ? AND account_id = ?", id, accountID).First(&wh).Error; err != nil {
		return nil, err
	}

	updates := map[string]any{"updated_at": time.Now()}
	if in.DefaultCourier != nil {
		if !validDefaultCourier(*in.DefaultCourier) {
			return nil, errors.New("invalid default courier")
		}
		updates["default_courier"] = *in.DefaultCourier
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		updates["name"] = strings.TrimSpace(*in.Name)
	}
	if in.Code != nil && strings.TrimSpace(*in.Code) != "" {
		updates["code"] = strings.TrimSpace(*in.Code)
	}
	if in.Type != nil && (*in.Type == "warehouse" || *in.Type == "shop") {
		updates["type"] = *in.Type
	}
	if in.Address != nil {
		updates["address"] = strings.TrimSpace(*in.Address)
	}
	if in.Phone != nil {
		updates["phone"] = strings.TrimSpace(*in.Phone)
	}
	if in.IsActive != nil {
		updates["is_active"] = *in.IsActive
	}

	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if in.IsActive != nil && !*in.IsActive {
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", accountID, id).Take(&wh).Error; e != nil {
				return e
			}
			var n int64
			if e := activeHoldQuery(tx, accountID, id, "").Count(&n).Error; e != nil {
				return e
			}
			if n > 0 {
				return ErrStockHeld
			}
		}
		if in.IsDefault != nil && *in.IsDefault {
			if err := tx.Model(&database.WarehouseModel{}).Where("account_id = ?", accountID).Update("is_default", false).Error; err != nil {
				return err
			}
			updates["is_default"] = true
		}
		return tx.Model(&wh).Updates(updates).Error
	})
	if err != nil {
		return nil, err
	}
	_ = u.db.WithContext(ctx).Where("id = ?", id).First(&wh)
	return &wh, nil
}

func (u *Inventory) DeleteWarehouse(ctx context.Context, accountID, id string) error {
	var wh database.WarehouseModel
	if err := u.db.WithContext(ctx).Where("id = ? AND account_id = ?", id, accountID).First(&wh).Error; err != nil {
		return err
	}
	if wh.IsDefault {
		return errors.New("cannot delete default warehouse")
	}
	return u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", accountID, id).Take(&wh).Error; e != nil {
			return e
		}
		if wh.IsDefault {
			return errors.New("cannot delete default warehouse")
		}
		var n int64
		if e := activeHoldQuery(tx, accountID, id, "").Count(&n).Error; e != nil {
			return e
		}
		if n > 0 {
			return ErrStockHeld
		}
		return tx.Where("id=? AND account_id=?", id, accountID).Delete(&database.WarehouseModel{}).Error
	})
}

func (u *Inventory) GetProductStocks(ctx context.Context, accountID, productID string) ([]database.WarehouseStockModel, error) {
	scope, err := requestWarehouseScope(ctx, u.db, accountID, false)
	if err != nil {
		return nil, err
	}
	var stocks []database.WarehouseStockModel
	err = scope.Apply(u.db.WithContext(ctx), "", "warehouse_id").Preload("Warehouse").Where("product_id = ?", productID).Find(&stocks).Error
	if err == nil {
		err = annotateStockAvailability(ctx, u.db, stocks)
	}
	return stocks, err
}

// LocationStocks is one tenant-scoped inventory snapshot for POS, rather
// than one HTTP request per product. An unknown location is not an empty stock.
func (u *Inventory) LocationStocks(ctx context.Context, accountID, warehouseID string) ([]database.WarehouseStockModel, error) {
	scope, scopeErr := requestWarehouseScope(ctx, u.db, accountID, false)
	if scopeErr != nil {
		return nil, scopeErr
	}
	if scopeErr = scope.Require(warehouseID); scopeErr != nil {
		return nil, scopeErr
	}
	var wh database.WarehouseModel
	if err := u.db.WithContext(ctx).Where("account_id=? AND id=? AND is_active=true", accountID, warehouseID).First(&wh).Error; err != nil {
		return nil, err
	}
	rows := []database.WarehouseStockModel{}
	err := u.db.WithContext(ctx).Table("warehouse_stock_models").Select("warehouse_stock_models.*").Joins("JOIN product_models ON product_models.id=warehouse_stock_models.product_id AND product_models.account_id=warehouse_stock_models.account_id").Where("warehouse_stock_models.account_id=? AND warehouse_stock_models.warehouse_id=?", accountID, warehouseID).Find(&rows).Error
	if err == nil {
		err = annotateStockAvailability(ctx, u.db, rows)
	}
	return rows, err
}

func (u *Inventory) SetProductStock(ctx context.Context, accountID, productID, warehouseID string, quantity int64, alertThreshold *int64) error {
	if quantity < 0 || (alertThreshold != nil && *alertThreshold < 0) {
		return errors.New("stock and alert threshold must be nonnegative")
	}
	threshold := int64(5)
	if alertThreshold != nil {
		threshold = *alertThreshold
	}

	return u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireRequestWarehouses(ctx, tx, accountID, warehouseID); err != nil {
			return err
		}
		var product database.ProductModel
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND account_id=?", productID, accountID).First(&product).Error; e != nil {
			return errors.New("product unavailable")
		}
		if catalog, _, e := catalogCounts(product); e != nil {
			return e
		} else if len(catalog) > 0 {
			return errors.New("adjust stock by SKU instead")
		}
		var warehouse database.WarehouseModel
		if e := tx.Where("id=? AND account_id=? AND is_active=true", warehouseID, accountID).First(&warehouse).Error; e != nil {
			return errors.New("warehouse unavailable")
		}
		var stock database.WarehouseStockModel
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND product_id=? AND warehouse_id=?", accountID, productID, warehouseID).First(&stock).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			stock = database.WarehouseStockModel{
				ID:             uuid.NewString(),
				AccountID:      accountID,
				ProductID:      productID,
				WarehouseID:    warehouseID,
				Quantity:       quantity,
				AlertThreshold: threshold,
				UpdatedAt:      time.Now(),
			}
			if createErr := tx.Create(&stock).Error; createErr != nil {
				return createErr
			}
		} else if err != nil {
			return err
		} else {
			stock.Quantity = quantity
			if e := assertReservedBalance(tx, stock); e != nil {
				return e
			}
			if updateErr := tx.Model(&stock).Updates(map[string]any{
				"quantity":        quantity,
				"alert_threshold": threshold,
				"updated_at":      time.Now(),
			}).Error; updateErr != nil {
				return updateErr
			}
		}

		if e := InvalidatePurchaseSKUCosts(tx, accountID, warehouseID, productID); e != nil {
			return e
		}
		// Recalculate total product quantity across all warehouses
		var totalQty int64
		if sumErr := tx.Model(&database.WarehouseStockModel{}).
			Where("account_id = ? AND product_id = ?", accountID, productID).
			Select("COALESCE(SUM(quantity), 0)").Scan(&totalQty).Error; sumErr != nil {
			return sumErr
		}
		return tx.Model(&database.ProductModel{}).Where("id = ? AND account_id = ?", productID, accountID).Update("quantity", totalQty).Error
	})
}

// UpdateAnousithOrigin changes only the default for subsequent warehouse orders.
// It deliberately does not alter existing orders, shipment drafts or carrier bills.
func (u *Inventory) UpdateAnousithOrigin(ctx context.Context, accountID, warehouseID, branchID string) (*database.WarehouseModel, error) {
	var wh database.WarehouseModel
	branchID = strings.TrimSpace(branchID)
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := requireRequestWarehouses(ctx, tx, accountID, warehouseID); e != nil {
			return e
		}
		if e := tx.Where("account_id=? AND id=? AND is_active=true", accountID, warehouseID).Take(&wh).Error; e != nil {
			return e
		}
		fields, e := branchFields(tx, accountID, "Anousith Express", branchID, "")
		if e != nil {
			return e
		}
		if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=? AND is_active=true", accountID, warehouseID).Take(&wh).Error; e != nil {
			return e
		}
		wh.DefaultAnousithOriginID = branchID
		wh.DefaultAnousithOriginName = fields["branch_name"].(string)
		return tx.Model(&wh).Updates(map[string]any{"default_anousith_origin_id": wh.DefaultAnousithOriginID, "default_anousith_origin_name": wh.DefaultAnousithOriginName}).Error
	})
	return &wh, err
}
