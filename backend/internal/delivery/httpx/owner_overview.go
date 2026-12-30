package httpx

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
)

func (h *Handler) ownerOverview(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	ctx, cancel := requestContext(c)
	defer cancel()
	overview, err := h.Orders.OwnerOverview(ctx, c.Locals("accountID").(string), usecase.OwnerOverviewFilter{
		From: c.Query("from"), Through: c.Query("through"), Currency: c.Query("currency", "LAK"),
		Channel: c.Query("channel"), Warehouse: c.Query("warehouse"),
	})
	if errors.Is(err, usecase.ErrOwnerOverviewFilter) {
		return fail(c, 400, "owner_overview_filter", "Check dates, currency, channel and warehouse.")
	}
	if errors.Is(err, usecase.ErrOwnerOverviewRange) {
		return fail(c, 422, "owner_overview_range", "Choose a shorter date range.")
	}
	if err != nil {
		return fail(c, 500, "owner_overview_unavailable", "The owner overview could not be loaded.")
	}
	return c.JSON(overview)
}
