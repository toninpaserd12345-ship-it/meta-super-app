package database

import "time"

// One durable submission per workspace/merchant/carrier batch. An uncertain
// submission is never repeated automatically, even after restart/reconnect.
type CODCarrierConfirmation struct {
	AccountID string `gorm:"type:uuid;primaryKey"`
	Merchant  string `gorm:"primaryKey;size:32;uniqueIndex:idx_cod_confirm_merchant_batch"`
	BatchID   string `gorm:"primaryKey;size:32;uniqueIndex:idx_cod_confirm_merchant_batch"`
	Reference string
	ActorID   string
	State     string
	CreatedAt time.Time
	UpdatedAt time.Time
}
