package usecase

import (
	"context"
	"github.com/meta-super-app/backend/internal/domain"
)

type commentConnector interface {
	ListInboxComments(context.Context, string, int, int) ([]domain.InboxComment, error)
	ReplyInboxComment(context.Context, string, string, string, string, string) error
}

func (u *Meta) ListInboxComments(ctx context.Context, accountID string, offset, limit int) ([]domain.InboxComment, error) {
	c, ok := u.connector.(commentConnector)
	if !ok {
		return nil, domain.ErrCommentUnavailable
	}
	return c.ListInboxComments(ctx, accountID, offset, limit)
}
func (u *Meta) GetInboxComment(ctx context.Context, accountID, pageID, commentID string) (*domain.InboxComment, error) {
	c, ok := u.connector.(interface {
		GetInboxComment(context.Context, string, string, string) (*domain.InboxComment, error)
	})
	if !ok {
		return nil, domain.ErrCommentUnavailable
	}
	return c.GetInboxComment(ctx, accountID, pageID, commentID)
}
func (u *Meta) ReplyInboxComment(ctx context.Context, accountID, pageID, commentID, kind, text string) error {
	c, ok := u.connector.(commentConnector)
	if !ok {
		return domain.ErrCommentUnavailable
	}
	return c.ReplyInboxComment(ctx, accountID, pageID, commentID, kind, text)
}
