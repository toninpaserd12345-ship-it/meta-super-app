package database

import "time"

// Owner-recorded bank evidence; this is accounting only, never a transfer.
type CODRemittanceBatch struct {
	ID                   string              `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID            string              `gorm:"type:uuid;uniqueIndex:idx_cod_batch_ref;uniqueIndex:idx_cod_bank_ref" json:"-"`
	Provider             string              `gorm:"size:100;uniqueIndex:idx_cod_batch_ref" json:"provider"`
	Reference            string              `gorm:"size:120;uniqueIndex:idx_cod_batch_ref" json:"reference"`
	BankReference        string              `gorm:"size:120;uniqueIndex:idx_cod_bank_ref" json:"bankReference"`
	TransferredAt        time.Time           `json:"transferredAt"`
	GrossLAK             int64               `json:"grossLak"`
	FreightLAK           int64               `json:"freightLak"`
	FeeLAK               int64               `json:"feeLak"`
	NetLAK               int64               `json:"netLak"`
	Fingerprint          string              `json:"-"`
	CreatorID            string              `json:"creatorId"`
	CreatedAt            time.Time           `json:"createdAt"`
	BankNetLAK           int64               `json:"bankNetLak"`
	AdvanceGrossLAK      int64               `json:"advanceGrossLak"`
	AdvanceNetLAK        int64               `json:"advanceNetLak"`
	AdvanceDeductionsLAK int64               `json:"advanceDeductionsLak"`
	ExternalNetLAK       int64               `json:"externalNetLak"`
	Supplemental         []CODSupplementLine `gorm:"foreignKey:BatchID" json:"supplemental"`
	Lines                []CODRemittanceLine `gorm:"foreignKey:BatchID" json:"lines"`
}
type CODRemittanceLine struct {
	BatchID    string `gorm:"type:uuid;primaryKey" json:"batchId"`
	OrderID    string `gorm:"type:uuid;primaryKey;index:idx_cod_account_order" json:"orderId"`
	AccountID  string `gorm:"type:uuid;index:idx_cod_account_order" json:"-"`
	GrossLAK   int64  `json:"grossLak"`
	FreightLAK int64  `json:"freightLak"`
	FeeLAK     int64  `json:"feeLak"`
	NetLAK     int64  `json:"netLak"`
}

// An owner-attested actual advance outflow, not an instruction to pay the carrier.
type CODAdvance struct {
	ID           string    `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID    string    `gorm:"type:uuid;uniqueIndex:idx_advance_ref;index" json:"-"`
	Reference    string    `gorm:"size:120;uniqueIndex:idx_advance_ref" json:"reference"`
	OrderID      string    `gorm:"type:uuid;index" json:"orderId"`
	Provider     string    `gorm:"size:100" json:"provider"`
	Merchant     string    `json:"-"`
	Tracking     string    `json:"tracking"`
	GrossLAK     int64     `json:"grossLak"`
	RecoveredLAK int64     `json:"recoveredLak"`
	OccurredAt   time.Time `json:"occurredAt"`
	EvidenceNote string    `gorm:"size:500" json:"evidenceNote"`
	CreatorID    string    `json:"creatorId"`
	Fingerprint  string    `json:"-"`
	CreatedAt    time.Time `json:"createdAt"`
}

// Non-sale components of the same bank receipt. Provider reference unique
// within account and provider; immutable and never used as an order receipt.
type CODSupplementLine struct {
	ID           string  `gorm:"type:uuid;primaryKey" json:"id"`
	BatchID      string  `gorm:"type:uuid;index" json:"batchId"`
	AccountID    string  `gorm:"type:uuid;uniqueIndex:idx_cod_supplement_ref" json:"-"`
	Provider     string  `gorm:"size:100;uniqueIndex:idx_cod_supplement_ref" json:"provider"`
	Reference    string  `gorm:"size:120;uniqueIndex:idx_cod_supplement_ref" json:"reference"`
	Source       string  `gorm:"size:30" json:"source"`
	AdvanceID    *string `gorm:"type:uuid;index" json:"advanceId,omitempty"`
	Tracking     string  `json:"tracking"`
	EvidenceNote string  `gorm:"size:500" json:"evidenceNote"`
	GrossLAK     int64   `json:"grossLak"`
	FreightLAK   int64   `json:"freightLak"`
	FeeLAK       int64   `json:"feeLak"`
	NetLAK       int64   `json:"netLak"`
}
