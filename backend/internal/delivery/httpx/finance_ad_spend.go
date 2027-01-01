package httpx

import (
	"context"
	"errors"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/usecase"
)

func (h *Handler) financeAdSpend(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(c.Context(), 75*time.Second)
	defer cancel()
	report, err := h.meta.FinanceSpend(ctx, userID(c), c.Locals("accountID").(string), c.Query("from"), c.Query("through"))
	switch {
	case errors.Is(err, usecase.ErrOwnerOverviewFilter):
		return fail(c, 400, "finance_ads_filter", "Check the report dates.")
	case errors.Is(err, domain.ErrMetaReconnectRequired):
		return usecaseError(c, err)
	case err != nil:
		return fail(c, 502, "finance_ads_unavailable", "Unable to load actual Meta spend.")
	}
	view, err := h.Orders.FinanceAdReport(ctx, c.Locals("accountID").(string), report)
	if err != nil {
		return fail(c, 500, "finance_ads_selection", "Unable to read finance account selection.")
	}
	return c.JSON(view)
}

func (h *Handler) financeAdPreferences(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	ctx, cancel := context.WithTimeout(c.Context(), 75*time.Second)
	defer cancel()
	var in usecase.FinanceAdPreferences
	if c.Bind().JSON(&in) != nil {
		return fail(c, 400, "finance_ads_selection", "Invalid account selection.")
	}
	account := c.Locals("accountID").(string)
	accounts, err := h.meta.ListAdAccounts(ctx, userID(c), account)
	if err != nil {
		return fail(c, 502, "finance_ads_unavailable", "Unable to verify Meta accounts.")
	}
	if err = h.Orders.SaveFinanceAdPreferences(ctx, account, in, accounts); errors.Is(err, usecase.ErrFinanceAdSelection) {
		return fail(c, 422, "finance_ads_selection", "Choose a primary account from selected accounts and valid rates.")
	} else if err != nil {
		return fail(c, 500, "finance_ads_selection", "Unable to save account selection.")
	}
	return c.SendStatus(204)
}
