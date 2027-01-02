package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type financeTimeoutFixture struct{ codCalls, summaryCalls int }

func (f *financeTimeoutFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	var in struct{ OperationName string }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return nil, err
	}
	var body string
	switch in.OperationName {
	case "CustomerLogin":
		body = `{"data":{"customerLogin":{"accessToken":"fixture-token","data":{"id_list":"123"}}}}`
	case "SummaryItemOfCustomers":
		f.summaryCalls++
		body = `{"data":{"summaryItemOfCustomers":{"totalOrigin":0,"totalTransit":1,"totalDest":0,"totalCompleted":114,"sumPackagePriceOrigin":0,"sumPackagePriceDest":923000,"summaryRealValueKIP":23948000,"summaryValueKIP":0,"summaryValueTHB":0,"summaryValueUSD":0,"summaryRealValueTHB":0,"summaryRealValueUSD":0}}}`
	case "ConsolidateLists":
		f.codCalls++
		<-r.Context().Done()
		return nil, r.Context().Err()
	default:
		return nil, fmt.Errorf("unexpected operation %s", in.OperationName)
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestFinanceReportKeepsPrimaryWhenOptionalCODTimesOut(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = g.AutoMigrate(&db.AnousithHistory{}, &db.AnousithConnection{}, &db.AnousithCooldown{}, &db.CarrierParcelSnapshot{}, &db.AnousithShipment{}, &db.CarrierRedispatch{}, &db.OrderModel{}); e != nil {
		t.Fatal(e)
	}
	f := &financeTimeoutFixture{}
	u := NewAnousith(g, strings.Repeat("f", 32), carrier.Client{Transport: f})
	a := uuid.NewString()
	if _, e = u.Connect(context.Background(), a, "fixture", "fixture"); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	r, e := u.FinanceReport(ctx, a, day, day)
	if e != nil || r.Report.DestinationFeeKIP == nil || *r.Report.DestinationFeeKIP != 923000 || !r.CODUnavailable || r.COD != nil || f.codCalls != 1 || ctx.Err() != nil {
		t.Fatalf("primary report lost on optional timeout: %+v %v calls=%d parent=%v", r, e, f.codCalls, ctx.Err())
	}
}

func TestFinanceForecastCallsFreshSummaryWithoutSettlementChecks(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = g.AutoMigrate(&db.AnousithHistory{}, &db.AnousithConnection{}, &db.AnousithCooldown{}); e != nil {
		t.Fatal(e)
	}
	f := &financeTimeoutFixture{}
	u := NewAnousith(g, strings.Repeat("f", 32), carrier.Client{Transport: f})
	a := uuid.NewString()
	if _, e = u.Connect(context.Background(), a, "fixture", "fixture"); e != nil {
		t.Fatal(e)
	}
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 2; i++ {
		r, e := u.FinanceReport(context.Background(), a, day, day, true)
		if e != nil || r.Report.OriginFeeKIP == nil || r.Report.DestinationFeeKIP == nil || *r.Report.OriginFeeKIP+*r.Report.DestinationFeeKIP != 923000 || r.COD != nil || r.CheckedAt.IsZero() {
			t.Fatalf("bad summary: %+v %v", r, e)
		}
	}
	if f.summaryCalls != 2 || f.codCalls != 0 {
		t.Fatalf("expected two fresh summaries, no settlement scan: %+v", f)
	}
}
