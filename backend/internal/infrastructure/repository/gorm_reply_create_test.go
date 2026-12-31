package repository

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestAtomicReplyCreateWithItemsDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("disposable PostgreSQL required")
	}
	g, err := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = g.AutoMigrate(&db.ReplySetModel{}, &db.ReplyItemModel{}); err != nil {
		t.Fatal(err)
	}
	repo := NewGorm(g)
	svc := usecase.NewReply(repo)
	ctx := context.Background()
	account, actor := uuid.NewString(), uuid.NewString()
	input := []domain.ReplyItem{{Type: "text", Content: "Second", IsEnabled: true, OrderIndex: 42}, {Type: "image", Content: "https://fixture.invalid/image.png", IsEnabled: false}, {Type: "voice", Content: "https://fixture.invalid/audio.ogg", IsEnabled: true}}
	set, err := svc.CreateSetWithItems(ctx, account, actor, "user", "", "Fixture create", input)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Items) != 3 || set.Items[0].ReplySetID != set.ID || set.Items[1].IsEnabled {
		t.Fatalf("response items not preserved: %#v", set.Items)
	}
	stored, err := svc.GetSet(ctx, set.ID, account)
	if err != nil || len(stored.Items) != 3 {
		t.Fatalf("stored items missing: %v", err)
	}
	for i, item := range stored.Items {
		if item.ID == "" || item.ReplySetID != set.ID || item.OrderIndex != i {
			t.Fatalf("invalid item identity/order: %#v", item)
		}
	}
	if stored.Items[1].IsEnabled || stored.Items[2].Type != "audio" {
		t.Fatalf("disabled/type lost: %#v", stored.Items)
	}
	if _, err = svc.GetSet(ctx, set.ID, uuid.NewString()); err == nil {
		t.Fatal("cross-workspace lookup allowed")
	}
	if _, err = svc.CreateSetWithItems(ctx, account, actor, "user", "", "Fixture invalid", []domain.ReplyItem{{Type: "image", Content: "http://invalid.test/a", IsEnabled: true}}); !errors.Is(err, usecase.ErrInvalidReplyItems) {
		t.Fatalf("expected validation error: %v", err)
	}
	// Trigger a real DB insert failure after the parent insert. No partial set may remain.
	bad := &domain.ReplySet{AccountID: account, CreatedBy: actor, Source: "user", Code: "BAD-TRANSACTION", Name: "Fixture rollback", Items: []domain.ReplyItem{{Type: strings.Repeat("x", 40), Content: "bad row", IsEnabled: true}}}
	if err = repo.CreateSet(ctx, bad); err == nil {
		t.Fatal("expected DB validation failure")
	}
	sets, err := repo.GetSetsByAccountID(ctx, account)
	if err != nil || len(sets) != 1 {
		t.Fatalf("partial set remained: count=%d err=%v", len(sets), err)
	}
	if _, err = svc.CreateSetWithItems(ctx, account, actor, "user", "", "fixture create", input); !errors.Is(err, usecase.ErrReplySetNameExists) {
		t.Fatalf("duplicate name: %v", err)
	}
	if _, err = svc.CreateSet(ctx, account, actor, "user", "", "Legacy blank set"); err != nil {
		t.Fatalf("legacy create failed: %v", err)
	}
}
