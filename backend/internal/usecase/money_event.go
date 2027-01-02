package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrMoneyEvidence = errors.New("invalid cash evidence")
var ErrMoneyConflict = errors.New("cash evidence already exists or exceeds recorded amount")

type MoneyInput struct {
	Kind        string `json:"kind"`
	Reference   string `json:"reference"`
	OrderID     string `json:"orderId"`
	Category    string `json:"category"`
	Method      string `json:"method"`
	Currency    string `json:"currency"`
	AmountMinor int64  `json:"amountMinor"`
	Date        string `json:"date"`
	Note        string `json:"note"`
	Confirmed   bool   `json:"confirmed"`
}

func monetaryScale(currency string) int64 {
	switch currency {
	case "LAK":
		return 1
	case "THB", "USD":
		return 100
	default:
		return 0
	}
}

// Reject unrepresentable POS amounts rather than silently rounding tender.
func validPOSMoney(amount float64, currency string) bool {
	scale := monetaryScale(currency)
	if scale == 0 || math.IsNaN(amount) || math.IsInf(amount, 0) || amount < 0 {
		return false
	}
	raw := amount * float64(scale)
	return raw <= 1e13 && math.Abs(raw-math.Round(raw)) < 0.00001
}
func (u *Orders) RecordMoney(ctx context.Context, a, actor string, in MoneyInput) (db.MoneyEvent, error) {
	out := db.MoneyEvent{}
	in.Reference = strings.TrimSpace(in.Reference)
	in.Note = strings.TrimSpace(in.Note)
	scale := monetaryScale(in.Currency)
	if a == "" || actor == "" || !in.Confirmed || in.Reference == "" || len(in.Reference) > 120 || len(in.Note) > 500 || scale == 0 || in.AmountMinor <= 0 || in.AmountMinor > 1e13 || (in.Method != "cash" && in.Method != "transfer") {
		return out, ErrMoneyEvidence
	}
	zone := time.FixedZone("ICT", 7*3600)
	at, e := time.ParseInLocation(time.DateOnly, in.Date, zone)
	if e != nil || at.After(time.Now().In(zone)) {
		return out, ErrMoneyEvidence
	}
	switch in.Kind {
	case "expense":
		if in.OrderID != "" || in.Note == "" {
			return out, ErrMoneyEvidence
		}
		switch in.Category {
		case "rent", "salary", "utilities", "equipment", "purchase_payment", "tax", "other", "ads_payment", "shipping_payment", "return_shipping_payment", "insurance_payment", "packaging_purchase", "office_supplies", "maintenance", "general_operating":
		default:
			return out, ErrMoneyEvidence
		}
	case "receipt", "refund":
		if _, e := uuid.Parse(in.OrderID); e != nil || in.Category != "" {
			return out, ErrMoneyEvidence
		}
	default:
		return out, ErrMoneyEvidence
	}
	raw, _ := json.Marshal(in)
	sum := sha256.Sum256(raw)
	fingerprint := hex.EncodeToString(sum[:])
	e = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "money-event:"+a).Error; e != nil {
			return e
		}
		var previous db.MoneyEvent
		err := tx.Where("account_id=? AND kind=? AND reference=?", a, in.Kind, in.Reference).Take(&previous).Error
		if err == nil {
			if previous.Fingerprint != fingerprint {
				return ErrMoneyConflict
			}
			out = previous
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if e := openCashDate(tx, a, in.Date); e != nil {
			return e
		}
		var advanceCount int64
		if e := tx.Model(&db.CODAdvance{}).Where("account_id=? AND reference=?", a, in.Reference).Count(&advanceCount).Error; e != nil {
			return e
		}
		if advanceCount > 0 {
			return ErrMoneyConflict
		}
		if e := tx.Model(&db.CODRemittanceBatch{}).Where("account_id=? AND bank_reference=?", a, in.Reference).Count(&advanceCount).Error; e != nil {
			return e
		}
		if advanceCount > 0 {
			return ErrMoneyConflict
		}
		out = db.MoneyEvent{ID: uuid.NewString(), AccountID: a, CreatorID: actor, Kind: in.Kind, Reference: in.Reference, Category: in.Category, Method: in.Method, Currency: in.Currency, AmountMinor: in.AmountMinor, OccurredAt: at, Note: in.Note, Fingerprint: fingerprint}
		if in.Kind != "expense" {
			var order db.OrderModel
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, in.OrderID).Take(&order).Error; e != nil {
				return ErrMoneyConflict
			}
			if isExternalCarrierHistory(order) || order.CODMerchantAdvanceLAK > 0 || order.IsCOD || order.Currency != in.Currency || order.TotalAmount <= 0 || order.TotalAmount > 1e11 {
				return ErrMoneyConflict
			}
			if order.FulfillmentStatus == "cancelled" && in.Kind == "receipt" {
				return ErrMoneyConflict
			}
			gross := int64(math.Round(order.TotalAmount * float64(scale)))
			var received, refunded int64
			q := tx.Model(&db.MoneyEvent{}).Where("account_id=? AND order_id=?", a, order.ID)
			if e := q.Session(&gorm.Session{}).Where("kind=?", "receipt").Select("COALESCE(SUM(amount_minor),0)").Scan(&received).Error; e != nil {
				return e
			}
			if e := q.Session(&gorm.Session{}).Where("kind=?", "refund").Select("COALESCE(SUM(amount_minor),0)").Scan(&refunded).Error; e != nil {
				return e
			}
			if in.Kind == "receipt" && received+in.AmountMinor > gross || in.Kind == "refund" && refunded+in.AmountMinor > received {
				return ErrMoneyConflict
			}
			out.OrderID = &order.ID
			// Legacy order status remains visible separately; we never infer evidence
			// from it or alter stock/order state simply by recording an actual receipt.
		}
		return tx.Create(&out).Error
	})
	return out, e
}

