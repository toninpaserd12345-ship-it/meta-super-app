package database

import "time"

// Evidence association only. This is not a sale, payment, carrier booking,
// cancellation, or warehouse movement. Original shipment tracking is immutable.
type CarrierRedispatch struct {
	AssociationKind      string                  `gorm:"size:24" json:"associationKind,omitempty"`
	ID                   string                  `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID            string                  `gorm:"type:uuid;uniqueIndex:idx_redispatch_tracking;index" json:"-"`
	Merchant             string                  `gorm:"size:120;uniqueIndex:idx_redispatch_tracking" json:"-"`
	Tracking             string                  `gorm:"size:120;uniqueIndex:idx_redispatch_tracking" json:"tracking"`
	ParcelID             string                  `gorm:"size:120" json:"parcelId"`
	OrderID              string                  `gorm:"type:uuid;index" json:"orderId"`
	ParentTracking       string                  `gorm:"size:120" json:"parentTracking"`
	ReceiverName         string                  `json:"receiverName"`
	ReceiverPhone        string                  `json:"receiverPhone"`
	DestinationBranch    string                  `json:"destinationBranch"`
	CurrentBranch        string                  `json:"currentBranch,omitempty"`
	CurrentBranchAddress string                  `json:"currentBranchAddress,omitempty"`
	RouteObservedAt      *time.Time              `json:"routeObservedAt,omitempty"`
	DestinationAddress   string                  `json:"destinationAddress"`
	CurrentStatus        string                  `json:"currentStatus,omitempty"`
	CurrentFulfillment   string                  `json:"currentFulfillment,omitempty"`
	LastCheckedAt        *time.Time              `json:"lastCheckedAt,omitempty"`
	NextCheckAt          *time.Time              `gorm:"index" json:"-"`
	Status               string                  `json:"status"`
	ObservedAt           time.Time               `json:"observedAt"`
	ActorID              string                  `json:"actorId"`
	Fingerprint          string                  `json:"-"`
	CreatedAt            time.Time               `json:"createdAt"`
	Items                []CarrierRedispatchItem `gorm:"foreignKey:RedispatchID" json:"items"`
}
type CarrierRedispatchItem struct {
	RedispatchID string `gorm:"type:uuid;primaryKey" json:"redispatchId"`
	OrderItemID  string `gorm:"type:uuid;primaryKey;index:idx_redispatch_item" json:"orderItemId"`
	AccountID    string `gorm:"type:uuid;index:idx_redispatch_item" json:"-"`
	Quantity     int    `json:"quantity"`
}
