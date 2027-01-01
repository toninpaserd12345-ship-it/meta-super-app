package meta

import (
	"context"
	"errors"
	"github.com/meta-super-app/backend/internal/usecase"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/meta-super-app/backend/internal/domain"
)

func TestWhatsAppReplayDoesNotResendAfterReplyCooldown(t *testing.T) {
	const secret = "synthetic-test-secret"
	g := NewGraphConnector(GraphConfig{Version: "v23.0", AppSecret: secret}, nil)
	stream := usecase.NewChatStream(nil)
	g.SetChatStream(stream)
	events := stream.Subscribe("test-account")
	var sends int
	g.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || req.URL.Path != "/v23.0/test-phone/messages" {
			t.Fatalf("unexpected fake sender request: %s %s", req.Method, req.URL.Path)
		}
		sends++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"outbound"}]}`)), Header: make(http.Header)}, nil
	})}
	g.sessions["test-account"] = &graphSession{Pages: map[string]graphPage{
		"test-phone": {MetaPage: domain.MetaPage{ID: "test-phone", Category: "WhatsApp", Connected: true}, AccessToken: "synthetic-token"},
	}}
	g.SetAutomationProvider(&mockMultiAutomationProvider{
		directSets: map[string]*domain.ReplySet{"help": {ID: "test-set", AccountID: "test-account"}},
		items:      map[string][]domain.ReplyItem{"test-set": {{ID: "test-item", Type: "text", Content: "Synthetic reply", IsEnabled: true}}},
	})

	deliver := func(messageID string) {
		t.Helper()
		payload := []byte(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"test-phone"},"messages":[{"timestamp":"1700000000","from":"test-sender","id":"` + messageID + `","type":"text","text":{"body":"help"}}]}}]}]}`)
		if err := g.ReceiveWebhook(context.Background(), payload, signPayload(secret, payload)); err != nil {
			t.Fatal(err)
		}
	}
	deliver("first")
	select {
	case event := <-events:
		if !event.Inbound || event.MID != "first" || event.Timestamp != "1700000000" || event.Platform != "whatsapp" {
			t.Fatal("missing checkout evidence")
		}
	case <-time.After(time.Second):
		t.Fatal("no inbound event")
	}
	g.firstReplies["whatsapp:test-phone:test-sender:reply-set-name:test-set"] = time.Now().Add(-time.Minute)
	deliver("first")
	if sends != 1 {
		t.Fatalf("replayed delivery produced %d sends, want 1", sends)
	}
	deliver("second")
	if sends != 2 {
		t.Fatalf("new delivery produced %d total sends, want 2", sends)
	}
}

type retryInboundRepo struct {
	calls int
	saved map[string]usecase.ChatEvent
}

func (r *retryInboundRepo) SaveMessage(context.Context, usecase.ChatEvent) error {
	return errors.New("unexpected async save")
}
func (r *retryInboundRepo) GetRecentMessages(context.Context, string, int) ([]usecase.ChatEvent, error) {
	return nil, nil
}
func (r *retryInboundRepo) SaveInboundOnce(_ context.Context, m usecase.ChatEvent) (usecase.ChatEvent, bool, error) {
	r.calls++
	if r.calls == 1 {
		return m, false, errors.New("synthetic DB outage")
	}
	if _, ok := r.saved[m.MID]; ok {
		return m, false, nil
	}
	m.SeqID = 42
	r.saved[m.MID] = m
	return m, true, nil
}

func TestWhatsAppSignedInboundRetriesAfterStorageFailure(t *testing.T) {
	const secret = "synthetic-test-secret"
	g := NewGraphConnector(GraphConfig{Version: "v23.0", AppSecret: secret}, nil)
	repo := &retryInboundRepo{saved: map[string]usecase.ChatEvent{}}
	stream := usecase.NewChatStream(repo)
	g.SetChatStream(stream)
	ch := stream.Subscribe("test-account")
	defer stream.Unsubscribe("test-account", ch)
	g.sessions["test-account"] = &graphSession{Pages: map[string]graphPage{"test-phone": {MetaPage: domain.MetaPage{ID: "test-phone", Category: "WhatsApp", Connected: true}, AccessToken: "synthetic"}}}
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"test-waba","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"phone_number_id":"test-phone"},"contacts":[{"profile":{"name":"Other"},"wa_id":"someone-else"},{"profile":{"name":"QA Sender"},"wa_id":"test-sender"}],"messages":[{"from":"test-sender","id":"wamid.fixture","type":"text","timestamp":"1700000000","text":{"body":"hello"}}]}}]}]}`)
	if err := g.ReceiveWebhook(context.Background(), body, "sha256=invalid"); err == nil || repo.calls != 0 {
		t.Fatal("invalid signature accepted")
	}
	if err := g.ReceiveWebhook(context.Background(), body, signPayload(secret, body)); !errors.Is(err, domain.ErrMetaWebhookRetry) {
		t.Fatalf("storage failure not retried: %v", err)
	}
	select {
	case <-ch:
		t.Fatal("broadcast before persistence")
	default:
	}
	for i := 0; i < 2; i++ {
		if err := g.ReceiveWebhook(context.Background(), body, signPayload(secret, body)); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case event := <-ch:
		if event.SenderName != "QA Sender" || event.SeqID != 42 || event.Message != "hello" {
			t.Fatalf("wrong event %+v", event)
		}
	default:
		t.Fatal("no persisted event")
	}
	select {
	case <-ch:
		t.Fatal("duplicate")
	default:
	}
	if len(repo.saved) != 1 {
		t.Fatal("wrong durable count")
	}
}
