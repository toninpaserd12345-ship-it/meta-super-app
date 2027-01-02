package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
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

// Stable primary key makes provider retries atomic in the chat DB. Check
// existing legacy rows first so migrating does not duplicate old messages.
func (r *GormChat) SaveInboundOnce(ctx context.Context, msg usecase.ChatEvent) (usecase.ChatEvent, bool, error) {
	if !msg.Inbound || (msg.Platform != "whatsapp" && msg.Platform != "facebook" && msg.Platform != "instagram") || msg.AccountID == "" || msg.PageID == "" || msg.SenderID == "" || msg.MID == "" {
		return msg, false, errors.New("invalid inbound provider scope")
	}
	g := r.db.WithContext(ctx)
	var n int64
	if e := g.Model(&database.ChatMessageModel{}).Where("account_id=? AND page_id=? AND platform=? AND inbound=true", msg.AccountID, msg.PageID, msg.Platform).Where(clause.Eq{Column: clause.Column{Name: g.NamingStrategy.ColumnName("chat_message_models", "MID")}, Value: msg.MID}).Count(&n).Error; e != nil {
		return msg, false, e
	}
	if n > 0 {
		return msg, false, nil
	}
	key := strings.Join([]string{"packdee-provider-inbound-v1", msg.AccountID, msg.PageID, msg.Platform, msg.MID}, "\x00")
	model := database.ChatMessageModel{
		ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte(key)).String(), MID: msg.MID, Inbound: true,
		AccountID: msg.AccountID, PageID: msg.PageID, SenderID: msg.SenderID, SenderName: msg.SenderName, SenderPic: msg.SenderPic,
		Message: msg.Message, Type: msg.Type, Platform: msg.Platform, Timestamp: msg.Timestamp,
	}
	result := g.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).Create(&model)
	if result.Error != nil || result.RowsAffected != 1 {
		return msg, false, result.Error
	}
	msg.SeqID = model.SeqID
	return msg, true, nil
}

func (r *GormChat) SaveWhatsAppOutboundOnce(ctx context.Context, msg usecase.ChatEvent) (usecase.ChatEvent, bool, error) {
	if msg.Inbound || msg.Platform != "whatsapp" || msg.AccountID == "" || msg.PageID == "" || msg.SenderID == "" || msg.MID == "" {
		return msg, false, errors.New("invalid WhatsApp outbound scope")
	}
	g := r.db.WithContext(ctx)
	var n int64
	if e := g.Model(&database.ChatMessageModel{}).Where("account_id=? AND page_id=? AND platform=? AND inbound=false", msg.AccountID, msg.PageID, msg.Platform).Where(clause.Eq{Column: clause.Column{Name: g.NamingStrategy.ColumnName("chat_message_models", "MID")}, Value: msg.MID}).Count(&n).Error; e != nil {
		return msg, false, e
	}
	if n > 0 {
		return msg, false, nil
	}
	key := strings.Join([]string{"packdee-provider-outbound-v1", msg.AccountID, msg.PageID, msg.Platform, msg.MID}, "\x00")
	model := database.ChatMessageModel{ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte(key)).String(), MID: msg.MID, Inbound: false, AccountID: msg.AccountID, PageID: msg.PageID, SenderID: msg.SenderID, Message: msg.Message, Type: msg.Type, Platform: msg.Platform, Timestamp: msg.Timestamp}
	result := g.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).Create(&model)
	if result.Error != nil || result.RowsAffected != 1 {
		return msg, false, result.Error
	}
	msg.SeqID = model.SeqID
	return msg, true, nil
}

// A confirmed manual client UUID is scoped to the workspace, page and exact
// conversation. A mismatching payload cannot recover another sent receipt.
func (r *GormChat) FindConfirmedOutbound(ctx context.Context, msg usecase.ChatEvent) (usecase.ChatEvent, bool, error) {
	if msg.AccountID == "" || msg.PageID == "" || msg.SenderID == "" || !strings.HasPrefix(msg.MID, "packdee-outbox:") || msg.Type != "text" {
		return msg, false, nil
	}
	g := r.db.WithContext(ctx)
	var row database.ChatMessageModel
	err := g.Where("account_id=? AND page_id=? AND sender_id=? AND platform='system' AND inbound=false AND type=? AND message=?", msg.AccountID, msg.PageID, msg.SenderID, msg.Type, msg.Message).Where(clause.Eq{Column: clause.Column{Name: g.NamingStrategy.ColumnName("chat_message_models", "MID")}, Value: msg.MID}).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return msg, false, nil
	}
	if err != nil {
		return msg, false, err
	}
	msg.SeqID = row.SeqID
	msg.ProviderMID = row.ProviderMID
	msg.Timestamp = row.Timestamp
	msg.Platform = row.Platform
	msg.Inbound = false
	return msg, true, nil
}

