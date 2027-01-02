package httpx

import (
	"errors"
	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
)

func (h *Handler) listWarehouses(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	list, restricted, err := h.Inventory.ListWarehousesWithScope(c.Context(), accountID)
	if err != nil {
		if errors.Is(err, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, err)
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"items": list, "warehouseRestricted": restricted})
}

func (h *Handler) createWarehouse(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	var in usecase.CreateWarehouseInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	wh, err := h.Inventory.CreateWarehouse(c.Context(), accountID, in)
	if err != nil {
		if errors.Is(err, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, err)
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(wh)
}

func (h *Handler) updateWarehouse(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	id := c.Params("id")
	var in usecase.UpdateWarehouseInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	wh, err := h.Inventory.UpdateWarehouse(c.Context(), accountID, id, in)
	if err != nil {
		if errors.Is(err, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, err)
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(wh)
}

func (h *Handler) updateWarehouseAnousithOrigin(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	var in struct {
		BranchID *string `json:"branchId"`
	}
	if len(c.Body()) > 1024 || c.Bind().JSON(&in) != nil || in.BranchID == nil || len(*in.BranchID) > 100 {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid origin branch"})
	}
	wh, err := h.Inventory.UpdateAnousithOrigin(c.Context(), accountID, c.Params("id"), *in.BranchID)
	if err != nil {
		if errors.Is(err, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, err)
		}
		return c.Status(400).JSON(fiber.Map{"error": "Warehouse or carrier branch not available"})
	}
	return c.JSON(wh)
}

func (h *Handler) deleteWarehouse(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	id := c.Params("id")
	if err := h.Inventory.DeleteWarehouse(c.Context(), accountID, id); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

func (h *Handler) getProductStocks(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	productID := c.Params("id")
	stocks, err := h.Inventory.GetProductStocks(c.Context(), accountID, productID)
	if err != nil {
		if errors.Is(err, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, err)
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"items": stocks})
}

func (h *Handler) setProductStock(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	productID := c.Params("id")
	var in usecase.SetStockInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if in.WarehouseID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "warehouseId is required"})
	}
	err := h.Inventory.SetProductStock(c.Context(), accountID, productID, in.WarehouseID, in.Quantity, in.AlertThreshold)
	if err != nil {
		if errors.Is(err, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, err)
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *Handler) stockHistory(c fiber.Ctx) error {
	rows, e := h.Inventory.StockHistory(c.Context(), c.Locals("accountID").(string), c.Params("id"))
	if e != nil {
		if errors.Is(e, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, e)
		}
		return c.SendStatus(500)
	}
	return c.JSON(fiber.Map{"items": rows})
}
func (h *Handler) adjustStock(c fiber.Ctx) error {
	var in usecase.StockAdjustment
	if c.Bind().JSON(&in) != nil {
		return c.SendStatus(400)
	}
	if e := h.Inventory.AdjustStock(c.Context(), c.Locals("accountID").(string), c.Params("id"), userID(c), in); e != nil {
		if errors.Is(e, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, e)
		}
		return c.Status(400).JSON(fiber.Map{"error": fiber.Map{"message": e.Error()}})
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *Handler) locationStocks(c fiber.Ctx) error {
	rows, e := h.Inventory.LocationStocks(c.Context(), c.Locals("accountID").(string), c.Params("id"))
	if e != nil {
		if errors.Is(e, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, e)
		}
		return c.Status(400).JSON(fiber.Map{"error": fiber.Map{"message": "Stock location unavailable"}})
	}
	return c.JSON(fiber.Map{"items": rows})
}

func (h *Handler) holdStock(c fiber.Ctx) error {
	var in usecase.StockHoldInput
	if c.Bind().JSON(&in) != nil {
		return c.SendStatus(400)
	}
	row, e := h.Inventory.HoldStock(c.Context(), c.Locals("accountID").(string), userID(c), in)
	if e != nil {
		if errors.Is(e, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, e)
		}
		if errors.Is(e, usecase.ErrStockHeld) || errors.Is(e, usecase.ErrReservation) {
			return c.Status(409).JSON(fiber.Map{"error": e.Error()})
		}
		return c.SendStatus(500)
	}
	return c.Status(201).JSON(row)
}
func (h *Handler) releaseStock(c fiber.Ctx) error {
	e := h.Inventory.ReleaseStock(c.Context(), c.Locals("accountID").(string), userID(c), c.Params("id"))
	if e != nil {
		if errors.Is(e, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, e)
		}
		if errors.Is(e, usecase.ErrReservation) {
			return c.SendStatus(404)
		}
		return c.SendStatus(500)
	}
	return c.SendStatus(204)
}
