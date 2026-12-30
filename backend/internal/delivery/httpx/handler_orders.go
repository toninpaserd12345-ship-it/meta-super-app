package httpx

import (
	"encoding/json"
	"errors"
	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/usecase"
	"strconv"
)

func (h *Handler) listOrders(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	status := c.Query("status", "")
	orders, err := h.Orders.ListOrders(c.Context(), accountID, status)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if accountCan(c, "analytics:read") {
		return c.JSON(fiber.Map{"items": orders})
	}
	safe := make([]any, 0, len(orders))
	for _, o := range orders {
		safe = append(safe, operationalOrder(&o))
	}
	return c.JSON(fiber.Map{"items": safe})
}

func (h *Handler) getOrder(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	id := c.Params("id")
	order, err := h.Orders.GetOrder(c.Context(), accountID, id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Order not found"})
	}
	return c.JSON(orderForRole(c, order))
}

func (h *Handler) createOrder(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	var in usecase.CreateOrderInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if c.Locals("accountMembership") != nil && !accountCan(c, domain.ClaimPagesConnect) && (in.Key == "" || in.PageID != "" || in.SenderID != "" || in.LeadID != "") {
		return fail(c, 403, "permission_denied", "Use POS or confirmed manual checkout.")
	}
	in.CreatorID = userID(c)
	if in.CreatorID == "" {
		return c.SendStatus(401)
	}
	order, err := h.Orders.CreateOrder(c.Context(), accountID, in)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(orderForRole(c, order))
}

func (h *Handler) updateOrderStatus(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	id := c.Params("id")
	var in usecase.UpdateOrderStatusInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	order, err := h.Orders.UpdateOrderStatus(c.Context(), accountID, id, in)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(orderForRole(c, order))
}

func (h *Handler) deleteOrder(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	id := c.Params("id")
	if err := h.Orders.DeleteOrder(c.Context(), accountID, id); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

func (h *Handler) saveSpend(c fiber.Ctx) error {
	var s database.SpendSnapshot
	if c.Bind().JSON(&s) != nil || h.Orders.SaveSpend(c.Context(), c.Locals("accountID").(string), s) != nil {
		return c.SendStatus(400)
	}
	return c.SendStatus(204)
}

// Preserve receipt/fulfillment fields but suppress private cost and profit details
// for members whose existing claims allow operational orders only.
func orderForRole(c fiber.Ctx, o *database.OrderModel) any {
	if accountCan(c, "analytics:read") || c.Locals("accountMembership") == nil {
		return o
	}
	return operationalOrder(o)
}
func operationalOrder(o *database.OrderModel) map[string]any {
	raw, _ := json.Marshal(o)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	for _, key := range []string{"costKnown", "productCost", "packagingCost", "storeShippingCost", "totalVariableCost", "netProfitBeforeAds", "actualShipping", "fees", "returnFee"} {
		delete(out, key)
	}
	if items, ok := out["items"].([]any); ok {
		for _, row := range items {
			if item, ok := row.(map[string]any); ok {
				delete(item, "product")
				delete(item, "costPrice")
				delete(item, "totalCost")
			}
		}
	}
	return out
}

func (h *Handler) customerHistory(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	// A POST or unrelated workspace must not be able to search this directory.
	offset, e := strconv.Atoi(c.Query("offset", "0"))
	if e != nil {
		return c.SendStatus(400)
	}
	result, e := h.Orders.CustomerHistory(c.Context(), c.Locals("accountID").(string), c.Query("phone"), offset)
	if errors.Is(e, usecase.ErrHistoryPhone) {
		return fail(c, 400, "history_phone", "Enter a complete phone number.")
	}
	if e != nil {
		return fail(c, 500, "history_unavailable", "Could not load customer history.")
	}
	out := fiber.Map{"orders": result.Orders, "total": result.Total}
	if h.anousith != nil && accountCan(c, "settings:update") {
		if list, err := h.anousith.CustomerCarrierHistory(c.Context(), c.Locals("accountID").(string), c.Query("phone")); err == nil {
			out["carrier"] = list
		}
	}
	return c.JSON(out)
}
