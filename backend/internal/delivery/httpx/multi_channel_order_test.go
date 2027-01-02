package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/meta-super-app/backend/internal/domain"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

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
	check(g.AutoMigrate(&db.OrderModel{}, &db.OrderItemModel{}, &db.ProductModel{}, &db.WarehouseModel{}, &db.WarehouseStockModel{}, &db.StockMovement{}, &db.StockReservation{}, &db.StockReservationLine{}, &db.WorkspaceAuditEvent{}, &db.MembershipModel{}, &db.WarehouseScopePolicy{}, &db.PurchaseSKUCost{}, &db.StaffCommissionRate{}, &db.MoneyEvent{}, &db.CODAdvance{}, &db.CODSupplementLine{}, &db.CashDayClose{}, &db.LeadModel{}, &db.ChatMessageModel{}, &db.AutomationRuleModel{}, &db.AdEvidence{}, &db.SpendSnapshot{}, &db.MetaWhatsAppConnectionModel{}, &db.MetaPageTokenModel{}))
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
	// An inbound written after staff reviewed the cart must prevent creation.
	if in.ChatReviewedSeq == nil || *in.ChatReviewedSeq != 0 {
		t.Fatal("UI did not submit reviewed chat sequence")
	}
	check(repo.SaveMessage(ctx, usecase.ChatEvent{AccountID: a, PageID: "page", SenderID: "test", Inbound: true, Platform: "facebook", MID: "qa-unseen", Type: "text", Message: "Change size"}))
	post(in, 409)
	var before db.WarehouseStockModel
	check(g.Where("account_id=? AND warehouse_id=? AND product_id=?", a, w, p).Take(&before).Error)
	if before.Quantity != 10 {
		t.Fatalf("unreviewed chat changed stock: %d", before.Quantity)
	}
	latest, err := repo.LatestInboundSequence(ctx, a, "page", "test")
	check(err)
	if latest == 0 {
		t.Fatal("missing persisted inbound")
	}
	in.ChatReviewedSeq = &latest
	// Foreign tenant, page and recipient must not affect this conversation.
	check(repo.SaveMessage(ctx, usecase.ChatEvent{AccountID: uuid.NewString(), PageID: "page", SenderID: "test", Inbound: true, Platform: "facebook", MID: "qa-other-tenant", Type: "text", Message: "Foreign"}))
	check(repo.SaveMessage(ctx, usecase.ChatEvent{AccountID: a, PageID: "page", SenderID: "other", Inbound: true, Platform: "facebook", MID: "qa-other-sender", Type: "text", Message: "Foreign"}))
	fbOrder := post(in, 201)
	if len(fbOrder.Items) != 2 || fbOrder.TotalAmount != 505 || fbOrder.PageID != "page" || fbOrder.CustomerPlatform != "facebook" || fbOrder.VerifiedAd != "ad-fb" || fbOrder.CreatorID != staff {
		t.Fatalf("FB cart invalid: total=%v items=%d channel=%s ad=%s", fbOrder.TotalAmount, len(fbOrder.Items), fbOrder.CustomerPlatform, fbOrder.VerifiedAd)
	}
	check(repo.SaveMessage(ctx, usecase.ChatEvent{AccountID: a, PageID: "page", SenderID: "test", Inbound: true, Platform: "facebook", MID: "qa-after-order", Type: "text", Message: "Later update"}))
	if post(in, 201).ID != fbOrder.ID {
		t.Fatal("duplicate order")
	}
	in.Key = uuid.NewString()
	in.PageID = "wa"
	in.LeadID = wa
	waReviewed := uint64(0)
	in.ChatReviewedSeq = &waReviewed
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
	var receipts []db.MoneyEvent
	check(g.Where("account_id=? AND order_id=? AND kind='receipt'", a, sale.ID).Find(&receipts).Error)
	if len(receipts) != 1 || receipts[0].AmountMinor != 300 || receipts[0].Method != "cash" {
		t.Fatalf("POS cash ledger mismatch: %+v", receipts)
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
	pos.Discount = 0.5
	post(pos, 400)
	pos.Discount = 0
	fraction := 500.5
	pos.CashReceived = &fraction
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
	if len(hist) != 5 {
		t.Fatalf("duplicate or missing stock movements: %d", len(hist))
	}
	otherHist, e := inv.StockHistory(ctx, uuid.NewString(), shoes)
	check(e)
	if len(otherHist) != 0 {
		t.Fatal("cross tenant movement leak")
	}

	batch := usecase.StockAdjustment{RequestKey: uuid.NewString(), WarehouseID: w2, Reason: "received", Counts: []usecase.SKUCount{{Color: "black", Size: "42", Quantity: 2}, {Color: "white", Size: "42", Quantity: 3}}}
	check(inv.AdjustStock(ctx, a, shoes, staff, batch))
	check(inv.AdjustStock(ctx, a, shoes, staff, batch))
	batch.Counts[0].Quantity = 3
	if inv.AdjustStock(ctx, a, shoes, staff, batch) == nil {
		t.Fatal("changed stock adjustment replay accepted")
	}
	batch.RequestKey = uuid.NewString()
	batch.Reason = "damaged"
	batch.Note = "Test damage"
	batch.Counts[0].Quantity = 1
	batch.Counts[1].Quantity = 100
	if inv.AdjustStock(ctx, a, shoes, staff, batch) == nil {
		t.Fatal("atomic batch damage overdraw accepted")
	}
	rows, e = inv.LocationStocks(ctx, a, w2)
	check(e)
	if len(rows) != 1 || rows[0].Quantity != 14 {
		t.Fatal("batch stock receipt or rollback mismatch")
	}
	var mapQty map[string]int64
	check(json.Unmarshal([]byte(rows[0].SKUStock), &mapQty))
	if mapQty[`["black","42"]`] != 3 || mapQty[`["white","42"]`] != 11 {
		t.Fatalf("wrong batch SKU quantities: %v", mapQty)
	}
	hist, e = inv.StockHistory(ctx, a, shoes)
	check(e)
	if len(hist) != 6 {
		t.Fatal("batch replay duplicated movement")
	}

	unpaid := usecase.CreateOrderInput{Key: uuid.NewString(), Confirmed: true, WarehouseID: w, Currency: "LAK", CustomerName: "QA unpaid", CustomerPhone: "02012345678", PaymentMethod: "Bank Transfer", PaymentStatus: "unpaid", FulfillmentStatus: "pending", DeliveryCourier: "Other", Items: []usecase.CreateOrderItemInput{{ProductID: q, Quantity: 1, UnitPrice: 200}}}
	unpaidOrder := post(unpaid, 201)
	if unpaidOrder.PrepaidAmount != 0 || unpaidOrder.PaymentStatus != "unpaid" || unpaidOrder.CODAmount != 0 {
		t.Fatal("unpaid transfer incorrectly counted as received money")
	}
	paidStatus, unpaidStatus := "paid", "unpaid"
	updatedPay, e := u.UpdateOrderStatus(ctx, a, unpaidOrder.ID, usecase.UpdateOrderStatusInput{PaymentStatus: &paidStatus})
	check(e)
	if updatedPay.PrepaidAmount != unpaidOrder.TotalAmount {
		t.Fatal("recorded transfer is missing prepaid amount")
	}
	updatedPay, e = u.UpdateOrderStatus(ctx, a, unpaidOrder.ID, usecase.UpdateOrderStatusInput{PaymentStatus: &unpaidStatus})
	check(e)
	if updatedPay.PrepaidAmount != 0 {
		t.Fatal("unpaid status retains revenue received")
	}
	ship, fees, returns := 10., 5., 2.
	updatedPay, e = u.UpdateOrderStatus(ctx, a, unpaidOrder.ID, usecase.UpdateOrderStatusInput{ActualShipping: &ship, Fees: &fees, ReturnFee: &returns})
	check(e)
	expectedCost := unpaidOrder.ProductCost + unpaidOrder.PackagingCost + ship + fees + returns
	if updatedPay.TotalVariableCost != expectedCost || updatedPay.NetProfitBeforeAds != unpaidOrder.TotalAmount-expectedCost {
		t.Fatal("persisted order costs and profit do not reconcile")
	}

	unpaid.Key = uuid.NewString()
	unpaid.PaymentMethod = "COD"
	unpaid.PaymentStatus = "paid"
	post(unpaid, 400)

	defaultCourier := "HAL Logistics"
	edited, err := inv.UpdateWarehouse(ctx, a, w2, usecase.UpdateWarehouseInput{DefaultCourier: &defaultCourier})
	check(err)
	if edited.ID != w2 || edited.DefaultCourier != defaultCourier {
		t.Fatalf("warehouse default not saved: %+v", edited)
	}
	invalidCourier := "invalid fixture courier"
	if _, err = inv.UpdateWarehouse(ctx, a, w2, usecase.UpdateWarehouseInput{DefaultCourier: &invalidCourier}); err == nil {
		t.Fatal("invalid default courier accepted")
	}
	identity := salesRoleIdentity{account: a, users: map[string]string{}}
	for _, role := range []string{"owner", "member", "viewer", "sales"} {
		id, mid := uuid.NewString(), uuid.NewString()
		identity.users[role] = id
		check(g.Create(&db.MembershipModel{ID: mid, AccountID: a, UserID: id, Role: role}).Error)
		if role == "member" {
			check(g.Create(&db.WarehouseScopePolicy{MembershipID: mid, WarehouseIDs: []string{w}}).Error)
		}
	}
	roleHandler := Handler{auth: usecase.NewAuth(identity, identity, nil, identity), tokens: identity, Orders: u, Product: usecase.NewProduct(repository.NewGorm(g)), Inventory: inv}
	roleApp := roleHandler.App()
	roleCall := func(role, account, method, path string, body any, want int) string {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+role)
		req.Header.Set("X-Account-ID", account)
		response, err := roleApp.Test(req)
		check(err)
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		check(err)
		if response.StatusCode != want {
			t.Fatalf("%s %s %s got %d want %d: %s", role, method, path, response.StatusCode, want, data)
		}
		return string(data)
	}
	roleCall("viewer", a, "GET", "/api/v1/orders", nil, 200)
	roleCall("sales", a, "GET", "/api/v1/orders", nil, 200)
	roleCall("sales", a, "POST", "/api/v1/orders", map[string]any{"rememberOrigin": true}, 403)
	roleCall("sales", a, "GET", "/api/v1/meta/pages", nil, 403)
	roleCall("sales", a, "GET", "/api/v1/meta/ad-accounts", nil, 403)
	roleCall("sales", a, "POST", "/api/v1/meta/pages/connect", map[string]string{}, 403)
	roleCall("sales", a, "POST", "/api/v1/automations", map[string]string{}, 403)
	roleCall("sales", a, "PUT", "/api/v1/orders/"+unpaidOrder.ID+"/status", map[string]string{}, 403)
	roleCall("sales", a, "POST", "/api/v1/chat/send", map[string]string{}, 400)
	roleCall("sales", uuid.NewString(), "POST", "/api/v1/chat/send", map[string]string{}, 403)
	roleCall("member", a, "POST", "/api/v1/chat/send", map[string]string{}, 403)

	roleCall("viewer", a, "POST", "/api/v1/orders", pos, 403)
	memberWarehouses := roleCall("member", a, "GET", "/api/v1/warehouses", nil, 200)
	if !strings.Contains(memberWarehouses, `"warehouseRestricted":true`) || strings.Contains(memberWarehouses, w2) {
		t.Fatal("restricted warehouse response did not expose correct scope")
	}
	ownerWarehouses := roleCall("owner", a, "GET", "/api/v1/warehouses", nil, 200)
	if !strings.Contains(ownerWarehouses, `"warehouseRestricted":false`) || !strings.Contains(ownerWarehouses, w2) {
		t.Fatal("unrestricted warehouse response did not expose correct scope")
	}
	roleCall("member", a, "GET", "/api/v1/warehouses/"+w+"/stock", nil, 200)
	roleCall("member", a, "GET", "/api/v1/warehouses/"+w2+"/stock", nil, 403)
	safeProducts := roleCall("member", a, "GET", "/api/v1/products", nil, 200)
	if !strings.Contains(safeProducts, `"warehouseRestricted":true`) {
		t.Fatal("catalog response lost warehouse scope")
	}
	if strings.Contains(safeProducts, `"cost"`) || strings.Contains(safeProducts, `"targetProfit"`) {
		t.Fatal("member received catalog costs")
	}
	safeOrders := roleCall("member", a, "GET", "/api/v1/orders", nil, 200)
	if strings.Contains(safeOrders, `"productCost"`) || strings.Contains(safeOrders, `"costPrice"`) {
		t.Fatal("member received order costs")
	}
	roleCall("member", a, "GET", "/api/v1/orders/profit", nil, 403)
	roleCall("member", a, "POST", "/api/v1/products/"+p+"/stock/adjust", nil, 403)
	roleCall("member", a, "POST", "/api/v1/meta/pages/connect", nil, 403)
	roleCall("member", a, "PUT", "/api/v1/orders/"+sale.ID+"/status", nil, 403)
	roleCall("member", uuid.NewString(), "GET", "/api/v1/orders", nil, 403)
	pos.Key = uuid.NewString()
	pos.Items = []usecase.CreateOrderItemInput{{ProductID: q, Quantity: 1, UnitPrice: 200}}
	staffReceipt := roleCall("member", a, "POST", "/api/v1/orders", pos, 201)
	if strings.Contains(staffReceipt, `"costPrice"`) || !strings.Contains(staffReceipt, `"origin":"pos"`) {
		t.Fatal("staff receipt payload incorrect")
	}
	check(g.AutoMigrate(&db.AnousithDirectory{}, &db.AnousithConnection{}))
	revision := uuid.NewString()
	check(g.Create(&db.AnousithConnection{AccountID: a, Merchant: "1", Ciphertext: []byte("synthetic"), Revision: revision, ExpiresAt: time.Now().Add(time.Hour)}).Error)
	dir := carrier.Directory{Branches: []carrier.Location{{ID: "12", Name: "Fixture branch", ProvinceID: "1", Province: "Fixture province", District: "Fixture district"}, {ID: "11", Name: "Fixture origin", ProvinceID: "1", Province: "Fixture province"}, {ID: "13", Name: "Other province origin", ProvinceID: "2", Province: "Other province"}}, Categories: []carrier.Category{{ID: "46", Title: "Custom"}}}
	rawDir, err := json.Marshal(dir)
	check(err)
	check(g.Create(&db.AnousithDirectory{AccountID: a, Revision: revision, Expires: time.Now().Add(time.Hour), Data: rawDir}).Error)
	check(g.Model(&db.ProductModel{}).Where("account_id=? AND id=?", a, q).Updates(map[string]any{"weight": 0.25, "package_length_cm": 25, "package_width_cm": 20, "package_height_cm": 5}).Error)
	savedDefault := usecase.CreateOrderInput{Key: uuid.NewString(), Confirmed: true, WarehouseID: w, PageID: "page", SenderID: "test", LeadID: fb, CustomerName: "Fixture", CustomerPhone: "02012345678", CustomerAddress: "", RememberDestination: true, BranchID: "12", ShippingOriginBranchID: "11", RememberOrigin: true, ShippingFee: 10, CarrierCategoryID: "46", DeliveryCourier: "Anousith Express", Currency: "LAK", PaymentStatus: "unpaid", PaymentMethod: "cod", FulfillmentStatus: "confirmed", Items: []usecase.CreateOrderItemInput{{ProductID: q, Quantity: 1, UnitPrice: 200}}}
	newOrder := post(savedDefault, 201)
	if newOrder.ShippingOriginBranchID != "11" || newOrder.ShippingOriginBranchName != "Fixture origin" || newOrder.CODAmount != 210 || newOrder.TotalAmount != 210 || newOrder.Warehouse == nil || newOrder.Warehouse.DefaultAnousithOriginID != "11" {
		t.Fatal("origin and COD freight not persisted")
	}
	if !strings.Contains(newOrder.CustomerAddress, "Fixture branch") || len(newOrder.Items) != 1 || newOrder.Items[0].WeightKg == nil || *newOrder.Items[0].WeightKg != 0.25 || newOrder.Items[0].PackageLengthCM == nil || *newOrder.Items[0].PackageLengthCM != 25 || newOrder.Items[0].PackageWidthCM == nil || *newOrder.Items[0].PackageWidthCM != 20 || newOrder.Items[0].PackageHeightCM == nil || *newOrder.Items[0].PackageHeightCM != 5 {
		t.Fatal("branch address derivation or weight snapshot failed")
	}
	if post(savedDefault, 201).ID != newOrder.ID {
		t.Fatal("preference replay duplicated order")
	}
	var fbSaved, waSaved db.LeadModel
	check(g.Where("id=?", fb).First(&fbSaved).Error)
	check(g.Where("id=?", wa).First(&waSaved).Error)
	if fbSaved.DefaultAnousithBranchID != "12" || fbSaved.DefaultAnousithBranchName != "Fixture branch" || waSaved.DefaultAnousithBranchID != "" {
		t.Fatal("destination preference crossed customer channel")
	}
	invalidOrigin := savedDefault
	invalidOrigin.Key = uuid.NewString()
	invalidOrigin.ShippingOriginBranchID = "invalid"
	post(invalidOrigin, 400)
	savedDefault.Key = uuid.NewString()
	savedDefault.BranchID = "invalid"
	post(savedDefault, 400)

	pickup := savedDefault
	pickup.Key = uuid.NewString()
	pickup.RememberDestination = false
	pickup.RememberOrigin = false
	pickup.ShippingOriginBranchID = ""
	pickup.ShippingFee = 0
	pickup.BranchID = ""
	pickup.CarrierCategoryID = ""
	pickup.CustomerAddress = "Store pickup"
	pickup.DeliveryCourier = "Store Pickup"
	pickup.PaymentMethod = "cod"
	pickup.PaymentStatus = "unpaid"
	post(pickup, 400)
	pickup.Key = uuid.NewString()
	pickup.PaymentMethod = "cash"
	collected := post(pickup, 201)
	if collected.IsCOD || collected.CODAmount != 0 || collected.ShippingFee != 0 || collected.PaymentStatus != "unpaid" || collected.DeliveryCourier != "Store Pickup" {
		t.Fatal("pickup was incorrectly classified as carrier COD")
	}
	external := pickup
	external.Key = uuid.NewString()
	external.DeliveryCourier = "HAL Logistics"
	external.PaymentMethod = "cod"
	external.CustomerAddress = "Synthetic dropoff"
	external.ShippingFee = 10
	shipped := post(external, 201)
	if !shipped.IsCOD || shipped.CODAmount != 210 || shipped.DeliveryCourier != "HAL Logistics" || shipped.BranchID != "" {
		t.Fatal("other carrier checkout incorrectly required Anousith")
	}

	originURL := "/api/v1/warehouses/" + w + "/anousith-origin"
	roleCall("member", a, "PUT", originURL, map[string]string{"branchId": "13"}, 403)
	roleCall("owner", a, "PUT", originURL, map[string]string{"branchId": "missing"}, 400)
	roleCall("owner", a, "PUT", "/api/v1/warehouses/"+uuid.NewString()+"/anousith-origin", map[string]string{"branchId": "13"}, 400)
	updatedOrigin := roleCall("owner", a, "PUT", originURL, map[string]string{"branchId": "13", "branchName": "forged"}, 200)
	if !strings.Contains(updatedOrigin, `"defaultAnousithOriginId":"13"`) || !strings.Contains(updatedOrigin, "Other province origin") || strings.Contains(updatedOrigin, "forged") {
		t.Fatal("origin settings did not use verified directory")
	}
	var unchanged db.OrderModel
	check(g.Where("account_id=? AND id=?", a, newOrder.ID).Take(&unchanged).Error)
	if unchanged.ShippingOriginBranchID != "11" {
		t.Fatal("default changed historical order")
	}
	fallback := savedDefault
	fallback.Key = uuid.NewString()
	fallback.BranchID = "12"
	fallback.ShippingOriginBranchID = ""
	fallback.RememberOrigin = false
	fallback.RememberDestination = false
	automatic := post(fallback, 201)
	if automatic.ShippingOriginBranchID != "13" || automatic.ShippingOriginBranchName != "Other province origin" {
		t.Fatal("new order did not receive saved default")
	}
	override := fallback
	override.Key = uuid.NewString()
	override.ShippingOriginBranchID = "11"
	specific := post(override, 201)
	if specific.ShippingOriginBranchID != "11" || specific.Warehouse == nil || specific.Warehouse.DefaultAnousithOriginID != "13" {
		t.Fatal("one-off origin overwrote warehouse default")
	}
	roleCall("owner", a, "PUT", originURL, map[string]string{"branchId": ""}, 200)
	var cleared db.WarehouseModel
	check(g.Where("account_id=? AND id=?", a, w).Take(&cleared).Error)
	if cleared.DefaultAnousithOriginID != "" || cleared.DefaultAnousithOriginName != "" {
		t.Fatal("clear did not persist")
	}

	ownerProducts := roleCall("owner", a, "GET", "/api/v1/products", nil, 200)
	if !strings.Contains(ownerProducts, `"warehouseRestricted":false`) {
		t.Fatal("owner catalog response lost warehouse scope")
	}
	if !strings.Contains(ownerProducts, `"cost"`) {
		t.Fatal("owner lost catalog cost access")
	}

}

type salesRoleIdentity struct {
	domain.UserRepository
	domain.AccountRepository
	domain.TokenService
	account string
	users   map[string]string
}

func (s salesRoleIdentity) Parse(token string) (*domain.TokenClaims, error) {
	if _, ok := domain.DefaultRoleClaims[domain.Role(token)]; !ok {
		return nil, errors.New("invalid role")
	}
	return &domain.TokenClaims{UserID: s.users[token]}, nil
}
func (s salesRoleIdentity) FindMembership(_ context.Context, user, id string) (*domain.Membership, error) {
	if id != s.account {
		return nil, errors.New("foreign workspace")
	}
	role := domain.Role("")
	for name, id := range s.users {
		if id == user {
			role = domain.Role(name)
		}
	}
	claims, ok := domain.DefaultRoleClaims[role]
	if !ok {
		return nil, errors.New("unknown role")
	}
	return &domain.Membership{Account: domain.Account{ID: id}, Role: role, Claims: claims}, nil
}
