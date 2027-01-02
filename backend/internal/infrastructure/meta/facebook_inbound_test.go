package meta

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/infrastructure/repository"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func facebookInboundFixture(page, sender, mid string, ts int64) []byte {
	return []byte(fmt.Sprintf(`{"object":"page","entry":[{"id":%q,"messaging":[{"sender":{"id":%q},"recipient":{"id":%q},"timestamp":%d,"message":{"mid":%q,"text":"hello"}}]}]}`, page, sender, page, ts, mid))
}
func facebookFixtureConnector(t *testing.T, account, page string, stream *usecase.ChatStream) *GraphConnector {
	t.Helper()
	g := NewGraphConnector(GraphConfig{Version: "v23.0", AppSecret: "qa-secret", EncryptionKey: "qa-key"}, nil)
	g.SetChatStream(stream)
	g.sessions[account] = &graphSession{Pages: map[string]graphPage{page: {MetaPage: domain.MetaPage{ID: page, Connected: true}, AccessToken: "fixture-token"}}}
	g.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" {
			t.Fatalf("unexpected provider action: %s", req.Method)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"first_name":"QA","last_name":"Sender"}`)), Header: make(http.Header)}, nil
	})}
	return g
}

func TestFacebookSignedInboundRetriesAfterStorageFailure(t *testing.T) {
	ctx := context.Background()
	repo := &retryInboundRepo{saved: map[string]usecase.ChatEvent{}}
	stream := usecase.NewChatStream(repo)
	g := facebookFixtureConnector(t, "test-account", "test-page", stream)
	ch := stream.Subscribe("test-account")
	defer stream.Unsubscribe("test-account", ch)
	body := facebookInboundFixture("test-page", "test-sender", "fixture-mid", 1700000000000)
	if err := g.ReceiveWebhook(ctx, body, "sha256=invalid"); err == nil || repo.calls != 0 {
		t.Fatal("invalid signature accepted")
	}
	if err := g.ReceiveWebhook(ctx, body, signPayload("qa-secret", body)); !errors.Is(err, domain.ErrMetaWebhookRetry) {
		t.Fatalf("storage failure not retried: %v", err)
	}
	select {
	case <-ch:
		t.Fatal("published before durable save")
	default:
	}
	for _, p := range [][]byte{body, body, facebookInboundFixture("test-page", "test-sender", "fixture-mid", 1700000000001)} {
		if err := g.ReceiveWebhook(ctx, p, signPayload("qa-secret", p)); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case event := <-ch:
		if event.SeqID != 42 || event.SenderName != "QA Sender" || event.Message != "hello" || event.Platform != "facebook" {
			t.Fatalf("bad event: %+v", event)
		}
	default:
		t.Fatal("missing durable event")
	}
	select {
	case <-ch:
		t.Fatal("duplicate event")
	default:
	}
	if len(repo.saved) != 1 {
		t.Fatal("unexpected durable row count")
	}
}

func TestFacebookDurableInboundAcrossRestartDB(t *testing.T) {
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
	if err = db.AutoMigrate(&database.MetaWebhookEventModel{}, &database.ChatMessageModel{}, &database.MetaPageTokenModel{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	a, page, sender := uuid.NewString(), uuid.NewString(), uuid.NewString()
	repo := repository.NewGormChat(db)
	stream := usecase.NewChatStream(repo)
	ch := stream.Subscribe(a)
	defer stream.Unsubscribe(a, ch)
	first := facebookFixtureConnector(t, a, page, stream)
	first.db = db
	if err = db.Create(&database.MetaPageTokenModel{AccountID: a, PageID: page, Name: "QA", AccessToken: first.encryptToken("fixture-token"), IsConnected: true}).Error; err != nil {
		t.Fatal(err)
	}
	second := facebookFixtureConnector(t, a, page, stream)
	second.db = db
	p := facebookInboundFixture(page, sender, "fixture-mid", 1700000000000)
	if err = first.ReceiveWebhook(ctx, p, signPayload("qa-secret", p)); err != nil {
		t.Fatal(err)
	}
	if err = second.ReceiveWebhook(ctx, p, signPayload("qa-secret", p)); err != nil {
		t.Fatal(err)
	}
	p2 := facebookInboundFixture(page, sender, "later-arrival", 1699999999000)
	if err = second.ReceiveWebhook(ctx, p2, signPayload("qa-secret", p2)); err != nil {
		t.Fatal(err)
	}
	var last uint64
	for i := 0; i < 2; i++ {
		select {
		case ev := <-ch:
			if ev.SeqID == 0 || ev.SeqID <= last {
				t.Fatalf("unsequenced or unordered: %+v", ev)
			}
			last = ev.SeqID
		default:
			t.Fatal("missing durable event")
		}
	}
	select {
	case <-ch:
		t.Fatal("duplicate after restart")
	default:
	}
	hist, err := stream.GetHistory(ctx, a)
	if err != nil || len(hist) != 2 {
		t.Fatalf("history count %d: %v", len(hist), err)
	}
	seq, err := repo.LatestInboundSequence(ctx, a, page, sender)
	if err != nil || seq != last {
		t.Fatalf("latest durable review seq %d want %d: %v", seq, last, err)
	}
}
