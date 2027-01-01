package httpx

import (
	"context"
	"errors"
	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
	"mime"
	"time"
)

func (h *Handler) getChatHistory(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)

	if h.Stream == nil {
		return c.JSON(fiber.Map{"items": []interface{}{}})
	}

	history, err := h.Stream.GetHistory(c.Context(), accountID)
	if err != nil {
		return fail(c, fiber.StatusInternalServerError, "db_error", err.Error())
	}

	cursors, readErr := h.Stream.ReadCursors(c.Context(), accountID, userID(c))
	if readErr != nil {
		return c.JSON(fiber.Map{"items": history, "readCursors": nil})
	}
	return c.JSON(fiber.Map{"items": history, "readCursors": cursors})
}

func (h *Handler) markChatRead(c fiber.Ctx) error {
	if h.Stream == nil {
		return fail(c, 503, "chat_read_unavailable", "Read state unavailable.")
	}
	var in usecase.ChatReadState
	if c.Bind().JSON(&in) != nil {
		return fail(c, 400, "invalid_read_cursor", "Invalid read cursor.")
	}
	result, e := h.Stream.MarkRead(c.Context(), c.Locals("accountID").(string), userID(c), in)
	if errors.Is(e, usecase.ErrChatReadCursor) {
		return fail(c, 400, "invalid_read_cursor", "Invalid read cursor.")
	}
	if e != nil {
		return fail(c, 503, "chat_read_unavailable", "Read state unavailable.")
	}
	return c.JSON(result)
}

func (h *Handler) getWhatsAppAttachment(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	c.Set("X-Content-Type-Options", "nosniff")
	account := c.Locals("accountID").(string)
	ctx, cancel := context.WithTimeout(c.Context(), 20*time.Second)
	defer cancel()
	row, err := h.Stream.WhatsAppAttachment(ctx, account, c.Query("pageId"), c.Query("mid"))
	if err != nil {
		return fail(c, 404, "attachment_missing", "Attachment unavailable in this workspace.")
	}
	media, err := h.meta.WhatsAppMedia(ctx, account, row.PageID, row.Message)
	if err != nil {
		return fail(c, 424, "attachment_unavailable", "Attachment is not available from WhatsApp.")
	}
	c.Set("Content-Type", media.ContentType)
	c.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": media.Filename}))
	return c.Send(media.Data)
}
