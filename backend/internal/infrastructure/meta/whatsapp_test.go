package meta

import (
	"context"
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
