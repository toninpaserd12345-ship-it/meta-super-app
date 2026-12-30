package database

import "time"

// Provider-originated parcel is independent of an internal sale. This
// durable ledger is not an order, receivable, payment, or stock movement.
type CarrierParcelSnapshot struct {
	AccountID     string `gorm:"type:uuid;primaryKey;uniqueIndex:idx_provider_tracking"`
	Provider      string `gorm:"size:80;primaryKey;uniqueIndex:idx_provider_tracking"`
	Merchant      string `gorm:"size:120;primaryKey;uniqueIndex:idx_provider_tracking" json:"-"`
	ParcelID      string `gorm:"size:120;primaryKey"`
	Tracking      string `gorm:"size:120;uniqueIndex:idx_provider_tracking"`
	ReceiverPhone string `gorm:"size:50;index"`
	Data          []byte
	Revision      string
	LastSeenAt    time.Time
}
