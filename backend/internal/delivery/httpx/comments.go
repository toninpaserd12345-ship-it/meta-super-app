package httpx

import (
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/domain"
)

func (h *Handler) listInboxComments(c fiber.Ctx) error {
	page, comment := strings.TrimSpace(c.Query("pageId")), strings.TrimSpace(c.Query("commentId"))
	if page != "" || comment != "" {
		if page == "" || comment == "" || len(page) > 255 || len(comment) > 255 {
			return fail(c, 400, "invalid_comment", "Select one valid comment.")
		}
		row, err := h.meta.GetInboxComment(c.Context(), c.Locals("accountID").(string), page, comment)
		if errors.Is(err, domain.ErrCommentNotFound) {
			return fail(c, 404, "comment_not_found", "Comment not found.")
		}
		if err != nil {
			return fail(c, 503, "comments_unavailable", "Comment could not be loaded.")
		}
		return c.JSON(fiber.Map{"items": []*domain.InboxComment{row}, "hasMore": false})
	}
	offset, err := strconv.Atoi(c.Query("offset", "0"))
	if err != nil || offset < 0 {
		return fail(c, 400, "invalid_offset", "Invalid offset.")
	}
	limit, err := strconv.Atoi(c.Query("limit", "50"))
	if err != nil || limit < 1 || limit > 100 {
		return fail(c, 400, "invalid_limit", "Invalid limit.")
	}
	rows, err := h.meta.ListInboxComments(c.Context(), c.Locals("accountID").(string), offset, limit)
	if err != nil {
		return fail(c, 503, "comments_unavailable", "Comments could not be loaded.")
	}
	return c.JSON(fiber.Map{"items": rows, "hasMore": len(rows) == limit})
}
func (h *Handler) replyInboxComment(c fiber.Ctx) error {
	var in struct {
		PageID     string `json:"pageId"`
		CommentID  string `json:"commentId"`
		Kind       string `json:"kind"`
		Text       string `json:"text"`
		ReplySetID string `json:"replySetId"`
	}
	if err := c.Bind().Body(&in); err != nil {
		return fail(c, 400, "invalid_reply", "Invalid reply.")
	}
	account := c.Locals("accountID").(string)
	if in.ReplySetID != "" {
		if in.Kind != "private" || strings.TrimSpace(in.Text) != "" || h.Reply == nil {
			return fail(c, 400, "invalid_reply_set", "Choose one text-only private reply set.")
		}
		set, err := h.Reply.GetSet(c.Context(), in.ReplySetID, account)
		if err != nil || set == nil {
			return fail(c, 404, "reply_set_not_found", "Reply set not found.")
		}
		items := append([]domain.ReplyItem(nil), set.Items...)
		sort.SliceStable(items, func(i, j int) bool { return items[i].OrderIndex < items[j].OrderIndex })
		var text []string
		for _, item := range items {
			if !item.IsEnabled {
				continue
			}
			if item.Type != "text" {
				return fail(c, 400, "reply_set_text_only", "Private replies support only one text message. Choose a text-only set.")
			}
			if x := strings.TrimSpace(item.Content); x != "" {
				text = append(text, x)
			}
		}
		in.Text = strings.Join(text, "\n\n")
	}
	err := h.meta.ReplyInboxComment(c.Context(), account, in.PageID, in.CommentID, in.Kind, in.Text)
	switch {
	case err == nil:
		return c.JSON(fiber.Map{"status": "sent"})
	case errors.Is(err, domain.ErrCommentNotFound):
		return fail(c, 404, "comment_not_found", "Comment or connected Page not found.")
	case errors.Is(err, domain.ErrCommentInvalid):
		return fail(c, 400, "invalid_reply", "Enter a valid reply (maximum 2,000 characters).")
	case errors.Is(err, domain.ErrCommentAlreadyAttempted):
		return fail(c, 409, "reply_already_attempted", "Reply already sent or awaiting verification. Do not send again.")
	case errors.Is(err, domain.ErrCommentWindowClosed):
		return fail(c, 409, "private_window_closed", "Private reply window closed or comment age unavailable.")
	default:
		return fail(c, 503, "reply_unconfirmed", "Reply outcome not confirmed. Check the Page before another attempt.")
	}
}
