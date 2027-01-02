package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/infrastructure/repository"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type confirmedChatFixture struct {
	domain.MetaConnector
	calls  int
	fail   bool
	failAt int
}

func (f *confirmedChatFixture) SendMessage(_ context.Context, a, p, r, m string) error {
	f.calls++
	if f.fail || f.calls == f.failAt {
		return errors.New("mock provider rejected")
	}
	return nil
}

func TestChatHTTPConfirmedReceiptReplay(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	db, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.AutoMigrate(&database.ChatMessageModel{}, &database.MetaWebhookEventModel{}); e != nil {
		t.Fatal(e)
	}
	account := uuid.NewString()
	fixture := &confirmedChatFixture{}
	repo := repository.NewGormChat(db)
	stream := usecase.NewChatStream(repo)
	h := &Handler{meta: usecase.NewMeta(fixture), Stream: stream}
	app := fiber.New()
	app.Post("/chat/send", func(c fiber.Ctx) error { c.Locals("accountID", account); return h.sendChatMessage(c) })
	payload := map[string]string{"page_id": "test-page", "recipient_id": "test-recipient", "message": "synthetic confirmed", "client_message_id": uuid.NewString()}
	post := func(want int) usecase.ChatEvent {
		t.Helper()
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest("POST", "/chat/send", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("status %d want %d", resp.StatusCode, want)
		}
		var out struct {
			Event usecase.ChatEvent `json:"message_event"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out.Event
	}
	first := post(200)
	if first.SeqID == 0 || first.MID != "packdee-outbox:"+payload["client_message_id"] || fixture.calls != 1 {
		t.Fatalf("invalid confirmed response %+v calls=%d", first, fixture.calls)
	}
	rows, err := repo.GetRecentMessages(context.Background(), account, 10)
	if err != nil || len(rows) != 1 || rows[0].SeqID != first.SeqID {
		t.Fatal("receipt not durably recorded before HTTP response")
	}
	replay := post(200)
	if replay.SeqID != first.SeqID || fixture.calls != 1 {
		t.Fatal("duplicate send instead of exact replay")
	}
	payload["message"] = "wrong content"
	post(409)
	if fixture.calls != 1 {
		t.Fatal("mismatched replay attempted")
	}
	payload["client_message_id"] = uuid.NewString()
	fixture.fail = true
	post(502)
	post(409)
	if fixture.calls != 2 {
		t.Fatal("failed provider send retried")
	}
	rows, err = repo.GetRecentMessages(context.Background(), account, 10)
	if err != nil || len(rows) != 1 {
		t.Fatal("unconfirmed message incorrectly saved")
	}
}

func TestChatHTTPReplySetNoDuplicate(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	db, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.AutoMigrate(&database.ChatMessageModel{}, &database.MetaWebhookEventModel{}); e != nil {
		t.Fatal(e)
	}
	account := uuid.NewString()
	replies := usecase.NewReply(repository.NewMemory(""))
	set, e := replies.CreateSetWithItems(context.Background(), account, "qa", "manual", "QA-CODE", "QA message set", []domain.ReplyItem{{Type: "text", Content: "synthetic first", IsEnabled: true}, {Type: "text", Content: "synthetic second", IsEnabled: true}})
	if e != nil {
		t.Fatal(e)
	}
	fixture := &confirmedChatFixture{}
	repo := repository.NewGormChat(db)
	h := &Handler{meta: usecase.NewMeta(fixture), Stream: usecase.NewChatStream(repo), Reply: replies}
	app := fiber.New()
	app.Post("/chat/send", func(c fiber.Ctx) error { c.Locals("accountID", account); return h.sendChatMessage(c) })
	payload := map[string]string{"page_id": "test-page", "recipient_id": "test-recipient", "message": "QA-CODE", "reply_set_id": set.ID, "reply_set_attempt_id": uuid.NewString()}
	post := func(want int) []usecase.ChatEvent {
		t.Helper()
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest("POST", "/chat/send", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out struct {
			Events []usecase.ChatEvent `json:"message_events"`
			Error  any                 `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		if resp.StatusCode != want {
			t.Fatalf("status %d want %d (%v)", resp.StatusCode, want, out.Error)
		}
		return out.Events
	}
	events := post(200)
	if len(events) != 2 || events[0].SeqID == 0 || events[0].SeqID == events[1].SeqID || events[0].Message != "synthetic first" || events[1].Message != "synthetic second" || fixture.calls != 2 {
		t.Fatalf("bad reply receipt: %+v calls=%d", events, fixture.calls)
	}
	post(409) // identical request replay
	payload["reply_set_attempt_id"] = uuid.NewString()
	post(409) // another tap or browser refresh
	payload["recipient_id"] = "another-customer"
	payload["reply_set_attempt_id"] = uuid.NewString()
	post(200) // other customers are not blocked
	payload["recipient_id"] = "failed-customer"
	payload["reply_set_attempt_id"] = uuid.NewString()
	fixture.fail = true
	post(502)
	fixture.fail = false
	payload["reply_set_attempt_id"] = uuid.NewString()
	post(409) // ambiguous failure is not retried
	payload["recipient_id"] = "partial-customer"
	payload["reply_set_attempt_id"] = uuid.NewString()
	fixture.failAt = fixture.calls + 2
	post(502)
	fixture.failAt = 0
	payload["reply_set_attempt_id"] = uuid.NewString()
	post(409) // confirmed first step must not be resent after second fails
	payload["recipient_id"] = "missing-code-customer"
	payload["reply_set_id"] = ""
	payload["message"] = "NONEXISTENT-CODE"
	payload["reply_set_attempt_id"] = uuid.NewString()
	post(404) // must never leak a shortcut as literal text
	if fixture.calls != 7 {
		t.Fatalf("provider calls=%d, expected 7", fixture.calls)
	}
	rows, e := repo.GetRecentMessages(context.Background(), account, 20)
	if e != nil || len(rows) != 5 {
		t.Fatalf("confirmed rows=%d err=%v", len(rows), e)
	}
}

type receiptChatFixture struct {
	confirmedChatFixture
	providerID string
}

func (f *receiptChatFixture) SendMessageReceipt(ctx context.Context, a, p, r, text string) (string, error) {
	if err := f.SendMessage(ctx, a, p, r, text); err != nil {
		return "", err
	}
	return f.providerID, nil
}

func TestChatHTTPAttachesEchoFirstReceipt(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	db, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.AutoMigrate(&database.ChatMessageModel{}, &database.MetaWebhookEventModel{}); e != nil {
		t.Fatal(e)
	}
	account := uuid.NewString()
	fixture := &receiptChatFixture{providerID: "synthetic-graph-receipt-1"}
	repo := repository.NewGormChat(db)
	stream := usecase.NewChatStream(repo)
	echo, e := stream.PersistConfirmedOutbound(context.Background(), usecase.ChatEvent{AccountID: account, PageID: "test-page", SenderID: "test-recipient", Message: "synthetic confirmed", Type: "text", Platform: "system", Timestamp: "1798884000000", ProviderMID: fixture.providerID})
	if e != nil {
		t.Fatal(e)
	}
	h := &Handler{meta: usecase.NewMeta(fixture), Stream: stream}
	app := fiber.New()
	app.Post("/chat/send", func(c fiber.Ctx) error { c.Locals("accountID", account); return h.sendChatMessage(c) })
	clientID := uuid.NewString()
	payload, _ := json.Marshal(map[string]string{"page_id": "test-page", "recipient_id": "test-recipient", "message": "synthetic confirmed", "client_message_id": clientID})
	post := func() usecase.ChatEvent {
		req := httptest.NewRequest("POST", "/chat/send", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		resp, e := app.Test(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("unexpected status %d", resp.StatusCode)
		}
		var out struct {
			Event usecase.ChatEvent `json:"message_event"`
		}
		if e = json.NewDecoder(resp.Body).Decode(&out); e != nil {
			t.Fatal(e)
		}
		return out.Event
	}
	ack := post()
	replay := post()
	if ack.SeqID != echo.SeqID || ack.MID != "packdee-outbox:"+clientID || ack.ProviderMID != fixture.providerID || replay.SeqID != ack.SeqID || replay.ProviderMID != ack.ProviderMID || fixture.calls != 1 {
		t.Fatalf("echo receipt did not converge: %+v %+v", ack, replay)
	}
	rows, e := repo.GetRecentMessages(context.Background(), account, 10)
	if e != nil || len(rows) != 1 {
		t.Fatalf("duplicate persisted: %d %v", len(rows), e)
	}
}
