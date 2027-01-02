package httpx

import (
	"encoding/json"
	"errors"
	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/usecase"
	"strconv"
	"strings"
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
	if c.Locals("accountMembership") != nil && !accountCan(c, domain.ClaimPagesConnect) && !accountCan(c, domain.ClaimChatSend) && (in.Key == "" || in.PageID != "" || in.SenderID != "" || in.LeadID != "") {
		return fail(c, 403, "permission_denied", "Use POS or confirmed manual checkout.")
	}
	if c.Locals("accountMembership") != nil && in.RememberOrigin && !accountCan(c, "settings:update") {
		return fail(c, 403, "permission_denied", "Only a workspace administrator may change the warehouse origin default.")
	}
	in.CreatorID = userID(c)
	if in.CreatorID == "" {
		return c.SendStatus(401)
	}
	order, err := h.Orders.CreateOrder(c.Context(), accountID, in)
	if err != nil {
		if errors.Is(err, usecase.ErrChatReviewChanged) {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "Customer chat changed. Review the latest messages.", "code": "chat_changed", "reason": "chat"})
		}
		if errors.Is(err, usecase.ErrChatReviewUnavailable) {
			return fail(c, fiber.StatusServiceUnavailable, "chat_review_unavailable", "Customer chat review could not be verified. Retry the same request.")
		}
		if errors.Is(err, usecase.ErrOrderOutcomeUnknown) {
			return fail(c, fiber.StatusServiceUnavailable, "order_outcome_unknown", "Order outcome unconfirmed. Retry the same request.")
		}
		if errors.Is(err, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, err)
		}
		if errors.Is(err, usecase.ErrReservation) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error(), "code": "reservation_unavailable"})
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error(), "code": "order_rejected", "reason": orderRejectionReason(err)})
	}
	return c.Status(fiber.StatusCreated).JSON(orderForRole(c, order))
}

// Return only known, non-sensitive correction categories to the UI.
func orderRejectionReason(err error) string {
	switch err.Error() {
	case "invalid Lao recipient phone", "invalid recipient phone", "invalid customer phone":
		return "phone"
	case "insufficient stock", "insufficient warehouse stock", "warehouse stock missing", "warehouse inactive", "product unavailable", "invalid quantity":
		return "stock"
	case "check price and currency", "use updated order checkout for variant products":
		return "price"
	case "ambiguous customer channel", "no matching customer in this workspace", "ambiguous customer; select a Page", "customer channel unavailable", "customer channel unavailable; select the correct Page or WhatsApp conversation", "lead mismatch":
		return "channel"
	case "pickup requires no carrier, COD or shipping fee", "destination default requires a verified customer and carrier branch", "origin requires a valid carrier branch", "Anousith tracking must be verified after order creation":
		return "delivery"
	case "invalid quick order", "invalid manual checkout", "invalid POS checkout", "invalid manual payment status":
		return "validate"
	}
	return "unknown"
}

// Packing is a narrow operation; it cannot update payment, stock or carrier-owned status.
func (h *Handler) updateOrderPacking(c fiber.Ctx) error {
	var in usecase.OrderPackingInput
	if c.Bind().JSON(&in) != nil {
		return c.SendStatus(400)
	}
	in.ActorID = userID(c)
	if in.ActorID == "" {
		return c.SendStatus(401)
	}
	order, err := h.Orders.UpdateOrderPacking(c.Context(), c.Locals("accountID").(string), c.Params("id"), in)
	if errors.Is(err, usecase.ErrWarehouseScopeDenied) {
		return warehouseScopeError(c, err)
	}
	if err != nil {
		return fail(c, 400, "packing_rejected", "Packing action unavailable or invalid.")
	}
	return c.JSON(orderForRole(c, order))
}

