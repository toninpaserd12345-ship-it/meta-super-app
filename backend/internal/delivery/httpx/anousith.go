package httpx

import (
	"context"
	"errors"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	carrier "github.com/meta-super-app/backend/internal/infrastructure/anousith"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/gorm"
	"strconv"
	"time"
)

func (h *Handler) WithAnousith(service *usecase.Anousith) *Handler { h.anousith = service; return h }
func (h *Handler) carrierAction(c fiber.Ctx) error {
	if h.anousith == nil {
		return c.SendStatus(503)
	}
	a := c.Locals("accountID").(string)
	ctx, cancel := context.WithTimeout(c.Context(), 25*time.Second)
	defer cancel()
	var response any
	var e error
	switch c.Method() {
	case "GET":
		if c.Path() == "/api/v1/anousith/requested" {
			zone, err := time.LoadLocation("Asia/Vientiane")
			if err != nil {
				zone = time.FixedZone("ICT", 7*3600)
			}
			date, err := time.ParseInLocation(time.DateOnly, c.Query("date"), zone)
			if err != nil {
				return c.SendStatus(400)
			}
			response, e = h.anousith.Requested(ctx, a, date)
			break
		}
		if c.Path() == "/api/v1/anousith/verification" {
			var verified bool
			verified, e = h.anousith.Verified(ctx, a)
			response = fiber.Map{"verified": verified}
			break
		}
		if c.Path() == "/api/v1/anousith/branches" {
			refresh := c.Query("refresh", "0")
			if refresh != "0" && refresh != "1" {
				return c.SendStatus(400)
			}
			response, e = h.anousith.Directory(ctx, a, refresh == "1")
			break
		}
		response, e = h.anousith.Status(ctx, a)
	case "DELETE":
		e = h.anousith.Disconnect(ctx, a)
		response = usecase.ConnectionStatus{State: "disconnected"}
	case "POST":
		var input struct {
			Workspace, Username, Password, Tracking string
			BranchID, CarrierCategoryID             *string
		}
		if len(c.Body()) > 4096 || c.Bind().JSON(&input) != nil || input.Workspace != a {
			return c.SendStatus(400)
		}
		if id := c.Params("id"); id != "" {
			if _, err := uuid.Parse(id); err != nil {
				return c.SendStatus(400)
			}
			response, e = h.anousith.SyncSelection(ctx, a, id, input.Tracking, input.BranchID, input.CarrierCategoryID)
		} else {
			response, e = h.anousith.Connect(ctx, a, input.Username, input.Password)
		}
	}
	var limited *carrier.RateLimit
	switch {
	case errors.As(e, &limited):
		if !limited.Until.IsZero() {
			c.Set("Retry-After", strconv.Itoa(max(1, int(time.Until(limited.Until).Seconds())+1)))
		}
		return fail(c, 429, "carrier_limit", "Anousith rate limit. Try again later.")
	case e == nil:
		return c.JSON(response)
	case errors.Is(e, carrier.Unauthorized):
		return fail(c, 422, "reconnect", "Check merchant credentials and reconnect.")
	case errors.Is(e, carrier.Missing):
		return fail(c, 404, "unverified", "No matching merchant bill in the recent tracking window.")
	case errors.Is(e, gorm.ErrRecordNotFound):
		return c.SendStatus(404)
	case errors.Is(e, usecase.ErrShipmentConflict):
		return fail(c, 409, "conflict", "Check the linked merchant, tracking number and order status.")
	case c.Method() == "POST" && c.Params("id") == "":
		if errors.Is(e, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fail(c, 504, "login_timeout", "Login timed out. Check workspace connection status before retrying.")
		}
		code := "login_unavailable"
		switch {
		case errors.Is(e, usecase.ErrAnousithSession):
			code = "login_session"
		case errors.Is(e, carrier.LoginTransport):
			code = "login_transport"
		case errors.Is(e, carrier.LoginHTTP):
			code = "login_http"
		case errors.Is(e, carrier.LoginGraphQL):
			code = "login_graphql"
		case errors.Is(e, carrier.Unavailable):
			code = "login_response"
		}
		return fail(c, 503, code, "Login unavailable. Check workspace connection status before retrying.")
	default:
		return fail(c, 502, "unavailable", "Anousith unavailable. Existing shipment details were preserved.")
	}
}
