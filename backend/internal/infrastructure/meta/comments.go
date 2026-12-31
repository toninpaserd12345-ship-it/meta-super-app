package meta

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (g *GraphConnector) captureComment(ctx context.Context, pageID, postID, commentID, senderID, senderName, message string, created int64) (string, error) {
	if g.db == nil {
		return "", nil
	}
	// Page token table is authoritative, not the in-memory OAuth cache.
	var page database.MetaPageTokenModel
	err := g.db.WithContext(ctx).Where("page_id = ? AND is_connected = ?", pageID, true).First(&page).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	var at *time.Time
	if created > 0 {
		t := time.Unix(created, 0).UTC()
		if !t.After(now.Add(time.Minute)) {
			at = &t
		}
	}
	row := database.MetaCommentModel{AccountID: page.AccountID, PageID: pageID, PageName: page.Name, PostID: postID, CommentID: commentID, SenderID: senderID, SenderName: senderName, Message: message, CommentAt: at, ReceivedAt: now, PublicState: "pending", PrivateState: "pending"}
	err = g.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
	return page.AccountID, err
}

func (g *GraphConnector) ListInboxComments(ctx context.Context, accountID string, offset, limit int) ([]domain.InboxComment, error) {
	if g.db == nil {
		return nil, domain.ErrCommentUnavailable
	}
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, domain.ErrCommentInvalid
	}
	var rows []database.MetaCommentModel
	if err := g.db.WithContext(ctx).Where("account_id = ?", accountID).Order("received_at DESC, comment_id DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.InboxComment, 0, len(rows))
	for _, r := range rows {
		out = append(out, domain.InboxComment{PageID: r.PageID, PageName: r.PageName, PostID: r.PostID, CommentID: r.CommentID, SenderID: r.SenderID, SenderName: r.SenderName, Message: r.Message, CommentAt: r.CommentAt, ReceivedAt: r.ReceivedAt, PublicState: r.PublicState, PrivateState: r.PrivateState, PublicReplyID: r.PublicReplyID, PrivateReplyID: r.PrivateReplyID})
	}
	return out, nil
}

func (g *GraphConnector) ReplyInboxComment(ctx context.Context, accountID, pageID, commentID, kind, text string) error {
	return g.deliverInboxComment(ctx, accountID, pageID, commentID, kind, text, false)
}

func (g *GraphConnector) deliverInboxComment(ctx context.Context, accountID, pageID, commentID, kind, text string, automatic bool) error {
	if g.db == nil {
		return domain.ErrCommentUnavailable
	}
	text = strings.TrimSpace(text)
	if accountID == "" || pageID == "" || commentID == "" || text == "" || utf8.RuneCountInString(text) > 2000 || (kind != "public" && kind != "private") {
		return domain.ErrCommentInvalid
	}
	var row database.MetaCommentModel
	where := "account_id = ? AND page_id = ? AND comment_id = ?"
	err := g.db.WithContext(ctx).Where(where, accountID, pageID, commentID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ErrCommentNotFound
	}
	if err != nil {
		return err
	}
	// Manual private replies require actual comment age evidence. Automatic replies
	// from a signed newly-created webhook retain existing behavior when age missing.
	if kind == "private" && ((row.CommentAt == nil && !automatic) || (row.CommentAt != nil && time.Since(*row.CommentAt) >= 7*24*time.Hour)) {
		return domain.ErrCommentWindowClosed
	}
	var model database.MetaPageTokenModel
	err = g.db.WithContext(ctx).Where("account_id = ? AND page_id = ? AND is_connected = ?", accountID, pageID, true).First(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ErrCommentNotFound
	}
	if err != nil {
		return err
	}
	token := g.decryptToken(model.AccessToken)
	if token == "" {
		return domain.ErrCommentUnavailable
	}
	stateCol, idCol, edge := "public_state", "public_reply_id", "comments"
	if kind == "private" {
		stateCol, idCol, edge = "private_state", "private_reply_id", "private_replies"
	}
	claim := g.db.WithContext(ctx).Model(&database.MetaCommentModel{}).Where(where+" AND "+stateCol+" = ?", accountID, pageID, commentID, "pending").Update(stateCol, "sending")
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected != 1 {
		return domain.ErrCommentAlreadyAttempted
	}
	// No blind retry, even if the provider accepted but the connection was lost.
	receipt, sendErr := g.postCommentReply(ctx, token, commentID, edge, text)
	finalState := "sent"
	if sendErr != nil {
		finalState = "unknown"
	}
	dbctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	saved := g.db.WithContext(dbctx).Model(&database.MetaCommentModel{}).Where(where+" AND "+stateCol+" = ?", accountID, pageID, commentID, "sending").Updates(map[string]interface{}{stateCol: finalState, idCol: receipt})
	if saved.Error != nil || saved.RowsAffected != 1 || sendErr != nil {
		return domain.ErrCommentUnconfirmed
	}
	return nil
}

func (g *GraphConnector) postCommentReply(ctx context.Context, token, commentID, edge, text string) (string, error) {
	form := url.Values{"message": {text}, "access_token": {token}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://graph.facebook.com/"+g.cfg.Version+"/"+url.PathEscape(commentID)+"/"+edge, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var result struct {
		ID        string      `json:"id"`
		MessageID string      `json:"message_id"`
		Error     *graphError `json:"error"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return "", domain.ErrCommentUnconfirmed
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || result.Error != nil {
		return "", domain.ErrCommentUnconfirmed
	}
	id := firstNonEmpty(result.ID, result.MessageID)
	if id == "" {
		return "", domain.ErrCommentUnconfirmed
	}
	return id, nil
}