// Action receipts are a different namespace from plain messages. A replay
// of a plain message may never claim an action receipt.
func validManualChatMID(mid string) bool {
	for _, prefix := range []string{"packdee-outbox:", "packdee-action:"} {
		if strings.HasPrefix(mid, prefix) {
			raw := strings.TrimPrefix(mid, prefix)
			id, err := uuid.Parse(raw)
			return err == nil && id.String() == raw
		}
	}
	return false
}

func (r *GormChat) SaveConfirmedOutbound(ctx context.Context, msg usecase.ChatEvent) (usecase.ChatEvent, bool, error) {
	if msg.Inbound || msg.Platform != "system" || msg.AccountID == "" || msg.PageID == "" || msg.SenderID == "" || msg.Type == "" || msg.Message == "" {
		return msg, false, errors.New("invalid confirmed outbound scope")
	}
	if msg.ProviderMID != "" {
		return r.saveProviderConfirmed(ctx, msg)
	}
	id := uuid.NewString()
	if msg.MID != "" {
		if !validManualChatMID(msg.MID) {
			return msg, false, errors.New("invalid manual client receipt")
		}
		if found, ok, err := r.FindConfirmedOutbound(ctx, msg); err != nil || ok {
			return found, false, err
		}
		id = uuid.NewSHA1(uuid.NameSpaceOID, []byte(strings.Join([]string{"packdee-manual-outbound-v1", msg.AccountID, msg.MID}, "\x00"))).String()
	}
	row := database.ChatMessageModel{ID: id, MID: msg.MID, AccountID: msg.AccountID, PageID: msg.PageID, SenderID: msg.SenderID, Message: msg.Message, Type: msg.Type, Platform: msg.Platform, Timestamp: msg.Timestamp}
	result := r.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).Create(&row)
	if result.Error != nil {
		return msg, false, result.Error
	}
	if result.RowsAffected != 1 {
		if found, ok, err := r.FindConfirmedOutbound(ctx, msg); err != nil || ok {
			return found, false, err
		}
		return msg, false, errors.New("conflicting confirmed client receipt")
	}
	msg.SeqID = row.SeqID
	return msg, true, nil
}

// One row per provider receipt regardless of whether the webhook or send
// response arrives first. Do not compare message text: repeated identical
// messages and media with different provider IDs are legitimate.
func (r *GormChat) saveProviderConfirmed(ctx context.Context, msg usecase.ChatEvent) (usecase.ChatEvent, bool, error) {
	if len(msg.ProviderMID) > 4096 {
		return msg, false, errors.New("invalid provider receipt")
	}
	if msg.MID != "" {
		if !validManualChatMID(msg.MID) {
			return msg, false, errors.New("invalid client receipt")
		}
	}
	key := strings.Join([]string{"packdee-provider-confirmed-v2", msg.AccountID, msg.PageID, msg.SenderID, msg.ProviderMID}, "\x00")
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(key)).String()
	g := r.db.WithContext(ctx)
	row := database.ChatMessageModel{ID: id, MID: msg.MID, ProviderMID: msg.ProviderMID, AccountID: msg.AccountID, PageID: msg.PageID, SenderID: msg.SenderID, SenderName: msg.SenderName, SenderPic: msg.SenderPic, Message: msg.Message, Type: msg.Type, Platform: msg.Platform, Timestamp: msg.Timestamp}
	result := g.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).Create(&row)
	if result.Error != nil {
		return msg, false, result.Error
	}
	if result.RowsAffected == 1 {
		msg.SeqID = row.SeqID
		return msg, true, nil
	}
	// Echo-first: attach the original client UUID to the SAME row, so a
	// lost client response can still be replayed without another Meta send.
	if msg.MID != "" {
		midCol := g.NamingStrategy.ColumnName("chat_message_models", "MID")
		result = g.Model(&database.ChatMessageModel{}).Where("id=? AND (COALESCE("+midCol+",'')='' OR "+midCol+"=?)", id, msg.MID).Updates(map[string]any{midCol: msg.MID, "message": msg.Message, "type": msg.Type, "timestamp": msg.Timestamp})
		if result.Error != nil {
			return msg, false, result.Error
		}
		if result.RowsAffected != 1 {
			return msg, false, errors.New("conflicting client/provider receipt")
		}
	}
	if err := g.Where("id=?", id).Take(&row).Error; err != nil {
		return msg, false, err
	}
	msg.SeqID = row.SeqID
	msg.MID = row.MID
	msg.Message = row.Message
	msg.Type = row.Type
	msg.Timestamp = row.Timestamp
	msg.SenderName = row.SenderName
	msg.SenderPic = row.SenderPic
	return msg, false, nil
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
			Inbound: m.Inbound, MID: m.MID, ProviderMID: m.ProviderMID,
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

