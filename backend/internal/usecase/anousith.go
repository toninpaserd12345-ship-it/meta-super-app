package usecase

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"golang.org/x/sync/singleflight"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrShipmentConflict = errors.New("shipment conflict")

type Anousith struct {
	requests     singleflight.Group
	partialMu    sync.Mutex
	partialCache map[string]partialInboxResult
	db           *gorm.DB
	api          carrier.Client
	vault        cipher.AEAD
}

func NewAnousith(g *gorm.DB, secret string, api carrier.Client) *Anousith {
	if len(secret) < 32 {
		return nil
	}
	key := sha256.Sum256([]byte("packdee/anousith/v1\x00" + secret))
	block, e := aes.NewCipher(key[:])
	if e != nil {
		return nil
	}
	vault, e := cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		return nil
	}
	return &Anousith{db: g, api: api, vault: vault}
}

type ConnectionStatus struct {
	MaskedAccount string     `json:"maskedAccount,omitempty"`
	State         string     `json:"state"`
	Expires       *time.Time `json:"expires,omitempty"`
}

func identity(c db.AnousithConnection) []byte {
	return []byte(c.AccountID + ":" + c.Merchant + ":" + c.Revision)
}

// Only the provider token determines expiry. Previous versions persisted
// a synthetic 24-hour ExpiresAt, so recompute from the authenticated ciphertext.
func providerExpiry(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) == 3 {
		var claims struct {
			Exp *int64 `json:"exp"`
		}
		b, e := base64.RawURLEncoding.DecodeString(parts[1])
		if e == nil && json.Unmarshal(b, &claims) == nil && claims.Exp != nil {
			return time.Unix(*claims.Exp, 0).UTC()
		}
	}
	return time.Time{}
}
func (u *Anousith) session(g *gorm.DB, a string) (db.AnousithConnection, string, error) {
	var c db.AnousithConnection
	if e := g.Where("account_id=?", a).Take(&c).Error; e != nil {
		return c, "", e
	}
	if len(c.Ciphertext) == 0 {
		return c, "", carrier.Unauthorized
	}
	plain, e := u.vault.Open(nil, nil, c.Ciphertext, identity(c))
	if e != nil {
		return c, "", carrier.Unavailable
	}
	token := string(plain)
	c.ExpiresAt = providerExpiry(token)
	if !c.ExpiresAt.IsZero() && !c.ExpiresAt.After(time.Now()) {
		return c, "", carrier.Unauthorized
	}
	return c, token, nil
}
func connected(c db.AnousithConnection) ConnectionStatus {
	state := ConnectionStatus{State: "connected", MaskedAccount: "••••"}
	if len(c.Merchant) > 2 {
		state.MaskedAccount += c.Merchant[len(c.Merchant)-2:]
	}
	if !c.ExpiresAt.IsZero() {
		state.Expires = &c.ExpiresAt
	}
	return state
}

// The encrypted workspace row is the shared session cache. Reads never call
// the carrier, and a disconnect on another process takes effect immediately.
func (u *Anousith) Status(ctx context.Context, a string) (ConnectionStatus, error) {
	c, _, e := u.session(u.db.WithContext(ctx), a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return ConnectionStatus{State: "disconnected"}, nil
	}
	if errors.Is(e, carrier.Unauthorized) {
		return ConnectionStatus{State: "reconnect"}, nil
	}
	if e != nil {
		return ConnectionStatus{}, e
	}
	return connected(c), nil
}
func checkCooldown(g *gorm.DB, a string, manualLogin ...bool) error {
	var limit db.AnousithCooldown
	query := g.Where("account_id=? AND retry_at>?", a, time.Now())
	// Explicit user login must not be blocked by a fabricated one-hour window.
	// Background operations still respect local backoff; provider Retry-After always applies.
	if len(manualLogin) > 0 && manualLogin[0] {
		query = query.Where("local_backoff = false")
	}
	if e := query.Limit(1).Find(&limit).Error; e != nil {
		return e
	}
	if limit.AccountID != "" {
		if limit.LocalBackoff {
			// Legacy local-only windows last one hour. A successful, newer
			// provider login must not leave its newly authenticated queries blocked
			// by a prior session's invented backoff. A newer error still applies.
			var session db.AnousithConnection
			if e := g.Where("account_id=? AND updated_at>? AND ciphertext IS NOT NULL", a, limit.RetryAt.Add(-time.Hour)).Limit(1).Find(&session).Error; e != nil {
				return e
			}
			if session.AccountID != "" && len(session.Ciphertext) > 0 {
				return nil
			}
			return &carrier.RateLimit{}
		}
		return &carrier.RateLimit{Until: limit.RetryAt}
	}
	return nil
}
func saveCooldown(g *gorm.DB, a string, err error) error {
	var limit *carrier.RateLimit
	if !errors.As(err, &limit) {
		return nil
	}
	row := db.AnousithCooldown{AccountID: a, RetryAt: limit.Until, LocalBackoff: limit.Until.IsZero()}
	// Suppress requests locally. Do not schedule a retry or promise a reset.
	if row.LocalBackoff {
		row.RetryAt = time.Now().Add(time.Hour)
	}
	return g.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "account_id"}}, DoUpdates: clause.AssignmentColumns([]string{"retry_at", "local_backoff"}), Where: clause.Where{Exprs: []clause.Expression{gorm.Expr("(anousith_cooldowns.local_backoff AND NOT excluded.local_backoff) OR anousith_cooldowns.retry_at <= ? OR (anousith_cooldowns.local_backoff = excluded.local_backoff AND excluded.retry_at > anousith_cooldowns.retry_at)", time.Now())}}}).Create(&row).Error
}
func (u *Anousith) changeSession(ctx context.Context, a string, fn func(*gorm.DB) error) error {
	return u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "anousith:"+a).Error; e != nil {
			return e
		}
		return fn(tx)
	})
}

