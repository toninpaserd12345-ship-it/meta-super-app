package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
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
	mu     sync.Mutex
	logins int
	mode   string
	calls  int
}

func (f *fixtureCarrier) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if r.URL.String() != "https://pro.api.anousith.express/graphql" || r.Method != "POST" {
		return nil, fmt.Errorf("wrong endpoint")
	}
	var in struct {
		Query         string
		OperationName string
		Variables     struct {
			OrderBy string
			Where   struct {
				Global                                string `json:"status_global"`
				Route                                 string `json:"status_route"`
				Deleted                               *int   `json:"isDeleted"`
				TrackingStart                         string `json:"originReceiveDate_gte"`
				TrackingEnd                           string `json:"originReceiveDate_lt"`
				MultipleItemStatus, SearchMultipleCOD []string
				Username, Password                    string
				ID                                    int    `json:"id_list"`
				Start                                 string `json:"createdDate_gte"`
				End                                   string `json:"createdDate_lt"`
				ItemStatus, ProviderId                string
				Public, IsExtra                       int
				CustomerID                            int
			}
			Skip, Limit int
		}
	}
	if e := json.NewDecoder(r.Body).Decode(&in); e != nil {
		return nil, e
	}
	if r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Referer") != "https://app.anousith.express/" || !strings.Contains(in.Query, " "+in.OperationName+"(") {
		return nil, fmt.Errorf("invalid GraphQL request")
	}
	if in.OperationName != "CustomerLogin" && r.Header.Get("Authorization") != "synthetic-token" {
		return nil, fmt.Errorf("invalid session")
	}
	body := ""
	status := 200
	if in.OperationName != "itemsFinalCustomers" && in.OperationName != "CustomerLogin" && !strings.Contains(in.Query, "\n  ") {
		return nil, fmt.Errorf("lookup query must preserve verified multiline document")
	}
	switch in.OperationName {
	case "Provinces", "Branches":
		v := in.Variables
		name, size := "provinces", 25
		if in.OperationName == "Branches" {
			name, size = "branches", 50
			if v.Where.Public != 1 {
				return nil, fmt.Errorf("not public")
			}
		}
		if v.Limit != size || (v.Skip != 0 && v.Skip != size) || r.Header.Get("Authorization") != "synthetic-token" {
			return nil, fmt.Errorf("pagination")
		}
		rows := []map[string]any{}
		if v.Skip == 0 || f.mode == "repeat" {
			for i := 1; i <= size; i++ {
				if size == 25 {
					rows = append(rows, map[string]any{"id_state": i, "provinceName": fmt.Sprint("State", i)})
				} else {
					rows = append(rows, map[string]any{"id_branch": fmt.Sprint(i), "branch_name": fmt.Sprint("Branch", i), "public": 1, "provinceID": map[string]any{"id_state": i}})
				}
			}
		} else if size == 50 {
			rows = append(rows, map[string]any{"id_branch": "2", "branch_name": "duplicate"}, map[string]any{"id_branch": "51", "branch_name": "No state", "provinceID": nil})
		}
		raw, _ := json.Marshal(rows)
		body = fmt.Sprintf(`{"data":{"%s":{"data":%s}}}`, name, raw)
	case "ItemCategory":
		if in.Variables.Limit != 500 || in.Variables.Where.ProviderId != "1" || in.Variables.Where.IsExtra != 1 {
			return nil, fmt.Errorf("category")
		}
		body = `{"data":{"itemCategory":{"total":1,"data":[{"_id":"46","title":"Test","icon":null,"packagePrice":8000}]}}}`
	case "DeliveryRouteVillage":
		w := in.Variables.Where
		if w.Global != "GLOBAL" || w.Route != "SEND_TO_DESTINATION" || w.Deleted == nil || *w.Deleted != 0 || in.Variables.Limit != 1 {
			return nil, fmt.Errorf("route")
		}
		body = `{"data":{"deliveryRouteVillage":{"total":1,"data":[{"_id":1,"price":8000}]}}}`
	case "Customers":
		if in.Variables.Where.ID != 771 || in.Variables.Limit != 1 {
			return nil, fmt.Errorf("merchant")
		}
		body = `{"data":{"customers":{"data":[{"id_list":"771","isVerify":"PASS","Bank_KIP":"synthetic-private"}]}}}`
	case "ItemsFinalCustomers":
		w := in.Variables.Where
		if w.CustomerID != 771 || w.ItemStatus != "REQUESTED" || w.Start != "2030-12-31" || w.End != "2031-01-01" {
			return nil, fmt.Errorf("requested")
		}
		body = `{"data":{"itemsFinalCustomers":{"total":0,"data":[]}}}`
		if f.mode == "parcel" {
			body = `{"data":{"itemsFinalCustomers":{"total":1,"data":[{"_id":"abc","trackingId":"FX123"}]}}}`
		}
	case "CustomerLogin":
		f.logins++
		if in.Variables.Where.Username != "02000000000" || in.Variables.Where.Password != "synthetic-password" || r.Header.Values("Authorization") != nil || r.Header.Values("Origin") != nil {
			return nil, fmt.Errorf("wrong login contract")
		}
		body = `{"data":{"customerLogin":{"accessToken":"synthetic-token","data":{"id_list":"771","isActive":1,"isVerify":"1","status":1,"address":null,"district":{"id_list":"6"},"state":{"id_state":"5"},"contact_info":"synthetic-private"}}}}`
		switch f.mode {
		case "incorrect":
			body = `{"errors":[{"message":"PHONE_NUMBER_OR_PASSWORD_IS_INCORRECT","locations":[{"line":2,"column":3}],"path":["customerLogin"],"extensions":{"code":"INTERNAL_SERVER_ERROR"}}],"data":{"customerLogin":null}}`
		case "deadline":
			return nil, context.DeadlineExceeded
		case "internal":
			body = `{"errors":[{"message":"synthetic-private","extensions":{"code":"INTERNAL_SERVER_ERROR"}}]}`
		case "transport":
			return nil, fmt.Errorf("synthetic-private")
		case "gateway":
			status = 502
			body = "synthetic-private"
		}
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
		w := in.Variables.Where
		if in.Variables.Limit != 100 || in.Variables.Skip != 0 || in.Variables.OrderBy != "" || w.TrackingStart != "" || w.TrackingEnd != "" || len(w.MultipleItemStatus) != 0 || len(w.SearchMultipleCOD) != 0 || w.Deleted == nil || *w.Deleted != 0 {
			return nil, fmt.Errorf("activity tracking filter")
		}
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
		case "returning":
			body = strings.ReplaceAll(body, "TRANSIT_TO_DEST_BRANCH", "TRANSIT_TO_ORIGIN_BRANCH")
		case "returned":
			body = strings.ReplaceAll(body, "TRANSIT_TO_DEST_BRANCH", "ORIGIN_BRANCH_RECEIVED_BACKWARD")
		}
	default:
		return nil, fmt.Errorf("unexpected operation")
	}
	header := make(http.Header)
	if f.mode == "limited" {
		status = 429
		header.Set("Retry-After", "120")
	}
	if f.mode == "daily" {
		body = `{"errors":[{"message":"ResultLimitToDay","extensions":{"code":"BLOCK_USER"}}]}`
	}
	if f.mode == "blocked" {
		body = `{"errors":[{"message":"BLOCK_USER"}]}`
	}
	if f.mode == "restricted" {
		status = 403
	}
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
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
	check(g.AutoMigrate(&db.OrderItemModel{}, &db.WarehouseModel{}, &db.AnousithDirectory{}, &db.AnousithCooldown{}, &db.AnousithConnection{}, &db.AnousithShipment{}, &db.CarrierRedispatch{}, &db.CarrierRedispatchItem{}, &db.OrderModel{}))
	a, b := uuid.NewString(), uuid.NewString()
	order := db.OrderModel{ID: uuid.NewString(), OrderNumber: uuid.NewString(), AccountID: a, WarehouseID: uuid.NewString(), FulfillmentStatus: "confirmed", IsCOD: true, CODTransferStatus: "pending", PaymentStatus: "unpaid"}
	check(g.Create(&db.WarehouseModel{ID: order.WarehouseID, AccountID: a, Name: "Fixture warehouse"}).Error)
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
	h.Orders = usecase.NewOrders(g, nil, nil, nil)
	app.Put("/orders/:id/status", h.updateOrderStatus)
	app.Get("/api/v1/anousith/requested", h.merchantHandler(h.merchantParcels))
	app.Get("/api/v1/anousith/verification", h.merchantHandler(h.merchantVerification))
	app.Get("/api/v1/anousith/branches", h.merchantHandler(h.merchantDirectory))
	app.Get("/account", h.merchantHandler(h.merchantStatus))
	app.Get("/api/v1/anousith", h.merchantHandler(h.merchantStatus))
	app.Post("/account", h.merchantHandler(h.merchantLogin))
	app.Post("/api/v1/anousith", h.merchantHandler(h.merchantLogin))
	app.Delete("/account", h.merchantHandler(h.merchantDisconnect))
	app.Post("/orders/:id/anousith", h.merchantHandler(h.merchantTracking))
	call := func(account, method, path string, code int, want string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"workspace": account, "username": "02000000000", "password": "synthetic-password", "tracking": "FX001"})
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Account-ID", account)
		res, e := app.Test(r)
		check(e)
		defer res.Body.Close()
		if code == 429 && (fake.mode == "blocked" || fake.mode == "daily") && res.Header.Get("Retry-After") != "" {
			t.Fatal("invented reset")
		}
		result, e := io.ReadAll(res.Body)
		check(e)
		if res.StatusCode != code || !strings.Contains(string(result), want) || bytes.Contains(result, []byte("02000000000")) || bytes.Contains(result, []byte(`"771"`)) || bytes.Contains(result, []byte(`"id_list"`)) || bytes.Contains(result, []byte(`"merchantId"`)) || bytes.Contains(result, []byte("synthetic-")) {
			t.Fatalf("unexpected or unsafe response %d expected %d", res.StatusCode, code)
		}
	}
	path := "/orders/" + order.ID + "/anousith"
	call(a, "GET", "/api/v1/anousith", 200, "disconnected")
	call(a, "GET", "/api/v1/anousith/branches", 422, "reconnect")
	call(a, "GET", "/api/v1/anousith/verification", 422, "reconnect")
	call(a, "GET", "/api/v1/anousith/requested?date=2030-12-31", 422, "reconnect")
	call(a, "POST", path, 422, "reconnect")
	if fake.calls != 0 {
		t.Fatal("provider contacted before login")
	}
	fake.mode = "incorrect"
	call(a, "POST", "/api/v1/anousith", 422, "reconnect")
	call(a, "GET", "/api/v1/anousith", 200, "disconnected")
	if fake.calls != 1 {
		t.Fatal("incorrect login retried")
	}
	for _, mode := range []string{"internal", "deadline", "gateway", "transport"} {
		fake.mode = mode
		before := fake.calls
		if mode == "deadline" {
			call(a, "POST", "/api/v1/anousith", 504, "login_timeout")
		} else {
			call(a, "POST", "/api/v1/anousith", 503, map[string]string{"internal": "login_graphql", "gateway": "login_http", "transport": "login_transport"}[mode])
		}
		call(a, "GET", "/api/v1/anousith", 200, "disconnected")
		if fake.calls != before+1 {
			t.Fatal("repeated provider login")
		}
	}
	for _, mode := range []string{"bad", "expired"} {
		fake.mode = mode
		call(a, "POST", "/account", 422, "reconnect")
	}
	fake.mode = ""
	newService := func() *usecase.Anousith {
		return usecase.NewAnousith(g, strings.Repeat("k", 32), carrier.Client{Transport: fake})
	}
	peer := newService()
	initial := fake.logins
	results := make(chan error, 16)
	for j := 0; j < 16; j++ {
		instance := []*usecase.Anousith{svc, peer}[j%2]
		go func() {
			_, err := instance.Connect(context.Background(), a, "02000000000", "synthetic-password")
			results <- err
		}()
	}
	for j := 0; j < 16; j++ {
		check(<-results)
	}
	if fake.logins != initial+1 {
		t.Fatal("parallel logins not deduplicated")
	}
	call(a, "POST", "/account", 200, "connected")
	var saved db.AnousithConnection
	check(g.Where("account_id=?", a).First(&saved).Error)
	if len(saved.Ciphertext) == 0 || bytes.Contains(saved.Ciphertext, []byte("synthetic-")) {
		t.Fatal("plaintext token")
	}
	// Existing rows can have a stale, locally assigned expiry.
	check(g.Model(&saved).Update("expires_at", time.Now().Add(-48*time.Hour)).Error)
	h.anousith = newService()
	statusCalls := fake.calls
	call(a, "GET", "/api/v1/anousith", 200, "••••71")
	if fake.calls != statusCalls {
		t.Fatal("status contacted provider after restart")
	}
	call(a, "POST", "/account", 200, "connected")
	if fake.logins != initial+1 {
		t.Fatal("unexpected login after restart")
	}
	copied := saved
	copied.AccountID = b
	check(g.Create(&copied).Error)
	call(b, "GET", "/account", 502, "unavailable")
	check(g.Delete(&copied).Error)
	before := fake.calls
	call(b, "GET", "/account", 200, "disconnected")
	call(b, "POST", path, 404, "")
	if fake.calls != before {
		t.Fatal("foreign order reached carrier")
	}
	const dirURL = "/api/v1/anousith/branches"
	call(b, "GET", dirURL, 422, "")
	call(b, "GET", "/api/v1/anousith/verification", 422, "reconnect")
	call(b, "GET", "/api/v1/anousith/requested?date=2030-12-31", 422, "reconnect")
	call(a, "GET", dirURL, 200, "No state")
	after := fake.calls
	h.anousith = newService()
	call(a, "GET", dirURL, 200, "8000")
	directory, err := h.anousith.Directory(context.Background(), a, false)
	check(err)
	if fake.calls != after || len(directory.Branches) != 51 || directory.Branches[1].Province != "State2" {
		t.Fatal("invalid cached directory")
	}
	var savedDirectory db.AnousithDirectory
	check(g.Where("account_id=?", a).Take(&savedDirectory).Error)
	if savedDirectory.Expires.Sub(time.Now()) < 23*time.Hour || !bytes.Contains(savedDirectory.Data, []byte(`"source":{"branch_name":"Branch1","id_branch":"1","provinceID":{"id_state":1},"public":1}`)) {
		t.Fatal("source structure or daily TTL was not persisted")
	}
	if len(directory.Branches[0].Source) == 0 || len(directory.PublicSnapshot().Branches[0].Source) != 0 || len(directory.Branches[0].Source) == 0 {
		t.Fatal("public response leaked source or mutated cached directory")
	}
	check(h.anousith.ProcessDirectoryRefresh(context.Background()))
	if fake.calls != after {
		t.Fatal("background fetched a fresh directory")
	}
	check(g.Model(&db.AnousithDirectory{}).Where("account_id=?", a).Update("expires", time.Now().Add(-time.Hour)).Error)
	check(h.anousith.ProcessDirectoryRefresh(context.Background()))
	if fake.calls == after {
		t.Fatal("background did not refresh expired cache")
	}
	after = fake.calls
	call(a, "GET", dirURL, 200, "Branch2")
	check(h.anousith.ProcessDirectoryRefresh(context.Background()))
	if fake.calls != after {
		t.Fatal("redundant directory request after refresh")
	}
	check(g.Where("account_id=?", a).Take(&savedDirectory).Error)
	fake.mode = "repeat"
	call(a, "GET", dirURL+"?refresh=1", 502, "")
	var retained db.AnousithDirectory
	check(g.Where("account_id=?", a).Take(&retained).Error)
	if !bytes.Equal(retained.Data, savedDirectory.Data) || !retained.Expires.Equal(savedDirectory.Expires) {
		t.Fatal("partial provider refresh overwrote stored directory")
	}

	fake.mode = ""
	call(a, "GET", "/api/v1/anousith/verification", 200, "true")
	call(a, "GET", "/api/v1/anousith/requested?date=bad", 400, "")
	call(a, "GET", "/api/v1/anousith/requested?date=2030-12-31", 200, "[]")
	fake.mode = "parcel"
	call(a, "GET", "/api/v1/anousith/requested?date=2030-12-31", 200, "FX123")
	if fake.logins != initial+1 {
		t.Fatal("lookup logged in again")
	}
	after = fake.calls
	saveDraft := func(tenant, origin string, want int) {
		t.Helper()
		body := fmt.Sprintf(`{"deliveryCourier":"Anousith Express","branchId":"2","carrierCategoryId":"46","shipmentDraft":{"originBranchId":"%s","originBranchName":"forged","state":"booked","parcelName":"Sample","weightKg":1,"lengthCm":2,"widthCm":3,"heightCm":4,"recipient":"Fixture","phone":"+8562012345678","cod":true,"codAmount":19000,"feePaid":true}}`, origin)
		r := httptest.NewRequest("PUT", "/orders/"+order.ID+"/status", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Account-ID", tenant)
		res, e := app.Test(r)
		check(e)
		defer res.Body.Close()
		if res.StatusCode != want {
			t.Fatalf("draft status %d expected %d", res.StatusCode, want)
		}
	}
	saveDraft(b, "1", 400)
	saveDraft(a, "missing", 400)
	saveDraft(a, "1", 200)
	firstDraft, firstErr := h.Orders.GetOrder(context.Background(), a, order.ID)
	check(firstErr)
	saveDraft(a, "1", 200)
	loaded, e := h.Orders.GetOrder(context.Background(), a, order.ID)
	check(e)
	if !loaded.UpdatedAt.Equal(firstDraft.UpdatedAt) {
		t.Fatal("draft replay changed order")
	}
	d := loaded.ShipmentDraft
	if fake.calls != after || d == nil || d.State != "draft" || d.OriginBranchName != "Branch1" || d.OriginProvinceID != "1" || loaded.BranchProvinceID != "2" || loaded.BranchName != "Branch2" || loaded.CarrierReferencePrice == nil || *loaded.CarrierReferencePrice != 8000 || loaded.CODAmount != order.CODAmount || loaded.TotalAmount != order.TotalAmount || loaded.PaymentStatus != "unpaid" || loaded.FulfillmentStatus != "confirmed" || loaded.DeliveryTracking != "" {
		t.Fatal("draft isolation")
	}

	remembered, err := h.Orders.UpdateOrderStatus(context.Background(), a, order.ID, usecase.UpdateOrderStatusInput{ShipmentDraft: d, RememberOrigin: true})
	check(err)
	if remembered.Warehouse == nil || remembered.Warehouse.DefaultAnousithOriginID != "1" || remembered.Warehouse.DefaultAnousithOriginName != "Branch1" {
		t.Fatal("warehouse origin was not saved")
	}
	if _, err := h.Orders.UpdateOrderStatus(context.Background(), b, order.ID, usecase.UpdateOrderStatusInput{ShipmentDraft: d, RememberOrigin: true}); err == nil {
		t.Fatal("foreign workspace changed origin")
	}
	if fake.calls != after {
		t.Fatal("remember origin called carrier")
	}
	fake.mode = "blocked"
	call(a, "GET", dirURL+"?refresh=1", 429, "carrier_limit")
	before = fake.calls
	h.anousith = newService()
	call(a, "GET", dirURL, 200, "fetchedAt")
	call(a, "GET", dirURL+"?refresh=1", 429, "carrier_limit")
	call(a, "GET", "/api/v1/anousith/requested?date=2030-12-31", 429, "carrier_limit")
	call(a, "POST", "/account", 200, "connected")
	if before != fake.calls {
		t.Fatal("blocked workspace made requests")
	}
	check(g.Where("account_id=?", a).Delete(&db.AnousithCooldown{}).Error)
	fake.mode = "foreign"
	call(a, "POST", path, 404, "unverified")
	fake.mode = "unavailable"
	call(a, "POST", path, 502, "unavailable")
	fake.mode = "restricted"
	call(a, "POST", path, 502, "unavailable")
	call(a, "GET", "/account", 200, "connected")
	fake.mode = "limited"
	call(a, "POST", path, 429, "carrier_limit")
	calls := fake.calls
	h.anousith = newService()
	call(a, "POST", path, 429, "carrier_limit")
	call(a, "GET", "/account", 200, "connected")
	if fake.calls != calls {
		t.Fatal("cooldown ignored after restart")
	}
	check(g.Where("account_id=?", a).Delete(&db.AnousithCooldown{}).Error)
	fake.mode = "401"
	call(a, "POST", path, 422, "reconnect")
	call(a, "GET", "/account", 200, "reconnect")
	fake.mode = "other"
	call(a, "POST", "/account", 409, "conflict")
	fake.mode = ""
	call(a, "POST", "/account", 200, "connected")
	call(a, "POST", path, 200, "shipping")
	call(a, "POST", path, 200, "shipping")
	call(a, "POST", "/orders/"+other.ID+"/anousith", 409, "conflict")
	fake.mode = "returning"
	call(a, "POST", path, 200, "TRANSIT_TO_ORIGIN_BRANCH")
	fake.mode = "delivered"
	call(a, "POST", path, 200, "returned")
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
	call(a, "GET", "/account", 200, "connected")
	fake.mode = "daily"
	call(b, "POST", "/account", 429, "carrier_limit")
	before = fake.calls
	call(b, "POST", "/account", 429, "carrier_limit")
	if fake.calls != before+1 {
		t.Fatal("manual login was blocked by the local-only backoff")
	}
	// A genuine Retry-After must supersede the fabricated local window.
	fake.mode = "limited"
	call(b, "POST", "/account", 429, "carrier_limit")
	before = fake.calls
	call(b, "POST", "/account", 429, "carrier_limit")
	if fake.calls != before {
		t.Fatal("provider retry-after was ignored")
	}
	fake.mode = ""
	h.anousith = newService()
	// Successful manual login clears its old invented local window, allowing
	// all six authenticated queries without touching other workspaces.
	c := uuid.NewString()
	fake.mode = "daily"
	call(c, "POST", "/account", 429, "carrier_limit")
	fake.mode = ""
	call(c, "POST", "/account", 200, "connected")
	var cooldowns int64
	check(g.Model(&db.AnousithCooldown{}).Where("account_id=?", c).Count(&cooldowns).Error)
	if cooldowns != 0 {
		t.Fatal("successful login retained stale local backoff")
	}
	// Existing deployments may already have both a newer session and a legacy row.
	check(g.Create(&db.AnousithCooldown{AccountID: c, RetryAt: time.Now().Add(30 * time.Minute), LocalBackoff: true}).Error)
	call(c, "GET", dirURL+"?refresh=1", 200, "branches")
	call(c, "GET", "/api/v1/anousith/verification", 200, "true")
	call(c, "GET", "/api/v1/anousith/requested?date=2030-12-31", 200, "[]")
	count := fake.logins
	_, err = h.anousith.Sync(context.Background(), a, order.ID, "FX001")
	if err != usecase.ErrShipmentConflict || fake.logins != count {
		t.Fatal("background sync did not reuse connected session", err)
	}
	call(a, "GET", "/account", 200, "connected")
	call(a, "DELETE", "/account", 200, "disconnected")
	check(g.Model(&db.AnousithShipment{}).Where("account_id=? AND order_id=? AND tracking=?", a, order.ID, "FX001").Count(&n).Error)
	if n != 1 {
		t.Fatal("disconnect removed shipment evidence")
	}
	var preserved db.OrderModel
	check(g.Where("id=? AND account_id=?", order.ID, a).First(&preserved).Error)
	if !preserved.UpdatedAt.Equal(result.UpdatedAt) || preserved.DeliveryTracking != result.DeliveryTracking || preserved.ShipmentDraft == nil {
		t.Fatal("disconnect changed order or draft")
	}
}

