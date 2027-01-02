package database

import "time"

type AnousithConnection struct {
	AccountID                 string `gorm:"type:uuid;primaryKey"`
	Merchant                  string `json:"-"`
	Ciphertext                []byte `json:"-"`
	Revision                  string `json:"-"`
	ExpiresAt                 time.Time
	DirectoryRefreshAttemptAt *time.Time `json:"-"`
	UpdatedAt                 time.Time
}

type AnousithShipment struct {
	AccountID     string `gorm:"type:uuid;primaryKey;uniqueIndex:idx_ans_tracking"`
	OrderID       string `gorm:"type:uuid;primaryKey"`
	Tracking      string `gorm:"uniqueIndex:idx_ans_tracking"`
	Merchant      string `json:"-"`
	CarrierStatus string
	// 0: forward delivery; 1: return. Nil: legacy or incomplete evidence.
	CompletionDirection *int
	NextCheckAt         *time.Time `gorm:"index"`
	UpdatedAt           time.Time
}

// Keep provider cooldowns independent from disconnect and credential rotation.
type AnousithCooldown struct {
	AccountID    string `gorm:"type:uuid;primaryKey"`
	RetryAt      time.Time
	LocalBackoff bool
}

// A revision change makes the previous merchant's directory unusable.
type AnousithDirectory struct {
	AccountID string `gorm:"type:uuid;primaryKey"`
	Revision  string
	Data      []byte
	Expires   time.Time
}

// AnousithInbox stores the last complete explicitly refreshed carrier window.
// Never an order or stock movement. Revision prevents reuse after reconnect.
type AnousithInbox struct {
	AccountID string `gorm:"type:uuid;primaryKey"`
	Revision  string
	From      string
	Through   string
	Data      []byte
	FetchedAt time.Time
}

// History scan checkpoints are distinct from sales and rolling date windows.
type AnousithHistory struct {
	AccountID string `gorm:"type:uuid;primaryKey"`
	Revision  string
	ScanID    string
	State     string
	Total     int
	Offset    int `gorm:"column:scan_offset"`
	Manifest  []byte
	StartedAt time.Time
	UpdatedAt time.Time
}
