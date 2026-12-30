package httpx

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/infrastructure/repository"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestMultiChannelCartDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	check(e)
	check(g.AutoMigrate(&db.OrderModel{}, &db.OrderItemModel{}, &db.ProductModel{}, &db.WarehouseModel{}, &db.WarehouseStockModel{}, &db.StockMovement{}, &db.LeadModel{}, &db.ChatMessageModel{}, &db.AutomationRuleModel{}, &db.AdEvidence{}, &db.SpendSnapshot{}, &db.MetaWhatsAppConnectionModel{}, &db.MetaPageTokenModel{}))
	a, p, q, w := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	quantity := int64(10)
	price1, price2, cost := 100., 200., 30.
	check(g.Create(&db.ProductModel{ID: p, AccountID: a, Quantity: &quantity, SalePrice: &price1, Cost: &cost, Variants: `[{"color":"red","size":"M","price":105,"quantity":10}]`}).Error)
	check(g.Create(&db.ProductModel{ID: q, AccountID: a, Quantity: &quantity, SalePrice: &price2, Cost: &cost}).Error)
	check(g.Create(&db.WarehouseModel{ID: w, AccountID: a}).Error)
	for _, id := range []string{p, q} {
		check(g.Create(&db.WarehouseStockModel{ID: uuid.NewString(), AccountID: a, ProductID: id, WarehouseID: w, Quantity: 10}).Error)
	}
	fb, wa := uuid.NewString(), uuid.NewString()
	check(g.Omit("AssignedUserID").Create(&db.LeadModel{ID: fb, AccountID: a, PageID: "page", SenderID: "test", SourceType: "ad", SourceID: "ad-fb", ProductID: p}).Error)
	check(g.Omit("AssignedUserID", "ProductID").Create(&db.LeadModel{ID: wa, AccountID: a, PageID: "wa", SenderID: "test", SourceType: "whatsapp"}).Error)
	check(g.Create(&db.AutomationRuleModel{ID: uuid.NewString(), AccountID: a, PageID: "page", TriggerType: "ad", TriggerValue: "ad-fb", ProductID: &p, ReplySetID: uuid.NewString(), IsActive: true}).Error)
	repo := repository.NewGormChat(g)
	stream := usecase.NewChatStream(repo)
	leads := usecase.NewLeads(g, nil, stream, "v23.0")
	u := usecase.NewOrders(g, nil, stream, nil)
	ctx := t.Context()
	check(repo.SaveMessage(ctx, usecase.ChatEvent{AccountID: a, PageID: "page", SenderID: "test", Message: "Test FB", Type: "text", Platform: "facebook"}))
	check(repo.SaveMessage(ctx, usecase.ChatEvent{AccountID: a, PageID: "wa", SenderID: "test", Message: "Test WA", Type: "text", Platform: "whatsapp"}))
	newName := "WA only"
	updated, e := leads.UpdateLeadDetailsForPage(ctx, a, "wa", "test", usecase.LeadDetailsInput{Name: &newName})
	check(e)
	if updated.ID != wa {
		t.Fatal("wrong Page lead updated")
	}
	var original db.LeadModel
	check(g.Where("id=?", fb).First(&original).Error)
	if original.Name == newName {
		t.Fatal("cross-channel update")
	}
	if _, e = leads.GetLeadBySender(ctx, a, "test"); e == nil {
		t.Fatal("ambiguous legacy sender lookup")
	}
	raw, e := exec.Command("node", "../../../../frontend/tests/quick-order.mjs", p, w, fb, uuid.NewString(), q).CombinedOutput()
	if e != nil {
		t.Fatal(string(raw))
	}
	var in usecase.CreateOrderInput
	check(json.Unmarshal(raw, &in))
	if len(in.Items) != 2 {
		t.Fatal("UI cart omitted product")
	}
	h := Handler{Orders: u}
	app := fiber.New()
	staff := uuid.NewString()
	app.Post("/api/v1/orders", func(c fiber.Ctx) error { c.Locals(userIDKey, staff); c.Locals("accountID", a); return h.createOrder(c) })
	post := func(input usecase.CreateOrderInput, expected int) db.OrderModel {
		t.Helper()
		raw, _ := json.Marshal(input)
		r := httptest.NewRequest("POST", "/api/v1/orders", bytes.NewReader(raw))
		r.Header.Set("Content-Type", "application/json")
		resp, e := app.Test(r)
		check(e)
		defer resp.Body.Close()
		if resp.StatusCode != expected {
			var body any
			json.NewDecoder(resp.Body).Decode(&body)
			t.Fatalf("status %d wanted %d: %v", resp.StatusCode, expected, body)
		}
		var result db.OrderModel
		if expected == 201 {
			check(json.NewDecoder(resp.Body).Decode(&result))
		}
		return result
	}
	fbOrder := post(in, 201)
	if len(fbOrder.Items) != 2 || fbOrder.TotalAmount != 505 || fbOrder.PageID != "page" || fbOrder.CustomerPlatform != "facebook" || fbOrder.VerifiedAd != "ad-fb" || fbOrder.CreatorID != staff {
		t.Fatalf("FB cart invalid: total=%v items=%d channel=%s ad=%s", fbOrder.TotalAmount, len(fbOrder.Items), fbOrder.CustomerPlatform, fbOrder.VerifiedAd)
	}
	if post(in, 201).ID != fbOrder.ID {
		t.Fatal("duplicate order")
	}
	in.Key = uuid.NewString()
	in.PageID = "wa"
	in.LeadID = wa
	waOrder := post(in, 201)
	if waOrder.CustomerPlatform != "whatsapp" || waOrder.PageID != "wa" || waOrder.SenderID != "test" || waOrder.VerifiedAd != "" {
		t.Fatal("wrong WA source")
	}
	in.Key = uuid.NewString()
	in.LeadID = fb
	post(in, 400)
	for id, want := range map[string]int64{p: 8, q: 6} {
		var row db.WarehouseStockModel
		check(g.Where("account_id=? AND warehouse_id=? AND product_id=?", a, w, id).First(&row).Error)
		if row.Quantity != want {
			t.Fatalf("stock mismatch for %s %d wanted %d", id, row.Quantity, want)
		}
	}
	tender := 500.0
	pos := usecase.CreateOrderInput{POS: true, CashReceived: &tender, Key: uuid.NewString(), Confirmed: true, WarehouseID: w, Currency: "LAK", PaymentMethod: "cash", PaymentStatus: "paid", FulfillmentStatus: "delivered", DeliveryCourier: "Store Pickup", Discount: 5, Items: []usecase.CreateOrderItemInput{{ProductID: p, Color: "red", Size: "M", Quantity: 1, UnitPrice: 105}, {ProductID: q, Quantity: 1, UnitPrice: 200}}}
	sale := post(pos, 201)
	if sale.CashReceived == nil || *sale.CashReceived != 500 || sale.ChangeAmount == nil || *sale.ChangeAmount != 200 {
		t.Fatal("cash receipt does not reconcile")
	}
	if sale.Origin != "pos" || sale.TotalAmount != 300 || sale.CreatorID != staff || !(sale.CustomerName == "Walk-in") || sale.PageID != "" {
		t.Fatal("POS receipt mismatch")
	}
	if post(pos, 201).ID != sale.ID {
		t.Fatal("duplicate POS receipt")
	}
	pos.Key = uuid.NewString()
	pos.Items[1].Quantity = 100
	post(pos, 400)
	pos.Items[1].Quantity = 1
	pos.Items[1].UnitPrice = 1
	post(pos, 400)
	pos.Items[1].UnitPrice = 200
	pos.Discount = 1000
	post(pos, 400)
	pos.Discount = 0
	short := 1.0
	pos.CashReceived = &short
	post(pos, 400)
	pos.CashReceived = &tender
	for id, want := range map[string]int64{p: 7, q: 5} {
		var row db.WarehouseStockModel
		check(g.Where("account_id=? AND warehouse_id=? AND product_id=?", a, w, id).First(&row).Error)
		if row.Quantity != want {
			t.Fatalf("POS stock mismatch: %d want %d", row.Quantity, want)
		}
	}
	inv := usecase.NewInventory(g)
	if inv.SetProductStock(ctx, a, p, w, -1, nil) == nil {
		t.Fatal("negative stock accepted")
	}
	if inv.SetProductStock(ctx, uuid.NewString(), p, w, 5, nil) == nil {
		t.Fatal("cross-tenant stock accepted")
	}
	check(inv.SetProductStock(ctx, a, q, w, 12, nil))
	var adjusted db.ProductModel
	check(g.Where("id=?", q).First(&adjusted).Error)
	if adjusted.Quantity == nil || *adjusted.Quantity != 12 {
		t.Fatal("stock management did not reconcile total")
	}

	// Same product has two distinct SKUs and two warehouses; the larger total
	// at another location cannot be used to sell an unavailable color.
	shoes, w2 := uuid.NewString(), uuid.NewString()
	z := int64(0)
	shoePrice := 150.
	check(g.Create(&db.ProductModel{ID: shoes, AccountID: a, Quantity: &z, SalePrice: &shoePrice, Variants: `[{"color":"black","size":"42","quantity":0},{"color":"white","size":"42","quantity":0}]`}).Error)
	check(g.Create(&db.WarehouseModel{ID: w2, AccountID: a, Name: "Branch 2"}).Error)
	receive := usecase.StockAdjustment{RequestKey: uuid.NewString(), WarehouseID: w, Reason: "received", Color: "black", Size: "42", Quantity: 4}
	check(inv.AdjustStock(ctx, a, shoes, staff, receive))
	check(inv.AdjustStock(ctx, a, shoes, staff, receive))
	receive.RequestKey = uuid.NewString()
	receive.WarehouseID = w2
	receive.Color = "white"
	receive.Quantity = 9
	check(inv.AdjustStock(ctx, a, shoes, staff, receive))
	damage := usecase.StockAdjustment{RequestKey: uuid.NewString(), WarehouseID: w, Reason: "damaged", Color: "black", Size: "42", Quantity: 1, Note: "broken sole"}
	check(inv.AdjustStock(ctx, a, shoes, staff, damage))
	damage.RequestKey = uuid.NewString()
	damage.Quantity = 8
	if inv.AdjustStock(ctx, a, shoes, staff, damage) == nil {
		t.Fatal("accepted excessive damaged quantity")
	}
	pos.Discount = 0
	pos.Key = uuid.NewString()
	pos.Items = []usecase.CreateOrderItemInput{{ProductID: shoes, Color: "white", Size: "42", Quantity: 1, UnitPrice: 150}}
	post(pos, 400)
	pos.Key = uuid.NewString()
	pos.Items[0].Color = "black"
	post(pos, 201)
	count := usecase.StockAdjustment{RequestKey: uuid.NewString(), WarehouseID: w2, Reason: "count", Note: "Physical count", Counts: []usecase.SKUCount{{Color: "black", Size: "42", Quantity: 1}, {Color: "white", Size: "42", Quantity: 8}}}
	check(inv.AdjustStock(ctx, a, shoes, staff, count))
	rows, e := inv.LocationStocks(ctx, a, w2)
	check(e)
	if len(rows) != 1 || rows[0].ProductID != shoes || rows[0].Quantity != 9 {
		t.Fatal("location stock snapshot mismatch")
	}
	if _, e = inv.LocationStocks(ctx, uuid.NewString(), w2); e == nil {
		t.Fatal("location stocks leaked across account")
	}
	var final db.ProductModel
	check(g.Where("id=?", shoes).First(&final).Error)
	if final.Quantity == nil || *final.Quantity != 11 {
		t.Fatalf("wrong reconciled stock: %v", final.Quantity)
	}
	hist, e := inv.StockHistory(ctx, a, shoes)
	check(e)
	if len(hist) != 4 {
		t.Fatalf("duplicate or missing stock movements: %d", len(hist))
	}
	otherHist, e := inv.StockHistory(ctx, uuid.NewString(), shoes)
	check(e)
	if len(otherHist) != 0 {
		t.Fatal("cross tenant movement leak")
	}

}
