package httpx

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
)

func (h *Handler) commerceAttribution(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	ctx, cancel := requestContext(c)
	defer cancel()
	report, err := h.Orders.CommerceAttribution(ctx, c.Locals("accountID").(string), usecase.AttributionFilter{
		From: c.Query("from"), Through: c.Query("through"), Currency: c.Query("currency", "LAK"),
	})
	switch {
	case errors.Is(err, usecase.ErrOwnerOverviewFilter):
		return fail(c, 400, "attribution_filter", "Check the dates and currency.")
	case errors.Is(err, usecase.ErrOwnerOverviewRange):
		return fail(c, 422, "attribution_range", "Choose a shorter date range.")
	case err != nil:
		return fail(c, 500, "attribution_unavailable", "Unable to load saved attribution evidence.")
	}
	return c.JSON(report)
}
