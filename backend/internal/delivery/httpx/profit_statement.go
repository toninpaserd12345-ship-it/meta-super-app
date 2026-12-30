package httpx

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
)

func (h *Handler) profitStatement(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	ctx, cancel := requestContext(c)
	defer cancel()
	statement, err := h.Orders.ProfitStatement(ctx, c.Locals("accountID").(string), usecase.ProfitStatementFilter{
		From: c.Query("from"), Through: c.Query("through"), Currency: c.Query("currency", "LAK"),
	})
	switch {
	case errors.Is(err, usecase.ErrOwnerOverviewFilter):
		return fail(c, 400, "profit_statement_filter", "Check the dates and currency.")
	case errors.Is(err, usecase.ErrOwnerOverviewRange):
		return fail(c, 422, "profit_statement_range", "Choose a shorter date range.")
	case err != nil:
		return fail(c, 500, "profit_statement_unavailable", "Unable to load profit statement evidence.")
	}
	return c.JSON(statement)
}
