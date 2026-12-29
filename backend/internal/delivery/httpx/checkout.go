package httpx

import (
	"encoding/json"
	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/usecase"
	"net/url"
	"os"
	"strings"
)

func (h *Handler) invite(c fiber.Ctx) error {
	var input struct {
		Lead, Warehouse string
		Send            bool
	}
	if c.Bind().JSON(&input) != nil {
		return c.SendStatus(400)
	}
	var sender usecase.CheckoutSender
	origin := os.Getenv("PACKDEE_CHECKOUT_ORIGIN")
	if input.Send {
		parsed, e := url.Parse(origin)
		if os.Getenv("PACKDEE_CHECKOUT_SEND") != "enabled" || e != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Path != "" {
			return c.SendStatus(403)
		}
		sender = h.meta
	}
	inv, e := h.Orders.Invite(c.Context(), c.Locals("accountID").(string), input.Lead, input.Warehouse, sender, origin, userID(c))
	if e != nil {
		return c.SendStatus(409)
	}
	return c.JSON(fiber.Map{"token": inv.Token, "expires": inv.Expires})
}
func (h *Handler) checkout(c fiber.Ctx) error {
	token := c.Params("token")
	if c.Method() == "POST" {
		var input usecase.Confirmation
		if c.Bind().JSON(&input) != nil {
			return c.SendStatus(400)
		}
		status, e := h.Orders.Confirm(c.Context(), token, input)
		if e != nil {
			return c.SendStatus(409)
		}
		return c.JSON(fiber.Map{"status": status})
	}
	_, p, e := h.Orders.Offer(c.Context(), token)
	if e != nil {
		return c.SendStatus(404)
	}
	type option struct {
		Color, Size string
		Price       *float64
		Quantity    int
	}
	var options []option
	if p.Variants != "" && json.Unmarshal([]byte(p.Variants), &options) != nil {
		return c.SendStatus(409)
	}
	if len(options) == 0 {
		for _, color := range strings.Split(p.Colors, ",") {
			for _, size := range strings.Split(p.Sizes, ",") {
				options = append(options, option{strings.TrimSpace(color), strings.TrimSpace(size), p.SalePrice, 100})
			}
		}
	}
	valid := []option{}
	for _, v := range options {
		if v.Price == nil {
			v.Price = p.SalePrice
		}
		if v.Quantity > 0 && v.Price != nil && *v.Price > 0 {
			valid = append(valid, v)
		}
	}
	if p.Currency == "" {
		p.Currency = "LAK"
	}
	return c.JSON(fiber.Map{"name": p.Name, "currency": p.Currency, "options": valid})
}
