package httpx

import (
	"errors"
	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
)

func (h *Handler) WithOrderPush(p *usecase.OrderPush) *Handler { h.OrderPush = p; return h }
func (h *Handler) orderPushKey(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"configured": h.OrderPush.Enabled(), "publicKey": h.OrderPush.PublicKey()})
}
func (h *Handler) orderPushSubscribe(c fiber.Ctx) error {
	if !h.OrderPush.Enabled() {
		return fail(c, 503, "push_unavailable", "Web Push is not configured.")
	}
	var body usecase.PushSubscriptionInput
	if e := c.Bind().JSON(&body); e != nil {
		return fail(c, 400, "invalid_subscription", "Invalid browser push subscription.")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	e := h.OrderPush.Register(ctx, c.Locals("accountID").(string), userID(c), body)
	if errors.Is(e, usecase.ErrWarehouseScopeDenied) {
		return warehouseScopeError(c, e)
	}
	if errors.Is(e, usecase.ErrPushSubscription) {
		return fail(c, 400, "invalid_subscription", "Invalid browser push subscription.")
	}
	if e != nil {
		return fail(c, 500, "push_error", "Could not save notification subscription.")
	}
	return c.JSON(fiber.Map{"subscribed": true})
}
func (h *Handler) orderPushRevoke(c fiber.Ctx) error {
	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if e := c.Bind().JSON(&body); e != nil {
		return fail(c, 400, "invalid_subscription", "Invalid browser push subscription.")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	e := h.OrderPush.Revoke(ctx, c.Locals("accountID").(string), userID(c), body.Endpoint)
	if errors.Is(e, usecase.ErrPushSubscription) {
		return fail(c, 400, "invalid_subscription", "Invalid browser push subscription.")
	}
	if e != nil {
		return fail(c, 500, "push_error", "Could not remove notification subscription.")
	}
	return c.JSON(fiber.Map{"subscribed": false})
}

// A lightweight read-only attention count; independent of Web Push configuration.
func (h *Handler) orderFollowupCounts(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	ctx, cancel := requestContext(c)
	defer cancel()
	counts, e := h.Orders.CarrierFollowupCounts(ctx, c.Locals("accountID").(string))
	if errors.Is(e, usecase.ErrWarehouseScopeDenied) {
		return warehouseScopeError(c, e)
	}
	if e != nil {
		return fail(c, 503, "followups_unavailable", "Could not check COD follow-ups.")
	}
	return c.JSON(counts)
}
