package database

import "time"

// Manually confirmed route evidence. Original Packdee destination and the
// original association stay immutable; this table records carrier changes.
type CarrierRouteSync struct {
	ID                 string    `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID          string    `gorm:"type:uuid;index:idx_route_history" json:"-"`
	OrderID            string    `gorm:"type:uuid;index:idx_route_history" json:"orderId"`
	Merchant           string    `json:"-"`
	Tracking           string    `gorm:"size:120;index:idx_route_history" json:"tracking"`
	ParcelID           string    `gorm:"size:120" json:"parcelId"`
	PreviousBranch     string    `json:"previousBranch"`
	PreviousAddress    string    `json:"previousAddress"`
	DestinationBranch  string    `json:"destinationBranch"`
	DestinationAddress string    `json:"destinationAddress"`
	ObservedAt         time.Time `json:"observedAt"`
	ActorID            string    `json:"actorId"`
	CreatedAt          time.Time `json:"createdAt"`
}