func TestCarrierInboxFailureStatus(t *testing.T) {
	cases := []struct {
		cause  error
		want   string
		status int
	}{
		{&carrier.InboxFailure{Stage: "requested", Cause: carrier.QueryGraphQL}, "inbox_requested_graphql", 424},
		{&carrier.InboxFailure{Stage: "accepted", Cause: context.DeadlineExceeded}, "inbox_accepted_timeout", 424},
		{&carrier.InboxFailure{Stage: "cache_write", Cause: fmt.Errorf("private fixture error must not escape")}, "inbox_cache_write_validation", 424},
		{&carrier.InboxFailure{Stage: "cooldown_write", Cause: fmt.Errorf("private fixture error must not escape")}, "inbox_cooldown_write_validation", 424},
		{&carrier.InboxFailure{Stage: "requested", Cause: &carrier.RateLimit{Until: time.Now().Add(time.Minute)}}, "carrier_limit", 429},
	}
	for _, tc := range cases {
		h := Handler{}
		app := fiber.New()
		app.Get("/inbox", func(c fiber.Ctx) error { c.Locals("accountID", "fixture"); return c.Next() }, h.carrierHandler(func(context.Context, fiber.Ctx, string) (any, error) { return nil, tc.cause }, func() bool { return true }))
		res, e := app.Test(httptest.NewRequest(http.MethodGet, "/inbox", nil))
		if e != nil {
			t.Fatal(e)
		}
		b, e := io.ReadAll(res.Body)
		res.Body.Close()
		if e != nil || res.StatusCode != tc.status || !strings.Contains(string(b), tc.want) || strings.Contains(string(b), "private fixture") {
			t.Fatalf("status=%d response=%s err=%v", res.StatusCode, b, e)
		}
	}
}
