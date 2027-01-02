package repository

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestDurableClientMessageClaim(t *testing.T) {
	socket := os.Getenv("PACKDEE_TEST_SOCKET")
	if socket == "" {
		t.Skip("disposable PostgreSQL required")
	}
	db, err := gorm.Open(postgres.Open("host="+socket+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&database.MetaWebhookEventModel{}); err != nil {
		t.Fatal(err)
	}
	r := NewGormChat(db)
	a, b, id := uuid.NewString(), uuid.NewString(), uuid.NewString()
	var wg sync.WaitGroup
	results := make(chan bool, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			clear, e := r.ClaimClientMessage(context.Background(), a, "page", "customer", id)
			results <- clear
			errs <- e
		}()
	}
	wg.Wait()
	close(results)
	close(errs)
	n := 0
	for clear := range results {
		if clear {
			n++
		}
	}
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	if n != 1 {
		t.Fatalf("expected exactly one claim, got %d", n)
	}
	clear, e := NewGormChat(db).ClaimClientMessage(context.Background(), a, "other-page", "other-recipient", id)
	if e != nil || clear {
		t.Fatalf("duplicate claim accepted across page or restart: %v %v", clear, e)
	}
	clear, e = r.ClaimClientMessage(context.Background(), b, "page", "customer", id)
	if e != nil || !clear {
		t.Fatalf("independent workspace rejected: %v %v", clear, e)
	}
}

func TestConfirmedManualOutboundPersistsBeforePublish(t *testing.T) {
	socket := os.Getenv("PACKDEE_TEST_SOCKET")
	if socket == "" {
		t.Skip("disposable PostgreSQL required")
	}
	db, err := gorm.Open(postgres.Open("host="+socket+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&database.ChatMessageModel{}); err != nil {
		t.Fatal(err)
	}
	r := NewGormChat(db)
	stream := usecase.NewChatStream(r)
	ctx := context.Background()
	msg := usecase.ChatEvent{AccountID: uuid.NewString(), PageID: "qa-page", SenderID: "qa-recipient", MID: "packdee-outbox:" + uuid.NewString(), Message: "fixture", Platform: "system", Type: "text", Timestamp: "1700000000000"}
	ch := stream.Subscribe(msg.AccountID)
	defer stream.Unsubscribe(msg.AccountID, ch)
	saved, err := stream.PersistConfirmedOutbound(ctx, msg)
	if err != nil || saved.SeqID == 0 {
		t.Fatalf("persist: seq=%d err=%v", saved.SeqID, err)
	}
	select {
	case event := <-ch:
		if event.SeqID != saved.SeqID {
			t.Fatal("publish missing persisted sequence")
		}
	default:
		t.Fatal("missing publish")
	}
	history, err := r.GetRecentMessages(ctx, msg.AccountID, 10)
	if err != nil || len(history) != 1 || history[0].SeqID != saved.SeqID {
		t.Fatalf("history not durable: %+v %v", history, err)
	}
	replay, found, err := usecase.NewChatStream(NewGormChat(db)).FindConfirmedOutbound(ctx, msg)
	if err != nil || !found || replay.SeqID != saved.SeqID || replay.Timestamp != msg.Timestamp {
		t.Fatalf("exact replay failed: %+v %v %v", replay, found, err)
	}
	again, err := stream.PersistConfirmedOutbound(ctx, msg)
	if err != nil || again.SeqID != saved.SeqID {
		t.Fatalf("persist replay failed: %+v %v", again, err)
	}
	select {
	case <-ch:
		t.Fatal("duplicate live publish")
	default:
	}
	for _, changed := range []usecase.ChatEvent{func() usecase.ChatEvent { x := msg; x.PageID = "wrong-page"; return x }(), func() usecase.ChatEvent { x := msg; x.AccountID = uuid.NewString(); return x }(), func() usecase.ChatEvent { x := msg; x.SenderID = "wrong-recipient"; return x }(), func() usecase.ChatEvent { x := msg; x.Message = "wrong-content"; return x }()} {
		if _, ok, e := r.FindConfirmedOutbound(ctx, changed); e != nil || ok {
			t.Fatalf("scope mismatch replayed: %v %v", ok, e)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	msg.MID = "packdee-outbox:" + uuid.NewString()
	if _, err = stream.PersistConfirmedOutbound(canceled, msg); err == nil {
		t.Fatal("failed DB insert acknowledged")
	}
	select {
	case <-ch:
		t.Fatal("failed storage was published")
	default:
	}
}
