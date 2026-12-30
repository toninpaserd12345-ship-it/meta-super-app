package database

import "time"

// Immutable owner-recorded cash evidence. Minor units are LAK whole kip,
// USD/THB cents. COD remittance batches use their own ledger.
type MoneyEvent struct {
	ID          string    `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID   string    `gorm:"type:uuid;uniqueIndex:idx_money_reference;index" json:"-"`
	Kind        string    `gorm:"size:20;uniqueIndex:idx_money_reference" json:"kind"`
	Reference   string    `gorm:"size:120;uniqueIndex:idx_money_reference" json:"reference"`
	OrderID     *string   `gorm:"type:uuid;index" json:"orderId,omitempty"`
	Category    string    `gorm:"size:40" json:"category"`
	Method      string    `gorm:"size:20" json:"method"`
	Currency    string    `gorm:"size:3" json:"currency"`
	AmountMinor int64     `json:"amountMinor"`
	OccurredAt  time.Time `gorm:"index" json:"occurredAt"`
	Note        string    `gorm:"size:500" json:"note"`
	CreatorID   string    `json:"creatorId"`
	Fingerprint string    `json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
}
