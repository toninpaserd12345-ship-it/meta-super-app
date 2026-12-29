package httpx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type fixtureCarrier struct {
	mode  string
	calls int
}

func (f *fixtureCarrier) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	if r.URL.String() != "https://pro.api.anousith.express/graphql" || r.Method != "POST" {
		return nil, fmt.Errorf("wrong endpoint")
	}
	var in struct {
		OperationName string
		Variables     struct {
			Where struct {
				Username, Password string
				CustomerID         int
			}
			Skip int
		}
	}
	if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
		return nil, e
	}
	body := ""
	status := 200
	switch in.OperationName {
	case "CustomerLogin":
		if in.Variables.Where.Username != "fixture" || in.Variables.Where.Password != "synthetic-password" || r.Header.Get("Authorization") != "" {
			return nil, fmt.Errorf("wrong login contract")
		}
		body = `{"data":{"customerLogin":{"accessToken":"synthetic-token","data":{"id_list":"771","isActive":true}}}}`
		if f.mode == "bad" {
			body = `{"errors":[{"message":"synthetic-password synthetic-token"}]}`
		}
		if f.mode == "other" {
			body = strings.ReplaceAll(body, "771", "772")
		}
		if f.mode == "expired" {
			body = strings.ReplaceAll(body, "synthetic-token", "a.eyJleHAiOjF9.b")
		}
	case "itemsFinalCustomers":
		if r.Header.Get("Authorization") != "synthetic-token" || in.Variables.Where.CustomerID != 771 {
			return nil, fmt.Errorf("wrong tracking contract")
		}
		body = `{"data":{"itemsFinalCustomers":{"total":1,"data":[{"trackingId":"FX001","itemStatus":"TRANSIT_TO_DEST_BRANCH","customerId":{"id_list":771}}]}}}`
		switch f.mode {
		case "401":
			status = 401
		case "unavailable":
			status = 503
		case "foreign":
			body = strings.ReplaceAll(body, "771", "772")
		case "delivered":
			body = strings.ReplaceAll(body, "TRANSIT_TO_DEST_BRANCH", "COMPLETED")
		case "returned":
			body = strings.ReplaceAll(body, "TRANSIT_TO_DEST_BRANCH", "ORIGIN_BRANCH_RECEIVED_BACKWARD")
		}
	default:
		return nil, fmt.Errorf("unexpected operation")
	}
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestAnousithDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("requires disposable PostgreSQL socket")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	check(e)
	check(g.AutoMigrate(&db.AnousithConnection{}, &db.AnousithShipment{}, &db.OrderModel{}))
	a, b := uuid.NewString(), uuid.NewString()
	order := db.OrderModel{ID: uuid.NewString(), OrderNumber: uuid.NewString(), AccountID: a, WarehouseID: uuid.NewString(), FulfillmentStatus: "confirmed", IsCOD: true, CODTransferStatus: "pending", PaymentStatus: "unpaid"}
	check(g.Create(&order).Error)
	other := order
	other.ID = uuid.NewString()
	other.OrderNumber = uuid.NewString()
	check(g.Create(&other).Error)
	fake := &fixtureCarrier{}
	svc := usecase.NewAnousith(g, strings.Repeat("k", 32), carrier.Client{Transport: fake})
	h := Handler{anousith: svc}
	app := fiber.New()
	app.Use(func(c fiber.Ctx) error { c.Locals("accountID", c.Get("X-Account-ID")); return c.Next() })
	app.Get("/account", h.carrierAction)
	app.Post("/account", h.carrierAction)
	app.Delete("/account", h.carrierAction)
	app.Post("/orders/:id/anousith", h.carrierAction)
	call := func(account, method, path string, code int, want string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"workspace": account, "username": "fixture", "password": "synthetic-password", "tracking": "FX001"})
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Account-ID", account)
		res, e := app.Test(r)
		check(e)
		defer res.Body.Close()
		result, e := io.ReadAll(res.Body)
		check(e)
		if res.StatusCode != code || !strings.Contains(string(result), want) || bytes.Contains(result, []byte("synthetic-")) {
			t.Fatalf("unexpected or unsafe response %d expected %d", res.StatusCode, code)
		}
	}
	path := "/orders/" + order.ID + "/anousith"
	call(a, "GET", "/account", 200, "disconnected")
	for _, mode := range []string{"bad", "expired"} {
		fake.mode = mode
		call(a, "POST", "/account", 422, "reconnect")
	}
	fake.mode = ""
	call(a, "POST", "/account", 200, "connected")
	var saved db.AnousithConnection
	check(g.Where("account_id=?", a).First(&saved).Error)
	if len(saved.Ciphertext) == 0 || bytes.Contains(saved.Ciphertext, []byte("synthetic-")) {
		t.Fatal("plaintext token")
	}
	fake.mode = "other"
	call(a, "POST", "/account", 409, "conflict")
	before := fake.calls
	call(b, "GET", "/account", 200, "disconnected")
	call(b, "POST", path, 404, "")
	if fake.calls != before {
		t.Fatal("foreign order reached carrier")
	}
	fake.mode = "foreign"
	call(a, "POST", path, 404, "unverified")
	fake.mode = "unavailable"
	call(a, "POST", path, 502, "unavailable")
	fake.mode = "401"
	call(a, "POST", path, 422, "reconnect")
	call(a, "GET", "/account", 200, "reconnect")
	fake.mode = ""
	call(a, "POST", "/account", 200, "connected")
	call(a, "POST", path, 200, "shipping")
	call(a, "POST", path, 200, "shipping")
	call(a, "POST", "/orders/"+other.ID+"/anousith", 409, "conflict")
	fake.mode = "delivered"
	call(a, "POST", path, 200, "delivered")
	fake.mode = ""
	call(a, "POST", path, 409, "conflict")
	fake.mode = "returned"
	call(a, "POST", path, 200, "returned")
	var n int64
	check(g.Model(&db.AnousithShipment{}).Where("account_id=?", a).Count(&n).Error)
	var result db.OrderModel
	check(g.Where("id=?", order.ID).First(&result).Error)
	if n != 1 || result.DeliveryTracking != "FX001" || result.FulfillmentStatus != "returned" || result.CODTransferStatus != "pending" || result.PaymentStatus != "unpaid" {
		t.Fatal("unexpected shipment or payment change")
	}
	check(g.Model(&saved).Update("expires_at", time.Now().Add(-time.Hour)).Error)
	call(a, "GET", "/account", 200, "reconnect")
	call(a, "DELETE", "/account", 200, "disconnected")
}
