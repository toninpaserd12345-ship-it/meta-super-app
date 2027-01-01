package database

import "time"

// A reply claim is durable across processes and deployments. Unknown outcomes
// deliberately remain blocked until reconciled, rather than sending twice.
type MetaCommentModel struct {
	AccountID         string `gorm:"type:uuid;primaryKey;index:idx_meta_comment_inbox,priority:1"`
	PageID            string `gorm:"size:255;primaryKey"`
	CommentID         string `gorm:"size:255;primaryKey"`
	PageName          string
	PostID            string `gorm:"size:255;not null"`
	SenderID          string `gorm:"size:255;not null"`
	SenderName        string
	Message           string `gorm:"type:text"`
	CommentAt         *time.Time
	ReceivedAt        time.Time `gorm:"not null;index:idx_meta_comment_inbox,priority:2,sort:desc"`
	PublicState       string    `gorm:"size:20;not null;default:pending"`
	PrivateState      string    `gorm:"size:20;not null;default:pending"`
	PublicReplyID     string
	PrivateReplyID    string
	PublicDiagnostic  CommentDiagnostic `gorm:"embedded;embeddedPrefix:public_diag_"`
	PrivateDiagnostic CommentDiagnostic `gorm:"embedded;embeddedPrefix:private_diag_"`
}

// Persist only an allowlisted reason, numeric provider codes and timestamp.
type CommentDiagnostic struct {
	Issue       string `gorm:"size:40"`
	MetaCode    int
	MetaSubcode int
	HTTPStatus  int
	AttemptedAt *time.Time
}

// Verified ad creative story mapping, scoped to its workspace. It is a cache,
// not an authorization to send; the current active rule and page are checked.
type MetaAdPostBinding struct {
	AccountID  string `gorm:"type:uuid;primaryKey;index:idx_comment_story,priority:1"`
	AdID       string `gorm:"size:255;primaryKey"`
	PageID     string `gorm:"size:255;index:idx_comment_story,priority:2"`
	PostID     string `gorm:"size:255;index:idx_comment_story,priority:3"`
	CampaignID string `gorm:"size:255;index"`
	AdSetID    string `gorm:"size:255"`
	VerifiedAt time.Time
}
