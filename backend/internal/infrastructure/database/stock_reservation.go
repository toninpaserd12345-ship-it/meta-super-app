package database

import "time"

// A draft hold is not a sale or a physical inventory movement.
type StockReservation struct {
	ID          string    `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID   string    `gorm:"type:uuid;not null;index:idx_active_stock_hold,priority:1" json:"-"`
	WarehouseID string    `gorm:"type:uuid;not null;index:idx_active_stock_hold,priority:2" json:"warehouseId"`
	ActorID     string    `gorm:"not null" json:"-"`
	Fingerprint string    `gorm:"not null" json:"-"`
	State       string    `gorm:"not null;index:idx_active_stock_hold,priority:3" json:"state"`
	ExpiresAt   time.Time `gorm:"not null;index:idx_active_stock_hold,priority:4" json:"expiresAt"`
	OrderID     *string   `gorm:"type:uuid" json:"orderId,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}
type StockReservationLine struct {
	ReservationID string `gorm:"type:uuid;primaryKey" json:"-"`
	ProductID     string `gorm:"type:uuid;primaryKey;index" json:"productId"`
	SKU           string `gorm:"type:text;primaryKey" json:"sku"`
	Quantity      int64  `gorm:"not null;check:stock_reservation_quantity_positive,quantity>0" json:"quantity"`
}
