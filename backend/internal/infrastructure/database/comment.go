package database

import "time"

// A reply claim is durable across processes and deployments. Unknown outcomes
// deliberately remain blocked until reconciled, rather than sending twice.
type MetaCommentModel struct {
	AccountID      string `gorm:"type:uuid;primaryKey;index:idx_meta_comment_inbox,priority:1"`
	PageID         string `gorm:"size:255;primaryKey"`
	CommentID      string `gorm:"size:255;primaryKey"`
	PageName       string
	PostID         string `gorm:"size:255;not null"`
	SenderID       string `gorm:"size:255;not null"`
	SenderName     string
	Message        string `gorm:"type:text"`
	CommentAt      *time.Time
	ReceivedAt     time.Time `gorm:"not null;index:idx_meta_comment_inbox,priority:2,sort:desc"`
	PublicState    string    `gorm:"size:20;not null;default:pending"`
	PrivateState   string    `gorm:"size:20;not null;default:pending"`
	PublicReplyID  string
	PrivateReplyID string
}
