package httpx

import (
	"errors"
	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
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
