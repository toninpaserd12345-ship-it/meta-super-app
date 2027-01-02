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
		// Preserve a known future timestamp as invalid reply evidence, rather
		// than treating it as a missing timestamp on a signed automatic reply.
		if t.Year() > 9999 {
			return "", domain.ErrCommentInvalid
		}
		at = &t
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
		out = append(out, inboxCommentDomain(r))
	}
	return out, nil
}

func inboxCommentDomain(r database.MetaCommentModel) domain.InboxComment {
	return domain.InboxComment{PageID: r.PageID, PageName: r.PageName, PostID: r.PostID, CommentID: r.CommentID, SenderID: r.SenderID, SenderName: r.SenderName, Message: r.Message, CommentAt: r.CommentAt, ReceivedAt: r.ReceivedAt, PublicState: r.PublicState, PrivateState: r.PrivateState, PublicReplyID: r.PublicReplyID, PrivateReplyID: r.PrivateReplyID, PublicDiagnostic: commentDiagnosticDomain(r.PublicDiagnostic), PrivateDiagnostic: commentDiagnosticDomain(r.PrivateDiagnostic)}
}
func commentDiagnosticDomain(d database.CommentDiagnostic) *domain.CommentDiagnostic {
	if d.Issue == "" && d.AttemptedAt == nil {
		return nil
	}
	return &domain.CommentDiagnostic{Issue: d.Issue, MetaCode: d.MetaCode, MetaSubcode: d.MetaSubcode, HTTPStatus: d.HTTPStatus, AttemptedAt: d.AttemptedAt}
}
func (g *GraphConnector) GetInboxComment(ctx context.Context, account, page, comment string) (*domain.InboxComment, error) {
	if g.db == nil {
		return nil, domain.ErrCommentUnavailable
	}
	var row database.MetaCommentModel
	if err := g.db.WithContext(ctx).Where("account_id=? AND page_id=? AND comment_id=?", account, page, comment).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrCommentNotFound
		}
		return nil, err
	}
	result := inboxCommentDomain(row)
	return &result, nil
}
func commentDiagUpdates(kind string, d database.CommentDiagnostic) map[string]interface{} {
	prefix := kind + "_diag_"
	return map[string]interface{}{prefix + "issue": d.Issue, prefix + "meta_code": d.MetaCode, prefix + "meta_subcode": d.MetaSubcode, prefix + "http_status": d.HTTPStatus, prefix + "attempted_at": d.AttemptedAt}
}
func (g *GraphConnector) markCommentPendingIssue(ctx context.Context, account, page, comment, kind, issue string) {
	if g.db == nil || account == "" || page == "" || comment == "" || (kind != "public" && kind != "private") {
		return
	}
	_ = g.db.WithContext(ctx).Model(&database.MetaCommentModel{}).
		Where("account_id=? AND page_id=? AND comment_id=? AND "+kind+"_state=?", account, page, comment, "pending").
		Updates(commentDiagUpdates(kind, database.CommentDiagnostic{Issue: issue})).Error
}

type commentProviderFailure struct{ diagnostic database.CommentDiagnostic }

func (e *commentProviderFailure) Error() string { return domain.ErrCommentUnconfirmed.Error() }
func (e *commentProviderFailure) Unwrap() error { return domain.ErrCommentUnconfirmed }
func classifyCommentProvider(status int, ge *graphError) database.CommentDiagnostic {
	d := database.CommentDiagnostic{HTTPStatus: status, Issue: "provider_unconfirmed"}
	if ge != nil {
		d.MetaCode = ge.Code
		d.MetaSubcode = ge.ErrorSubcode
		switch {
		case ge.Code == 190 || ge.Code == 102:
			d.Issue = "token_invalid"
		case ge.Code == 10 || (ge.Code >= 200 && ge.Code <= 299) || ge.ErrorSubcode == 492:
			d.Issue = "permission_denied"
		case ge.Code == 4 || ge.Code == 17 || ge.Code == 32 || ge.Code == 613 || ge.Code == 80006 || status == 429:
			d.Issue = "rate_limited"
		case ge.Code == 368:
			d.Issue = "provider_restricted"
		case ge.Code == 100:
			d.Issue = "request_rejected"
		default:
			if status >= 500 {
				d.Issue = "provider_unavailable"
			} else {
				d.Issue = "provider_rejected"
			}
		}
	} else if status == 429 {
		d.Issue = "rate_limited"
	} else if status >= 500 {
		d.Issue = "provider_unavailable"
	}
	return d
}

