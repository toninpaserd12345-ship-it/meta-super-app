package meta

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
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/infrastructure/repository"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestWhatsAppConnectionEvidenceAndInboundDB(t *testing.T) {
	socket := os.Getenv("PACKDEE_TEST_SOCKET")
	if socket == "" {
		t.Skip("disposable PostgreSQL required")
	}
	if !strings.HasPrefix(socket, "/") {
		t.Fatal("local socket required")
	}
	db, err := gorm.Open(postgres.Open("host="+socket+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&database.MetaWhatsAppConnectionModel{}, &database.WhatsAppReplyGuard{}, &database.MetaWebhookEventModel{}, &database.ChatMessageModel{}, &database.ChatReadCursor{}); err != nil {
		t.Fatal(err)
	}
	g := NewGraphConnector(GraphConfig{Version: "v24.0", AppSecret: "qa-secret", EncryptionKey: "qa-key"}, nil)
	g.db = db
	ctx := context.Background()
	a, b, phone := uuid.NewString(), uuid.NewString(), uuid.NewString()
	connection := database.MetaWhatsAppConnectionModel{AccountID: a, PhoneNumberID: phone, WABAID: "fixture-waba", AccessToken: g.encryptToken("fixture-token"), IsConnected: true}
	if err = g.saveWhatsAppConnection(ctx, connection); err != nil {
		t.Fatal(err)
	}
	foreign := connection
	foreign.AccountID = b
	foreign.AccessToken = g.encryptToken("foreign-token")
	if err = g.saveWhatsAppConnection(ctx, foreign); err == nil {
		t.Fatal("foreign workspace unexpectedly hijacked phone")
	}
	var actual database.MetaWhatsAppConnectionModel
	if err = db.Where("phone_number_id=?", phone).Take(&actual).Error; err != nil || actual.AccountID != a || actual.AccessToken != connection.AccessToken || whatsappWebhookStatus(actual) != "unverified" {
		t.Fatalf("unexpected saved scope/status: %v", err)
	}
	stream := usecase.NewChatStream(repository.NewGormChat(db))
	g.SetChatStream(stream)
	ch := stream.Subscribe(a)
	defer stream.Unsubscribe(a, ch)
	g.cachePage(a, graphPage{MetaPage: domain.MetaPage{ID: phone, Category: "WhatsApp", Connected: true}, AccessToken: "fixture-token"})
	if err = db.Model(&actual).Update("is_connected", false).Error; err != nil {
		t.Fatal(err)
	}
	payload := func(waba, id, kind, body string) []byte {
		return []byte(`{"object":"whatsapp_business_account","entry":[{"id":"` + waba + `","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"` + phone + `"},"contacts":[{"profile":{"name":"QA Sender"},"wa_id":"qa-sender"}],"messages":[{"from":"qa-sender","id":"` + id + `","type":"` + kind + `","timestamp":"1700000000",` + body + `}]}}]}]}`)
	}
	deliver := func(p []byte) {
		t.Helper()
		if err := g.ReceiveWebhook(ctx, p, signPayload("qa-secret", p)); err != nil {
			t.Fatal(err)
		}
	}
	deliver(payload("fixture-waba", "paused", "text", `"text":{"body":"ignored"}`))
	select {
	case <-ch:
		t.Fatal("paused phone routed via stale cache")
	default:
	}
	fail := true
	calls := 0
	g.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "POST" || !strings.HasSuffix(req.URL.Path, "/fixture-waba/subscribed_apps") {
			t.Fatalf("unexpected outbound request %s", req.URL.Path)
		}
		status, body := 200, `{"success":true}`
		if fail {
			status, body = 403, `{"error":{"code":10,"message":"fixture permission denied"}}`
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	if _, err = g.ConnectPage(ctx, "", a, phone); err == nil {
		t.Fatal("subscription failure reported enabled")
	}
	fail = false
	page, err := g.ConnectPage(ctx, "", a, phone)
	if err != nil || page.WebhookStatus != "awaiting_inbound" || !page.Connected || calls != 2 {
		t.Fatalf("enable evidence mismatch: %v %+v", err, page)
	}
	deliver(payload("wrong-waba", "wrong", "text", `"text":{"body":"wrong account"}`))
	deliver(payload("", "no-waba", "text", `"text":{"body":"missing account"}`))
	deliver(payload("fixture-waba", "hello", "text", `"text":{"body":"hello"}`))
	deliver(payload("fixture-waba", "attachment", "image", `"image":{"id":"media-fixture","caption":"QA caption","mime_type":"image/jpeg"}`))
	deliver(payload("fixture-waba", "attachment", "image", `"image":{"id":"media-fixture","caption":"QA caption"}`))
	events, err := stream.GetHistory(ctx, a)
	if err != nil || len(events) != 2 || events[0].Message != "hello" || events[1].Type != "wa_attachment" {
		t.Fatalf("chat evidence mismatch: %+v %v", events, err)
	}
	var attachment WhatsAppAttachment
	if err = json.Unmarshal([]byte(events[1].Message), &attachment); err != nil || attachment.ID != "media-fixture" || attachment.Caption != "QA caption" {
		t.Fatalf("attachment reference unavailable: %v", err)
	}
	if err = db.Where("phone_number_id=?", phone).Take(&actual).Error; err != nil || whatsappWebhookStatus(actual) != "received" || actual.LastInboundAt == nil {
		t.Fatalf("missing inbound proof %v", err)
	}
	if calls != 2 {
		t.Fatal("receipt triggered a real provider operation")
	}
}

func TestWhatsAppPersistentRuleAndOutboundEvidenceDB(t *testing.T) {
	socket := os.Getenv("PACKDEE_TEST_SOCKET")
	if socket == "" {
		t.Skip("disposable PostgreSQL required")
	}
	db, e := gorm.Open(postgres.Open("host="+socket+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.AutoMigrate(&database.MetaWhatsAppConnectionModel{}, &database.WhatsAppReplyGuard{}, &database.MetaWebhookEventModel{}, &database.ChatMessageModel{}); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	a, b, phone := uuid.NewString(), uuid.NewString(), uuid.NewString()
	sends := 0
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		sends++
		body := fmt.Sprintf(`{"messages":[{"id":"confirmed-%d"}]}`, sends)
		if sends == 2 {
			body = `{"success":true}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	rule := &domain.AutomationRule{ID: "first", AccountID: a, PageID: phone, TriggerType: "keyword", TriggerValue: "hello", ReplySetID: "set", IsActive: true, FirstMessageOnly: true}
	second := &domain.AutomationRule{ID: "second", AccountID: a, PageID: phone, TriggerType: "keyword", TriggerValue: "second", ReplySetID: "set2", IsActive: true, CooldownSeconds: 3}
	foreign := &domain.AutomationRule{ID: "foreign", AccountID: b, PageID: phone, TriggerType: "keyword", TriggerValue: "foreign", ReplySetID: "set", IsActive: true}
	same := &domain.AutomationRule{ID: "same", AccountID: a, PageID: phone, TriggerType: "keyword", TriggerValue: "same", ReplySetID: "set", IsActive: true, CooldownSeconds: 3}
	provider := &mockMultiAutomationProvider{rules: map[string]*domain.AutomationRule{"first": rule, "second": second, "same": same, "foreign": foreign}, items: map[string][]domain.ReplyItem{"set": {{ID: "item", Type: "text", Content: "QA auto reply", IsEnabled: true}}, "set2": {{ID: "item2", Type: "text", Content: "QA second reply", IsEnabled: true}}}}
	stream := usecase.NewChatStream(repository.NewGormChat(db))
	makeConnector := func() *GraphConnector {
		g := NewGraphConnector(GraphConfig{Version: "v24.0", AppSecret: "qa-secret", EncryptionKey: "qa-key"}, nil)
		g.db = db
		g.client = client
		g.SetChatStream(stream)
		g.SetAutomationProvider(provider)
		return g
	}
	g := makeConnector()
	if e = g.saveWhatsAppConnection(ctx, database.MetaWhatsAppConnectionModel{AccountID: a, PhoneNumberID: phone, WABAID: "qa-waba", AccessToken: g.encryptToken("qa-token"), IsConnected: true}); e != nil {
		t.Fatal(e)
	}
	deliver := func(g *GraphConnector, id, body string) {
		t.Helper()
		p := []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"id":"qa-waba","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"%s"},"messages":[{"from":"qa-sender","id":"%s","type":"text","timestamp":"1700000000","text":{"body":"%s"}}]}}]}]}`, phone, id, body))
		if e := g.ReceiveWebhook(ctx, p, signPayload("qa-secret", p)); e != nil {
			t.Fatal(e)
		}
	}
	deliver(g, "msg1", "hello")
	restart := makeConnector()
	deliver(restart, "msg2", "hello")
	deliver(restart, "msg2", "hello")
	deliver(restart, "msg3", "foreign")
	deliver(restart, "msg4", "second")
	deliver(restart, "msg5", "same")
	if sends != 2 {
		t.Fatalf("unexpected auto replies: %d", sends)
	}
	events, e := stream.GetHistory(ctx, a)
	if e != nil {
		t.Fatal(e)
	}
	out := 0
	for _, ev := range events {
		if !ev.Inbound {
			out++
			if ev.MID != "confirmed-1" || ev.Message != "QA auto reply" || ev.SeqID <= 0 {
				t.Fatalf("bad outbound evidence %+v", ev)
			}
		}
	}
	if out != 1 || len(events) != 6 {
		t.Fatalf("unknown response persisted or replay duplicated: %d/%d", out, len(events))
	}
	// Separate persistent cooldown claim respects elapsed time and an active lease.
	now := time.Now().Round(time.Microsecond)
	key := "qa-cooldown:" + phone
	if !g.claimWhatsAppReply(ctx, a, key, false, 3*time.Second, now) {
		t.Fatal("initial claim")
	}
	if restart.claimWhatsAppReply(ctx, a, key, false, 3*time.Second, now.Add(4*time.Second)) {
		t.Fatal("concurrent lease ignored")
	}
	g.releaseWhatsAppReply(ctx, a, key, now)
	if !restart.claimWhatsAppReply(ctx, a, key, false, 3*time.Second, now.Add(4*time.Second)) {
		t.Fatal("elapsed configured cooldown blocked")
	}
}
