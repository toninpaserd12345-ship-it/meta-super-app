package usecase

import (
	"context"
	"errors"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"testing"
)

func TestPersonalNotificationPreferencesDB(t *testing.T) {
	g := openOwnerLedgerFixture(t)
	if e := g.AutoMigrate(&db.NotificationPreferenceModel{}); e != nil {
		t.Fatal(e)
	}
	u := NewNotificationPreferences(g)
	ctx := context.Background()
	account, foreign, actor, other := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	set := NotificationPreference{Type: "order_updates", Frequency: "instant", Enabled: false}
	if _, e := u.Save(ctx, account, actor, []NotificationPreference{set}); e != nil {
		t.Fatal(e)
	}
	for _, scope := range [][2]string{{account, other}, {foreign, actor}} {
		prefs, e := u.List(ctx, scope[0], scope[1])
		if e != nil {
			t.Fatal(e)
		}
		for _, p := range prefs {
			if p.Type == "order_updates" && !p.Enabled {
				t.Fatal("personal preference leaked across tenants or users")
			}
		}
	}
	set.Enabled = true
	if _, e := u.Save(ctx, account, actor, []NotificationPreference{set, {Type: "unknown", Frequency: "instant"}}); !errors.Is(e, ErrInvalidNotificationPreference) {
		t.Fatalf("invalid batch accepted: %v", e)
	}
	prefs, e := u.List(ctx, account, actor)
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range prefs {
		if p.Type == "order_updates" && p.Enabled {
			t.Fatal("partially applied invalid preference batch")
		}
	}
}
