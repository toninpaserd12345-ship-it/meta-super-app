package usecase

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"strings"
	"testing"
)

func TestPushEndpoints(t *testing.T) {
	for _, url := range []string{"https://fcm.googleapis.com/fcm/send/fixture", "https://updates.push.services.mozilla.com/wpush/v2/fixture", "https://web.push.apple.com/Qfixture", "https://x.notify.windows.com/fixture"} {
		if !validPushEndpoint(url) {
			t.Fatal(url)
		}
	}
	for _, url := range []string{"http://fcm.googleapis.com/a", "https://fcm.googleapis.com.attacker.invalid/a", "https://fcm.googleapis.com@localhost/a", "https://127.0.0.1/a", "https://web.push.apple.com:444/a", "https://push.apple.com/a", "https://fcm.googleapis.com/"} {
		if validPushEndpoint(url) {
			t.Fatal("accepted unsafe endpoint", url)
		}
	}
	a, b := DefaultVAPIDKeys(strings.Repeat("a", 32))
	c, d := DefaultVAPIDKeys(strings.Repeat("a", 32))
	if a != c || b != d || !validEncodedKey(a, 65) || !validEncodedKey(b, 32) {
		t.Fatal("unstable VAPID")
	}
	other, _ := DefaultVAPIDKeys(strings.Repeat("b", 32))
	if a == other {
		t.Fatal("installation key collision")
	}
}

type pushMemberships struct {
	domain.AccountRepository
	allowed map[string]bool
}

