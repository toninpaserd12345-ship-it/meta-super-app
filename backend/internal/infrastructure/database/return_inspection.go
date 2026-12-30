package database

import "time"

// Physical inspection is separate from carrier return status. Only sellable
// units go back to available stock.
type ReturnInspection struct {
	ID          string                 `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID   string                 `gorm:"type:uuid;index;uniqueIndex:idx_return_key" json:"-"`
	RequestKey  string                 `gorm:"type:uuid;uniqueIndex:idx_return_key" json:"-"`
	OrderID     string                 `gorm:"type:uuid;index" json:"orderId"`
	ActorID     string                 `json:"actorId"`
	Note        string                 `json:"note"`
	Fingerprint string                 `json:"-"`
	CreatedAt   time.Time              `json:"createdAt"`
	Items       []ReturnInspectionItem `gorm:"foreignKey:InspectionID" json:"items"`
}
type ReturnInspectionItem struct {
	InspectionID string `gorm:"type:uuid;primaryKey" json:"inspectionId"`
	OrderItemID  string `gorm:"type:uuid;primaryKey;index:idx_return_item" json:"orderItemId"`
	AccountID    string `gorm:"type:uuid;index:idx_return_item" json:"-"`
	Sellable     int    `json:"sellable"`
	Damaged      int    `json:"damaged"`
	Lost         int    `json:"lost"`
}
