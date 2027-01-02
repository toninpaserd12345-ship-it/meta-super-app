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

func (h *Handler) WithShipmentBooking(name string, service usecase.ShipmentBookingAdapter) *Handler {
	if h.bookings == nil {
		h.bookings = make(usecase.ShipmentBookings)
	}
	if service != nil {
		h.bookings[name] = service
	}
	return h
}
func (h *Handler) WithAnousith(service *usecase.Anousith) *Handler {
	h.anousith = service
	if service != nil {
		h.WithShipmentBooking("Anousith Express", service)
	}
	return h
}

type merchantOperation func(context.Context, fiber.Ctx, string) (any, error)

var invalidCarrierRequest = errors.New("invalid shipping request")
var externalHistoryReadOnly = errors.New("external carrier history is read only")

func (h *Handler) merchantHandler(run merchantOperation) fiber.Handler {
	return h.carrierHandler(run, func() bool { return h.anousith != nil })
}
func (h *Handler) carrierHandler(run merchantOperation, enabled func() bool) fiber.Handler {
	return func(c fiber.Ctx) error {
		c.Set("Cache-Control", "private, no-store")
		if !enabled() {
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
		var inbox *carrier.InboxFailure
		switch {
		case errors.As(e, &limited):
			if !limited.Until.IsZero() {
				c.Set("Retry-After", strconv.Itoa(max(1, int(time.Until(limited.Until).Seconds())+1)))
			}
			return fail(c, 429, "carrier_limit", "Carrier rate limit. Try again later.")
		case e == nil:
			return c.JSON(response)
		case errors.Is(e, carrier.Unauthorized):
			return fail(c, 422, "reconnect", "Check merchant credentials and reconnect.")
		case errors.Is(e, carrier.DirectionUnverified):
			return fail(c, 422, "carrier_direction_unverified", "Carrier completion direction is unverified. Original order status is preserved.")
		case errors.Is(e, carrier.Missing):
			return fail(c, 404, "unverified", "No matching merchant bill in the recent tracking window.")
		case errors.As(e, &inbox):
			// Use Failed Dependency for a structured carrier failure. A proxy/CDN may replace 502 bodies with a generic HTML gateway page.
			return fail(c, 424, inbox.Code(), "Carrier bill retrieval failed. Last complete snapshot is preserved.")
		case errors.Is(e, gorm.ErrRecordNotFound):
			return c.SendStatus(404)
		case errors.Is(e, usecase.ErrCarrierUnsupported):
			return fail(c, 422, "carrier_unsupported", "This carrier requires manual booking.")
		case errors.Is(e, usecase.ErrCarrierDraft):
			return fail(c, 400, "shipment_draft", "Check the shipment draft, carrier category, dimensions and COD.")
		case errors.Is(e, usecase.ErrCarrierCOD):
			return fail(c, 422, "carrier_cod", "Verify the Anousith COD account.")
		case errors.Is(e, usecase.ErrRedispatch):
			return fail(c, 409, "redispatch_evidence", "Check the original carrier bill, refresh carrier history and verify the selected tracking and quantities.")
		case errors.Is(e, externalHistoryReadOnly):
			return fail(c, 409, "external_history_read_only", "External carrier bills are view-only history.")
		case errors.Is(e, usecase.ErrCODConfirmationConflict):
			return fail(c, 409, "cod_confirmation_conflict", "The carrier statement changed or is already being confirmed. Reload it before acting.")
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
			return fail(c, 502, "unavailable", "Carrier unavailable. Existing shipment details were preserved.")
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

func (h *Handler) merchantCreate(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	var input struct {
		Workspace string
		Confirm   bool
		CheckOnly bool
	}
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil || len(c.Body()) > 1024 || c.Bind().JSON(&input) != nil || input.Workspace != a || !input.Confirm {
		return nil, invalidCarrierRequest
	}
	order, err := h.Orders.GetOrder(ctx, a, id)
	if err != nil {
		return nil, err
	}
	return h.bookings.Book(ctx, *order, input.CheckOnly)
}

func (h *Handler) merchantFinanceReport(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	zone := time.FixedZone("ICT", 7*3600)
	from, e := time.ParseInLocation(time.DateOnly, c.Query("from"), zone)
	if e != nil {
		return nil, invalidCarrierRequest
	}
	through, e := time.ParseInLocation(time.DateOnly, c.Query("through"), zone)
	if e != nil || through.Before(from) || through.After(from.AddDate(0, 0, 30)) || through.Format(time.DateOnly) > time.Now().In(zone).Format(time.DateOnly) {
		return nil, invalidCarrierRequest
	}
	if mode := c.Query("summaryOnly"); mode != "" && mode != "true" && mode != "false" {
		return nil, invalidCarrierRequest
	}
	return h.anousith.FinanceReport(ctx, a, from, through, c.Query("summaryOnly") == "true")
}

func (h *Handler) merchantCODConfirm(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	var input struct {
		Workspace string                  `json:"workspace"`
		From      string                  `json:"from"`
		Through   string                  `json:"through"`
		Confirm   bool                    `json:"confirm"`
		Statement usecase.CODConfirmInput `json:"statement"`
	}
	id := c.Params("id")
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 || n > 9007199254740991 || strconv.FormatInt(n, 10) != id || len(c.Body()) > 4096 || c.Bind().JSON(&input) != nil || input.Workspace != a || !input.Confirm || userID(c) == "" {
		return nil, invalidCarrierRequest
	}
	zone := time.FixedZone("ICT", 7*3600)
	from, e := time.ParseInLocation(time.DateOnly, input.From, zone)
	through, e2 := time.ParseInLocation(time.DateOnly, input.Through, zone)
	if e != nil || e2 != nil || through.Before(from) || through.After(from.AddDate(0, 0, 30)) || through.Format(time.DateOnly) > time.Now().In(zone).Format(time.DateOnly) {
		return nil, invalidCarrierRequest
	}
	return h.anousith.ConfirmCarrierCOD(ctx, a, userID(c), id, from, through, input.Statement)
}

func (h *Handler) merchantCODEvidence(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	zone := time.FixedZone("ICT", 7*3600)
	from, e := time.ParseInLocation(time.DateOnly, c.Query("from"), zone)
	if e != nil {
		return nil, invalidCarrierRequest
	}
	through, e := time.ParseInLocation(time.DateOnly, c.Query("through"), zone)
	if e != nil || through.Before(from) || through.After(from.AddDate(0, 0, 30)) || through.Format(time.DateOnly) > time.Now().In(zone).Format(time.DateOnly) {
		return nil, invalidCarrierRequest
	}
	offset, e := strconv.Atoi(c.Query("offset", "0"))
	if e != nil || offset < 0 || offset > 100000 || offset%carrier.CODPageSize != 0 {
		return nil, invalidCarrierRequest
	}
	mode := c.Query("mode", "all")
	if mode != "all" && mode != "unconfirmed" && mode != "confirmed" && mode != "transferred" {
		return nil, invalidCarrierRequest
	}
	return h.anousith.CODEvidence(ctx, a, mode, c.Query("batchId"), from, through, offset)
}

func (h *Handler) merchantInbox(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	zone := time.FixedZone("ICT", 7*3600)
	from, e := time.ParseInLocation(time.DateOnly, c.Query("from"), zone)
	if e != nil {
		return nil, invalidCarrierRequest
	}
	through, e := time.ParseInLocation(time.DateOnly, c.Query("through"), zone)
	refresh := c.Query("refresh", "0")
	if e != nil || through.Before(from) || through.After(from.AddDate(0, 0, 30)) || through.Format(time.DateOnly) > time.Now().In(zone).Format(time.DateOnly) || (refresh != "0" && refresh != "1") {
		return nil, invalidCarrierRequest
	}
	return h.anousith.Inbox(ctx, a, from, through, refresh == "1")
}

func (h *Handler) merchantHistory(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	if c.Method() == "GET" && c.Query("register") == "1" {
		return h.anousith.CarrierRegister(ctx, a)
	}
	if c.Method() == "POST" {
		var in struct {
			Workspace string `json:"workspace"`
			usecase.HistoryStep
		}
		if len(c.Body()) > 1024 || c.Bind().JSON(&in) != nil || in.Workspace != a || in.Offset < 0 {
			return nil, invalidCarrierRequest
		}
		return h.anousith.HistoryStep(ctx, a, in.HistoryStep)
	}
	page, e := strconv.Atoi(c.Query("page", "1"))
	if e != nil || page < 1 || page > 201 || len(c.Query("search")) > 128 {
		return nil, invalidCarrierRequest
	}
	return h.anousith.History(ctx, a, c.Query("search"), c.Query("filter", "all"), page)
}

func (h *Handler) merchantLinkExternal(_ context.Context, _ fiber.Ctx, _ string) (any, error) {
	return nil, externalHistoryReadOnly
}
func (h *Handler) merchantAdoptExternal(_ context.Context, _ fiber.Ctx, _ string) (any, error) {
	return nil, externalHistoryReadOnly
}

func (h *Handler) merchantLegCosts(ctx context.Context, c fiber.Ctx, account string) (any, error) {
	id := c.Params("id")
	if _, e := uuid.Parse(id); e != nil {
		return nil, invalidCarrierRequest
	}
	return h.anousith.LegCosts(ctx, account, id)
}

func (h *Handler) merchantRedispatch(ctx context.Context, c fiber.Ctx, account string) (any, error) {
	id := c.Params("id")
	if _, err := uuid.Parse(id); err != nil {
		return nil, invalidCarrierRequest
	}
	if c.Method() == "GET" {
		return h.anousith.Redispatches(ctx, account, id)
	}
	var in usecase.RedispatchInput
	if len(c.Body()) > 32768 || c.Bind().JSON(&in) != nil {
		return nil, invalidCarrierRequest
	}
	return h.anousith.AssociateRedispatch(ctx, account, userID(c), id, in)
}
func (h *Handler) merchantRedispatchPreview(ctx context.Context, c fiber.Ctx, account string) (any, error) {
	id := c.Params("id")
	if _, e := uuid.Parse(id); e != nil {
		return nil, invalidCarrierRequest
	}
	return h.anousith.PreviewRedispatch(ctx, account, id, c.Query("tracking"))
}

func (h *Handler) merchantRefreshSelection(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	id := c.Params("id")
	if _, e := uuid.Parse(id); e != nil {
		return nil, invalidCarrierRequest
	}
	var in struct {
		Tracking string `json:"tracking"`
	}
	if len(c.Body()) > 2048 || c.Bind().JSON(&in) != nil {
		return nil, invalidCarrierRequest
	}
	if e := h.anousith.RefreshSelectedTracking(ctx, a, id, in.Tracking); e != nil {
		return nil, e
	}
	return fiber.Map{"refreshed": true}, nil
}
func (h *Handler) merchantRouteSync(ctx context.Context, c fiber.Ctx, a string) (any, error) {
	id := c.Params("id")
	if _, e := uuid.Parse(id); e != nil {
		return nil, invalidCarrierRequest
	}
	if c.Method() == "GET" {
		return h.anousith.PreviewRouteSync(ctx, a, id, c.Query("tracking"))
	}
	var in usecase.CarrierRouteInput
	if len(c.Body()) > 2048 || c.Bind().JSON(&in) != nil {
		return nil, invalidCarrierRequest
	}
	return h.anousith.ConfirmRouteSync(ctx, a, userID(c), id, in)
}
