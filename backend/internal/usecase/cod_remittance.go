package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrRemittance = errors.New("invalid COD remittance evidence")
var ErrRemittanceConflict = errors.New("remittance reference or order conflicts; reconcile before recording")

type CODRemittanceItem struct {
	OrderID    string `json:"orderId"`
	GrossLAK   int64  `json:"grossLak"`
	FreightLAK int64  `json:"freightLak"`
	FeeLAK     int64  `json:"feeLak"`
}
type CODRemittanceInput struct {
	Provider      string               `json:"provider"`
	Reference     string               `json:"reference"`
	BankReference string               `json:"bankReference"`
	TransferDate  string               `json:"transferDate"`
	NetLAK        int64                `json:"netLak"`
	Confirmed     bool                 `json:"confirmed"`
	Items         []CODRemittanceItem  `json:"items"`
	Supplemental  []CODSupplementInput `json:"supplemental,omitempty"`
}

// Reconcile a bank receipt against carrier parcel/order amounts. A carrier
// summary alone cannot call this; owner must confirm exact received funds.
// Integer LAK and a distinct batch ledger avoid treating gross COD as cash.
func (u *Orders) RecordCODRemittance(ctx context.Context, a, user string, in CODRemittanceInput) (db.CODRemittanceBatch, error) {
	out := db.CODRemittanceBatch{}
	in.Provider = strings.TrimSpace(in.Provider)
	in.Reference = strings.TrimSpace(in.Reference)
	in.BankReference = strings.TrimSpace(in.BankReference)
	if a == "" || user == "" || !in.Confirmed || in.Provider == "" || len(in.Provider) > 100 || in.Reference == "" || len(in.Reference) > 120 || in.BankReference == "" || len(in.BankReference) > 120 || len(in.Items)+len(in.Supplemental) == 0 || len(in.Items)+len(in.Supplemental) > 100 || in.NetLAK <= 0 || in.NetLAK > 1e13 {
		return out, ErrRemittance
	}
	zone := time.FixedZone("ICT", 7*3600)
	at, e := time.ParseInLocation(time.DateOnly, in.TransferDate, zone)
	if e != nil || at.After(time.Now().In(zone)) {
		return out, ErrRemittance
	}
	sort.Slice(in.Items, func(i, j int) bool { return in.Items[i].OrderID < in.Items[j].OrderID })
	var gross, freight, fees int64
	for i, item := range in.Items {
		if _, e = uuid.Parse(item.OrderID); e != nil || i > 0 && item.OrderID == in.Items[i-1].OrderID || item.GrossLAK <= 0 || item.GrossLAK > 1e11 || item.FreightLAK < 0 || item.FreightLAK > item.GrossLAK || item.FeeLAK < 0 || item.FeeLAK > item.GrossLAK-item.FreightLAK {
			return out, ErrRemittance
		}
		gross += item.GrossLAK
		freight += item.FreightLAK
		fees += item.FeeLAK
	}
	if len(in.Supplemental) == 0 && gross-freight-fees != in.NetLAK {
		return out, ErrRemittance
	}
	sort.Slice(in.Supplemental, func(i, j int) bool { return in.Supplemental[i].Reference < in.Supplemental[j].Reference })
	data, _ := json.Marshal(in)
	sum := sha256.Sum256(data)
	fingerprint := hex.EncodeToString(sum[:])
	e = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize per workspace; retries return original immutable batch only
		// when all evidence and amounts match exactly.
		for _, key := range []string{"money-event:" + a, "cod-remittance:" + a} {
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", key).Error; e != nil {
				return e
			}
		}
		var prior db.CODRemittanceBatch
		err := tx.Preload("Lines", "account_id=?", a).Preload("Supplemental", "account_id=?", a).Where("account_id=? AND provider=? AND reference=?", a, in.Provider, in.Reference).Take(&prior).Error
		if err == nil {
			if prior.Fingerprint != fingerprint {
				return ErrRemittanceConflict
			}
			out = prior
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if e := openCashDate(tx, a, in.TransferDate); e != nil {
			return e
		}
		var count int64
		if e := tx.Model(&db.CODRemittanceBatch{}).Where("account_id=? AND bank_reference=?", a, in.BankReference).Count(&count).Error; e != nil {
			return e
		}
		if count != 0 {
			return ErrRemittanceConflict
		}
		if e := tx.Model(&db.CODAdvance{}).Where("account_id=? AND reference=?", a, in.BankReference).Count(&count).Error; e != nil {
			return e
		}
		if count != 0 {
			return ErrRemittanceConflict
		}
		if e := tx.Model(&db.MoneyEvent{}).Where("account_id=? AND reference=?", a, in.BankReference).Count(&count).Error; e != nil {
			return e
		}
		if count != 0 {
			return ErrRemittanceConflict
		}
		out = db.CODRemittanceBatch{ID: uuid.NewString(), AccountID: a, Provider: in.Provider, Reference: in.Reference, BankReference: in.BankReference, TransferredAt: at, GrossLAK: gross, FreightLAK: freight, FeeLAK: fees, NetLAK: gross - freight - fees, BankNetLAK: in.NetLAK, Fingerprint: fingerprint, CreatorID: user, Lines: []db.CODRemittanceLine{}}
		if len(in.Supplemental) > 0 {
			if e := applyCODSupplements(tx, a, in, &out); e != nil {
				return e
			}
		}
		for _, item := range in.Items {
			var o db.OrderModel
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, item.OrderID).Take(&o).Error; e != nil {
				return ErrRemittanceConflict
			}
			if !o.IsCOD || o.Currency != "LAK" || o.DeliveryCourier != in.Provider || o.FulfillmentStatus != "delivered" || o.PaymentStatus == "refunded" || o.CODAmount <= 0 || o.CODAmount != math.Trunc(o.CODAmount) || o.CODAmount > 1e11 {
				return ErrRemittanceConflict
			}
			var advances int64
			if e := tx.Model(&db.CODAdvance{}).Where("account_id=? AND order_id=?", a, o.ID).Count(&advances).Error; e != nil {
				return e
			}
			if advances > 0 {
				return ErrRemittanceConflict
			}
			if len(in.Supplemental) > 0 && in.Provider == "Anousith Express" {
				var shipment db.AnousithShipment
				if e := tx.Where("account_id=? AND order_id=?", a, o.ID).Take(&shipment).Error; e != nil || o.CarrierSubmittedAt == nil || o.CarrierSyncState != "synced" || shipment.Tracking != o.DeliveryTracking || shipment.Merchant != o.CarrierMerchant || shipment.CarrierStatus != o.CarrierTrackingStatus || shipment.CarrierStatus != "COMPLETED" {
					return ErrRemittanceConflict
				}
			}
			var already int64
			if e := tx.Model(&db.CODRemittanceLine{}).Where("account_id=? AND order_id=?", a, o.ID).Select("COALESCE(SUM(gross_lak),0)").Scan(&already).Error; e != nil {
				return e
			}
			if already+item.GrossLAK > int64(o.CODAmount) {
				return ErrRemittanceConflict
			}
			next := "partial"
			if already+item.GrossLAK == int64(o.CODAmount) {
				next = "settled"
			}
			if e := tx.Model(&o).Updates(map[string]any{"cod_transfer_status": next, "cod_recorded_gross_lak": already + item.GrossLAK, "cod_recorded_net_lak": gorm.Expr("COALESCE(cod_recorded_net_lak,0) + ?", item.GrossLAK-item.FreightLAK-item.FeeLAK)}).Error; e != nil {
				return e
			}
			out.Lines = append(out.Lines, db.CODRemittanceLine{BatchID: out.ID, OrderID: o.ID, AccountID: a, GrossLAK: item.GrossLAK, FreightLAK: item.FreightLAK, FeeLAK: item.FeeLAK, NetLAK: item.GrossLAK - item.FreightLAK - item.FeeLAK})
		}
		return tx.Create(&out).Error
	})
	return out, e
}

func (u *Orders) ListCODRemittances(ctx context.Context, a string) ([]db.CODRemittanceBatch, error) {
	out := []db.CODRemittanceBatch{}
	e := u.db.WithContext(ctx).Where("account_id=?", a).Preload("Lines", "account_id=?", a).Preload("Supplemental", "account_id=?", a).Order("transferred_at DESC, created_at DESC").Limit(100).Find(&out).Error
	return out, e
}
