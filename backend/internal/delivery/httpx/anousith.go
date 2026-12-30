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

type merchantOperation func(context.Context, fiber.Ctx, string) (any, error)

var invalidCarrierRequest = errors.New("invalid shipping request")

func (h *Handler) merchantHandler(run merchantOperation) fiber.Handler {
	return func(c fiber.Ctx) error {
		c.Set("Cache-Control", "private, no-store")
		if h.anousith == nil {
			return c.SendStatus(503)
		}
		account, ok := c.Locals("accountID").(string)
		if !ok || account == "" {
			return c.SendStatus(403)
		}
		ctx, cancel := context.WithTimeout(c.Context(), 25*time.Second)
		defer cancel()
		response, e := run(ctx, c, account)
		if errors.Is(e, invalidCarrierRequest) {
			return c.SendStatus(400)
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

}
func (h *Handler) merchantStatus(ctx context.Context, _ fiber.Ctx, a string) (any, error) {
	return h.anousith.Status(ctx, a)
}
func (h *Handler) merchantDisconnect(ctx context.Context, _ fiber.Ctx, a string) (any, error) {
	return usecase.ConnectionStatus{State: "disconnected"}, h.anousith.Disconnect(ctx, a)
}
func (h *Handler) merchantLogin(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	var input struct{ Workspace, Username, Password string }
	if len(c.Body()) > 4096 || c.Bind().JSON(&input) != nil || input.Workspace != a {
		return nil, invalidCarrierRequest
	}
	return h.anousith.Connect(ctx, a, input.Username, input.Password)
}
func (h *Handler) merchantTracking(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	var input struct {
		Workspace, Tracking         string
		BranchID, CarrierCategoryID *string
	}
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil || len(c.Body()) > 4096 || c.Bind().JSON(&input) != nil || input.Workspace != a {
		return nil, invalidCarrierRequest
	}
	return h.anousith.SyncSelection(ctx, a, id, input.Tracking, input.BranchID, input.CarrierCategoryID)
}
func (h *Handler) merchantParcels(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	zone, err := time.LoadLocation("Asia/Vientiane")
	if err != nil {
		zone = time.FixedZone("ICT", 7*3600)
	}
	date, err := time.ParseInLocation(time.DateOnly, c.Query("date"), zone)
	if err != nil {
		return nil, invalidCarrierRequest
	}
	return h.anousith.Requested(ctx, a, date)
}
func (h *Handler) merchantDirectory(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	refresh := c.Query("refresh", "0")
	if refresh != "0" && refresh != "1" {
		return nil, invalidCarrierRequest
	}
	return h.anousith.Directory(ctx, a, refresh == "1")
}
func (h *Handler) merchantVerification(ctx context.Context, _ fiber.Ctx, a string) (any, error) {
	verified, err := h.anousith.Verified(ctx, a)
	return fiber.Map{"verified": verified}, err
}
