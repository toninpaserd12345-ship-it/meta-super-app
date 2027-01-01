package database

import "time"

// ProductShare is a deliberately separate, approved public projection. No
// internal product fields are serialized by the public endpoint.
type ProductShare struct {
	ProductID   string        `gorm:"type:uuid;primaryKey"`
	Product     *ProductModel `gorm:"foreignKey:ProductID;constraint:OnDelete:CASCADE" json:"-"`
	AccountID   string        `gorm:"type:uuid;index;not null"`
	Token       string        `gorm:"size:64;uniqueIndex;not null"`
	TokenHash   string        `gorm:"size:64;uniqueIndex;not null"`
	Title       string        `gorm:"size:120;not null"`
	PriceText   string        `gorm:"size:80"`
	Description string        `gorm:"size:1000"`
	ImageURL    string        `gorm:"size:1000"`
	ExpiresAt   time.Time     `gorm:"not null"`
	RevokedAt   *time.Time
}