func (h *Handler) updateOrderStatus(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	id := c.Params("id")
	var in usecase.UpdateOrderStatusInput
	if err := c.Bind().JSON(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if in.FulfillmentStatus != nil && strings.TrimSpace(*in.FulfillmentStatus) == "cancelled" && !accountCan(c, "orders:delete") {
		return fail(c, 403, "order_cancel_forbidden", "You do not have permission to cancel this order.")
	}
	in.ActorID = userID(c)
	order, err := h.Orders.UpdateOrderStatus(c.Context(), accountID, id, in)
	if err != nil {
		if errors.Is(err, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, err)
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(orderForRole(c, order))
}

func (h *Handler) amendOrderItems(c fiber.Ctx) error {
	var in usecase.AmendOrderItemsInput
	if c.Bind().JSON(&in) != nil {
		return fail(c, 400, "items_invalid", "Invalid items.")
	}
	in.ActorID = userID(c)
	if in.ActorID == "" {
		return c.SendStatus(401)
	}
	order, err := h.Orders.AmendOrderItems(c.Context(), c.Locals("accountID").(string), c.Params("id"), in)
	switch {
	case errors.Is(err, usecase.ErrWarehouseScopeDenied):
		return warehouseScopeError(c, err)
	case errors.Is(err, usecase.ErrOrderRevision):
		return fail(c, 409, "order_revision", err.Error())
	case errors.Is(err, usecase.ErrItemsLocked):
		return fail(c, 409, "items_locked", err.Error())
	case errors.Is(err, usecase.ErrCancellationStockEvidence):
		return fail(c, 409, "stock_evidence", err.Error())
	case err != nil:
		return fail(c, 409, "items_invalid", "Unable to amend items. Check available stock and price.")
	}
	return c.JSON(orderForRole(c, order))
}

func (h *Handler) updateOrderRecipient(c fiber.Ctx) error {
	var in usecase.UpdateOrderRecipientInput
	if c.Bind().JSON(&in) != nil {
		return fail(c, 400, "recipient_invalid", "Invalid request.")
	}
	in.ActorID = userID(c)
	if in.ActorID == "" {
		return c.SendStatus(401)
	}
	order, err := h.Orders.UpdateOrderRecipient(c.Context(), c.Locals("accountID").(string), c.Params("id"), in)
	switch {
	case errors.Is(err, usecase.ErrWarehouseScopeDenied):
		return warehouseScopeError(c, err)
	case errors.Is(err, usecase.ErrRecipientInvalid):
		return fail(c, 400, "recipient_invalid", err.Error())
	case errors.Is(err, usecase.ErrRecipientLocked):
		return fail(c, 409, "recipient_locked", err.Error())
	case errors.Is(err, usecase.ErrOrderRevision):
		return fail(c, 409, "order_revision", err.Error())
	case err != nil:
		return fail(c, 409, "recipient_unavailable", "Unable to amend recipient; refresh order.")
	}
	return c.JSON(orderForRole(c, order))
}

func (h *Handler) cancelOrder(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	cancelled := "cancelled"
	order, err := h.Orders.UpdateOrderStatus(c.Context(), accountID, c.Params("id"), usecase.UpdateOrderStatusInput{ActorID: userID(c), FulfillmentStatus: &cancelled})
	if errors.Is(err, usecase.ErrWarehouseScopeDenied) {
		return warehouseScopeError(c, err)
	}
	if err != nil {
		code := "order_cancel_rejected"
		switch {
		case errors.Is(err, usecase.ErrCancellationStockEvidence):
			code = "order_stock_evidence_missing"
		case errors.Is(err, usecase.ErrCancellationHandoff):
			code = "order_already_handed_off"
		case errors.Is(err, usecase.ErrCancellationCarrier):
			code = "order_carrier_exists"
		case errors.Is(err, usecase.ErrRemittanceConflict):
			code = "order_cod_recorded"
		}
		return fail(c, 409, code, err.Error())
	}
	return c.JSON(orderForRole(c, order))
}

func (h *Handler) deleteOrder(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	id := c.Params("id")
	if err := h.Orders.DeleteOrder(c.Context(), accountID, id); err != nil {
		if errors.Is(err, usecase.ErrOrderDeletionRequiresCancellation) {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": fiber.Map{"code": "order_requires_cancellation", "message": err.Error()}})
		}
		if errors.Is(err, usecase.ErrWarehouseScopeDenied) {
			return warehouseScopeError(c, err)
		}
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
	result, e := h.Orders.CustomerHistory(c.Context(), c.Locals("accountID").(string), c.Query("phone"), offset, accountCan(c, "analytics:read"))
	if errors.Is(e, usecase.ErrHistoryPhone) {
		return fail(c, 400, "history_phone", "Enter a complete phone number.")
	}
	if e != nil {
		return fail(c, 500, "history_unavailable", "Could not load customer history.")
	}
	out := fiber.Map{"orders": result.Orders, "total": result.Total, "summary": result.Summary}
	if !result.WarehouseRestricted && h.anousith != nil && accountCan(c, "settings:update") {
		if list, err := h.anousith.CustomerCarrierHistory(c.Context(), c.Locals("accountID").(string), c.Query("phone")); err == nil {
			out["carrier"] = list
		}
	}
	return c.JSON(out)
}

func (h *Handler) listCODAdvances(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	rows, e := h.Orders.ListCODAdvances(c.Context(), c.Locals("accountID").(string))
	if e != nil {
		return fail(c, 500, "advance_unavailable", "Unable to load advance ledger.")
	}
	return c.JSON(fiber.Map{"items": rows})
}
func (h *Handler) recordCODAdvance(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	var input usecase.CODAdvanceInput
	if len(c.Body()) > 50000 || c.Bind().JSON(&input) != nil {
		return c.SendStatus(400)
	}
	row, e := h.Orders.RecordCODAdvance(c.Context(), c.Locals("accountID").(string), userID(c), input)
	if errors.Is(e, usecase.ErrRemittance) {
		return fail(c, 400, "advance_invalid", "Check actual payment evidence.")
	}
	if errors.Is(e, usecase.ErrClosedCashDate) {
		return fail(c, 409, "cash_date_closed", "Cash date already closed.")
	}
	if errors.Is(e, usecase.ErrRemittanceConflict) {
		return fail(c, 409, "advance_conflict", "Advance or carrier evidence conflicts.")
	}
	if e != nil {
		return fail(c, 500, "advance_unavailable", "Unable to record advance.")
	}
	return c.JSON(row)
}

func (h *Handler) listCODRemittances(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	rows, e := h.Orders.ListCODRemittances(c.Context(), c.Locals("accountID").(string))
	if e != nil {
		return fail(c, 500, "remittance_unavailable", "Unable to load remittance ledger.")
	}
	return c.JSON(fiber.Map{"items": rows})
}
func (h *Handler) recordCODRemittance(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	var input usecase.CODRemittanceInput
	if len(c.Body()) > 50000 || c.Bind().JSON(&input) != nil {
		return c.SendStatus(400)
	}
	batch, e := h.Orders.RecordCODRemittance(c.Context(), c.Locals("accountID").(string), userID(c), input)
	if errors.Is(e, usecase.ErrRemittance) {
		return fail(c, 400, "remittance_invalid", "Check evidence and reconcile net amount.")
	}
	if errors.Is(e, usecase.ErrClosedCashDate) {
		return fail(c, 409, "cash_date_closed", "Cash date already closed.")
	}
	if errors.Is(e, usecase.ErrRemittanceConflict) {
		return fail(c, 409, "remittance_conflict", "Receipt or order conflicts with recorded evidence.")
	}
	if e != nil {
		return fail(c, 500, "remittance_unavailable", "Unable to record remittance.")
	}
	return c.JSON(batch)
}

func (h *Handler) listReturnInspections(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	list, e := h.Orders.ListReturnInspections(c.Context(), c.Locals("accountID").(string))
	if e != nil {
		return fail(c, 500, "returns_unavailable", "Unable to load return inspections.")
	}
	return c.JSON(fiber.Map{"items": list})
}
func (h *Handler) inspectReturn(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	var input usecase.ReturnInspectionInput
	if len(c.Body()) > 50000 || c.Bind().JSON(&input) != nil {
		return c.SendStatus(400)
	}
	result, e := h.Orders.InspectReturn(c.Context(), c.Locals("accountID").(string), userID(c), c.Params("id"), input)
	if errors.Is(e, usecase.ErrWarehouseScopeDenied) {
		return warehouseScopeError(c, e)
	}
	if errors.Is(e, usecase.ErrReturnInspection) {
		return fail(c, 409, "return_conflict", "Return not eligible or inspected quantities exceed original order.")
	}
	if e != nil {
		return fail(c, 500, "returns_unavailable", "Unable to record return inspection.")
	}
	return c.JSON(result)
}

func (h *Handler) cashOverview(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	result, e := h.Orders.CashOverview(c.Context(), c.Locals("accountID").(string), c.Query("from"), c.Query("through"))
	if errors.Is(e, usecase.ErrMoneyEvidence) {
		return c.SendStatus(400)
	}
	if e != nil {
		return fail(c, 500, "cash_unavailable", "Cash ledger is unavailable.")
	}
	return c.JSON(result)
}
func (h *Handler) recordMoney(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	var input usecase.MoneyInput
	if len(c.Body()) > 8192 || c.Bind().JSON(&input) != nil {
		return c.SendStatus(400)
	}
	row, e := h.Orders.RecordMoney(c.Context(), c.Locals("accountID").(string), userID(c), input)
	if errors.Is(e, usecase.ErrMoneyEvidence) {
		return fail(c, 400, "cash_invalid", "Verify the evidence, date and amount.")
	}
	if errors.Is(e, usecase.ErrClosedCashDate) {
		return fail(c, 409, "cash_date_closed", "Cash date already closed.")
	}
	if errors.Is(e, usecase.ErrMoneyConflict) {
		return fail(c, 409, "cash_conflict", "Evidence conflicts with the order or a prior receipt.")
	}
	if e != nil {
		return fail(c, 500, "cash_unavailable", "Cash ledger is unavailable.")
	}
	return c.JSON(row)
}

func (h *Handler) staffPerformance(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	result, e := h.Orders.StaffPerformance(c.Context(), c.Locals("accountID").(string), c.Query("from"), c.Query("through"))
	if errors.Is(e, usecase.ErrCommission) {
		return c.SendStatus(400)
	}
	if e != nil {
		return fail(c, 500, "staff_report_unavailable", "Staff report unavailable.")
	}
	return c.JSON(result)
}
func (h *Handler) staffCommission(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	var in struct {
		StaffID string
		BPS     *int
	}
	if len(c.Body()) > 4096 || c.Bind().JSON(&in) != nil || in.BPS == nil {
		return c.SendStatus(400)
	}
	result, e := h.Orders.SetStaffRate(c.Context(), c.Locals("accountID").(string), userID(c), in.StaffID, *in.BPS)
	if errors.Is(e, usecase.ErrCommission) {
		return c.SendStatus(400)
	}
	if e != nil {
		return fail(c, 500, "staff_rate_unavailable", "Commission setting unavailable.")
	}
	return c.JSON(result)
}

func (h *Handler) customerOverview(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	result, e := h.Orders.CustomerOverview(c.Context(), c.Locals("accountID").(string), c.Query("from"), c.Query("through"), accountCan(c, "analytics:read"))
	if errors.Is(e, usecase.ErrHistoryPhone) {
		return c.SendStatus(400)
	}
	if e != nil {
		return fail(c, 500, "customers_unavailable", "Customer summary unavailable.")
	}
	return c.JSON(result)
}

func (h *Handler) listCashCloses(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	result, e := h.Orders.ListCashCloses(c.Context(), c.Locals("accountID").(string))
	if e != nil {
		return c.SendStatus(500)
	}
	return c.JSON(fiber.Map{"items": result})
}
func (h *Handler) closeCashDay(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	var input usecase.CloseDayInput
	if len(c.Body()) > 4096 || c.Bind().JSON(&input) != nil {
		return c.SendStatus(400)
	}
	if len(input.Date) != 7 {
		return fail(c, 400, "monthly_close_required", "Select a completed calendar month (YYYY-MM).")
	}
	result, e := h.Orders.CloseCashDay(c.Context(), c.Locals("accountID").(string), userID(c), input)
	if errors.Is(e, usecase.ErrMoneyEvidence) {
		return c.SendStatus(400)
	}
	if e != nil {
		return c.SendStatus(500)
	}
	return c.JSON(result)
}
func (h *Handler) exportCash(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	csv, e := h.Orders.ExportCash(c.Context(), c.Locals("accountID").(string), c.Query("from"), c.Query("through"))
	if errors.Is(e, usecase.ErrMoneyEvidence) {
		return c.SendStatus(400)
	}
	if e != nil {
		return c.SendStatus(500)
	}
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", "attachment; filename=packdee-cash.csv")
	return c.Send(csv)
}

func (h *Handler) carrierPerformance(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	r, e := h.Orders.CarrierPerformance(c.Context(), c.Locals("accountID").(string), c.Query("from"), c.Query("through"))
	if errors.Is(e, usecase.ErrMoneyEvidence) {
		return c.SendStatus(400)
	}
	if e != nil {
		return fail(c, 500, "carrier_report_unavailable", "Carrier performance unavailable.")
	}
	return c.JSON(r)
}

func (h *Handler) stockTransfer(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	var in usecase.StockTransferInput
	if len(c.Body()) > 4096 || c.Bind().JSON(&in) != nil {
		return c.SendStatus(400)
	}
	row, e := h.Inventory.TransferStock(c.Context(), c.Locals("accountID").(string), userID(c), in)
	if errors.Is(e, usecase.ErrWarehouseScopeDenied) {
		return warehouseScopeError(c, e)
	}
	if errors.Is(e, usecase.ErrStockTransfer) {
		return fail(c, 409, "stock_transfer_conflict", "Check source warehouse, SKU and quantity.")
	}
	if e != nil {
		return fail(c, 500, "stock_transfer_failed", "Stock transfer not recorded. Check SKU counts.")
	}
	return c.JSON(row)
}

func (h *Handler) stockInsights(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	days, e := strconv.Atoi(c.Query("targetDays", "14"))
	if e != nil {
		return c.SendStatus(400)
	}
	result, e := h.Orders.StockInsights(c.Context(), c.Locals("accountID").(string), c.Query("from"), c.Query("through"), days)
	if errors.Is(e, usecase.ErrHistoryPhone) {
		return c.SendStatus(400)
	}
	if e != nil {
		return fail(c, 500, "stock_insights_unavailable", "Stock insight unavailable.")
	}
	return c.JSON(result)
}
