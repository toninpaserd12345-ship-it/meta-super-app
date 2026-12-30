package usecase

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"mime/multipart"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type chatMediaStorageFixture struct{ uploads atomic.Int32 }

func (f *chatMediaStorageFixture) UploadFile(_ context.Context, _ *multipart.FileHeader, _ string) (string, error) {
	f.uploads.Add(1)
	return uuid.NewString() + ".png", nil
}
func (f *chatMediaStorageFixture) DeleteFile(context.Context, string) error { return nil }
func (f *chatMediaStorageFixture) GetPublicURL(path string) string {
	return "https://cdn.invalid/" + path
}
func (f *chatMediaStorageFixture) StripPublicURL(path string) string {
	return strings.TrimPrefix(path, "https://cdn.invalid/")
}
func chatMediaFixtureFile(t *testing.T, name string, data []byte) *multipart.FileHeader {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, e := w.CreateFormFile("file", name)
	if e != nil {
		t.Fatal(e)
	}
	_, e = part.Write(data)
	if e != nil {
		t.Fatal(e)
	}
	if e = w.Close(); e != nil {
		t.Fatal(e)
	}
	f, e := multipart.NewReader(&body, w.Boundary()).ReadForm(1024 * 1024)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { f.RemoveAll() })
	return f.File["file"][0]
}
func pngFixture() []byte {
	b, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aJ9sAAAAASUVORK5CYII=")
	return b
}
func TestMediaFingerprint(t *testing.T) {
	a := chatMediaFixtureFile(t, "one.png", pngFixture())
	b := chatMediaFixtureFile(t, "renamed.png", pngFixture())
	x, n, e := fingerprintMedia(a)
	if e != nil || n <= 0 {
		t.Fatal(e)
	}
	y, _, e := fingerprintMedia(b)
	if e != nil || x != y {
		t.Fatal("same bytes must dedup")
	}
	bad := chatMediaFixtureFile(t, "image.png", []byte("<html>unsafe file</html>"))
	if _, _, e = fingerprintMedia(bad); !errors.Is(e, ErrChatMediaInvalid) {
		t.Fatal("HTML accepted")
	}
}
func TestChatMediaDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	if e = g.AutoMigrate(&db.ChatMediaAsset{}); e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	store := &chatMediaStorageFixture{}
	u := NewChatMedia(g, NewStorageUseCase(store))
	a, b, user := uuid.NewString(), uuid.NewString(), uuid.NewString()
	aFile, bFile := chatMediaFixtureFile(t, "test.png", pngFixture()), chatMediaFixtureFile(t, "same.png", pngFixture())
	var first, second ChatMediaItem
	var e1, e2 error
	var rg sync.WaitGroup
	rg.Add(2)
	go func() { defer rg.Done(); first, _, e1 = u.Save(ctx, a, user, aFile) }()
	go func() { defer rg.Done(); second, _, e2 = u.Save(ctx, a, user, bFile) }()
	rg.Wait()
	if e1 != nil || e2 != nil {
		t.Fatal(e1, e2)
	}
	if first.ID != second.ID || store.uploads.Load() != 1 {
		t.Fatal("duplicate R2 upload")
	}
	distinct, dup, e := u.Save(ctx, b, user, chatMediaFixtureFile(t, "test.png", pngFixture()))
	if e != nil || dup || distinct.ID == first.ID || store.uploads.Load() != 2 {
		t.Fatal("cross-tenant dedup or upload failure", e)
	}
	if _, e := u.Get(ctx, b, first.ID); !errors.Is(e, ErrChatMediaMissing) {
		t.Fatal("foreign media visible")
	}
	item, e := u.Get(ctx, a, first.ID)
	if e != nil || item.Kind != "image" {
		t.Fatal(e)
	}
	items, _, e := u.List(ctx, a, ".png", 0)
	if e != nil || len(items) != 1 || items[0].ID != first.ID {
		t.Fatal("library list scope", e)
	}
	u.Touch(ctx, a, first.ID)
	item, e = u.Get(ctx, a, first.ID)
	if e != nil || item.LastUsedAt == nil {
		t.Fatal("last use not updated", e)
	}
}
