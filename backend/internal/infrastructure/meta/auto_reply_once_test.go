package meta

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestAutomaticReplyOnceConcurrentDB(t *testing.T) {
	socket := os.Getenv("PACKDEE_TEST_SOCKET")
	if socket == "" {
		t.Skip("disposable PostgreSQL required")
	}
	db, e := gorm.Open(postgres.Open("host="+socket+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.AutoMigrate(&database.MetaWebhookEventModel{}); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	account, channel, recipient, set := uuid.NewString(), "page", "customer", "set"
	first := NewGraphConnector(GraphConfig{}, nil)
	first.db = db
	second := NewGraphConnector(GraphConfig{}, nil)
	second.db = db
	now := time.Now().Round(time.Microsecond)
	var count atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			g := first
			if i%2 != 0 {
				g = second
			}
			ok, err := g.claimAutoReplyOnce(ctx, account, "facebook", channel, recipient, set, now)
			if err != nil {
				t.Error(err)
			}
			if ok {
				count.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatalf("concurrent attempts=%d; want 1", count.Load())
	}
	verify := func(a, p, c, r, s string, when time.Time, want bool) {
		t.Helper()
		ok, e := second.claimAutoReplyOnce(ctx, a, p, c, r, s, when)
		if e != nil || ok != want {
			t.Fatalf("claim=%v err=%v want=%v", ok, e, want)
		}
	}
	verify(account, "facebook", channel, recipient, set, now.Add(23*time.Hour), false)
	verify(account, "facebook", channel, recipient, set, now.Add(24*time.Hour), true)
	verify(account, "facebook", channel, recipient, "new-set", now, true)
	verify(account, "facebook", channel, "other-customer", set, now, true)
	verify(account, "facebook", "other-page", recipient, set, now, true)
	verify(account, "whatsapp", channel, recipient, set, now, true)
	verify(uuid.NewString(), "facebook", channel, recipient, set, now, true)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if ok, e := first.claimAutoReplyOnce(canceled, account, "facebook", channel, recipient, "db-unavailable", now); e == nil || ok {
		t.Fatalf("database failure must fail closed: %v %v", ok, e)
	}
}

func TestAutomaticReplyDistinctWebhookIDsAndManualSendDB(t *testing.T) {
	socket := os.Getenv("PACKDEE_TEST_SOCKET")
	if socket == "" {
		t.Skip("disposable PostgreSQL required")
	}
	db, e := gorm.Open(postgres.Open("host="+socket+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.AutoMigrate(&database.MetaWebhookEventModel{}, &database.ChatMessageModel{}, &database.MetaPageTokenModel{}, &database.MetaWhatsAppConnectionModel{}); e != nil {
		t.Fatal(e)
	}
	account, page, customer := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if e = db.Create(&database.MetaPageTokenModel{AccountID: account, PageID: page, Name: "QA", AccessToken: "fixture-token", IsConnected: true}).Error; e != nil {
		t.Fatal(e)
	}
	var deliveries atomic.Int32
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Body != nil {
			b, _ := io.ReadAll(req.Body)
			if strings.Contains(string(b), "QA product information") {
				deliveries.Add(1)
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"success":true,"message_id":"qa-%d"}`, deliveries.Load()))), Header: make(http.Header)}, nil
	})
	provider := &mockMultiAutomationProvider{rules: map[string]*domain.AutomationRule{
		"ad:ad-one": {AccountID: account, PageID: page, TriggerType: "ad", TriggerValue: "ad-one", ReplySetID: "same-set", FlowID: "flow-one", IsActive: true},
		"ad:ad-two": {AccountID: account, PageID: page, TriggerType: "ad", TriggerValue: "ad-two", ReplySetID: "same-set", FlowID: "flow-two", IsActive: true},
	}, items: map[string][]domain.ReplyItem{"same-set": {{ID: "qa-product-message", Type: "text", Content: "QA product information", IsEnabled: true}}}}
	makeG := func() *GraphConnector {
		g := NewGraphConnector(GraphConfig{Version: "v24.0", AppSecret: "qa-secret"}, nil)
		g.db = db
		g.client = &http.Client{Transport: transport}
		g.sessions[account] = &graphSession{Pages: map[string]graphPage{page: {MetaPage: domain.MetaPage{ID: page, Connected: true}, AccessToken: "qa-token"}}}
		g.SetAutomationProvider(provider)
		return g
	}
	first, second := makeG(), makeG()
	send := func(g *GraphConnector, mid, ad string) {
		t.Helper()
		payload := []byte(fmt.Sprintf(`{"object":"page","entry":[{"id":"%s","messaging":[{"sender":{"id":"%s"},"recipient":{"id":"%s"},"timestamp":%d,"message":{"mid":"%s","text":"hello"},"referral":{"source":"ADS","type":"OPEN_THREAD","ad_id":"%s"}}]}]}`, page, customer, page, time.Now().UnixMilli(), mid, ad))
		if err := g.ReceiveWebhook(context.Background(), payload, signPayload("qa-secret", payload)); err != nil {
			t.Fatal(err)
		}
	}
	send(first, "one", "ad-one")
	send(second, "two", "ad-two")
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		first.mu.RLock()
		a := len(first.inFlight)
		first.mu.RUnlock()
		second.mu.RLock()
		b := len(second.inFlight)
		second.mu.RUnlock()
		if a+b == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if deliveries.Load() != 1 {
		t.Fatalf("automatic product deliveries=%d, want 1", deliveries.Load())
	}
	// A staff send is deliberately outside the automatic once-guard.
	if err := second.SendMessage(context.Background(), account, page, customer, "QA product information"); err != nil {
		t.Fatal(err)
	}
	if deliveries.Load() != 2 {
		t.Fatalf("manual send blocked: %d", deliveries.Load())
	}
}
