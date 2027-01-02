package meta

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm/clause"
)

// Claim automatic product information once per recipient, channel and reply set
// for a rolling active-chat window. Distinct rules referencing the same set
// cannot duplicate it. Manual admin sends and explicit commands do not use it.
// Claim before sending; an ambiguous provider result is never auto-retried.
func (g *GraphConnector) claimAutoReplyOnce(ctx context.Context, account, platform, channel, recipient, replySet string, now time.Time) (bool, error) {
	if account == "" || platform == "" || channel == "" || recipient == "" || replySet == "" {
		return false, nil
	}
	raw, _ := json.Marshal([]string{"automatic-product-reply-v1", account, platform, channel, recipient, replySet})
	digest := sha256.Sum256(raw)
	key := hex.EncodeToString(digest[:])
	window := 24 * time.Hour
	if g.db == nil {
		g.mu.Lock()
		defer g.mu.Unlock()
		memoryKey := "auto-reply:" + key
		if last, ok := g.firstReplies[memoryKey]; ok && now.Sub(last) < window {
			return false, nil
		}
		if g.firstReplies == nil {
			g.firstReplies = make(map[string]time.Time)
		}
		g.firstReplies[memoryKey] = now
		return true, nil
	}
	row := database.MetaWebhookEventModel{Key: key, CreatedAt: now}
	result := g.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"created_at"}),
		Where:     clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "meta_webhook_event_models.created_at <= ?", Vars: []any{now.Add(-window)}}}},
	}).Create(&row)
	return result.RowsAffected == 1, result.Error
}
