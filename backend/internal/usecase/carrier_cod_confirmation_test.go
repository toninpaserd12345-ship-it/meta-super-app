package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
)

type confirmCODFixture struct {
	batch                     int
	mutations                 int
	confirmed                 bool
	fail, unverified, foreign bool
}

func (f *confirmCODFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	var req struct {
		OperationName, Query string
		Variables            struct{ Where, Data map[string]any }
	}
	if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
		return nil, e
	}
	body := ""
	switch req.OperationName {
	case "CustomerLogin":
		body = `{"data":{"customerLogin":{"accessToken":"fixture-only","data":{"id_list":"123"}}}}`
	case "ConsolidateLists":
		if req.Variables.Where["Customer_Id"] != "123" || req.Variables.Where["id_list"] != strconv.Itoa(f.batch) {
			return nil, fmt.Errorf("unscoped bill")
		}
		confirmed := 0
		if f.confirmed {
			confirmed = 1
		}
		owner := "123"
		if f.foreign {
			owner = "999"
		}
		body = fmt.Sprintf(`{"data":{"consolidateLists":{"total":1,"data":[{"id_list":%q,"ConsolidateNumber":"QA-BATCH","Customer_Id":{"id_list":%q},"isCustomerConfirmed":%d,"isBalanceTransfer":0,"AmountOfItem":1,"IncomingBalanceInKip":290000,"IncomingBalanceInBaht":0,"IncomingBalanceInDollar":0,"Fee":0,"BalanceOfFeeFromCOD":null}]}}}`, strconv.Itoa(f.batch), owner, confirmed)
	case "Customers":
		if req.Variables.Where["id_list"] != float64(123) {
			return nil, fmt.Errorf("unscoped customer")
		}
		verify := "PASS"
		if f.unverified {
			verify = "NOT_RQUEST"
		}
		body = fmt.Sprintf(`{"data":{"customers":{"data":[{"id_list":123,"isVerify":%q,"Bank_KIP":"fixture-account-123456"}]}}}`, verify)
	case "UpdateConsolidateList":
		f.mutations++
		if req.Variables.Where["id_list"] != float64(f.batch) || req.Variables.Data["isCustomerConfirmed"] != float64(1) || len(req.Variables.Data) != 1 || !strings.Contains(req.Query, "updateConsolidateList") {
			return nil, fmt.Errorf("wrong mutation")
		}
		if f.fail {
			return nil, fmt.Errorf("ambiguous transport failure")
		}
		f.confirmed = true
		body = fmt.Sprintf(`{"data":{"updateConsolidateList":{"id_list":%q}}}`, strconv.Itoa(f.batch))
	default:
		return nil, fmt.Errorf("unexpected operation %s", req.OperationName)
	}
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}
func TestCarrierCODConfirmScopeAndNoRetry(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.AnousithConnection{}, &db.AnousithCooldown{}, &db.CODCarrierConfirmation{}); e != nil {
		t.Fatal(e)
	}
	day := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for index, tc := range []struct {
		name     string
		fixture  confirmCODFixture
		changed  bool
		expected string
		calls    int
	}{
		{"success", confirmCODFixture{}, false, "confirmed", 1},
		{"uncertain", confirmCODFixture{fail: true}, false, "unverified", 1},
		{"bank_not_verified", confirmCODFixture{unverified: true}, false, "", 0},
		{"wrong_merchant", confirmCODFixture{foreign: true}, false, "", 0},
		{"amount_changed", confirmCODFixture{}, true, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := uuid.NewString()
			actor := uuid.NewString()
			f := tc.fixture
			f.batch = index + 456
			u := NewAnousith(g, strings.Repeat("q", 32), carrier.Client{Transport: &f})
			if _, e := u.Connect(context.Background(), a, "fixture", "fixture"); e != nil {
				t.Fatal(e)
			}
			count, kip, zero := int64(1), int64(290000), float64(0)
			if tc.changed {
				kip++
			}
			in := CODConfirmInput{Reference: "QA-BATCH", ItemCount: &count, ReportedKIP: &kip, ReportedTHB: &zero, ReportedUSD: &zero, ReportedFee: &zero}
			for i := 0; i < 2; i++ {
				out, e := u.ConfirmCarrierCOD(context.Background(), a, actor, strconv.Itoa(f.batch), day, day, in)
				if tc.expected == "" {
					if e == nil {
						t.Fatal("expected rejection")
					}
				} else if e != nil || out.State != tc.expected {
					t.Fatalf("out=%+v err=%v", out, e)
				}
			}
			if tc.name == "uncertain" {
				other := uuid.NewString()
				if _, e := u.Connect(context.Background(), other, "fixture", "fixture"); e != nil {
					t.Fatal(e)
				}
				_, _ = u.ConfirmCarrierCOD(context.Background(), other, actor, strconv.Itoa(f.batch), day, day, in)
			}
			if f.mutations != tc.calls {
				t.Fatalf("mutations %d want %d", f.mutations, tc.calls)
			}
			var entries int64
			if e := g.Model(&db.MoneyEvent{}).Where("account_id=?", a).Count(&entries).Error; e != nil || entries != 0 {
				t.Fatalf("money ledger touched: %d %v", entries, e)
			}
		})
	}
}