type CashTotals struct {
	Currency                     string `json:"currency"`
	ReceiptsMinor                int64  `json:"receiptsMinor"`
	RefundsMinor                 int64  `json:"refundsMinor"`
	ExpenseMinor                 int64  `json:"expenseMinor"`
	AdvancePaidMinor             int64  `json:"advancePaidMinor"`
	AdvanceRecoveryMinor         int64  `json:"advanceRecoveryMinor"`
	AdvanceDeductionsMinor       int64  `json:"advanceDeductionsMinor"`
	ExternalCODMinor             int64  `json:"externalCodMinor"`
	BankCODMinor                 int64  `json:"bankCodMinor"`
	CODNetMinor                  int64  `json:"codNetMinor"`
	NetFlowMinor                 int64  `json:"netFlowMinor"`
	TotalMoneyInMinor            *int64 `json:"totalMoneyInMinor,omitempty"`
	BankInclusiveFlowMinor       *int64 `json:"bankInclusiveFlowMinor,omitempty"`
	CODAllocationDifferenceMinor *int64 `json:"codAllocationDifferenceMinor,omitempty"`
}

// Keep Packdee's shop cash movement separate from all recorded bank COD,
// which can contain recovered merchant advances and outside-system bills.
// This is ledger movement, not the balance of a bank account.
type cashFlowReconciliation struct {
	ShopNet, TotalMoneyIn, BankInclusiveNet, CODAllocationDifference int64
}

func reconcileCashFlow(receipts, customerCOD, advanceRecovery, externalCOD, bankCOD, outgo int64) cashFlowReconciliation {
	return cashFlowReconciliation{
		ShopNet:                 receipts + customerCOD + advanceRecovery - outgo,
		TotalMoneyIn:            receipts + bankCOD,
		BankInclusiveNet:        receipts + bankCOD - outgo,
		CODAllocationDifference: bankCOD - customerCOD - advanceRecovery - externalCOD,
	}
}

type CashExpenseCategory struct {
	Currency    string `json:"currency"`
	Category    string `json:"category"`
	AmountMinor int64  `json:"amountMinor"`
}
type CashCODBreakdown struct {
	GrossLAK   int64 `json:"grossLak"`
	FreightLAK int64 `json:"freightLak"`
	FeeLAK     int64 `json:"feeLak"`
	NetLAK     int64 `json:"netLak"`
}
type CashOverview struct {
	ExpenseBreakdown []CashExpenseCategory `json:"expenseBreakdown"`
	CODSettled       CashCODBreakdown      `json:"codSettled"`
	Totals           []CashTotals          `json:"totals"`
	Events           []db.MoneyEvent       `json:"events"`
	From             string                `json:"from"`
	Through          string                `json:"through"`
}

