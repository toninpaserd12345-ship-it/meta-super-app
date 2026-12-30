package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrStockTransfer = errors.New("invalid or conflicting stock transfer")

type StockTransferInput struct {
	RequestKey    string `json:"requestKey"`
	ProductID     string `json:"productId"`
	SourceID      string `json:"sourceId"`
	DestinationID string `json:"destinationId"`
	Color         string `json:"color"`
	Size          string `json:"size"`
	Quantity      int64  `json:"quantity"`
	Note          string `json:"note"`
	Confirmed     bool   `json:"confirmed"`
}

func (u *Inventory) TransferStock(ctx context.Context, a, actor string, in StockTransferInput) (db.StockTransfer, error) {
	var out db.StockTransfer
	for _, id := range []string{in.RequestKey, in.ProductID, in.SourceID, in.DestinationID} {
		if _, e := uuid.Parse(id); e != nil {
			return out, ErrStockTransfer
		}
	}
	if !in.Confirmed || a == "" || actor == "" || in.SourceID == in.DestinationID || in.Quantity <= 0 || in.Quantity > 1000000 || strings.TrimSpace(in.Note) == "" || len(in.Note) > 500 {
		return out, ErrStockTransfer
	}
	data, _ := json.Marshal(in)
	sum := sha256.Sum256(data)
	fingerprint := hex.EncodeToString(sum[:])
	e := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireRequestWarehouses(ctx, tx, a, in.SourceID, in.DestinationID); err != nil {
			return err
		}
		var p db.ProductModel
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, in.ProductID).Take(&p).Error; e != nil {
			return ErrStockTransfer
		}
		var prior db.StockTransfer
		e := tx.Where("account_id=? AND request_key=?", a, in.RequestKey).Take(&prior).Error
		if e == nil {
			if prior.Fingerprint != fingerprint {
				return ErrStockTransfer
			}
			out = prior
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		ids := []string{in.SourceID, in.DestinationID}
		sort.Strings(ids)
		stocks := map[string]db.WarehouseStockModel{}
		for _, id := range ids {
			var w db.WarehouseModel
			if e := tx.Where("account_id=? AND id=? AND is_active=true", a, id).Take(&w).Error; e != nil {
				return ErrStockTransfer
			}
			var row db.WarehouseStockModel
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND product_id=? AND warehouse_id=?", a, p.ID, id).Take(&row).Error
			if errors.Is(err, gorm.ErrRecordNotFound) && id == in.DestinationID {
				row = db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, ProductID: p.ID, WarehouseID: id}
				if e := tx.Create(&row).Error; e != nil {
					return e
				}
			} else if err != nil {
				return ErrStockTransfer
			}
			stocks[id] = row
		}
		src, dst := stocks[in.SourceID], stocks[in.DestinationID]
		if src.Quantity < in.Quantity {
			return ErrStockTransfer
		}
		srcSKU, e := moveLocationSKU(tx, p, src, in.Color, in.Size, -in.Quantity)
		if e != nil {
			return e
		}
		dstSKU, e := moveLocationSKU(tx, p, dst, in.Color, in.Size, in.Quantity)
		if e != nil {
			return e
		}
		// Move the existing cost pool exactly if its currency and quantity are known.
		// Otherwise preserve quantity while marking destination cost incomplete.
		var sourceCost db.PurchaseSKUCost
		costErr := purchaseCostQuery(tx, a, src.WarehouseID, p.ID, skuKey(in.Color, in.Size)).Take(&sourceCost).Error
		if costErr != nil && !errors.Is(costErr, gorm.ErrRecordNotFound) {
			return costErr
		}
		var value *int64
		if costErr == nil {
			value, e = ConsumePurchaseSKUCost(tx, p, src, in.Color, in.Size, sourceCost.Currency, in.Quantity)
			if e != nil {
				return e
			}
		}
		priorDest, e := purchaseSKUQuantity(tx, p, dst, in.Color, in.Size)
		if e != nil {
			return e
		}
		destCost := db.PurchaseSKUCost{AccountID: a, WarehouseID: dst.WarehouseID, ProductID: p.ID, SKU: skuKey(in.Color, in.Size)}
		if e := purchaseCostQuery(tx, a, dst.WarehouseID, p.ID, destCost.SKU).Take(&destCost).Error; e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		if value != nil {
			destCost, e = nextPurchaseCost(destCost, priorDest, in.Quantity, *value, sourceCost.Currency)
			if e != nil {
				return e
			}
		} else {
			destCost.Quantity = priorDest + in.Quantity
			destCost.Complete = false
			destCost.CostMinor = 0
		}
		if e := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&destCost).Error; e != nil {
			return e
		}
		if e := tx.Model(&src).Updates(map[string]any{"quantity": src.Quantity - in.Quantity, "sku_stock": srcSKU}).Error; e != nil {
			return e
		}
		if e := tx.Model(&dst).Updates(map[string]any{"quantity": dst.Quantity + in.Quantity, "sku_stock": dstSKU}).Error; e != nil {
			return e
		}
		out = db.StockTransfer{ID: uuid.NewString(), AccountID: a, RequestKey: in.RequestKey, ProductID: p.ID, SourceID: src.WarehouseID, DestinationID: dst.WarehouseID, Color: in.Color, Size: in.Size, Quantity: in.Quantity, Note: strings.TrimSpace(in.Note), ActorID: actor, Fingerprint: fingerprint}
		if e := movement(tx, a, p.ID, src.WarehouseID, actor, uuid.NewString(), "transfer_out", out.ID, skuKey(in.Color, in.Size), -in.Quantity, src.Quantity-in.Quantity); e != nil {
			return e
		}
		if e := movement(tx, a, p.ID, dst.WarehouseID, actor, uuid.NewString(), "transfer_in", out.ID, skuKey(in.Color, in.Size), in.Quantity, dst.Quantity+in.Quantity); e != nil {
			return e
		}
		return tx.Create(&out).Error
	})
	return out, e
}
