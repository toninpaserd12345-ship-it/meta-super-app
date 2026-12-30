package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type GormChat struct {
	db *gorm.DB
}

func NewGormChat(db *gorm.DB) *GormChat {
	return &GormChat{db: db}
}

func (r *GormChat) SaveMessage(ctx context.Context, msg usecase.ChatEvent) error {
	id := uuid.NewString()
	model := database.ChatMessageModel{
		ID:      id,
		Inbound: msg.Inbound, MID: msg.MID,
		AccountID:  msg.AccountID,
		PageID:     msg.PageID,
		SenderID:   msg.SenderID,
		SenderName: msg.SenderName,
		SenderPic:  msg.SenderPic,
		Message:    msg.Message,
		Type:       msg.Type,
		Platform:   msg.Platform,
		Timestamp:  msg.Timestamp,
	}
	return r.db.WithContext(ctx).Create(&model).Error
}

func (r *GormChat) GetRecentMessages(ctx context.Context, accountID string, limit int) ([]usecase.ChatEvent, error) {
	var models []database.ChatMessageModel
	err := r.db.WithContext(ctx).
		Where("account_id = ?", accountID).
		Order("created_at DESC").
		Limit(limit).
		Find(&models).Error
	if err != nil {
		return nil, err
	}

	// Reverse them so oldest comes first
	events := make([]usecase.ChatEvent, len(models))
	for i, m := range models {
		events[len(models)-1-i] = usecase.ChatEvent{
			SeqID:   m.SeqID,
			Inbound: m.Inbound, MID: m.MID,
			AccountID:  m.AccountID,
			PageID:     m.PageID,
			SenderID:   m.SenderID,
			SenderName: m.SenderName,
			SenderPic:  m.SenderPic,
			Message:    m.Message,
			Type:       m.Type,
			Platform:   m.Platform,
			Timestamp:  m.Timestamp,
		}
	}
	return events, nil
}

func (r *GormChat) CustomerPlatform(ctx context.Context, workspace, page, sender string) string {
	var platforms []string
	err := r.db.WithContext(ctx).Model(&database.ChatMessageModel{}).
		Where("account_id=? AND page_id=? AND sender_id=? AND platform IN ?", workspace, page, sender, []string{"facebook", "instagram", "whatsapp"}).
		Distinct("platform").Limit(2).Pluck("platform", &platforms).Error
	if err != nil || len(platforms) == 0 {
		return ""
	}
	if len(platforms) > 1 {
		return "ambiguous"
	}
	return platforms[0]
}

func (r *GormChat) LatestInboundText(ctx context.Context, a, page, sender, platform string) (usecase.ChatEvent, error) {
	var m database.ChatMessageModel
	e := r.db.WithContext(ctx).Where("account_id=? AND page_id=? AND sender_id=? AND platform=? AND inbound=true AND type=?", a, page, sender, platform, "text").Where(clause.Neq{Column: clause.Column{Name: r.db.NamingStrategy.ColumnName("chat_message_models", "MID")}, Value: ""}).Order("created_at DESC").Limit(1).Find(&m).Error
	return usecase.ChatEvent{AccountID: m.AccountID, PageID: m.PageID, SenderID: m.SenderID, Platform: m.Platform, Inbound: m.Inbound, MID: m.MID, Timestamp: m.Timestamp, Type: m.Type, Message: m.Message}, e
}

func (r *GormChat) InboundContacts(ctx context.Context, a string, start, end time.Time) ([]usecase.FunnelContact, error) {
	var rows []usecase.FunnelContact
	e := r.db.WithContext(ctx).Model(&database.ChatMessageModel{}).Where("account_id=? AND created_at>=? AND created_at<? AND inbound=true AND page_id<>'' AND sender_id<>'' AND platform IN ?", a, start, end, []string{"facebook", "instagram", "whatsapp"}).Select("DISTINCT page_id,sender_id,platform").Limit(10001).Scan(&rows).Error
	return rows, e
}
func (r *GormChat) UnansweredCount(ctx context.Context, a string, start time.Time) (int64, error) {
	var n int64
	e := r.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM (
 SELECT DISTINCT ON(page_id,sender_id) inbound FROM chat_message_models
 WHERE account_id=? AND created_at>=? AND page_id<>'' AND sender_id<>'' AND type IN ('text','image','video','audio','file') AND platform IN ('facebook','instagram','whatsapp','system')
 ORDER BY page_id,sender_id,created_at DESC,seq_id DESC
 ) recent WHERE inbound=true`, a, start).Scan(&n).Error
	return n, e
}