func (p pushMemberships) FindMembership(_ context.Context, user, account string) (*domain.Membership, error) {
	if !p.allowed[account+":"+user] {
		return nil, errors.New("denied")
	}
	return &domain.Membership{Account: domain.Account{ID: account, Status: "active"}, Claims: []domain.Permission{"orders:read"}}, nil
}
func TestOrderPushDB(t *testing.T) {
	sock := os.Getenv("PACKDEE_TEST_SOCKET")
	if sock == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	g, e := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(e)
	check(g.AutoMigrate(&db.OrderPushSubscription{}, &db.OrderPushJob{}, &db.NotificationPreferenceModel{}, &db.MembershipModel{}, &db.WarehouseScopePolicy{}, &db.WarehouseModel{}, &db.OrderModel{}))
	a, b, x, y, z := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	check(g.Create(&db.MembershipModel{ID: uuid.NewString(), AccountID: a, UserID: x, Role: "owner"}).Error)
	check(g.Create(&db.MembershipModel{ID: uuid.NewString(), AccountID: a, UserID: y, Role: "staff"}).Error)
	check(g.Create(&db.MembershipModel{ID: uuid.NewString(), AccountID: b, UserID: z, Role: "owner"}).Error)
	ctx := t.Context()
	auth := NewAuth(nil, pushMemberships{allowed: map[string]bool{a + ":" + x: true, a + ":" + y: true, b + ":" + z: true}}, nil, nil)
	pub, priv := DefaultVAPIDKeys(strings.Repeat("x", 32))
	u := NewOrderPush(g, auth, pub, priv, "https://example.invalid")
	sent := 0
	u.send = func(_ context.Context, s db.OrderPushSubscription, payload []byte, topic string) (int, error) {
		sent++
		if s.AccountID != a || s.UserID != x || len(topic) != 32 || strings.Contains(string(payload), x) || strings.Contains(string(payload), a) {
			t.Fatal("wrong recipient or private payload")
		}
		return 201, nil
	}
	sub := func(n string) PushSubscriptionInput {
		var in PushSubscriptionInput
		in.Endpoint = "https://fcm.googleapis.com/fcm/send/" + n
		in.Keys.P256dh = pub
		in.Keys.Auth = base64.RawURLEncoding.EncodeToString(make([]byte, 16))
		return in
	}
	sx, sy, sz := sub("x"+x), sub("y"+y), sub("z"+z)
	check(u.Register(ctx, a, x, sx))
	check(u.Register(ctx, a, x, sx))
	check(u.Register(ctx, a, y, sy))
	check(u.Register(ctx, b, z, sz))
	check(g.Create(&db.NotificationPreferenceModel{ID: uuid.NewString(), AccountID: a, UserID: y, Type: "order_updates", Frequency: "instant", Enabled: true}).Error)
	check(g.Model(&db.NotificationPreferenceModel{}).Where("account_id=? AND user_id=? AND type=?", a, y, "order_updates").Update("enabled", false).Error)
	order := uuid.NewString()
	check(g.Transaction(func(tx *gorm.DB) error {
		if e := u.Enqueue(tx, a, order); e != nil {
			return e
		}
		return u.Enqueue(tx, a, order)
	}))
	var count int64
	check(g.Model(&db.OrderPushJob{}).Where("order_id=?", order).Count(&count).Error)
	if count != 2 {
		t.Fatalf("duplicate or cross-tenant jobs %d", count)
	}
	check(u.Process(ctx))
	check(u.Process(ctx))
	if sent != 1 {
		t.Fatalf("delivery should occur once to enabled user, got %d", sent)
	}
	next := uuid.NewString()
	check(g.Transaction(func(tx *gorm.DB) error { return u.Enqueue(tx, a, next) }))
	check(u.Revoke(ctx, b, z, sx.Endpoint))
	check(u.Revoke(ctx, a, x, sx.Endpoint))
	check(u.Process(ctx))
	if sent != 1 {
		t.Fatal("revoked or disabled subscription delivered")
	}

	// Restricted staff may opt in, but only orders in their active warehouse
	// may be delivered. A changed scope is checked again when the job runs.
	var staff db.MembershipModel
	check(g.Where("account_id=? AND user_id=?", a, y).Take(&staff).Error)
	w1, w2 := uuid.NewString(), uuid.NewString()
	check(g.Create(&db.WarehouseModel{ID: w1, AccountID: a, Name: "Allowed"}).Error)
	check(g.Create(&db.WarehouseModel{ID: w2, AccountID: a, Name: "Other"}).Error)
	check(g.Create(&db.WarehouseScopePolicy{MembershipID: staff.ID, WarehouseIDs: []string{w1}}).Error)
	check(u.Register(WithWarehouseActor(ctx, y), a, y, sy))
	check(g.Model(&db.NotificationPreferenceModel{}).Where("account_id=? AND user_id=? AND type=?", a, y, "order_updates").Update("enabled", true).Error)
	allowed, other := uuid.NewString(), uuid.NewString()
	check(g.Create(&db.OrderModel{ID: allowed, AccountID: a, WarehouseID: w1, OrderNumber: allowed}).Error)
	check(g.Create(&db.OrderModel{ID: other, AccountID: a, WarehouseID: w2, OrderNumber: other}).Error)
	sent = 0
	u.send = func(_ context.Context, s db.OrderPushSubscription, payload []byte, topic string) (int, error) {
		sent++
		if s.UserID != y || s.AccountID != a || topic != strings.ReplaceAll(allowed, "-", "") {
			t.Fatal("restricted staff received out-of-scope order")
		}
		return 201, nil
	}
	check(g.Transaction(func(tx *gorm.DB) error {
		if e := u.Enqueue(tx, a, allowed); e != nil {
			return e
		}
		return u.Enqueue(tx, a, other)
	}))
	check(u.Process(ctx))
	if sent != 1 {
		t.Fatalf("expected one scoped notification, got %d", sent)
	}
	pending := uuid.NewString()
	check(g.Create(&db.OrderModel{ID: pending, AccountID: a, WarehouseID: w1, OrderNumber: pending}).Error)
	check(g.Transaction(func(tx *gorm.DB) error { return u.Enqueue(tx, a, pending) }))
	check(g.Model(&db.WarehouseModel{}).Where("id=?", w1).Update("is_active", false).Error)
	if !errors.Is(u.Register(WithWarehouseActor(ctx, y), a, y, sy), ErrWarehouseScopeDenied) {
		t.Fatal("inactive-only scope accepted subscription")
	}
	check(u.Process(ctx))
	if sent != 1 {
		t.Fatal("inactive warehouse scope delivered")
	}
}
