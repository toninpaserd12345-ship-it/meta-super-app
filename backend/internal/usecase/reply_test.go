package usecase_test

import (
	"context"
	"errors"
	"testing"

	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/repository"
	"github.com/meta-super-app/backend/internal/usecase"
)

func TestReplySetCodeIsNormalizedAndUniquePerWorkspace(t *testing.T) {
	ctx := context.Background()
	service := usecase.NewReply(repository.NewMemory(""))

	created, err := service.CreateSet(ctx, "account-1", "user-1", "user", " price-durian_01 ", "Durian price")
	if err != nil {
		t.Fatalf("CreateSet() error = %v", err)
	}
	if created.Code != "PRICE-DURIAN_01" {
		t.Fatalf("CreateSet() code = %q, want normalized code", created.Code)
	}

	if _, err = service.CreateSet(ctx, "account-1", "user-1", "user", "price-durian_01", "Duplicate"); !errors.Is(err, usecase.ErrReplySetCodeExists) {
		t.Fatalf("CreateSet(duplicate) error = %v, want ErrReplySetCodeExists", err)
	}
	if _, err = service.CreateSet(ctx, "account-2", "user-2", "user", "price-durian_01", "Other workspace"); err != nil {
		t.Fatalf("CreateSet(same code in another workspace) error = %v", err)
	}
	if _, err = service.CreateSet(ctx, "account-1", "user-1", "user", "bad code!", "Invalid"); !errors.Is(err, usecase.ErrInvalidReplySetCode) {
		t.Fatalf("CreateSet(invalid code) error = %v, want ErrInvalidReplySetCode", err)
	}
	found, err := service.FindSetByTrigger(ctx, "account-1", "  durian PRICE ")
	if err != nil || found == nil || found.ID != created.ID {
		t.Fatalf("FindSetByTrigger() = %#v, %v; want %q", found, err, created.ID)
	}
	notFound, err := service.FindSetByTrigger(ctx, "account-1", "please send Durian price")
	if err != nil || notFound != nil {
		t.Fatalf("FindSetByTrigger(partial sentence) = %#v, %v; want nil exact-match result", notFound, err)
	}
	if _, err = service.CreateSet(ctx, "account-1", "user-1", "user", "ANOTHER-CODE", "durian price"); !errors.Is(err, usecase.ErrReplySetNameExists) {
		t.Fatalf("CreateSet(duplicate name) error = %v, want ErrReplySetNameExists", err)
	}
	otherStore, err := service.CreateSet(ctx, "account-2", "user-2", "user", "STORE-2-DURIAN", "Durian price")
	if err != nil {
		t.Fatalf("CreateSet(same name in another workspace) error = %v", err)
	}
	otherFound, err := service.FindSetByTrigger(ctx, "account-2", "durian price")
	if err != nil || otherFound == nil || otherFound.ID != otherStore.ID {
		t.Fatalf("FindSetByTrigger(other workspace) = %#v, %v; want %q", otherFound, err, otherStore.ID)
	}
	if otherFound.ID == created.ID {
		t.Fatal("FindSetByTrigger leaked a Reply Set from another workspace")
	}
}

func TestReplySetFindsTriggerWithPrefix(t *testing.T) {
	service := usecase.NewReply(repository.NewMemory(""))
	ctx := context.Background()
	created, err := service.CreateSet(ctx, "account-1", "user-1", "user", "P01", "Set One")
	if err != nil {
		t.Fatalf("CreateSet() error = %v", err)
	}

	for _, trig := range []string{"P01", "#P01", "/P01", ":P01", "Set One", "#Set One", "/Set One"} {
		found, err := service.FindSetByTrigger(ctx, "account-1", trig)
		if err != nil || found == nil || found.ID != created.ID {
			t.Errorf("FindSetByTrigger(%q) = %#v, %v; want %q", trig, found, err, created.ID)
		}
	}
}

