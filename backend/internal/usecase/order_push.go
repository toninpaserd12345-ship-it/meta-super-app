package usecase

import (
	"context"
	"crypto/ecdh"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	push "github.com/SherClockHolmes/webpush-go"
	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrPushSubscription = errors.New("invalid browser push subscription")
var ErrPushUnavailable = errors.New("web push not configured")

type PushSubscriptionInput struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

type OrderPush struct {
	db                             *gorm.DB
	auth                           *Auth
	publicKey, privateKey, subject string
	send                           func(context.Context, database.OrderPushSubscription, []byte, string) (int, error)
}

func NewOrderPush(db *gorm.DB, auth *Auth, publicKey, privateKey, subject string) *OrderPush {
	u := &OrderPush{db: db, auth: auth, publicKey: strings.TrimSpace(publicKey), privateKey: strings.TrimSpace(privateKey), subject: strings.TrimSpace(subject)}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	u.send = func(ctx context.Context, s database.OrderPushSubscription, payload []byte, topic string) (int, error) {
		if !validPushEndpoint(s.Endpoint) {
			return 400, ErrPushSubscription
		}
		response, e := push.SendNotificationWithContext(ctx, payload, &push.Subscription{Endpoint: s.Endpoint, Keys: push.Keys{P256dh: s.P256dh, Auth: s.AuthKey}}, &push.Options{HTTPClient: client, Subscriber: u.subject, VAPIDPublicKey: u.publicKey, VAPIDPrivateKey: u.privateKey, TTL: 600, Topic: topic})
		if e != nil {
			return 0, e
		}
		defer response.Body.Close()
		return response.StatusCode, nil
	}
	return u
}

// Derive a separate stable VAPID key using a dedicated cryptographic domain.
// Explicit dedicated VAPID environment keys override this fallback. Rotating
// the installation secret requires browser devices to subscribe again.
func DefaultVAPIDKeys(secret string) (string, string) {
	if len(secret) < 32 {
		return "", ""
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("packdee:webpush:vapid:v1"))
	n := new(big.Int).Sub(elliptic.P256().Params().N, big.NewInt(1))
	k := new(big.Int).SetBytes(mac.Sum(nil))
	k.Mod(k, n)
	k.Add(k, big.NewInt(1))
	raw := k.FillBytes(make([]byte, 32))
	key, e := ecdh.P256().NewPrivateKey(raw)
	if e != nil {
		return "", ""
	}
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(raw)
}
func (u *OrderPush) Enabled() bool {
	return u != nil && u.publicKey != "" && u.privateKey != "" && u.subject != ""
}
func (u *OrderPush) PublicKey() string {
	if !u.Enabled() {
		return ""
	}
	return u.publicKey
}
func pushHash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func validPushEndpoint(endpoint string) bool {
	if len(endpoint) > 2048 {
		return false
	}
	p, e := url.Parse(endpoint)
	if e != nil || p.Scheme != "https" || p.User != nil || p.Fragment != "" || (p.Port() != "" && p.Port() != "443") || p.Path == "" || p.Path == "/" {
		return false
	}
	host := strings.ToLower(p.Hostname())
	return host == "fcm.googleapis.com" || host == "updates.push.services.mozilla.com" || strings.HasSuffix(host, ".push.apple.com") || strings.HasSuffix(host, ".notify.windows.com")
}
func validEncodedKey(s string, n int) bool {
	b, e := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	return e == nil && len(b) == n
}
func (u *OrderPush) Register(ctx context.Context, a, user string, in PushSubscriptionInput) error {
	if !u.Enabled() {
		return ErrPushUnavailable
	}
	keyBytes, _ := base64.RawURLEncoding.DecodeString(strings.TrimRight(in.Keys.P256dh, "="))
	_, keyErr := ecdh.P256().NewPublicKey(keyBytes)
	if !validPushEndpoint(in.Endpoint) || keyErr != nil || !validEncodedKey(in.Keys.Auth, 16) {
		return ErrPushSubscription
	}
	s := database.OrderPushSubscription{ID: uuid.NewString(), AccountID: a, UserID: user, EndpointHash: pushHash(in.Endpoint), Endpoint: in.Endpoint, P256dh: in.Keys.P256dh, AuthKey: in.Keys.Auth, Enabled: true}
	// The browser endpoint represents one installation. Rebinding on an explicit
	// opt-in prevents an old signed-out account from continuing to receive alerts.
	return u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope, err := requestWarehouseScope(ctx, tx, a, true)
		if err != nil {
			return err
		}
		if scope.Restricted && len(scope.WarehouseIDs) == 0 {
			return ErrWarehouseScopeDenied
		}
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "push:"+a+":"+user).Error; e != nil {
			return e
		}
		var count int64
		if e := tx.Model(&database.OrderPushSubscription{}).Where("account_id=? AND user_id=? AND enabled=true AND endpoint_hash<>?", a, user, s.EndpointHash).Count(&count).Error; e != nil {
			return e
		}
		if count >= 8 {
			return ErrPushSubscription
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "endpoint_hash"}}, DoUpdates: clause.AssignmentColumns([]string{"account_id", "user_id", "endpoint", "p256dh", "auth_key", "enabled", "updated_at"})}).Create(&s).Error
	})
}
func (u *OrderPush) Revoke(ctx context.Context, a, user, endpoint string) error {
	if u == nil {
		return nil
	}
	if !validPushEndpoint(endpoint) {
		return ErrPushSubscription
	}
	return u.db.WithContext(ctx).Model(&database.OrderPushSubscription{}).Where("account_id=? AND user_id=? AND endpoint_hash=?", a, user, pushHash(endpoint)).Update("enabled", false).Error
}
func (u *OrderPush) Enqueue(tx *gorm.DB, a, order string) error {
	if !u.Enabled() {
		return nil
	}
	var subscribers []database.OrderPushSubscription
	if e := tx.Select("id", "user_id").Where("account_id=? AND enabled=true", a).Find(&subscribers).Error; e != nil {
		return e
	}
	if len(subscribers) == 0 {
		return nil
	}
	now := time.Now()
	jobs := make([]database.OrderPushJob, 0, len(subscribers))
	for _, s := range subscribers {
		jobs = append(jobs, database.OrderPushJob{ID: uuid.NewString(), AccountID: a, UserID: s.UserID, OrderID: order, SubscriptionID: s.ID, State: "pending", NextAt: now, ExpiresAt: now.Add(15 * time.Minute)})
	}
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&jobs).Error
}
func (u *OrderPush) Process(ctx context.Context) error {
	if !u.Enabled() {
		return nil
	}
	now := time.Now()
	var jobs []database.OrderPushJob
	if e := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Model(&database.OrderPushJob{}).Where("state=? AND expires_at<=?", "pending", now).Update("state", "expired").Error; e != nil {
			return e
		}
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("state=? AND next_at<=? AND expires_at>?", "pending", now, now).Order("next_at").Limit(5).Find(&jobs).Error; e != nil {
			return e
		}
		for _, j := range jobs {
			if e := tx.Model(&database.OrderPushJob{}).Where("id=?", j.ID).Updates(map[string]any{"next_at": now.Add(2 * time.Minute), "attempts": gorm.Expr("attempts+1")}).Error; e != nil {
				return e
			}
		}
		return nil
	}); e != nil {
		return e
	}
	for _, j := range jobs {
		state, delay := u.deliver(ctx, j)
		updates := map[string]any{"state": state, "next_at": time.Now().Add(delay)}
		if e := u.db.WithContext(ctx).Model(&database.OrderPushJob{}).Where("id=?", j.ID).Updates(updates).Error; e != nil {
			return e
		}
	}
	// Prune only old terminal notification jobs, not commerce records.
	return u.db.WithContext(ctx).Where("state<>? AND created_at<?", "pending", now.Add(-7*24*time.Hour)).Delete(&database.OrderPushJob{}).Error
}
func (u *OrderPush) deliver(ctx context.Context, j database.OrderPushJob) (string, time.Duration) {
	retry := func() (string, time.Duration) {
		if j.Attempts >= 3 {
			return "failed", 0
		}
		return "pending", time.Duration(j.Attempts+1) * time.Minute
	}
	var s database.OrderPushSubscription
	e := u.db.WithContext(ctx).Where("id=? AND account_id=? AND user_id=? AND enabled=true", j.SubscriptionID, j.AccountID, j.UserID).Take(&s).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return "skipped", 0
	}
	if e != nil {
		return retry()
	}
	membership, e := u.auth.Membership(ctx, j.UserID, j.AccountID)
	if e != nil || membership == nil || membership.Account.Status == "suspended" || !membership.Can("orders:read") {
		return "skipped", 0
	}
	scope, scopeErr := ResolveWarehouseScope(ctx, u.db, j.AccountID, j.UserID)
	if errors.Is(scopeErr, ErrWarehouseScopeDenied) {
		return "skipped", 0
	}
	if scopeErr != nil {
		return retry()
	}
	if scope.Restricted {
		var order database.OrderModel
		err := u.db.WithContext(ctx).Select("id", "warehouse_id").Where("account_id=? AND id=?", j.AccountID, j.OrderID).Take(&order).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "skipped", 0
		}
		if err != nil {
			return retry()
		}
		if scope.Require(order.WarehouseID) != nil {
			return "skipped", 0
		}
	}
	var pref database.NotificationPreferenceModel
	e = u.db.WithContext(ctx).Where("account_id=? AND user_id=? AND type=?", j.AccountID, j.UserID, "order_updates").Take(&pref).Error
	if e == nil && (!pref.Enabled || pref.Frequency != "instant") {
		return "skipped", 0
	}
	if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
		return retry()
	}
	// Generic payload only: no customer phone/name, price, address, or workspace data.
	payload, _ := json.Marshal(map[string]string{"title": "Packdee · ອໍເດີໃໝ່", "body": "ມີ Order ໃໝ່ໃນລະບົບ", "tag": "order-" + j.OrderID, "url": "/orders"})
	status, e := u.send(ctx, s, payload, strings.ReplaceAll(j.OrderID, "-", ""))
	if status == 404 || status == 410 {
		_ = u.db.WithContext(ctx).Model(&database.OrderPushSubscription{}).Where("id=? AND account_id=? AND user_id=?", s.ID, s.AccountID, s.UserID).Update("enabled", false).Error
		return "expired", 0
	}
	if e != nil || status == 429 || status >= 500 {
		return retry()
	}
	if status >= 200 && status < 300 {
		return "delivered", 0
	}
	return "failed", 0
}
