package database

import "time"

type WorkspaceAuditEvent struct {
	ID        string    `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID string    `gorm:"type:uuid;index" json:"-"`
	ActorID   string    `gorm:"size:100;index" json:"actorId"`
	Action    string    `gorm:"size:80" json:"action"`
	TargetID  string    `gorm:"size:120" json:"targetId"`
	Detail    string    `gorm:"size:300" json:"detail"`
	CreatedAt time.Time `gorm:"index" json:"createdAt"`
}
