package usecase

import (
	"context"
	"errors"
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
	if e = g.AutoMigrate(&db.OrderModel{}, &db.CashDayClose{}, &db.CODRemittanceBatch{}, &db.CODRemittanceLine{}); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	a, b := uuid.NewString(), uuid.NewString()
	u := &Orders{db: g}
	fixture := func(a string) db.OrderModel {
		o := testCarrierOrder(a)
		o.OrderNumber = uuid.NewString()
		o.Currency = "LAK"
		o.DeliveryCourier = "Anousith Express"
		o.FulfillmentStatus = "delivered"
		o.IsCOD = true
		o.CODAmount = 100000
		o.CODTransferStatus = "pending"
		if e := g.Create(&o).Error; e != nil {
			t.Fatal(e)
		}
		return o
	}
	o1, o2, foreign := fixture(a), fixture(a), fixture(b)
	in := CODRemittanceInput{Provider: "Anousith Express", Reference: "BILL-1", BankReference: "BANK-1", TransferDate: time.Now().In(time.FixedZone("ICT", 7*3600)).Format(time.DateOnly), NetLAK: 140000, Confirmed: true, Items: []CODRemittanceItem{{OrderID: o1.ID, GrossLAK: 60000, FreightLAK: 5000, FeeLAK: 5000}, {OrderID: o2.ID, GrossLAK: 100000, FreightLAK: 5000, FeeLAK: 5000}}}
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
	lists, e := u.ListCODRemittances(ctx, b)
	if e != nil || len(lists) != 0 {
		t.Fatal("tenant leakage", e)
	}
}