// LatestInboundSequence is a small scoped query against the authoritative chat DB.
// No message contents are read or returned.
func (r *GormChat) LatestInboundSequence(ctx context.Context, workspace, page, sender string) (uint64, error) {
	var latest uint64
	e := r.db.WithContext(ctx).Model(&database.ChatMessageModel{}).
		Where("account_id=? AND page_id=? AND sender_id=? AND inbound=true AND platform IN ?", workspace, page, sender, []string{"facebook", "instagram", "whatsapp"}).
		Select("COALESCE(MAX(seq_id),0)").Scan(&latest).Error
	return latest, e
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

// Sales agents may reply only to an already-observed, provider-identified contact.
func (r *GormChat) LatestInboundMessage(ctx context.Context, a, page, sender string) (usecase.ChatEvent, error) {
	var m database.ChatMessageModel
	e := r.db.WithContext(ctx).Where("account_id=? AND page_id=? AND sender_id=? AND inbound=true AND platform IN ? AND type IN ?", a, page, sender, []string{"facebook", "instagram", "whatsapp"}, []string{"text", "image", "video", "audio", "file", "wa_attachment"}).Where(clause.Neq{Column: clause.Column{Name: r.db.NamingStrategy.ColumnName("chat_message_models", "MID")}, Value: ""}).Order("created_at DESC, seq_id DESC").Limit(1).Find(&m).Error
	return usecase.ChatEvent{AccountID: m.AccountID, PageID: m.PageID, SenderID: m.SenderID, Platform: m.Platform, Inbound: m.Inbound, MID: m.MID, ProviderMID: m.ProviderMID, Timestamp: m.Timestamp, Type: m.Type, Message: m.Message}, e
}

func (r *GormChat) LatestInboundText(ctx context.Context, a, page, sender, platform string) (usecase.ChatEvent, error) {
	var m database.ChatMessageModel
	e := r.db.WithContext(ctx).Where("account_id=? AND page_id=? AND sender_id=? AND platform=? AND inbound=true AND type=?", a, page, sender, platform, "text").Where(clause.Neq{Column: clause.Column{Name: r.db.NamingStrategy.ColumnName("chat_message_models", "MID")}, Value: ""}).Order("created_at DESC").Limit(1).Find(&m).Error
	return usecase.ChatEvent{AccountID: m.AccountID, PageID: m.PageID, SenderID: m.SenderID, Platform: m.Platform, Inbound: m.Inbound, MID: m.MID, ProviderMID: m.ProviderMID, Timestamp: m.Timestamp, Type: m.Type, Message: m.Message}, e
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
 WHERE account_id=? AND created_at>=? AND page_id<>'' AND sender_id<>'' AND type IN ('text','image','video','audio','file','wa_attachment','wa_event') AND platform IN ('facebook','instagram','whatsapp','system')
 ORDER BY page_id,sender_id,created_at DESC,seq_id DESC
 ) recent WHERE inbound=true`, a, start).Scan(&n).Error
	return n, e
}

func (r *GormChat) ReadCursors(ctx context.Context, account, actor string) ([]usecase.ChatReadState, error) {
	if account == "" || actor == "" {
		return nil, usecase.ErrChatReadCursor
	}
	out := []usecase.ChatReadState{}
	e := r.db.WithContext(ctx).Model(&database.ChatReadCursor{}).Where("account_id=? AND actor_id=?", account, actor).Select("page_id,sender_id,seq_id").Scan(&out).Error
	return out, e
}
func (r *GormChat) MarkRead(ctx context.Context, account, actor string, c usecase.ChatReadState) (usecase.ChatReadState, error) {
	if account == "" || actor == "" || c.PageID == "" || c.SenderID == "" || c.SeqID == 0 || len(c.PageID) > 50 || len(c.SenderID) > 50 {
		return c, usecase.ErrChatReadCursor
	}
	var n int64
	e := r.db.WithContext(ctx).Model(&database.ChatMessageModel{}).Where("account_id=? AND page_id=? AND sender_id=? AND seq_id=? AND inbound=true AND platform IN ?", account, c.PageID, c.SenderID, c.SeqID, []string{"facebook", "instagram", "whatsapp"}).Count(&n).Error
	if e != nil {
		return c, e
	}
	if n != 1 {
		return c, usecase.ErrChatReadCursor
	}
	row := database.ChatReadCursor{AccountID: account, ActorID: actor, PageID: c.PageID, SenderID: c.SenderID, SeqID: c.SeqID, UpdatedAt: time.Now()}
	e = r.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "account_id"}, {Name: "actor_id"}, {Name: "page_id"}, {Name: "sender_id"}}, DoUpdates: clause.Assignments(map[string]any{"seq_id": gorm.Expr("GREATEST(chat_read_cursors.seq_id, EXCLUDED.seq_id)"), "updated_at": time.Now()})}).Create(&row).Error
	if e != nil {
		return c, e
	}
	e = r.db.WithContext(ctx).Where("account_id=? AND actor_id=? AND page_id=? AND sender_id=?", account, actor, c.PageID, c.SenderID).Take(&row).Error
	c.SeqID = row.SeqID
	return c, e
}

func (r *GormChat) ClaimClientMessage(ctx context.Context, account, page, recipient, clientID string) (bool, error) {
	// Reuse the durable claim table without storing message contents or customer IDs.
	// Account-wide client UUID also prevents reuse against another Page or recipient.
	digest := sha256.Sum256([]byte("packdee-outbox:" + account + ":" + clientID))
	row := database.MetaWebhookEventModel{Key: hex.EncodeToString(digest[:]), CreatedAt: time.Now()}
	tx := r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	return tx.RowsAffected == 1, tx.Error
}

// ClaimReplySet prevents repeated taps and retries, even after refresh or across staff devices.
func (r *GormChat) ClaimReplySet(ctx context.Context, account, page, recipient, setID, attemptID string) (bool, error) {
	key := func(parts ...string) string {
		digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
		return hex.EncodeToString(digest[:])
	}
	now := time.Now().UTC()
	claimed := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		attempt := database.MetaWebhookEventModel{Key: key("packdee-reply-attempt", account, attemptID), CreatedAt: now}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&attempt)
		if result.Error != nil || result.RowsAffected != 1 {
			return result.Error
		}
		// A new client UUID must not bypass an in-flight or ambiguous send.
		guard := database.MetaWebhookEventModel{Key: key("packdee-reply-target", account, page, recipient, setID), CreatedAt: now}
		result = tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"created_at"}), Where: clause.Where{Exprs: []clause.Expression{clause.Lt{Column: clause.Column{Table: clause.CurrentTable, Name: "created_at"}, Value: now.Add(-2 * time.Minute)}}}}).Create(&guard)
		claimed = result.RowsAffected == 1
		return result.Error
	})
	return claimed, err
}

func (r *GormChat) WhatsAppAttachment(ctx context.Context, account, page, mid string) (usecase.ChatEvent, error) {
	var row database.ChatMessageModel
	g := r.db.WithContext(ctx)
	err := g.Where("account_id=? AND page_id=? AND platform='whatsapp' AND inbound=true AND type='wa_attachment'", account, page).Where(clause.Eq{Column: clause.Column{Name: g.NamingStrategy.ColumnName("chat_message_models", "MID")}, Value: mid}).Take(&row).Error
	if err != nil {
		return usecase.ChatEvent{}, err
	}
	return usecase.ChatEvent{AccountID: row.AccountID, PageID: row.PageID, MID: row.MID, Message: row.Message, Platform: row.Platform, Type: row.Type, Inbound: row.Inbound}, nil
}
