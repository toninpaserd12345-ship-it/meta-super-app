package database

import "time"

// Effective dated; order records snapshot the rate at creation.
type StaffCommissionRate struct {
	ID          string    `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID   string    `gorm:"type:uuid;index:idx_staff_commission" json:"-"`
	StaffID     string    `gorm:"type:uuid;index:idx_staff_commission" json:"staffId"`
	BPS         int       `json:"bps"`
	CreatorID   string    `json:"creatorId"`
	EffectiveAt time.Time `gorm:"index:idx_staff_commission" json:"effectiveAt"`
	CreatedAt   time.Time `json:"createdAt"`
}
