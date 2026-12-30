package httpx

import (
	"bytes"
	"encoding/json"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/infrastructure/repository"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
)

func TestCheckoutDB(t *testing.T) {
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
	check(g.AutoMigrate(&db.AdEvidence{}, &db.OrderModel{}, &db.OrderItemModel{}, &db.ProductModel{}, &db.WarehouseStockModel{}, &db.WarehouseModel{}, &db.PurchaseSKUCost{}, &db.StaffCommissionRate{}, &db.StockMovement{}, &db.StockReservation{}, &db.StockReservationLine{}, &db.WorkspaceAuditEvent{}, &db.MembershipModel{}, &db.WarehouseScopePolicy{}, &db.SpendSnapshot{}, &db.LeadModel{}, &db.AutomationRuleModel{}))
	a, p, w := uuid.NewString(), uuid.NewString(), uuid.NewString()
	q := int64(2)
	price, cost := 100., 30.
	check(g.Create(&db.ProductModel{ID: p, AccountID: a, Quantity: &q, SalePrice: &price, Cost: &cost, Variants: `[{"color":"red","size":"M","price":105,"quantity":2}]`}).Error)
	check(g.Create(&db.WarehouseModel{ID: w, AccountID: a}).Error)
	check(g.Create(&db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, ProductID: p, WarehouseID: w, Quantity: 2}).Error)
	check(g.AutoMigrate(&db.ChatMessageModel{}))
	repo := repository.NewGormChat(g)
	check(repo.SaveMessage(t.Context(), usecase.ChatEvent{AccountID: a, PageID: "page", SenderID: "test", Platform: "facebook", Type: "text", Message: "Test"}))
	check(repo.SaveMessage(t.Context(), usecase.ChatEvent{AccountID: uuid.NewString(), PageID: "page", SenderID: "test", Platform: "whatsapp", Type: "text", Message: "Test"}))
	u := usecase.NewOrders(g, nil, usecase.NewChatStream(repo), nil)
	h := Handler{Orders: u}
	app := fiber.New()
	staff := uuid.NewString()
	app.Post("/api/v1/orders", func(c fiber.Ctx) error { c.Locals(userIDKey, staff); c.Locals("accountID", a); return h.createOrder(c) })
	ctx := t.Context()
	in := usecase.CreateOrderInput{Key: uuid.NewString(), Confirmed: true, WarehouseID: w, SenderID: "test", PageID: "page", CustomerName: "Synthetic", CustomerAddress: "Fixture", CustomerPhone: "02012345678", PaymentMethod: "cod", PaymentStatus: "unpaid", Items: []usecase.CreateOrderItemInput{{ProductID: p, Color: "red", Size: "M", Quantity: 1, UnitPrice: 105}}}
	post := func(code int) db.OrderModel {
		t.Helper()
		b, _ := json.Marshal(in)
		r := httptest.NewRequest("POST", "/api/v1/orders", bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		res, e := app.Test(r)
		check(e)
		defer res.Body.Close()
		if res.StatusCode != code {
			var msg any
			json.NewDecoder(res.Body).Decode(&msg)
			t.Fatal(res.StatusCode, msg)
		}
		var o db.OrderModel
		if code == 201 {
			check(json.NewDecoder(res.Body).Decode(&o))
		}
		return o
	}
	for _, ad := range []string{"A", "B"} {
		id := uuid.NewString()
		check(g.Omit("AssignedUserID").Create(&db.LeadModel{ID: id, AccountID: a, PageID: "page", SenderID: "test", SourceType: "ad", SourceID: ad, ProductID: p}).Error)
		check(g.Create(&db.AutomationRuleModel{ID: uuid.NewString(), AccountID: a, PageID: "page", TriggerType: "ad", TriggerValue: ad, ProductID: &p, ReplySetID: uuid.NewString()}).Error)
		check(u.SaveSpend(ctx, a, db.SpendSnapshot{AdID: ad, AdAccount: ad, Currency: "LAK", Spend: 5, FX: 1}))
		in.Key = uuid.NewString()
		in.LeadID = id
		b, e := exec.Command("node", "../../../../frontend/tests/quick-order.mjs", p, w, id, in.Key).CombinedOutput()
		if e != nil {
			t.Fatal(string(b))
		}
		in = usecase.CreateOrderInput{}
		check(json.Unmarshal(b, &in))
		original := in.SenderID
		in.SenderID = "foreign"
		post(400)
		in.SenderID = original
		in.Items[0].UnitPrice = 1
		post(400)
		in.Items[0].UnitPrice = 105
		o := post(201)
		if o.CustomerPlatform != "facebook" || o.CreatorID != staff || o.Origin != "live_chat" || o.SenderID != "test" || o.PageID != "page" || o.LeadID == nil || *o.LeadID != id {
			t.Fatal("incorrect order provenance")
		}
		if post(201).ID != o.ID || o.AdAccount != ad || o.TotalAmount != 105 {
			t.Fatal("replay or attribution")
		}
		if _, e := u.GetOrder(ctx, uuid.NewString(), o.ID); e == nil {
			t.Fatal("tenant leak")
		}
		carrier, tracking, shippingStatus, label := "Fixture", "SYN-01", "shipping", "https://example.invalid/label"
		_, e = u.UpdateOrderStatus(ctx, a, o.ID, usecase.UpdateOrderStatusInput{DeliveryCourier: &carrier, DeliveryTracking: &tracking, FulfillmentStatus: &shippingStatus, LabelURL: &label})
		check(e)
		statusText, e := u.Status(ctx, *o.StatusToken)
		check(e)
		if statusText != "shipping" {
			t.Fatal(statusText)
		}
		if ad == "A" {
			delivered, settled := "delivered", "settled"
			fee, shipping := 2., 3.
			_, e = u.UpdateOrderStatus(ctx, a, o.ID, usecase.UpdateOrderStatusInput{FulfillmentStatus: &delivered, CODTransferStatus: &settled, Fees: &fee, ActualShipping: &shipping})
			check(e)
		}
		if ad == "B" {
			returned := "returned"
			_, e = u.UpdateOrderStatus(ctx, a, o.ID, usecase.UpdateOrderStatusInput{FulfillmentStatus: &returned})
			check(e)
			status := "refunded"
			_, e := u.UpdateOrderStatus(ctx, a, o.ID, usecase.UpdateOrderStatusInput{PaymentStatus: &status})
			check(e)
		}
	}
	in.Key = uuid.NewString()
	post(400)
	rows, e := u.Profit(ctx, a)
	check(e)
	if len(rows) != 2 {
		t.Fatal("grouping")
	}
	for _, r := range rows {
		if r.Orders != 1 || r.Account == "A" && (r.Estimated != 65 || r.Settled != 65) || r.Account == "B" && r.Estimated != -35 {
			t.Fatal(r)
		}
	}
	testInviteAndImport(t, g, a, p, w)
}
