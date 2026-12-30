package database

import "time"

type StockTransfer struct {
	ID            string    `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID     string    `gorm:"type:uuid;uniqueIndex:idx_transfer_req" json:"-"`
	RequestKey    string    `gorm:"type:uuid;uniqueIndex:idx_transfer_req" json:"-"`
	ProductID     string    `gorm:"type:uuid" json:"productId"`
	SourceID      string    `gorm:"type:uuid" json:"sourceId"`
	DestinationID string    `gorm:"type:uuid" json:"destinationId"`
	Color         string    `json:"color"`
	Size          string    `json:"size"`
	Quantity      int64     `json:"quantity"`
	Note          string    `json:"note"`
	ActorID       string    `json:"actorId"`
	Fingerprint   string    `json:"-"`
	CreatedAt     time.Time `json:"createdAt"`
}
