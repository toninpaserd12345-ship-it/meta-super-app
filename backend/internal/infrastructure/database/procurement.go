package database

import "time"

type Supplier struct {
	ID        string    `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID string    `gorm:"type:uuid;index;not null" json:"-"`
	Name      string    `json:"name"`
	Phone     string    `json:"phone"`
	Note      string    `json:"note"`
	Archived  bool      `json:"archived"`
	CreatedAt time.Time `json:"createdAt"`
}

type Purchase struct {
	ID                string          `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID         string          `gorm:"type:uuid;index;uniqueIndex:purchase_create_key;not null" json:"-"`
	CreateRequestKey  *string         `gorm:"size:100;uniqueIndex:purchase_create_key" json:"requestKey,omitempty"`
	CreateFingerprint string          `gorm:"size:64" json:"-"`
	SupplierID        string          `gorm:"type:uuid;not null" json:"supplierId"`
	WarehouseID       string          `gorm:"type:uuid;not null" json:"warehouseId"`
	Currency          string          `json:"currency"`
	Reference         string          `json:"reference"`
	Document          string          `json:"document"`
	PurchaseDate      string          `json:"purchaseDate"`
	DueDate           string          `json:"dueDate"`
	SupplierCredit    int64           `json:"supplierCredit"`
	Status            string          `json:"status"`
	ActorID           string          `json:"actorId"`
	Freight           int64           `json:"freight"`
	Duty              int64           `json:"duty"`
	Discount          int64           `json:"discount"`
	Total             int64           `json:"total"`
	ReceivedCost      int64           `json:"receivedCost"`
	Paid              int64           `json:"paid"`
	Items             []PurchaseItem  `gorm:"foreignKey:PurchaseID" json:"items"`
	Events            []PurchaseEvent `gorm:"foreignKey:PurchaseID" json:"events,omitempty"`
	CreatedAt         time.Time       `json:"createdAt"`
}

type PurchaseItem struct {
	ID          string `gorm:"type:uuid;primaryKey" json:"id"`
	PurchaseID  string `gorm:"type:uuid;index;not null" json:"-"`
	ProductID   string `gorm:"type:uuid;not null" json:"productId"`
	Color       string `json:"color"`
	Size        string `json:"size"`
	Quantity    int64  `json:"quantity"`
	Returned    int64  `json:"returned"`
	Received    int64  `json:"received"`
	UnitCost    int64  `json:"unitCost"`
	LandedTotal int64  `json:"landedTotal"`
}

type PurchaseEvent struct {
	ID            string    `gorm:"type:uuid;primaryKey" json:"id"`
	PurchaseID    string    `gorm:"type:uuid;uniqueIndex:purchase_request;not null" json:"purchaseId"`
	RequestKey    string    `gorm:"size:100;uniqueIndex:purchase_request;not null" json:"requestKey"`
	ItemID        string    `json:"itemId,omitempty"`
	Kind          string    `json:"kind"`
	Quantity      int64     `json:"quantity"`
	Amount        int64     `json:"amount"`
	MoneyEventID  *string   `gorm:"type:uuid;index" json:"moneyEventId,omitempty"`
	PaymentMethod string    `json:"paymentMethod,omitempty"`
	PaymentDate   string    `json:"paymentDate,omitempty"`
	Credit        int64     `json:"credit,omitempty"`
	Reference     string    `json:"reference"`
	ActorID       string    `json:"actorId"`
	CreatedAt     time.Time `json:"createdAt"`
}

// PurchaseSKUCost is moving-average evidence, reconciled against physical SKU quantity.
type PurchaseSKUCost struct {
	AccountID   string `gorm:"type:uuid;primaryKey"`
	WarehouseID string `gorm:"type:uuid;primaryKey"`
	ProductID   string `gorm:"type:uuid;primaryKey"`
	SKU         string `gorm:"type:text;primaryKey"`
	Currency    string
	Quantity    int64
	CostMinor   int64
	Complete    bool
}

// PurchaseDocumentBlob stays private in the workspace database. Deduplicate
// by content hash; no public media URL or supplier invoice leaks.
type PurchaseDocumentBlob struct {
	AccountID   string `gorm:"type:uuid;primaryKey"`
	SHA256      string `gorm:"size:64;primaryKey"`
	ContentType string `gorm:"size:50"`
	Size        int64
	Data        []byte `json:"-"`
}
type PurchaseDocument struct {
	ID          string    `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID   string    `gorm:"type:uuid;uniqueIndex:purchase_document_hash;index" json:"-"`
	PurchaseID  string    `gorm:"type:uuid;uniqueIndex:purchase_document_hash;index" json:"purchaseId"`
	SHA256      string    `gorm:"size:64;uniqueIndex:purchase_document_hash" json:"-"`
	Filename    string    `gorm:"size:150" json:"filename"`
	ContentType string    `gorm:"size:50" json:"contentType"`
	Size        int64     `json:"size"`
	ActorID     string    `json:"actorId"`
	CreatedAt   time.Time `json:"createdAt"`
}
