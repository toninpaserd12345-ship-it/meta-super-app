package database

import "time"

// Owner-recorded bank evidence; this is accounting only, never a transfer.
type CODRemittanceBatch struct {
	ID            string              `gorm:"type:uuid;primaryKey" json:"id"`
	AccountID     string              `gorm:"type:uuid;uniqueIndex:idx_cod_batch_ref;uniqueIndex:idx_cod_bank_ref" json:"-"`
	Provider      string              `gorm:"size:100;uniqueIndex:idx_cod_batch_ref" json:"provider"`
	Reference     string              `gorm:"size:120;uniqueIndex:idx_cod_batch_ref" json:"reference"`
	BankReference string              `gorm:"size:120;uniqueIndex:idx_cod_bank_ref" json:"bankReference"`
	TransferredAt time.Time           `json:"transferredAt"`
	GrossLAK      int64               `json:"grossLak"`
	FreightLAK    int64               `json:"freightLak"`
	FeeLAK        int64               `json:"feeLak"`
	NetLAK        int64               `json:"netLak"`
	Fingerprint   string              `json:"-"`
	CreatorID     string              `json:"creatorId"`
	CreatedAt     time.Time           `json:"createdAt"`
	Lines         []CODRemittanceLine `gorm:"foreignKey:BatchID" json:"lines"`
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
