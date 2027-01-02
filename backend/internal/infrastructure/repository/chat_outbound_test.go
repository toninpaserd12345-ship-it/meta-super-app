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

func TestProviderOutboundReceiptAndEchoConverge(t *testing.T) {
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
	ctx := context.Background()
	account := uuid.NewString()
	base := usecase.ChatEvent{AccountID: account, PageID: "page", SenderID: "recipient", Type: "text", Platform: "system", Message: "same text", Timestamp: "1798884000000", ProviderMID: "mock-provider-1"}
	// Echo-first: same provider receipt receives the exact client UUID.
	echo, created, e := r.SaveConfirmedOutbound(ctx, base)
	if e != nil || !created || echo.SeqID == 0 {
		t.Fatalf("echo: %v %v %+v", created, e, echo)
	}
	client := base
	client.MID = "packdee-outbox:" + uuid.NewString()
	ack, created, e := r.SaveConfirmedOutbound(ctx, client)
	if e != nil || created || ack.SeqID != echo.SeqID || ack.MID != client.MID {
		t.Fatalf("client receipt: %v %v %+v", created, e, ack)
	}
	recovered, found, e := r.FindConfirmedOutbound(ctx, client)
	if e != nil || !found || recovered.ProviderMID != base.ProviderMID || recovered.SeqID != echo.SeqID {
		t.Fatal("client replay lost provider identity")
	}
	// Receipt-first: echo with a different URL or text cannot create another row.
	client.ProviderMID = "mock-provider-2"
	client.MID = "packdee-outbox:" + uuid.NewString()
	second, created, e := r.SaveConfirmedOutbound(ctx, client)
	if e != nil || !created || second.SeqID == echo.SeqID {
		t.Fatal("distinct provider receipt collapsed")
	}
	echo2 := client
	echo2.MID = ""
	echo2.Message = "provider transformed message"
	same, created, e := r.SaveConfirmedOutbound(ctx, echo2)
	if e != nil || created || same.SeqID != second.SeqID || same.Message != client.Message {
		t.Fatal("provider echo overwrote or duplicated confirmed message")
	}
	// A legitimate identical send with a different receipt survives.
	third := base
	third.ProviderMID = "mock-provider-3"
	_, created, e = r.SaveConfirmedOutbound(ctx, third)
	if e != nil || !created {
		t.Fatal("identical text with distinct receipt was removed")
	}
	// Simultaneous arrival and a different workspace remain independent.
	race := base
	race.ProviderMID = "mock-provider-race"
	raceClient := race
	raceClient.MID = "packdee-outbox:" + uuid.NewString()
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	seqs := make(chan uint64, 2)
	for _, v := range []usecase.ChatEvent{race, raceClient} {
		wg.Add(1)
		go func(v usecase.ChatEvent) {
			defer wg.Done()
			saved, _, e := r.SaveConfirmedOutbound(ctx, v)
			errs <- e
			seqs <- saved.SeqID
		}(v)
	}
	wg.Wait()
	close(errs)
	close(seqs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	a, b := <-seqs, <-seqs
	if a == 0 || a != b {
		t.Fatal("race produced two message rows")
	}
	recovered, found, e = r.FindConfirmedOutbound(ctx, raceClient)
	if e != nil || !found || recovered.SeqID != a {
		t.Fatal("race lost client replay identity")
	}
	other := base
	other.AccountID = uuid.NewString()
	_, created, e = r.SaveConfirmedOutbound(ctx, other)
	if e != nil || !created {
		t.Fatal("foreign workspace incorrectly deduped")
	}
	rows, e := r.GetRecentMessages(ctx, account, 20)
	if e != nil || len(rows) != 4 {
		t.Fatalf("expected four real provider IDs, got %d: %v", len(rows), e)
	}
	for _, v := range rows {
		if v.ProviderMID == "" {
			t.Fatal("history lost exact provider identity")
		}
	}
}
