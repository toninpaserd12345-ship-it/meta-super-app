package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

var ErrChatMediaInvalid = errors.New("invalid or unsupported chat media; maximum 25 MB")
var ErrChatMediaMissing = errors.New("media not found in this workspace")

const maxChatMediaBytes = 25 * 1024 * 1024

type ChatMedia struct {
	db      *gorm.DB
	storage *StorageUseCase
}

func NewChatMedia(g *gorm.DB, storage *StorageUseCase) *ChatMedia {
	return &ChatMedia{db: g, storage: storage}
}

type ChatMediaItem struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Kind       string     `json:"kind"`
	URL        string     `json:"url"`
	Size       int64      `json:"size"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

func (u *ChatMedia) item(s db.ChatMediaAsset) ChatMediaItem {
	return ChatMediaItem{ID: s.ID, Name: s.Name, Kind: s.Kind, URL: u.storage.GetPublicURL(s.ObjectKey), Size: s.Size, CreatedAt: s.CreatedAt, LastUsedAt: s.LastUsedAt}
}
func fingerprintMedia(file *multipart.FileHeader) (string, int64, error) {
	if file == nil || file.Size <= 0 || file.Size > maxChatMediaBytes {
		return "", 0, ErrChatMediaInvalid
	}
	reader, e := file.Open()
	if e != nil {
		return "", 0, e
	}
	defer reader.Close()
	header := make([]byte, 512)
	n, e := io.ReadFull(reader, header)
	if e != nil && e != io.EOF && e != io.ErrUnexpectedEOF {
		return "", 0, e
	}
	header = header[:n]
	if n == 0 {
		return "", 0, ErrChatMediaInvalid
	}
	detected := http.DetectContentType(header)
	if strings.HasPrefix(detected, "text/") || detected == "application/zip" || detected == "application/x-msdownload" || detected == "application/pdf" {
		return "", 0, ErrChatMediaInvalid
	}
	hash := sha256.New()
	hash.Write(header)
	rest, e := io.Copy(hash, io.LimitReader(reader, maxChatMediaBytes-int64(n)+1))
	if e != nil {
		return "", 0, e
	}
	total := int64(n) + rest
	if total > maxChatMediaBytes || total != file.Size {
		return "", 0, ErrChatMediaInvalid
	}
	return hex.EncodeToString(hash.Sum(nil)), total, nil
}
func (u *ChatMedia) Save(ctx context.Context, account, user string, file *multipart.FileHeader) (ChatMediaItem, bool, error) {
	if u == nil || u.storage == nil || u.storage.storage == nil {
		return ChatMediaItem{}, false, errors.New("chat media storage unavailable")
	}
	hash, size, e := fingerprintMedia(file)
	if e != nil {
		return ChatMediaItem{}, false, e
	}
	var asset db.ChatMediaAsset
	reused := false
	e = u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Same hash in the same shop only. Never deduplicate or disclose content across shops.
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "chat-media:"+account+":"+hash).Error; e != nil {
			return e
		}
		e := tx.Where("account_id=? AND sha256=?", account, hash).Take(&asset).Error
		if e == nil {
			reused = true
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		path, e := u.storage.UploadFile(ctx, file, "chat-library")
		if e != nil {
			return e
		}
		mime := file.Header.Get("Content-Type")
		kind := strings.SplitN(mime, "/", 2)[0]
		if kind != "image" && kind != "audio" && kind != "video" {
			return ErrChatMediaInvalid
		}
		name := strings.TrimSpace(filepath.Base(file.Filename))
		if name == "" || name == "." {
			name = "Media"
		}
		r := []rune(name)
		if len(r) > 180 {
			name = string(r[:180])
		}
		asset = db.ChatMediaAsset{ID: uuid.NewString(), AccountID: account, CreatedBy: user, Name: name, SHA256: hash, Kind: kind, ObjectKey: path, Size: size}
		if e := tx.Create(&asset).Error; e != nil {
			_ = u.storage.DeleteFile(context.Background(), path)
			return e
		}
		return nil
	})
	if e != nil {
		return ChatMediaItem{}, false, e
	}
	return u.item(asset), reused, nil
}
func (u *ChatMedia) List(ctx context.Context, account, search string, offset int) ([]ChatMediaItem, bool, error) {
	if u == nil || u.storage == nil {
		return nil, false, errors.New("chat media storage unavailable")
	}
	if offset < 0 || offset > 10000 {
		offset = 0
	}
	q := u.db.WithContext(ctx).Where("account_id=?", account)
	search = strings.TrimSpace(search)
	if len(search) > 120 {
		search = search[:120]
	}
	if search != "" {
		q = q.Where("name ILIKE ?", "%"+search+"%")
	}
	var rows []db.ChatMediaAsset
	if e := q.Order("COALESCE(last_used_at,created_at) DESC, id DESC").Offset(offset).Limit(51).Find(&rows).Error; e != nil {
		return nil, false, e
	}
	more := len(rows) > 50
	if more {
		rows = rows[:50]
	}
	items := make([]ChatMediaItem, 0, len(rows))
	for _, a := range rows {
		items = append(items, u.item(a))
	}
	return items, more, nil
}
func (u *ChatMedia) Get(ctx context.Context, account, id string) (ChatMediaItem, error) {
	if u == nil || u.storage == nil {
		return ChatMediaItem{}, ErrChatMediaMissing
	}
	if _, e := uuid.Parse(id); e != nil {
		return ChatMediaItem{}, ErrChatMediaMissing
	}
	var asset db.ChatMediaAsset
	e := u.db.WithContext(ctx).Where("account_id=? AND id=?", account, id).Take(&asset).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return ChatMediaItem{}, ErrChatMediaMissing
	}
	if e != nil {
		return ChatMediaItem{}, e
	}
	return u.item(asset), nil
}
func (u *ChatMedia) Touch(ctx context.Context, account, id string) {
	if u == nil {
		return
	}
	_ = u.db.WithContext(ctx).Model(&db.ChatMediaAsset{}).Where("account_id=? AND id=?", account, id).Update("last_used_at", time.Now()).Error
}
