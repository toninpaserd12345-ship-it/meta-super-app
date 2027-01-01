package httpx

import (
	"errors"
	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
)

func (h *Handler) WithProductShares(s *usecase.ProductShares) *Handler { h.ProductShares = s; return h }
func shareError(c fiber.Ctx, e error) error {
	switch {
	case errors.Is(e, usecase.ErrShareUnavailable):
		return fail(c, 404, "share_unavailable", "Product share unavailable")
	case errors.Is(e, usecase.ErrShareInvalid):
		return fail(c, 400, "share_invalid", "Check public product details")
	case errors.Is(e, usecase.ErrShareConflict):
		return fail(c, 409, "share_conflict", "Sharing changed; reload")
	default:
		return fail(c, 503, "share_unavailable", "Sharing temporarily unavailable")
	}
}
func (h *Handler) productShare(c fiber.Ctx) error {
	if h.ProductShares == nil {
		return c.SendStatus(503)
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	a, p := c.Locals("accountID").(string), c.Params("id")
	if c.Method() == "GET" {
		state, e := h.ProductShares.State(ctx, a, p)
		if e != nil {
			return shareError(c, e)
		}
		return c.JSON(state)
	}
	var input usecase.ProductShareInput
	if err := c.Bind().JSON(&input); err != nil {
		return shareError(c, usecase.ErrShareInvalid)
	}
	state, e := h.ProductShares.Publish(ctx, a, p, input)
	if e != nil {
		return shareError(c, e)
	}
	return c.JSON(state)
}
func (h *Handler) revokeProductShare(c fiber.Ctx) error {
	if h.ProductShares == nil {
		return c.SendStatus(503)
	}
	var in struct {
		Token string `json:"token"`
	}
	if c.Bind().JSON(&in) != nil || len(in.Token) != 64 {
		return shareError(c, usecase.ErrShareInvalid)
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	if e := h.ProductShares.Revoke(ctx, c.Locals("accountID").(string), c.Params("id"), in.Token); e != nil {
		return shareError(c, e)
	}
	return c.JSON(fiber.Map{"active": false})
}
func (h *Handler) viewProductShare(c fiber.Ctx) error {
	c.Set("Cache-Control", "no-store")
	c.Set("Referrer-Policy", "no-referrer")
	c.Set("X-Robots-Tag", "noindex, nofollow")
	if h.ProductShares == nil {
		return c.SendStatus(503)
	}
	var in struct {
		Token string `json:"token"`
	}
	if c.Bind().JSON(&in) != nil {
		return c.SendStatus(404)
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	d, e := h.ProductShares.View(ctx, in.Token)
	if e != nil {
		return shareError(c, e)
	}
	return c.JSON(d)
}
