package repository

import (
	"context"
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
	if e = g.AutoMigrate(&db.ChatMessageModel{}); e != nil {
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
}
