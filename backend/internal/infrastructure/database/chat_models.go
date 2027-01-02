package database

import "time"

type ChatMessageModel struct {
	Inbound     bool
	SeqID       uint64    `gorm:"autoIncrement;index:idx_chat_seq;not null"` // Auto-incrementing BigInt for high-performance sequential B-Tree ordering & cursor pagination
	ID          string    `gorm:"type:uuid;primaryKey"`
	MID         string    `gorm:"size:120;index:idx_chat_mid"` // Meta Message ID for deduplication
	ProviderMID string    `gorm:"type:text"`                   // Exact provider receipt, independent of the client attempt ID.
	AccountID   string    `gorm:"type:uuid;index:idx_chat_acc_created,priority:1;not null"`
	PageID      string    `gorm:"size:50;index:idx_chat_thread,priority:1;not null"`
	SenderID    string    `gorm:"size:50;index:idx_chat_thread,priority:2;not null"` // Facebook User ID or WhatsApp Number
	SenderName  string    `gorm:"size:255"`
	SenderPic   string    `gorm:"type:text"`
	Message     string    `gorm:"type:text;not null"`
	Type        string    `gorm:"size:20;not null"` // text, image, video, audio, etc.
	Platform    string    `gorm:"size:20;not null"` // facebook, whatsapp, system (for outgoing)
	Timestamp   string    `gorm:"size:20;not null"`
	CreatedAt   time.Time `gorm:"index:idx_chat_acc_created,priority:2;index:idx_chat_thread,priority:3"`
}

// One durable read watermark per employee and exact conversation.
type ChatReadCursor struct {
	AccountID string    `gorm:"type:uuid;primaryKey" json:"-"`
	ActorID   string    `gorm:"primaryKey;size:80" json:"-"`
	PageID    string    `gorm:"primaryKey;size:50" json:"pageId"`
	SenderID  string    `gorm:"primaryKey;size:50" json:"senderId"`
	SeqID     uint64    `gorm:"not null" json:"seqId"`
	UpdatedAt time.Time `json:"-"`
}

type CheckoutInvite struct {
	CreatedBy                                                                   string
	Token                                                                       string `gorm:"primaryKey;type:uuid"`
	Source                                                                      string `gorm:"uniqueIndex"`
	AccountID, LeadID, PageID, SenderID, AdID, ProductID, WarehouseID, Platform string
	Expires                                                                     time.Time
	Attempted                                                                   bool
}
type InsightSnapshot struct {
	AccountID    string `gorm:"primaryKey"`
	AdAccount    string `gorm:"primaryKey"`
	Period       string `gorm:"primaryKey"`
	Zone         string
	Currency     string
	FX           float64
	VerifiedZero bool
	Data         string
	UpdatedAt    time.Time
}

// Last observed ad accounts; retain historical observations to avoid silently
// losing potentially uncovered spend when access changes.
type AdAccountObservation struct {
	AccountID      string    `gorm:"primaryKey;type:uuid" json:"-"`
	AdAccount      string    `gorm:"primaryKey" json:"adAccount"`
	LastObservedAt time.Time `json:"lastObservedAt"`
}

// FinanceAdPreference stores a shop's selected report accounts and overrides.
// An absent row means all currently visible Meta accounts are previewed.
type FinanceAdPreference struct {
	AccountID     string `gorm:"primaryKey;type:uuid"`
	SelectionJSON string
	UpdatedAt     time.Time
}
