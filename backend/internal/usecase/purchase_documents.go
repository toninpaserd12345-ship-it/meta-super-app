package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"
)

const maxPurchaseDocumentBytes = 2 * 1024 * 1024
const maxWorkspacePurchaseDocuments = 20 * 1024 * 1024

type PurchaseDocumentInput struct {
	Filename      string `json:"filename"`
	ContentBase64 string `json:"contentBase64"`
}
type PurchaseDocumentDownload struct {
	Filename      string `json:"filename"`
	ContentType   string `json:"contentType"`
	ContentBase64 string `json:"contentBase64"`
}

var ErrPurchaseDocument = errors.New("invalid document or private attachment limit")

func (u *Inventory) purchaseDocumentAccess(ctx context.Context, tx *gorm.DB, a, id string, write bool) error {
	scope, e := requestWarehouseScope(ctx, tx, a, write)
	if e != nil {
		return e
	}
	var p db.Purchase
	if e = tx.WithContext(ctx).Select("id", "warehouse_id").Where("account_id=? AND id=?", a, id).Take(&p).Error; e != nil {
		return e
	}
	return scope.Require(p.WarehouseID)
}
func (u *Inventory) ListPurchaseDocuments(ctx context.Context, a, p string) ([]db.PurchaseDocument, error) {
	rows := []db.PurchaseDocument{}
	if e := u.purchaseDocumentAccess(ctx, u.db, a, p, false); e != nil {
		return rows, e
	}
	e := u.db.WithContext(ctx).Where("account_id=? AND purchase_id=?", a, p).Order("created_at DESC").Limit(100).Find(&rows).Error
	return rows, e
}
func (u *Inventory) SavePurchaseDocument(ctx context.Context, a, p, actor string, in PurchaseDocumentInput) (db.PurchaseDocument, error) {
	out := db.PurchaseDocument{}
	name := strings.TrimSpace(filepath.Base(strings.ReplaceAll(in.Filename, "\\", "/")))
	if name == "" || name == "." || len(name) > 150 || strings.ContainsFunc(name, unicode.IsControl) || len(in.ContentBase64) > base64.StdEncoding.EncodedLen(maxPurchaseDocumentBytes) {
		return out, ErrPurchaseDocument
	}
	raw, e := base64.StdEncoding.DecodeString(in.ContentBase64)
	if e != nil || len(raw) == 0 || len(raw) > maxPurchaseDocumentBytes {
		return out, ErrPurchaseDocument
	}
	ct, _, _ := mime.ParseMediaType(http.DetectContentType(raw))
	if ct != "application/pdf" && ct != "image/png" && ct != "image/jpeg" {
		return out, ErrPurchaseDocument
	}
	sum := sha256.Sum256(raw)
	key := hex.EncodeToString(sum[:])
	e = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := u.purchaseDocumentAccess(ctx, tx, a, p, true); e != nil {
			return e
		}
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "purchase-documents:"+a).Error; e != nil {
			return e
		}
		e := tx.Where("account_id=? AND purchase_id=? AND sha256=?", a, p, key).Take(&out).Error
		if e == nil {
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		var docCount int64
		if e = tx.Model(&db.PurchaseDocument{}).Where("account_id=? AND purchase_id=?", a, p).Count(&docCount).Error; e != nil {
			return e
		}
		if docCount >= 100 {
			return ErrPurchaseDocument
		}
		var exists int64
		if e = tx.Model(&db.PurchaseDocumentBlob{}).Where("account_id=? AND sha256=?", a, key).Count(&exists).Error; e != nil {
			return e
		}
		if exists == 0 {
			var used int64
			if e = tx.Model(&db.PurchaseDocumentBlob{}).Where("account_id=?", a).Select("COALESCE(SUM(size),0)").Scan(&used).Error; e != nil {
				return e
			}
			if used+int64(len(raw)) > maxWorkspacePurchaseDocuments {
				return ErrPurchaseDocument
			}
			if e = tx.Create(&db.PurchaseDocumentBlob{AccountID: a, SHA256: key, ContentType: ct, Size: int64(len(raw)), Data: raw}).Error; e != nil {
				return e
			}
		}
		out = db.PurchaseDocument{ID: uuid.NewString(), AccountID: a, PurchaseID: p, SHA256: key, Filename: name, ContentType: ct, Size: int64(len(raw)), ActorID: actor}
		if e = tx.Create(&out).Error; e != nil {
			return e
		}
		return tx.Create(&db.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: a, ActorID: actor, Action: "purchase_document_attached", TargetID: p, Detail: out.ID}).Error
	})
	return out, e
}
func (u *Inventory) GetPurchaseDocument(ctx context.Context, a, p, id string) (PurchaseDocumentDownload, error) {
	out := PurchaseDocumentDownload{}
	if e := u.purchaseDocumentAccess(ctx, u.db, a, p, false); e != nil {
		return out, e
	}
	var row db.PurchaseDocument
	if e := u.db.WithContext(ctx).Where("account_id=? AND purchase_id=? AND id=?", a, p, id).Take(&row).Error; e != nil {
		return out, e
	}
	var data db.PurchaseDocumentBlob
	if e := u.db.WithContext(ctx).Where("account_id=? AND sha256=?", a, row.SHA256).Take(&data).Error; e != nil {
		return out, e
	}
	out = PurchaseDocumentDownload{Filename: row.Filename, ContentType: row.ContentType, ContentBase64: base64.StdEncoding.EncodeToString(data.Data)}
	return out, nil
}
