package meta

import (
	"context"
	"errors"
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
	database "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestInboxCommentDurableClaims(t *testing.T) {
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
	if err = db.AutoMigrate(&database.MetaPageTokenModel{}, &database.MetaCommentModel{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	account, foreign, page := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if err = db.Create(&database.MetaPageTokenModel{AccountID: account, PageID: page, Name: "QA Page", IsConnected: true, AccessToken: "fixture-token"}).Error; err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	g := &GraphConnector{db: db, cfg: GraphConfig{Version: "v24.0"}, client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls.Add(1)
		if strings.Contains(req.URL.Path, "unknown") {
			return nil, errors.New("ambiguous network result")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"fixture-reply"}`)), Header: make(http.Header)}, nil
	})}}
	now := time.Now().Unix()
	for i := 0; i < 2; i++ {
		a, e := g.captureComment(ctx, page, "post", "fresh", "buyer", "Fixture", "hello", now)
		if e != nil || a != account {
			t.Fatalf("capture: %s %v", a, e)
		}
	}
	rows, e := g.ListInboxComments(ctx, account, 0, 50)
	if e != nil || len(rows) != 1 || rows[0].Message != "hello" {
		t.Fatalf("inbox = %+v %v", rows, e)
	}
	rows, e = g.ListInboxComments(ctx, foreign, 0, 50)
	if e != nil || len(rows) != 0 {
		t.Fatalf("foreign rows = %+v %v", rows, e)
	}
	if e = g.ReplyInboxComment(ctx, foreign, page, "fresh", "private", "fixture"); !errors.Is(e, domain.ErrCommentNotFound) {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- g.ReplyInboxComment(ctx, account, page, "fresh", "private", "fixture")
		}()
	}
	wg.Wait()
	close(results)
	success, blocked := 0, 0
	for e := range results {
		if e == nil {
			success++
		} else if errors.Is(e, domain.ErrCommentAlreadyAttempted) {
			blocked++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || blocked != 1 || calls.Load() != 1 {
		t.Fatalf("success %d blocked %d calls %d", success, blocked, calls.Load())
	}
	if e = g.ReplyInboxComment(ctx, account, page, "fresh", "public", "fixture"); e != nil {
		t.Fatal(e)
	}
	for _, q := range []struct {
		id string
		at int64
	}{{"old", now - 8*86400}, {"unknown", now}, {"no-age", 0}} {
		if _, e = g.captureComment(ctx, page, "post", q.id, "buyer", "Fixture", "hello", q.at); e != nil {
			t.Fatal(e)
		}
	}
	for _, id := range []string{"old", "no-age"} {
		if e = g.ReplyInboxComment(ctx, account, page, id, "private", "fixture"); !errors.Is(e, domain.ErrCommentWindowClosed) {
			t.Fatal(e)
		}
	}
	if e = g.ReplyInboxComment(ctx, account, page, "unknown", "private", "fixture"); !errors.Is(e, domain.ErrCommentUnconfirmed) {
		t.Fatal(e)
	}
	if e = g.ReplyInboxComment(ctx, account, page, "unknown", "private", "fixture"); !errors.Is(e, domain.ErrCommentAlreadyAttempted) {
		t.Fatal(e)
	}
	rows, e = g.ListInboxComments(ctx, account, 0, 50)
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range rows {
		if r.CommentID == "fresh" && (r.PrivateState != "sent" || r.PublicState != "sent") {
			t.Fatal(r)
		}
		if r.CommentID == "unknown" && r.PrivateState != "unknown" {
			t.Fatal(r)
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("unexpected provider calls %d", calls.Load())
	}
}