func TestReplySetTriggerSupportsAdminAndUserSources(t *testing.T) {
	service := usecase.NewReply(repository.NewMemory(""))
	ctx := context.Background()
	adminSet, err := service.CreateSet(ctx, "account-1", "admin-1", "admin", "ADMIN-OFFER", "Admin offer")
	if err != nil {
		t.Fatalf("CreateSet(admin) error = %v", err)
	}
	userSet, err := service.CreateSet(ctx, "account-1", "user-1", "user", "USER-OFFER", "User offer")
	if err != nil {
		t.Fatalf("CreateSet(user) error = %v", err)
	}

	for trigger, want := range map[string]*domain.ReplySet{
		"ADMIN-OFFER": adminSet,
		"USER-OFFER":  userSet,
	} {
		found, findErr := service.FindSetByTrigger(ctx, "account-1", trigger)
		if findErr != nil || found == nil || found.ID != want.ID || found.Source != want.Source {
			t.Errorf("FindSetByTrigger(%q) = %#v, %v; want source=%q id=%q", trigger, found, findErr, want.Source, want.ID)
		}
	}
}

func TestReplySetUpdateItemsNormalizesVoiceAndVideo(t *testing.T) {
	service := usecase.NewReply(repository.NewMemory(""))
	ctx := context.Background()
	created, err := service.CreateSet(ctx, "account-1", "user-1", "user", "MEDIA01", "Media Test")
	if err != nil {
		t.Fatalf("CreateSet() error = %v", err)
	}

	items := []domain.ReplyItem{
		{Type: "void", Content: "https://r2.example.com/voice.m4a", IsEnabled: true},
		{Type: "vedio", Content: "https://r2.example.com/video.mp4", IsEnabled: true},
		{Type: "voice", Content: "https://r2.example.com/voice2.ogg", IsEnabled: true},
		{Type: "text", Content: "Hello world", IsEnabled: true},
	}

	if err := service.UpdateItems(ctx, created.ID, "account-1", items); err != nil {
		t.Fatalf("UpdateItems() error = %v", err)
	}

	fetched, err := service.GetReplySetItems(ctx, created.ID, "account-1")
	if err != nil {
		t.Fatalf("GetReplySetItems() error = %v", err)
	}
	if len(fetched) != 4 {
		t.Fatalf("got %d items, want 4", len(fetched))
	}
	if fetched[0].Type != "audio" || fetched[1].Type != "video" || fetched[2].Type != "audio" {
		t.Fatalf("types not normalized properly: %v, %v, %v", fetched[0].Type, fetched[1].Type, fetched[2].Type)
	}
}

func TestCreateReplyWithItemsValidationAndCompatibility(t *testing.T) {
	ctx := context.Background()
	repo := repository.NewMemory("")
	svc := usecase.NewReply(repo)
	invalid := [][]domain.ReplyItem{
		{},
		{{Type: "text", Content: "", IsEnabled: true}},
		{{Type: "image", Content: "https://", IsEnabled: true}},
		{{Type: "text", Content: "disabled", IsEnabled: false}},
		{{Type: "unknown", Content: "valid", IsEnabled: true}},
	}
	for _, items := range invalid {
		if _, err := svc.CreateSetWithItems(ctx, "a", "u", "user", "", "Invalid", items); !errors.Is(err, usecase.ErrInvalidReplyItems) {
			t.Fatalf("invalid items accepted: %v", err)
		}
	}
	if sets, _ := svc.GetSets(ctx, "a"); len(sets) != 0 {
		t.Fatal("invalid draft created a set")
	}
	set, err := svc.CreateSetWithItems(ctx, "a", "u", "user", "", "Valid", []domain.ReplyItem{{Type: "text", Content: "Hello", IsEnabled: true}, {Type: "video", Content: "https://fixture.invalid/v.mp4", IsEnabled: false}})
	if err != nil || len(set.Items) != 2 || set.Items[0].ID == "" || set.Items[1].IsEnabled {
		t.Fatalf("created items invalid %v, %#v", err, set)
	}
	if _, err = svc.CreateSet(ctx, "a", "u", "user", "", "Legacy"); err != nil {
		t.Fatalf("legacy create: %v", err)
	}
}