var ErrAnousithSession = errors.New("merchant session unavailable")

func (u *Anousith) Connect(ctx context.Context, a, user, password string) (ConnectionStatus, error) {
	user = strings.TrimSpace(user)
	if user == "" || strings.TrimSpace(password) == "" || len(user) > 160 || len(password) > 512 {
		return ConnectionStatus{}, carrier.Unauthorized
	}
	value, e, _ := u.requests.Do("login:"+a, func() (any, error) {
		var status ConnectionStatus
		var failure error
		err := u.changeSession(ctx, a, func(tx *gorm.DB) error {
			old, _, e := u.session(tx, a)
			if e == nil {
				status = connected(old)
				return nil
			}
			if !errors.Is(e, carrier.Unauthorized) && !errors.Is(e, gorm.ErrRecordNotFound) {
				return e
			}
			if e = checkCooldown(tx, a, true); e != nil {
				return e
			}
			merchant, token, e := u.api.Login(ctx, user, password)
			if e != nil {
				failure = e
				return saveCooldown(tx, a, e)
			}
			if old.Merchant != "" && old.Merchant != merchant {
				return ErrShipmentConflict
			}
			c := db.AnousithConnection{AccountID: a, Merchant: merchant, Revision: uuid.NewString(), ExpiresAt: providerExpiry(token)}
			if !c.ExpiresAt.IsZero() && !c.ExpiresAt.After(time.Now()) {
				return carrier.Unauthorized
			}
			c.Ciphertext = u.vault.Seal(nil, nil, []byte(token), identity(c))
			status = connected(c)
			if e := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&c).Error; e != nil {
				return e
			}
			// A confirmed new provider session invalidates a prior local-only backoff.
			// Never delete a real provider Retry-After or another workspace's row.
			return tx.Where("account_id=? AND local_backoff = true", a).Delete(&db.AnousithCooldown{}).Error
		})
		if err != nil {
			var limit *carrier.RateLimit
			if errors.As(err, &limit) || errors.Is(err, ErrShipmentConflict) || errors.Is(err, carrier.Unauthorized) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			return nil, ErrAnousithSession
		}
		return status, failure
	})
	if e != nil {
		return ConnectionStatus{}, e
	}
	return value.(ConnectionStatus), nil
}
func (u *Anousith) Disconnect(ctx context.Context, a string) error {
	return u.changeSession(ctx, a, func(tx *gorm.DB) error {
		// Remove local merchant data only. Preserve shipment evidence and carrier cooldowns.
		if err := tx.Where("account_id=?", a).Delete(&db.AnousithDirectory{}).Error; err != nil {
			return err
		}
		return tx.Where("account_id=?", a).Delete(&db.AnousithConnection{}).Error
	})
}

type TrackingResult struct {
	Status      string `json:"status"`
	Fulfillment string `json:"fulfillment"`
}

