package repository

import (
	"context"
	"errors"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"testing"
)

func TestLatestInboundBillTextDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = g.AutoMigrate(&db.ChatMessageModel{}, &db.ChatReadCursor{}); e != nil {
		t.Fatal(e)
	}
	repo := NewGormChat(g)
	a := uuid.NewString()
	ctx := context.Background()
	for _, m := range []usecase.ChatEvent{
		{AccountID: a, PageID: "page", SenderID: "self", Platform: "facebook", Inbound: true, MID: "valid", Type: "text", Message: "fixture", Timestamp: "1798650000000"},
		{AccountID: a, PageID: "page", SenderID: "self", Platform: "facebook", Inbound: false, MID: "outbound", Type: "text", Message: "fixture", Timestamp: "1798650100000"},
		{AccountID: uuid.NewString(), PageID: "page", SenderID: "self", Platform: "facebook", Inbound: true, MID: "foreign", Type: "text", Message: "fixture", Timestamp: "1798650200000"},
	} {
		if e = repo.SaveMessage(ctx, m); e != nil {
			t.Fatal(e)
		}
	}
	m, e := repo.LatestInboundText(ctx, a, "page", "self", "facebook")
	if e != nil || m.MID != "valid" {
		t.Fatalf("verified inbound lookup failed: %v / %s", e, m.MID)
	}
	events, e := repo.GetRecentMessages(ctx, a, 20)
	if e != nil {
		t.Fatal(e)
	}
	var first, second uint64
	for _, ev := range events {
		if ev.MID == "valid" {
			first = ev.SeqID
		}
		if ev.MID == "outbound" {
			second = ev.SeqID
		}
	}
	actor, other := uuid.NewString(), uuid.NewString()
	if first == 0 || second == 0 {
		t.Fatal("missing persisted sequences")
	}
	cursor := usecase.ChatReadState{PageID: "page", SenderID: "self", SeqID: first}
	if _, e = repo.MarkRead(ctx, a, actor, cursor); e != nil {
		t.Fatal(e)
	}
	for _, invalid := range []usecase.ChatReadState{{PageID: "other", SenderID: "self", SeqID: first}, {PageID: "page", SenderID: "other", SeqID: first}, {PageID: "page", SenderID: "self", SeqID: second}} {
		if _, e = repo.MarkRead(ctx, a, actor, invalid); !errors.Is(e, usecase.ErrChatReadCursor) {
			t.Fatalf("accepted invalid cursor: %v", e)
		}
	}
	if _, e = repo.MarkRead(ctx, uuid.NewString(), actor, cursor); !errors.Is(e, usecase.ErrChatReadCursor) {
		t.Fatalf("foreign cursor: %v", e)
	}
	if e = repo.SaveMessage(ctx, usecase.ChatEvent{AccountID: a, PageID: "page", SenderID: "self", Platform: "facebook", Inbound: true, MID: "new-inbound", Type: "image", Message: "fixture", Timestamp: "1798650300000"}); e != nil {
		t.Fatal(e)
	}
	events, e = repo.GetRecentMessages(ctx, a, 20)
	if e != nil {
		t.Fatal(e)
	}
	for _, ev := range events {
		if ev.MID == "new-inbound" {
			cursor.SeqID = ev.SeqID
		}
	}
	if cursor.SeqID <= first {
		t.Fatal("new message lacks newer seq")
	}
	if _, e = repo.MarkRead(ctx, a, actor, cursor); e != nil {
		t.Fatal(e)
	}
	old := cursor
	old.SeqID = first
	latest, e := repo.MarkRead(ctx, a, actor, old)
	if e != nil || latest.SeqID != cursor.SeqID {
		t.Fatalf("cursor regressed: %+v %v", latest, e)
	}
	own, e := repo.ReadCursors(ctx, a, actor)
	if e != nil || len(own) != 1 || own[0].SeqID != cursor.SeqID {
		t.Fatalf("own cursors %+v %v", own, e)
	}
	theirs, e := repo.ReadCursors(ctx, a, other)
	if e != nil || len(theirs) != 0 {
		t.Fatal("employee cursor leaked")
	}
}