// Manual replies must have a valid, nonfuture creation timestamp.
// A signed newly-created webhook may omit the timestamp during automation.
func privateCommentWindow(at *time.Time, now time.Time, automatic bool) bool {
	if at == nil {
		return automatic
	}
	return !at.After(now) && now.Sub(*at) < 7*24*time.Hour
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
	if kind == "private" && !privateCommentWindow(row.CommentAt, time.Now(), automatic) {
		g.markCommentPendingIssue(ctx, accountID, pageID, commentID, kind, "window_closed")
		return domain.ErrCommentWindowClosed
	}
	var model database.MetaPageTokenModel
	err = g.db.WithContext(ctx).Where("account_id = ? AND page_id = ? AND is_connected = ?", accountID, pageID, true).First(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		g.markCommentPendingIssue(ctx, accountID, pageID, commentID, kind, "page_disconnected")
		return domain.ErrCommentNotFound
	}
	if err != nil {
		return err
	}
	token := g.decryptToken(model.AccessToken)
	if token == "" {
		g.markCommentPendingIssue(ctx, accountID, pageID, commentID, kind, "token_invalid")
		return domain.ErrCommentUnavailable
	}
	stateCol, idCol, edge := "public_state", "public_reply_id", "comments"
	if kind == "private" {
		stateCol, idCol, edge = "private_state", "private_reply_id", "private_replies"
	}
	at := time.Now().UTC()
	claimFields := commentDiagUpdates(kind, database.CommentDiagnostic{Issue: "sending", AttemptedAt: &at})
	claimFields[stateCol] = "sending"
	claim := g.db.WithContext(ctx).Model(&database.MetaCommentModel{}).Where(where+" AND "+stateCol+" = ?", accountID, pageID, commentID, "pending").Updates(claimFields)
	if claim.Error != nil {
		return claim.Error
	}
	if claim.RowsAffected != 1 {
		return domain.ErrCommentAlreadyAttempted
	}
	// No blind retry, even if the provider accepted but the connection was lost.
	receipt, sendErr := g.postCommentReply(ctx, token, commentID, edge, text)
	finalState := "sent"
	diagnostic := database.CommentDiagnostic{AttemptedAt: &at}
	if sendErr != nil {
		finalState = "unknown"
		var failure *commentProviderFailure
		if errors.As(sendErr, &failure) {
			diagnostic = failure.diagnostic
			diagnostic.AttemptedAt = &at
		} else {
			diagnostic.Issue = "transport_unknown"
		}
	}
	fields := commentDiagUpdates(kind, diagnostic)
	fields[stateCol] = finalState
	fields[idCol] = receipt
	dbctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	saved := g.db.WithContext(dbctx).Model(&database.MetaCommentModel{}).Where(where+" AND "+stateCol+" = ?", accountID, pageID, commentID, "sending").Updates(fields)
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
		return "", &commentProviderFailure{diagnostic: database.CommentDiagnostic{Issue: "transport_unknown"}}
	}
	defer resp.Body.Close()
	var result struct {
		ID        string      `json:"id"`
		MessageID string      `json:"message_id"`
		Error     *graphError `json:"error"`
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return "", &commentProviderFailure{diagnostic: classifyCommentProvider(resp.StatusCode, nil)}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || result.Error != nil {
		return "", &commentProviderFailure{diagnostic: classifyCommentProvider(resp.StatusCode, result.Error)}
	}
	id := firstNonEmpty(result.ID, result.MessageID)
	if id == "" {
		return "", &commentProviderFailure{diagnostic: classifyCommentProvider(resp.StatusCode, nil)}
	}
	return id, nil
}