func (u *Orders) CashOverview(ctx context.Context, a, from, through string) (CashOverview, error) {
	out := CashOverview{ExpenseBreakdown: []CashExpenseCategory{}, Totals: []CashTotals{}, Events: []db.MoneyEvent{}, From: from, Through: through}
	zone := time.FixedZone("ICT", 7*3600)
	start, e := time.ParseInLocation(time.DateOnly, from, zone)
	if e != nil {
		return out, ErrMoneyEvidence
	}
	end, e := time.ParseInLocation(time.DateOnly, through, zone)
	if e != nil || end.Before(start) || end.After(start.AddDate(0, 0, 365)) {
		return out, ErrMoneyEvidence
	}
	end = end.AddDate(0, 0, 1)
	g := u.db.WithContext(ctx)
	q := g.Model(&db.MoneyEvent{}).Where("account_id=? AND occurred_at>=? AND occurred_at<?", a, start, end)
	if e = q.Session(&gorm.Session{}).Order("occurred_at DESC, created_at DESC").Limit(100).Find(&out.Events).Error; e != nil {
		return out, e
	}
	var grouped []struct {
		Currency, Kind, Category string
		Amount                   int64
	}
	if e = q.Session(&gorm.Session{}).Select("currency,kind,category,SUM(amount_minor) AS amount").Group("currency,kind,category").Order("currency,category").Scan(&grouped).Error; e != nil {
		return out, e
	}
	total := map[string]*CashTotals{}
	row := func(c string) *CashTotals {
		if total[c] == nil {
			total[c] = &CashTotals{Currency: c}
		}
		return total[c]
	}
	for _, g := range grouped {
		r := row(g.Currency)
		switch g.Kind {
		case "receipt":
			r.ReceiptsMinor += g.Amount
		case "refund":
			r.RefundsMinor += g.Amount
		case "expense":
			r.ExpenseMinor += g.Amount
			out.ExpenseBreakdown = append(out.ExpenseBreakdown, CashExpenseCategory{Currency: g.Currency, Category: g.Category, AmountMinor: g.Amount})
		}
	}
	if e = g.Model(&db.CODRemittanceBatch{}).Where("account_id=? AND transferred_at>=? AND transferred_at<?", a, start, end).Select("COALESCE(SUM(gross_lak),0) AS gross_lak, COALESCE(SUM(freight_lak),0) AS freight_lak, COALESCE(SUM(fee_lak),0) AS fee_lak, COALESCE(SUM(net_lak),0) AS net_lak").Scan(&out.CODSettled).Error; e != nil {
		return out, e
	}
	if out.CODSettled.GrossLAK > 0 {
		row("LAK").CODNetMinor = out.CODSettled.NetLAK
	}
	mixed, e := codAdvanceSummary(g, a, start, end)
	if e != nil {
		return out, e
	}
	if mixed.BankNetLAK > 0 || mixed.AdvancePaidLAK > 0 {
		r := row("LAK")
		r.AdvancePaidMinor = mixed.AdvancePaidLAK
		r.AdvanceRecoveryMinor = mixed.AdvanceNetLAK
		r.AdvanceDeductionsMinor = mixed.AdvanceDeductionsLAK
		r.ExternalCODMinor = mixed.ExternalNetLAK
		r.BankCODMinor = mixed.BankNetLAK
	}
	for _, currency := range []string{"LAK", "THB", "USD"} {
		if r := total[currency]; r != nil {
			flow := reconcileCashFlow(r.ReceiptsMinor, r.CODNetMinor, r.AdvanceRecoveryMinor, r.ExternalCODMinor, r.BankCODMinor, r.AdvancePaidMinor+r.RefundsMinor+r.ExpenseMinor)
			r.NetFlowMinor = flow.ShopNet
			r.TotalMoneyInMinor = &flow.TotalMoneyIn
			r.BankInclusiveFlowMinor = &flow.BankInclusiveNet
			r.CODAllocationDifferenceMinor = &flow.CODAllocationDifference
			out.Totals = append(out.Totals, *r)
		}
	}
	return out, nil
}
