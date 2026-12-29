package usecase

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrShipmentConflict = errors.New("shipment conflict")

type Anousith struct {
	db    *gorm.DB
	api   carrier.Client
	vault cipher.AEAD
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
	return &Anousith{g, api, vault}
}

type ConnectionStatus struct {
	State   string     `json:"state"`
	Expires *time.Time `json:"expires,omitempty"`
}

func identity(c db.AnousithConnection) []byte {
	return []byte(c.AccountID + ":" + c.Merchant + ":" + c.Revision)
}
func (u *Anousith) session(ctx context.Context, a string) (db.AnousithConnection, string, error) {
	var c db.AnousithConnection
	if e := u.db.WithContext(ctx).Where("account_id=?", a).Take(&c).Error; e != nil {
		return c, "", e
	}
	if !c.ExpiresAt.After(time.Now()) {
		return c, "", carrier.Unauthorized
	}
	value, e := u.vault.Open(nil, nil, c.Ciphertext, identity(c))
	if e != nil {
		return c, "", carrier.Unauthorized
	}
	return c, string(value), nil
}
func (u *Anousith) Status(ctx context.Context, a string) (ConnectionStatus, error) {
	c, _, e := u.session(ctx, a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return ConnectionStatus{State: "disconnected"}, nil
	}
	if errors.Is(e, carrier.Unauthorized) {
		return ConnectionStatus{State: "reconnect"}, nil
	}
	if e != nil {
		return ConnectionStatus{}, e
	}
	return ConnectionStatus{State: "connected", Expires: &c.ExpiresAt}, nil
}

// An opaque token has no documented TTL. Cap local use at one day. A JWT
// expiry may shorten this limit, but never serves as proof of identity.
func localDeadline(token string) time.Time {
	end := time.Now().Add(24 * time.Hour)
	if parts := strings.Split(token, "."); len(parts) == 3 {
		var payload struct {
			Exp *int64 `json:"exp"`
		}
		b, e := base64.RawURLEncoding.DecodeString(parts[1])
		if e == nil && json.Unmarshal(b, &payload) == nil && payload.Exp != nil {
			exp := time.Unix(*payload.Exp, 0).Add(-time.Minute)
			if exp.Before(end) {
				return exp
			}
		}
	}
	return end
}
func (u *Anousith) Connect(ctx context.Context, a, user, password string) (ConnectionStatus, error) {
	user = strings.TrimSpace(user)
	password = strings.TrimSpace(password)
	if user == "" || password == "" || len(user) > 160 || len(password) > 512 {
		return ConnectionStatus{}, carrier.Unauthorized
	}
	merchant, token, e := u.api.Login(ctx, user, password)
	if e != nil {
		return ConnectionStatus{}, e
	}
	c := db.AnousithConnection{AccountID: a, Merchant: merchant, Revision: uuid.NewString(), ExpiresAt: localDeadline(token)}
	if !c.ExpiresAt.After(time.Now()) {
		return ConnectionStatus{}, carrier.Unauthorized
	}
	c.Ciphertext = u.vault.Seal(nil, nil, []byte(token), identity(c))
	// Re-authentication must not silently change merchant identity.
	result := u.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "account_id"}}, DoUpdates: clause.AssignmentColumns([]string{"ciphertext", "expires_at", "revision", "updated_at"}), Where: clause.Where{Exprs: []clause.Expression{gorm.Expr("anousith_connections.merchant = excluded.merchant")}}}).Create(&c)
	if result.Error != nil {
		return ConnectionStatus{}, result.Error
	}
	if result.RowsAffected != 1 {
		return ConnectionStatus{}, ErrShipmentConflict
	}
	return ConnectionStatus{State: "connected", Expires: &c.ExpiresAt}, nil
}
func (u *Anousith) Disconnect(ctx context.Context, a string) error {
	return u.db.WithContext(ctx).Where("account_id=?", a).Delete(&db.AnousithConnection{}).Error
}

type TrackingResult struct {
	Status      string `json:"status"`
	Fulfillment string `json:"fulfillment"`
}

func (u *Anousith) Sync(ctx context.Context, a, id, tracking string) (TrackingResult, error) {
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
	if original.FulfillmentStatus == "cancelled" || original.DeliveryTracking != "" && original.DeliveryTracking != tracking {
		return out, ErrShipmentConflict
	}
	c, token, e := u.session(ctx, a)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return out, carrier.Unauthorized
	}
	if e != nil {
		return out, e
	}
	status, e := u.api.Track(ctx, c.Merchant, token, tracking)
	if errors.Is(e, carrier.Unauthorized) {
		g.Model(&db.AnousithConnection{}).Where("account_id=? AND revision=?", a, c.Revision).Updates(map[string]any{"expires_at": time.Now(), "ciphertext": nil})
	}
	if e != nil {
		return out, e
	}
	var next string
	switch status {
	case "ORIGIN_BRANCH_RECEIVED_FORWARD", "TRANSIT_TO_DEST_BRANCH", "DEST_BRANCH_RECEIVED_FORWARD", "TRANSIT_TO_ORIGIN_BRANCH", "DEST_BRANCH_RECEIVED_BACKWARD":
		next = "shipping"
	case "COMPLETED":
		next = "delivered"
	case "ORIGIN_BRANCH_RECEIVED_BACKWARD":
		next = "returned"
	default:
		return out, carrier.Missing
	}
	e = g.Transaction(func(tx *gorm.DB) error {
		var current db.AnousithConnection
		if tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("account_id=? AND revision=? AND expires_at>?", a, c.Revision, time.Now()).First(&current).Error != nil {
			return carrier.Unauthorized
		}
		var o db.OrderModel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND id=?", a, id).First(&o).Error; err != nil {
			return err
		}
		if !original.UpdatedAt.Equal(o.UpdatedAt) || o.FulfillmentStatus == "cancelled" || o.FulfillmentStatus == "returned" && next != "returned" || o.FulfillmentStatus == "delivered" && next == "shipping" {
			return ErrShipmentConflict
		}
		var link db.AnousithShipment
		err := tx.Where("account_id=? AND order_id=?", a, id).Take(&link).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			link = db.AnousithShipment{AccountID: a, OrderID: id, Merchant: c.Merchant, Tracking: tracking, CarrierStatus: status}
			if tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&link).RowsAffected != 1 {
				return ErrShipmentConflict
			}
		} else if err != nil {
			return err
		} else if link.Tracking != tracking || link.Merchant != c.Merchant {
			return ErrShipmentConflict
		} else if link.CarrierStatus != status {
			if err := tx.Model(&link).Update("carrier_status", status).Error; err != nil {
				return err
			}
		}
		out = TrackingResult{status, next}
		if o.DeliveryTracking == tracking && o.FulfillmentStatus == next && o.DeliveryCourier == "Anousith Express" {
			return nil
		}
		return tx.Model(&o).Updates(map[string]any{"delivery_tracking": tracking, "delivery_courier": "Anousith Express", "fulfillment_status": next}).Error
	})
	return out, e
}
