package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/infrastructure/repository"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/gorm"
)

type fakeOrderChannel struct{ calls int }

func (f *fakeOrderChannel) SendMessage(_ context.Context, a, page, to, body string) error {
	if a != "" && page == "page" && to == "test" && strings.Contains(body, "https://example.invalid/checkout#") {
		f.calls++
	}
	return nil
}

type syntheticInsights struct{}

func (syntheticInsights) ListAdAccounts(context.Context, string, string) ([]domain.MetaAdAccount, error) {
	return []domain.MetaAdAccount{{ID: "act_A"}, {ID: "act_B"}}, nil
}
func (syntheticInsights) AdsInsights(_ context.Context, _, _, account, level, start, end string) (*domain.MetaInsightsReport, error) {
	spend := 3.
	return &domain.MetaInsightsReport{Level: level, Currency: "USD", Timezone: "UTC", DateStart: start, DateStop: end, Summary: &domain.MetaInsightItem{Spend: &spend}, Items: []domain.MetaInsightItem{{Spend: &spend, AdID: strings.TrimPrefix(account, "act_")}}}, nil
}
func testInviteAndImport(t *testing.T, g *gorm.DB, a, p, w string) {
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(g.AutoMigrate(&db.CheckoutInvite{}, &db.InsightSnapshot{}, &db.AdAccountObservation{}, &db.ChatMessageModel{}))
	repo := repository.NewGormChat(g)
	stream := usecase.NewChatStream(repo)
	u := usecase.NewOrders(g, nil, stream, nil)
	day := time.Now().UTC().Format("2006-01-02")
	for _, account := range []string{"A", "B", "B"} {
		in := usecase.SpendImport{AdAccount: account, Since: day, Until: day, Currency: "USD"}
		if u.ImportReport(ctx, syntheticInsights{}, "test", a, in) == nil {
			t.Fatal("accepted missing FX")
		}
		in.FX = 2
		check(u.ImportReport(ctx, syntheticInsights{}, "test", a, in))
	}
	rows, e := u.PeriodProfit(ctx, a, day, day)
	check(e)
	if len(rows) != 2 {
		t.Fatal("missing accounts")
	}
	for _, r := range rows {
		if r.Orders != 1 || r.Spend != 6 {
			t.Fatal("duplicate/missing spend", r)
		}
	}
	if _, e := u.PeriodProfit(ctx, uuid.NewString(), day, day); e == nil {
		t.Fatal("report leak")
	}
	id := uuid.NewString()
	check(g.Omit("AssignedUserID").Create(&db.LeadModel{ID: id, AccountID: a, PageID: "page", SenderID: "test", SourceType: "ad", SourceID: "A", ProductID: p}).Error)
	m := usecase.ChatEvent{AccountID: a, PageID: "page", SenderID: "test", Platform: "whatsapp", MID: "expired", Type: "text", Message: "Order", Inbound: true, Timestamp: strconv.FormatInt(time.Now().Add(-25*time.Hour).Unix(), 10)}
	check(repo.SaveMessage(ctx, m))
	fake := &fakeOrderChannel{}
	invite := func() (*db.CheckoutInvite, error) {
		return u.Invite(ctx, a, id, w, fake, "https://example.invalid", "staff-fixture")
	}
	if _, e := invite(); e == nil {
		t.Fatal("expired window")
	}
	m.Timestamp = strconv.FormatInt(time.Now().Unix(), 10)
	m.MID = "eligible"
	check(repo.SaveMessage(ctx, m))
	inv, e := invite()
	check(e)
	if _, e = invite(); e == nil || fake.calls != 1 {
		t.Fatal("replay")
	}
	if _, e = u.Invite(ctx, uuid.NewString(), id, w, nil, "", "staff-fixture"); e == nil {
		t.Fatal("invite leak")
	}
	check(g.Model(&db.ProductModel{}).Where("id=?", p).Updates(map[string]any{"quantity": 1, "variants": `[{"color":"red","size":"M","price":105,"quantity":1}]`}).Error)
	check(g.Model(&db.WarehouseStockModel{}).Where("product_id=?", p).Updates(map[string]any{"quantity": 1, "sku_stock": ""}).Error)
	h := Handler{Orders: u}
	app := fiber.New()
	app.Get("/checkout/:token", h.checkout)
	app.Post("/checkout/:token", h.checkout)
	app.Post("/invite", func(c fiber.Ctx) error { c.Locals("accountID", a); return h.invite(c) })
	t.Setenv("PACKDEE_CHECKOUT_SEND", "")
	req := func(method, path string, body any, code int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		res, e := app.Test(r)
		check(e)
		defer res.Body.Close()
		if res.StatusCode != code {
			t.Fatal(method, res.StatusCode, code)
		}
		var out map[string]any
		if code == 200 {
			check(json.NewDecoder(res.Body).Decode(&out))
		}
		return out
	}
	req("POST", "/invite", map[string]bool{"send": true}, 403)
	path := "/checkout/" + inv.Token
	if len(req("GET", path, nil, 200)) != 3 {
		t.Fatal("offer exposes extra fields")
	}
	c := usecase.Confirmation{Name: "Test", Address: "Fixture", Phone: "02012345678", Color: "red", Size: "M", Quantity: 1, Price: 105, Currency: "LAK"}
	req("POST", path, c, 409)
	c.Confirmed = true
	status := req("POST", path, c, 200)["status"]
	if status == nil || req("POST", path, c, 200)["status"] != status {
		t.Fatal("duplicate confirmation")
	}
	if result := req("GET", path, nil, 200); len(result) != 1 || result["status"] != status {
		t.Fatal("completed checkout refreshed as a new offer", result)
	}
	var confirmed db.OrderModel
	check(g.Where("account_id=? AND status_token=?", a, status).First(&confirmed).Error)
	if confirmed.CreatorID != "staff-fixture" || confirmed.CustomerPlatform != "whatsapp" || confirmed.Origin != "customer_checkout" {
		t.Fatal("checkout provenance")
	}
	if confirmed.AdAccount != "act_A" || confirmed.VerifiedAd != "A" {
		t.Fatal("missing imported attribution")
	}
	c.Name = "Different"
	req("POST", path, c, 409)
	check(g.Model(inv).Update("expires", time.Now().Add(-time.Minute)).Error)
	req("GET", path, nil, 404)
}
