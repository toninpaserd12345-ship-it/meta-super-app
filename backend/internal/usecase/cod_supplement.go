package usecase

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CODSupplementInput struct {
	Reference    string `json:"reference"`
	Source       string `json:"source"`
	AdvanceID    string `json:"advanceId"`
	Tracking     string `json:"tracking"`
	EvidenceNote string `json:"evidenceNote"`
	GrossLAK     int64  `json:"grossLak"`
	FreightLAK   int64  `json:"freightLak"`
	FeeLAK       int64  `json:"feeLak"`
}

// Called only inside the workspace-serialized remittance transaction.
// Owner attestation is explicit until provider funding-source API is available.
func applyCODSupplements(tx *gorm.DB, a string, in CODRemittanceInput, batch *db.CODRemittanceBatch) error {
	if in.Provider != "Anousith Express" {
		return ErrRemittance
	}
	var session db.AnousithConnection
	if e := tx.Where("account_id=? AND merchant<>''", a).Take(&session).Error; e != nil {
		return ErrRemittanceConflict
	}
	lines := make([]MixedCODLine, 0, len(in.Items)+len(in.Supplemental))
	for _, x := range in.Items {
		lines = append(lines, MixedCODLine{Reference: "order:" + x.OrderID, Source: CODCustomerFunds, OrderID: x.OrderID, GrossLAK: x.GrossLAK, FreightLAK: x.FreightLAK, FeeLAK: x.FeeLAK, NetLAK: x.GrossLAK - x.FreightLAK - x.FeeLAK})
	}
	balances := map[string]int64{}
	seenExternal := map[string]bool{}
	batch.Supplemental = []db.CODSupplementLine{}
	for _, x := range in.Supplemental {
		x.Reference = strings.TrimSpace(x.Reference)
		x.Tracking = strings.TrimSpace(x.Tracking)
		x.EvidenceNote = strings.TrimSpace(x.EvidenceNote)
		if x.GrossLAK <= 0 || x.GrossLAK > 1e11 || x.FreightLAK < 0 || x.FreightLAK > x.GrossLAK || x.FeeLAK < 0 || x.FeeLAK > x.GrossLAK-x.FreightLAK || x.Reference == "" || len(x.Reference) > 120 || strings.HasPrefix(x.Reference, "order:") || !numericHistoryTracking.MatchString(x.Tracking) || x.EvidenceNote == "" || len(x.EvidenceNote) > 500 {
			return ErrRemittance
		}
		var prior int64
		if e := tx.Model(&db.CODSupplementLine{}).Where("account_id=? AND provider=? AND reference=?", a, in.Provider, x.Reference).Count(&prior).Error; e != nil {
			return e
		}
		if prior > 0 {
			return ErrRemittanceConflict
		}
		var advanceID *string
		switch x.Source {
		case CODAdvanceRecovery:
			if _, e := uuid.Parse(x.AdvanceID); e != nil {
				return ErrRemittance
			}
			var advance db.CODAdvance
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=? AND provider=? AND merchant=? AND tracking=?", a, x.AdvanceID, in.Provider, session.Merchant, x.Tracking).Take(&advance).Error; e != nil || advance.OccurredAt.After(batch.TransferredAt) {
				return ErrRemittanceConflict
			}
			balances[advance.ID] = advance.GrossLAK - advance.RecoveredLAK
			advanceID = &advance.ID
		case CODExternalFunds:
			if seenExternal[x.Tracking] {
				return ErrRemittanceConflict
			}
			seenExternal[x.Tracking] = true
			var used int64
			if e := tx.Model(&db.CODSupplementLine{}).Where("account_id=? AND provider=? AND tracking=? AND source=?", a, in.Provider, x.Tracking, CODExternalFunds).Count(&used).Error; e != nil {
				return e
			}
			if used > 0 {
				return ErrRemittanceConflict
			}
			if x.AdvanceID != "" {
				return ErrRemittance
			}
			var snap db.CarrierParcelSnapshot
			if e := tx.Where("account_id=? AND provider=? AND merchant=? AND tracking=?", a, in.Provider, session.Merchant, x.Tracking).Take(&snap).Error; e != nil || snap.Revision != session.Revision || snap.LastSeenAt.Before(time.Now().Add(-24*time.Hour)) {
				return ErrRemittanceConflict
			}
			var row carrier.MerchantParcel
			if json.Unmarshal(snap.Data, &row) != nil || row.ID.String() != snap.ParcelID || row.TrackingID != x.Tracking || row.Customer.ID.String() != session.Merchant || row.RequestedOnly || row.StatusOnly || row.ItemStatus != "COMPLETED" || row.IsCOD.String() != "1" || row.InvalidMonetaryFields || row.ItemValueKIP == nil || x.GrossLAK != *row.ItemValueKIP || (row.ItemValueTHB != nil && *row.ItemValueTHB != 0) || (row.ItemValueUSD != nil && *row.ItemValueUSD != 0) {
				return ErrRemittanceConflict
			}
			for _, q := range []*gorm.DB{
				tx.Model(&db.OrderModel{}).Where("account_id=? AND delivery_tracking=?", a, x.Tracking),
				tx.Model(&db.AnousithShipment{}).Where("account_id=? AND tracking=?", a, x.Tracking),
				tx.Model(&db.CarrierRedispatch{}).Where("account_id=? AND tracking=?", a, x.Tracking),
			} {
				var n int64
				if e := q.Count(&n).Error; e != nil {
					return e
				}
				if n > 0 {
					return ErrRemittanceConflict
				}
			}
		default:
			return ErrRemittance
		}
		lines = append(lines, MixedCODLine{Reference: x.Reference, Source: x.Source, AdvanceID: x.AdvanceID, GrossLAK: x.GrossLAK, FreightLAK: x.FreightLAK, FeeLAK: x.FeeLAK, NetLAK: x.GrossLAK - x.FreightLAK - x.FeeLAK})
		batch.Supplemental = append(batch.Supplemental, db.CODSupplementLine{ID: uuid.NewString(), BatchID: batch.ID, AccountID: a, Provider: in.Provider, Reference: x.Reference, Source: x.Source, AdvanceID: advanceID, Tracking: x.Tracking, EvidenceNote: x.EvidenceNote, GrossLAK: x.GrossLAK, FreightLAK: x.FreightLAK, FeeLAK: x.FeeLAK, NetLAK: x.GrossLAK - x.FreightLAK - x.FeeLAK})
	}
	t, e := ValidateMixedCOD(in.NetLAK, lines, balances)
	if e != nil {
		return ErrRemittance
	}
	batch.AdvanceGrossLAK = t.AdvanceGrossLAK
	batch.AdvanceNetLAK = t.AdvanceNetLAK
	batch.AdvanceDeductionsLAK = t.AdvanceDeductionsLAK
	batch.ExternalNetLAK = t.ExternalNetLAK
	for _, x := range batch.Supplemental {
		if x.AdvanceID != nil {
			result := tx.Model(&db.CODAdvance{}).Where("account_id=? AND id=? AND recovered_lak+?<=gross_lak", a, *x.AdvanceID, x.GrossLAK).Update("recovered_lak", gorm.Expr("recovered_lak+?", x.GrossLAK))
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				return ErrRemittanceConflict
			}
		}
	}
	return nil
}