func (u *Anousith) Sync(ctx context.Context, a, id, tracking string) (TrackingResult, error) {
	return u.SyncSelection(ctx, a, id, tracking, nil, nil)
}
func (u *Anousith) SyncSelection(ctx context.Context, a, id, tracking string, branch, category *string) (TrackingResult, error) {
	var out TrackingResult
	tracking = strings.TrimSpace(tracking)
	if tracking == "" || len(tracking) > 100 || strings.ContainsAny(tracking, "\r\n") {
		return out, carrier.Missing
	}
	g := u.db.WithContext(ctx)
	var original db.OrderModel
	if e := g.Where("account_id=? AND id=?", a, id).First(&original).Error; e != nil {
		return out, e
	}
	if original.CarrierSyncState != "" && original.CarrierSyncState != "synced" {
		return out, ErrShipmentConflict
	}
	if original.FulfillmentStatus == "cancelled" || original.DeliveryTracking != "" && original.DeliveryTracking != tracking {
		return out, ErrShipmentConflict
	}
	c, token, e := u.session(g, a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return out, carrier.Unauthorized
	}
	if e != nil {
		return out, e
	}
	result, e, _ := u.requests.Do("track:"+a+":"+c.Revision+":"+tracking, func() (any, error) {
		if err := checkCooldown(g, a); err != nil {
			return nil, err
		}
		status, err := u.api.Track(ctx, c.Merchant, token, tracking)
		if persist := saveCooldown(g, a, err); persist != nil {
			return nil, persist
		}
		return status, err
	})
	evidence, _ := result.(carrier.TrackingEvidence)
	status := evidence.Status
	if errors.Is(e, carrier.Unauthorized) {
		g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, c.Revision).Updates(map[string]any{"expires_at": time.Now(), "ciphertext": nil})
	}
	if e != nil {
		return out, e
	}
	next := carrierFulfillmentEvidence(status, evidence.Backward, evidence.BackwardKnown, original.CarrierTrackingStatus)
	if next == "" {
		if status == "COMPLETED" {
			return out, carrier.DirectionUnverified
		}
		return out, carrier.Missing
	}

	e = g.Transaction(func(tx *gorm.DB) error {
		var current db.AnousithConnection
		if tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND revision=? AND ciphertext IS NOT NULL", a, c.Revision).First(&current).Error != nil {
			return carrier.Unauthorized
		}
		var o db.OrderModel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, id).First(&o).Error; err != nil {
			return err
		}
		if !original.UpdatedAt.Equal(o.UpdatedAt) || o.FulfillmentStatus == "cancelled" || o.FulfillmentStatus == "returned" && next != "returned" || o.FulfillmentStatus == "delivered" && next != "delivered" && next != "returned" {
			return ErrShipmentConflict
		}
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "carrier-child:"+a+":"+tracking).Error; e != nil {
			return e
		}
		var replacementCount int64
		if e := tx.Model(&db.CarrierRedispatch{}).Where("account_id=? AND tracking=?", a, tracking).Count(&replacementCount).Error; e != nil {
			return e
		}
		if replacementCount > 0 {
			return ErrShipmentConflict
		}
		var link db.AnousithShipment
		err := tx.Where("account_id=? AND order_id=?", a, id).Take(&link).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			link = db.AnousithShipment{AccountID: a, OrderID: id, Merchant: c.Merchant, Tracking: tracking, CarrierStatus: status, CompletionDirection: completionDirection(status, next)}
			if tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&link).RowsAffected != 1 {
				return ErrShipmentConflict
			}
		} else if err != nil {
			return err
		} else if link.Tracking != tracking || link.Merchant != c.Merchant {
			return ErrShipmentConflict
		} else {
			if link.CarrierStatus == "COMPLETED" && link.CompletionDirection != nil && status == "COMPLETED" && (*link.CompletionDirection == 1 && next != "returned") {
				return ErrShipmentConflict
			}
			if err := tx.Model(&link).Updates(map[string]any{"carrier_status": status, "completion_direction": completionDirection(status, next)}).Error; err != nil {
				return err
			}
		}
		out = TrackingResult{status, next}
		bid, cid := o.BranchID, o.CarrierCategoryID
		if branch != nil {
			bid = *branch
		}
		if category != nil {
			cid = *category
		}
		patch := map[string]any{}
		if bid != o.BranchID || cid != o.CarrierCategoryID {
			fields, e := branchFields(tx, a, "Anousith Express", bid, cid)
			if e != nil {
				return e
			}
			patch = fields
		}
		for k, v := range billPatch(o, tracking, status) {
			patch[k] = v
		}
		now := time.Now()
		patch["carrier_tracking_checked_at"] = now
		setCarrierReceiptDate(patch, o, evidence.OriginReceived, now)
		setCarrierDestinationReceiptDate(patch, o, evidence.DestinationReceived, evidence.DestinationBranch, status, now)
		patch["carrier_sync_state"] = "synced"
		patch["delivery_tracking"] = tracking
		patch["delivery_courier"] = "Anousith Express"
		patch["fulfillment_status"] = next
		return tx.Model(&o).Updates(patch).Error
	})
	return out, e
}
