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
	calls int
	fail  bool
}

func (f *confirmedChatFixture) SendMessage(_ context.Context, a, p, r, m string) error {
	f.calls++
	if f.fail {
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
