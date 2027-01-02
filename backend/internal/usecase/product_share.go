package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

var (
	ErrShareUnavailable = errors.New("product share unavailable")
	ErrShareInvalid     = errors.New("invalid public product details")
	ErrShareConflict    = errors.New("product sharing changed; reload")
	shareImageKey       = regexp.MustCompile(`^[a-f0-9-]{36}\.(jpg|jpeg|png|webp|gif)$`)
)

type ProductShares struct {
	db        *gorm.DB
	publicURL string
}

func NewProductShares(g *gorm.DB, publicURL string) *ProductShares {
	if g != nil {
		g = g.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)})
	}
	return &ProductShares{g, strings.TrimRight(publicURL, "/")}
}

type PublicProduct struct {
	Title       string    `json:"title"`
	PriceText   string    `json:"priceText"`
	Description string    `json:"description"`
	ImageURL    string    `json:"imageUrl,omitempty"`
	ExpiresAt   time.Time `json:"expiresAt"`
}
type ProductShareState struct {
	Active         bool           `json:"active"`
	CanPublish     bool           `json:"canPublish"`
	CandidateImage string         `json:"candidateImage,omitempty"`
	Token          string         `json:"token,omitempty"`
	Details        *PublicProduct `json:"details,omitempty"`
}
type ProductShareInput struct {
	Title       string `json:"title"`
	PriceText   string `json:"priceText"`
	Description string `json:"description"`
	ImageURL    string `json:"imageUrl"`
}

func (s *ProductShares) image(raw string) string {
	base, e := url.Parse(s.publicURL)
	if e != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return ""
	}
	key := strings.TrimPrefix(raw, s.publicURL+"/")
	if !shareImageKey.MatchString(key) {
		return ""
	}
	return s.publicURL + "/" + key
}
func shareHash(token string) string {
	d := sha256.Sum256([]byte(token))
	return hex.EncodeToString(d[:])
}
func sharePublic(r db.ProductShare) PublicProduct {
	return PublicProduct{r.Title, r.PriceText, r.Description, r.ImageURL, r.ExpiresAt}
}
func (s *ProductShares) product(tx *gorm.DB, a, p string, lock bool) (db.ProductModel, error) {
	var row db.ProductModel
	if _, e := uuid.Parse(p); e != nil {
		return row, ErrShareUnavailable
	}
	q := tx.Select("id", "account_id", "status", "image_url").Where("id=? AND account_id=?", p, a)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	res := q.Find(&row)
	if res.Error != nil {
		return row, res.Error
	}
	if res.RowsAffected != 1 {
		return row, ErrShareUnavailable
	}
	return row, nil
}
func (s *ProductShares) State(ctx context.Context, a, p string) (ProductShareState, error) {
	var state ProductShareState
	tx := s.db.WithContext(ctx)
	row, e := s.product(tx, a, p, false)
	if e != nil {
		return state, e
	}
	state.CanPublish = row.Status == "active"
	state.CandidateImage = s.image(row.ImageUrl)
	var r db.ProductShare
	res := tx.Where("product_id=? AND account_id=?", p, a).Find(&r)
	if res.Error != nil {
		return state, res.Error
	}
	if res.RowsAffected == 1 && r.RevokedAt == nil && r.ExpiresAt.After(time.Now()) {
		d := sharePublic(r)
		state.Details = &d
		state.Token = r.Token
		state.Active = state.CanPublish
	}
	return state, nil
}
func (s *ProductShares) Publish(ctx context.Context, a, p string, in ProductShareInput) (ProductShareState, error) {
	var state ProductShareState
	in.Title = strings.TrimSpace(in.Title)
	in.PriceText = strings.TrimSpace(in.PriceText)
	in.Description = strings.TrimSpace(in.Description)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 120 || utf8.RuneCountInString(in.PriceText) > 80 || utf8.RuneCountInString(in.Description) > 1000 || !utf8.ValidString(in.Title+in.PriceText+in.Description) {
		return state, ErrShareInvalid
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row, e := s.product(tx, a, p, true)
		if e != nil {
			return e
		}
		if row.Status != "active" {
			return ErrShareUnavailable
		}
		image := s.image(row.ImageUrl)
		if in.ImageURL != "" && (image == "" || in.ImageURL != image) {
			return ErrShareInvalid
		}
		var old db.ProductShare
		result := tx.Where("product_id=? AND account_id=?", p, a).Find(&old)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 && old.RevokedAt == nil && old.ExpiresAt.After(time.Now()) {
			return ErrShareConflict
		}
		b := make([]byte, 32)
		if _, e = rand.Read(b); e != nil {
			return e
		}
		token := hex.EncodeToString(b)
		r := db.ProductShare{ProductID: p, AccountID: a, Token: token, TokenHash: shareHash(token), Title: in.Title, PriceText: in.PriceText, Description: in.Description, ImageURL: in.ImageURL, ExpiresAt: time.Now().UTC().Add(7 * 24 * time.Hour)}
		if e = tx.Save(&r).Error; e != nil {
			return e
		}
		d := sharePublic(r)
		state = ProductShareState{Active: true, CanPublish: true, CandidateImage: image, Token: token, Details: &d}
		return nil
	})
	return state, err
}
func (s *ProductShares) Revoke(ctx context.Context, a, p, token string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, e := s.product(tx, a, p, true); e != nil {
			return e
		}
		now := time.Now().UTC()
		res := tx.Model(&db.ProductShare{}).Where("account_id=? AND product_id=? AND token_hash=? AND revoked_at IS NULL", a, p, shareHash(token)).Update("revoked_at", now)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrShareConflict
		}
		return nil
	})
}
func (s *ProductShares) View(ctx context.Context, token string) (PublicProduct, error) {
	var out PublicProduct
	if len(token) != 64 {
		return out, ErrShareUnavailable
	}
	if _, e := hex.DecodeString(token); e != nil {
		return out, ErrShareUnavailable
	}
	var r db.ProductShare
	res := s.db.WithContext(ctx).Table("product_shares").Select("product_shares.title,product_shares.price_text,product_shares.description,product_shares.image_url,product_shares.expires_at").Joins("JOIN product_models ON product_models.id=product_shares.product_id AND product_models.account_id=product_shares.account_id").Where("token_hash=? AND revoked_at IS NULL AND expires_at>? AND product_models.status=?", shareHash(token), time.Now(), "active").Find(&r)
	if res.Error != nil {
		return out, res.Error
	}
	if res.RowsAffected != 1 {
		return out, ErrShareUnavailable
	}
	return sharePublic(r), nil
}
