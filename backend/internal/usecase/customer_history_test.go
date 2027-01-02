package usecase

import (
	"context"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"testing"
	"time"
)

func TestHistoryPhoneAliases(t *testing.T) {
	for _, p := range []string{"12345678", "020 12345678", "+856 20 12345678", "00856-20-12345678"} {
		a := historyPhoneAliases(p)
		if len(a) != 5 || a[0] != "12345678" {
			t.Fatalf("aliases %q %+v", p, a)
		}
	}
	if len(historyPhoneAliases("12")) != 0 || len(historyPhoneAliases("00000000")) != 0 || len(historyPhoneAliases("02000000000")) != 0 || len(historyPhoneAliases("+8562000000000")) != 0 {
		t.Fatal("invalid phone accepted")
	}
}
func TestCustomerHistoryDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = g.AutoMigrate(&db.OrderModel{}, &db.MoneyEvent{}); e != nil {
		t.Fatal(e)
	}
	a, b := uuid.NewString(), uuid.NewString()
	for _, f := range []struct{ tenant, phone string }{{a, "+856 20 12345678"}, {a, "020-12345678"}, {a, "12345679"}, {b, "12345678"}} {
		o := testCarrierOrder(f.tenant)
		o.CustomerPhone = f.phone
		o.OrderNumber = uuid.NewString()
		o.Currency = "LAK"
		o.CODRecordedNetLAK = 100
		o.IsCOD = true
		if e = g.Create(&o).Error; e != nil {
			t.Fatal(e)
		}
	}
	u := &Orders{db: g}
	result, e := u.CustomerHistory(context.Background(), a, "12345678", 0)
	if e != nil || result.Total != 2 || len(result.Orders) != 2 {
		t.Fatalf("phone history %v count %d", e, result.Total)
	}
	if len(result.Summary) != 1 || result.Summary[0].Orders != 2 || result.Summary[0].RecordedNetMinor != nil {
		t.Fatalf("unexpected history summary: %+v", result.Summary)
	}
	withMoney, e := u.CustomerHistory(context.Background(), a, "12345678", 0, true)
	if e != nil || len(withMoney.Summary) != 1 || withMoney.Summary[0].RecordedNetMinor == nil || *withMoney.Summary[0].RecordedNetMinor != 200 {
		t.Fatalf("money scope: %+v %v", withMoney, e)
	}
	if result.Orders[0].CustomerPhone == "12345679" {
		t.Fatal("similar phone included")
	}
	result, e = u.CustomerHistory(context.Background(), uuid.NewString(), "12345678", 0)
	if e != nil || result.Total != 0 {
		t.Fatal("tenant isolation", e)
	}
	day := time.Now().In(ownerZone).Format(time.DateOnly)
	contacts, e := u.CustomerOverview(context.Background(), a, day, day, false)
	if e != nil || len(contacts.Rows) != 2 {
		t.Fatalf("contacts %+v %v", contacts, e)
	}
	for _, r := range contacts.Rows {
		if r.RecordedReceiptsMinor != nil || r.RecordedCODNetLAK != nil {
			t.Fatal("unauthorized cash disclosed")
		}
	}
	contacts, e = u.CustomerOverview(context.Background(), a, day, day, true)
	if e != nil || len(contacts.Rows) != 2 {
		t.Fatalf("owner contacts %+v %v", contacts, e)
	}
	for _, r := range contacts.Rows {
		if r.Phone == "12345678" && (r.RecordedCODNetLAK == nil || *r.RecordedCODNetLAK != 200 || r.RecordedReceiptsMinor == nil || *r.RecordedReceiptsMinor != 0) {
			t.Fatalf("owner finance: %+v", r)
		}
	}
}
