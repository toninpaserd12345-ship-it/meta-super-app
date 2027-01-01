package database

import "time"

// Immutable, tenant-scoped item history; no customer PII or payment credentials.
type OrderItemAmendment struct {
	ID          string    `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID   string    `gorm:"type:uuid;index" json:"-"`
	OrderID     string    `gorm:"type:uuid;index" json:"orderId"`
	ActorID     string    `gorm:"size:100" json:"actorId"`
	BeforeItems string    `gorm:"type:text" json:"-"`
	AfterItems  string    `gorm:"type:text" json:"-"`
	BeforeTotal float64   `gorm:"type:decimal(18,2)" json:"beforeTotal"`
	AfterTotal  float64   `gorm:"type:decimal(18,2)" json:"afterTotal"`
	CreatedAt   time.Time `json:"createdAt"`
}
