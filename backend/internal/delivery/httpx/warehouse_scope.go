package httpx

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
)

func (h *Handler) warehouseScopeSettings(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	ctx, cancel := requestContext(c)
	defer cancel()
	result, err := h.Orders.WarehouseScopeSettings(ctx, c.Locals("accountID").(string), userID(c))
	if err != nil {
		return warehouseScopeError(c, err)
	}
	return c.JSON(result)
}

func (h *Handler) setWarehouseScope(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	var input usecase.WarehouseScopeInput
	if err := c.Bind().JSON(&input); err != nil {
		return warehouseScopeError(c, usecase.ErrWarehouseScopeInvalid)
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	if err := h.Orders.SetWarehouseScope(ctx, c.Locals("accountID").(string), userID(c), c.Params("userID"), input); err != nil {
		return warehouseScopeError(c, err)
	}
	return c.Status(fiber.StatusNoContent).Send(nil)
}

func warehouseScopeError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, usecase.ErrWarehouseScopeDenied):
		return fail(c, 403, "warehouse_scope_denied", "Warehouse access was denied.")
	case errors.Is(err, usecase.ErrWarehouseScopeInvalid):
		return fail(c, 400, "warehouse_scope_invalid", "Choose a scope and active warehouses in this workspace.")
	case errors.Is(err, usecase.ErrWarehouseScopeConflict):
		return fail(c, 409, "warehouse_scope_conflict", "Warehouse access changed. Reload and review it again.")
	default:
		return fail(c, 500, "warehouse_scope_unavailable", "Warehouse access could not be processed.")
	}
}

// warehouseOperation runs after the normal account/claim middleware. Its
// use cases apply the scope in their own queries and mutation transactions.
func (h *Handler) warehouseOperation(c fiber.Ctx) error {
	c.SetContext(usecase.WithWarehouseActor(c.Context(), userID(c)))
	return c.Next()
}

func (h *Handler) unrestrictedWarehouse(c fiber.Ctx) error {
	if h.Orders == nil {
		return warehouseScopeError(c, usecase.ErrWarehouseScopeDenied)
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	scope, err := h.Orders.WarehouseScope(ctx, c.Locals("accountID").(string), userID(c))
	if err != nil {
		return warehouseScopeError(c, err)
	}
	if scope.Restricted {
		return warehouseScopeError(c, usecase.ErrWarehouseScopeDenied)
	}
	return c.Next()
}
