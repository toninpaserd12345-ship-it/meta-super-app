package database

import "time"

// Closed-period evidence (YYYY-MM for months; YYYY-MM-DD for legacy days) is a snapshot of recorded cash, not a bank statement or
// profit and loss account. Later corrections remain separate auditable entries.
type CashDayClose struct {
	AccountID    string    `gorm:"type:uuid;primaryKey" json:"-"`
	BusinessDate string    `gorm:"size:10;primaryKey" json:"businessDate"`
	ActorID      string    `json:"actorId"`
	Note         string    `gorm:"size:500" json:"note"`
	Data         []byte    `json:"-"`
	ClosedAt     time.Time `json:"closedAt"`
}
