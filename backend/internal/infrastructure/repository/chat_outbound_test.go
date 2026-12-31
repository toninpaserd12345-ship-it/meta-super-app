package repository

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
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
