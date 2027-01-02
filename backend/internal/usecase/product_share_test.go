package usecase

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestProductShareImage(t *testing.T) {
	s := NewProductShares(nil, "https://example.invalid/assets")
	key := "12345678-1234-1234-1234-123456789abc.png"
	for _, v := range []string{key, "https://example.invalid/assets/" + key} {
		if s.image(v) != "https://example.invalid/assets/"+key {
			t.Fatal("valid image rejected")
		}
	}
	for _, v := range []string{"https://other.invalid/" + key, "https://example.invalid/assets/" + key + "?secret=abc", "../" + key, "private.pdf", "data:image/png;base64,a"} {
		if s.image(v) != "" {
			t.Fatal("unsafe image accepted", v)
		}
	}
}
func TestProductShareDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if e != nil {
		t.Fatal(e)
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(g.AutoMigrate(&db.ProductModel{}, &db.ProductShare{}))
	a, p, other := uuid.NewString(), uuid.NewString(), uuid.NewString()
	cost, q := 12345., int64(98765)
	row := db.ProductModel{ID: p, AccountID: a, Name: "Private catalog name", Description: "PRIVATE NOTE", Status: "active", Cost: &cost, Quantity: &q, ImageUrl: "12345678-1234-1234-1234-123456789abc.png"}
	check(g.Create(&row).Error)
	s := NewProductShares(g, "https://example.invalid/assets")
	ctx := t.Context()
	st, e := s.State(ctx, a, p)
	check(e)
	if st.Active || !st.CanPublish || st.Token != "" || st.CandidateImage == "" {
		t.Fatal(st)
	}
	if _, e = s.State(ctx, other, p); !errors.Is(e, ErrShareUnavailable) {
		t.Fatal("foreign read", e)
	}
	in := ProductShareInput{Title: "ສິນຄ້າທົດລອງ ແພັກດີ ສີຟ້າ ຂະໜາດກາງ ຄຸນນະພາບດີ ສຳລັບລູກຄ້າ", PriceText: "110,000 ກີບ", Description: strings.TrimSpace(strings.Repeat("ສິນຄ້າດີ ", 80))}
	tooLong := in
	tooLong.Title = strings.Repeat("ກ", 121)
	if _, e = s.Publish(ctx, a, p, tooLong); !errors.Is(e, ErrShareInvalid) {
		t.Fatal("overlong unicode title accepted", e)
	}
	tooLong = in
	tooLong.Description = strings.Repeat("ກ", 1001)
	if _, e = s.Publish(ctx, a, p, tooLong); !errors.Is(e, ErrShareInvalid) {
		t.Fatal("overlong unicode description accepted", e)
	}
	if _, e = s.Publish(ctx, other, p, in); !errors.Is(e, ErrShareUnavailable) {
		t.Fatal("foreign publish", e)
	}
	wrong := in
	wrong.ImageURL = "https://other.invalid/image.png"
	if _, e = s.Publish(ctx, a, p, wrong); !errors.Is(e, ErrShareInvalid) {
		t.Fatal("invalid image", e)
	}
	st, e = s.Publish(ctx, a, p, in)
	check(e)
	token := st.Token
	if !st.Active || len(token) != 64 {
		t.Fatal("missing token")
	}
	if _, e = s.Publish(ctx, a, p, in); !errors.Is(e, ErrShareConflict) {
		t.Fatal("duplicate publish", e)
	}
	v, e := s.View(ctx, token)
	check(e)
	raw, _ := json.Marshal(v)
	if v.Title != in.Title || v.PriceText != in.PriceText || v.Description != in.Description || v.ImageURL != "" {
		t.Fatal(v)
	}
	for _, secret := range []string{"PRIVATE NOTE", "12345", "98765", a, p, token, "Private catalog name"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("public projection leaked private data")
		}
	}
	if e = s.Revoke(ctx, other, p, token); !errors.Is(e, ErrShareUnavailable) {
		t.Fatal("foreign revoke", e)
	}
	check(s.Revoke(ctx, a, p, token))
	if _, e = s.View(ctx, token); !errors.Is(e, ErrShareUnavailable) {
		t.Fatal("revoked visible", e)
	}
	in.ImageURL = st.CandidateImage
	next, e := s.Publish(ctx, a, p, in)
	check(e)
	if next.Token == token {
		t.Fatal("token reused")
	}
	if e = s.Revoke(ctx, a, p, token); !errors.Is(e, ErrShareConflict) {
		t.Fatal("stale revoke", e)
	}
	v, e = s.View(ctx, next.Token)
	check(e)
	if v.ImageURL != in.ImageURL {
		t.Fatal("approved image omitted")
	}
	check(g.Model(&db.ProductShare{}).Where("product_id=?", p).Update("expires_at", time.Now().Add(-time.Hour)).Error)
	if _, e = s.View(ctx, next.Token); !errors.Is(e, ErrShareUnavailable) {
		t.Fatal("expired visible", e)
	}
	next, e = s.Publish(ctx, a, p, in)
	check(e)
	check(g.Model(&db.ProductModel{}).Where("id=?", p).Update("status", "inactive").Error)
	if _, e = s.View(ctx, next.Token); !errors.Is(e, ErrShareUnavailable) {
		t.Fatal("inactive visible", e)
	}
	check(g.Delete(&row).Error)
	if _, e = s.View(ctx, next.Token); !errors.Is(e, ErrShareUnavailable) {
		t.Fatal("deleted visible", e)
	}
}
