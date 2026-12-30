package httpx

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
)

func (h *Handler) customerInsight(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	ctx, cancel := requestContext(c)
	defer cancel()
	result, err := h.Orders.CustomerInsight(ctx, c.Locals("accountID").(string), c.Query("from"), c.Query("through"))
	if errors.Is(err, usecase.ErrCustomerInsightDates) {
		return fail(c, 400, "customer_insight_dates", "Check the report dates.")
	}
	if errors.Is(err, usecase.ErrCustomerInsightRange) {
		return fail(c, 422, "customer_insight_range", "Choose a shorter period.")
	}
	if err != nil {
		return fail(c, 500, "customer_insight_unavailable", "Customer insights are unavailable.")
	}
	return c.JSON(result)
}
