package httpx

import (
	"errors"
	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
	"strconv"
)

func (h *Handler) WithChatMedia(uc *usecase.ChatMedia) *Handler { h.ChatMedia = uc; return h }
func (h *Handler) listChatMedia(c fiber.Ctx) error {
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	if offset < 0 || offset > 10000 {
		offset = 0
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	items, more, e := h.ChatMedia.List(ctx, c.Locals("accountID").(string), c.Query("search"), offset)
	if e != nil {
		return fail(c, 503, "media_unavailable", "Chat media is unavailable.")
	}
	return c.JSON(fiber.Map{"items": items, "hasMore": more, "nextOffset": offset + len(items)})
}
func (h *Handler) uploadChatMedia(c fiber.Ctx) error {
	file, e := c.FormFile("file")
	if e != nil {
		return fail(c, 400, "invalid_media", "Choose a supported image, video, or audio up to 25 MB.")
	}
	item, reused, e := h.ChatMedia.Save(c.Context(), c.Locals("accountID").(string), userID(c), file)
	if errors.Is(e, usecase.ErrChatMediaInvalid) {
		return fail(c, 400, "invalid_media", "Choose a supported image, video, or audio up to 25 MB.")
	}
	if e != nil {
		return fail(c, 422, "media_upload_failed", "Could not save media. Check file format and storage.")
	}
	return c.JSON(fiber.Map{"item": item, "reused": reused})
}
