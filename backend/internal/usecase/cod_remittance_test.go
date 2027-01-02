package usecase

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"testing"
	"time"
)

func TestCODRemittanceDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = g.AutoMigrate(&db.OrderModel{}, &db.AnousithShipment{}, &db.CashDayClose{}, &db.CODRemittanceBatch{}, &db.CODRemittanceLine{}, &db.CODAdvance{}, &db.CODSupplementLine{}, &db.MoneyEvent{}); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	a, b := uuid.NewString(), uuid.NewString()
	u := &Orders{db: g}
	counter := 0
	fixture := func(a string) db.OrderModel {
		counter++
		o := testCarrierOrder(a)
		o.OrderNumber = uuid.NewString()
		o.Currency = "LAK"
		o.DeliveryCourier = "Anousith Express"
		o.FulfillmentStatus = "delivered"
		o.IsCOD = true
		o.CODAmount = 100000
		o.CODTransferStatus = "pending"
		o.CarrierSyncState = "synced"
		o.CarrierMerchant = "123"
		o.CarrierParcelID = uuid.NewString()
		o.CarrierTrackingStatus = "COMPLETED"
		o.DeliveryTracking = fmt.Sprintf("826000%07d", counter)
		if e := g.Create(&o).Error; e != nil {
			t.Fatal(e)
		}
		if e := g.Create(&db.AnousithShipment{AccountID: a, OrderID: o.ID, Merchant: o.CarrierMerchant, Tracking: o.DeliveryTracking, CarrierStatus: "COMPLETED", CompletionDirection: completionDirection("COMPLETED", "delivered")}).Error; e != nil {
			t.Fatal(e)
		}
		return o
	}
	o1, o2, foreign := fixture(a), fixture(a), fixture(b)
	in := CODRemittanceInput{Provider: "Anousith Express", Reference: "BILL-1", BankReference: "BANK-1", TransferDate: time.Now().In(time.FixedZone("ICT", 7*3600)).Format(time.DateOnly), NetLAK: 140000, Confirmed: true, Items: []CODRemittanceItem{{OrderID: o1.ID, GrossLAK: 60000, FreightLAK: 5000, FeeLAK: 5000}, {OrderID: o2.ID, GrossLAK: 100000, FreightLAK: 5000, FeeLAK: 5000}}}
	// Unknown legacy completion cannot be allocated to customer revenue.
	if e = g.Model(&db.AnousithShipment{}).Where("account_id=? AND order_id=?", a, o1.ID).Update("completion_direction", nil).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = u.RecordCODRemittance(ctx, a, "owner", in); !errors.Is(e, ErrRemittanceConflict) {
		t.Fatal("unknown completion accepted", e)
	}
	var blocked int64
	if e = g.Model(&db.CODRemittanceBatch{}).Where("account_id=?", a).Count(&blocked).Error; e != nil || blocked != 0 {
		t.Fatal("partial batch written", e)
	}
	if e = g.Model(&db.AnousithShipment{}).Where("account_id=? AND order_id=?", a, o1.ID).Update("completion_direction", 1).Error; e != nil {
		t.Fatal(e)
	}
	if _, e = u.RecordCODRemittance(ctx, a, "owner", in); !errors.Is(e, ErrRemittanceConflict) {
		t.Fatal("backward completion accepted", e)
	}
	if e = g.Model(&db.AnousithShipment{}).Where("account_id=? AND order_id=?", a, o1.ID).Update("completion_direction", 0).Error; e != nil {
		t.Fatal(e)
	}
	batch, e := u.RecordCODRemittance(ctx, a, "owner", in)
	if e != nil || len(batch.Lines) != 2 || batch.GrossLAK != 160000 || batch.NetLAK != 140000 {
		t.Fatal("batch", e)
	}
	again, e := u.RecordCODRemittance(ctx, a, "owner", in)
	if e != nil || again.ID != batch.ID {
		t.Fatal("idempotency", e)
	}
	var read db.OrderModel
	if e = g.Where("id=?", o1.ID).Take(&read).Error; e != nil || read.CODTransferStatus != "partial" || read.CODRecordedGrossLAK != 60000 || read.CODRecordedNetLAK != 50000 {
		t.Fatal("partial", read.CODTransferStatus, e)
	}
	read = db.OrderModel{}
	if e = g.Where("id=?", o2.ID).Take(&read).Error; e != nil || read.CODTransferStatus != "settled" || read.CODRecordedNetLAK != 90000 {
		t.Fatal("settled", e)
	}
	changed := in
	changed.NetLAK++
	if _, e = u.RecordCODRemittance(ctx, a, "owner", changed); !errors.Is(e, ErrRemittance) {
		t.Fatal("unreconciled net accepted", e)
	}
	next := in
	next.Reference = "BILL-2"
	next.BankReference = "BANK-2"
	next.Items = []CODRemittanceItem{{OrderID: o1.ID, GrossLAK: 40000, FeeLAK: 1000}}
	next.NetLAK = 39000
	if _, e = u.RecordCODRemittance(ctx, a, "owner", next); e != nil {
		t.Fatal("second receipt", e)
	}
	next.Reference = "BILL-3"
	next.BankReference = "BANK-3"
	if _, e = u.RecordCODRemittance(ctx, a, "owner", next); !errors.Is(e, ErrRemittanceConflict) {
		t.Fatal("overpayment accepted", e)
	}
	next.Items = []CODRemittanceItem{{OrderID: foreign.ID, GrossLAK: 40000, FeeLAK: 1000}}
	if _, e = u.RecordCODRemittance(ctx, a, "owner", next); !errors.Is(e, ErrRemittanceConflict) {
		t.Fatal("foreign order accepted", e)
	}
	expense := MoneyInput{Kind: "expense", Category: "general_operating", Note: "Fixture general expense", Reference: "FIXTURE-GENERAL", AmountMinor: 9000, Currency: "LAK", Method: "cash", Date: in.TransferDate, Confirmed: true}
	if _, e := u.RecordMoney(ctx, a, "owner", expense); e != nil {
		t.Fatal(e)
	}
	expense.Category, expense.Reference, expense.AmountMinor = "ads_payment", "FIXTURE-ADS", 20000
	if _, e := u.RecordMoney(ctx, a, "owner", expense); e != nil {
		t.Fatal(e)
	}
	if _, e := u.RecordMoney(ctx, b, "owner", expense); e != nil {
		t.Fatal(e)
	}
	overview, e := u.CashOverview(ctx, a, in.TransferDate, in.TransferDate)
	if e != nil || len(overview.Totals) != 1 || overview.Totals[0].NetFlowMinor != 150000 || overview.Totals[0].ExpenseMinor != 29000 || overview.CODSettled != (CashCODBreakdown{GrossLAK: 200000, FreightLAK: 10000, FeeLAK: 11000, NetLAK: 179000}) || len(overview.ExpenseBreakdown) != 2 || overview.ExpenseBreakdown[0].Category != "ads_payment" || overview.ExpenseBreakdown[0].AmountMinor != 20000 || overview.ExpenseBreakdown[1].Category != "general_operating" || overview.ExpenseBreakdown[1].AmountMinor != 9000 {
		t.Fatalf("cash breakdown %+v %v", overview, e)
	}
	foreignCash, e := u.CashOverview(ctx, b, in.TransferDate, in.TransferDate)
	if e != nil || foreignCash.CODSettled.GrossLAK != 0 || len(foreignCash.Totals) != 1 || foreignCash.Totals[0].ExpenseMinor != 20000 {
		t.Fatalf("foreign cash %+v %v", foreignCash, e)
	}
	lists, e := u.ListCODRemittances(ctx, b)
	if e != nil || len(lists) != 0 {
		t.Fatal("tenant leakage", e)
	}
}
