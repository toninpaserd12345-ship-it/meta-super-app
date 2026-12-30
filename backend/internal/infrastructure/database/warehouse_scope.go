package database

import "time"

// WarehouseScopePolicy is attached to a membership, so removing a membership
// removes its policy and a later invite starts with the existing default.
type WarehouseScopePolicy struct {
	MembershipID string          `gorm:"type:uuid;primaryKey"`
	Membership   MembershipModel `gorm:"foreignKey:MembershipID;constraint:OnDelete:CASCADE"`
	WarehouseIDs []string        `gorm:"serializer:json;type:text;not null"`
	UpdatedAt    time.Time
}
