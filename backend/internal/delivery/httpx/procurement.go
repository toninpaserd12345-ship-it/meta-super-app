package httpx

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/gorm"
)

func (h *Handler) registerProcurement(auth fiber.Router) {
	group := auth.Group("/api/v1/procurement", requireAccount(h.auth, "settings:update"))
	group.Get("/suppliers", h.unrestrictedWarehouse, h.procurementSuppliers)
	group.Get("/payables", h.unrestrictedWarehouse, h.procurementPayables)
	group.Post("/suppliers", h.unrestrictedWarehouse, h.procurementSupplier)
	group.Put("/suppliers/:id", h.unrestrictedWarehouse, h.procurementSupplier)
	group.Delete("/suppliers/:id", h.unrestrictedWarehouse, h.procurementSupplier)
	group.Get("/purchases", h.warehouseOperation, h.procurementPurchases)
	group.Get("/purchases/:id", h.warehouseOperation, h.procurementPurchase)
	group.Post("/purchases", h.warehouseOperation, h.procurementCreate)
	group.Post("/purchases/:id/receipts", h.warehouseOperation, h.procurementAction("receipt"))
	group.Post("/purchases/:id/payments", requireAccount(h.auth, "analytics:read"), h.warehouseOperation, h.procurementAction("payment"))
	group.Post("/purchases/:id/returns", h.warehouseOperation, h.procurementAction("return"))
	group.Get("/purchases/:id/documents", h.warehouseOperation, h.purchaseDocuments)
	group.Post("/purchases/:id/documents", h.warehouseOperation, h.purchaseDocumentSave)
	group.Get("/purchases/:id/documents/:docId", h.warehouseOperation, h.purchaseDocumentGet)
}

func procurementAccount(c fiber.Ctx) string { return c.Locals("accountID").(string) }
func procurementResponse(c fiber.Ctx, value any, err error) error {
	switch {
	case errors.Is(err, usecase.ErrPurchaseDocument):
		return fail(c, 400, "purchase_document_invalid", "Choose a PDF, PNG or JPEG up to 2 MB; private workspace limit 20 MB.")
	case errors.Is(err, usecase.ErrWarehouseScopeDenied):
		return warehouseScopeError(c, err)
	case err == nil:
		return c.JSON(value)
	case errors.Is(err, gorm.ErrRecordNotFound):
		return fail(c, 404, "procurement_not_found", "Supplier, warehouse, product or purchase was not found.")
	case errors.Is(err, usecase.ErrClosedCashDate):
		return fail(c, 409, "closed_cash_date", "The payment date is closed.")
	case errors.Is(err, usecase.ErrPurchaseCreateConflict):
		return fail(c, 409, "purchase_create_conflict", "This purchase may already exist. Check the purchase list before entering it again.")
	case errors.Is(err, usecase.ErrMoneyConflict):
		return fail(c, 409, "purchase_payment_conflict", "The payment reference already exists or the amount exceeds the balance.")
	case errors.Is(err, usecase.ErrMoneyEvidence):
		return fail(c, 400, "invalid_payment_evidence", "Confirm the actual payment amount, method, reference, currency and date.")
	case errors.Is(err, usecase.ErrProcurement):
		return fail(c, 400, "invalid_procurement", "Check the supplier, SKU, quantities, amounts and request reference.")
	default:
		return fail(c, 500, "procurement_failed", "Purchase operation failed. Check warehouse counts before receiving.")
	}
}
func (h *Handler) procurementSuppliers(c fiber.Ctx) error {
	rows, err := h.Inventory.Suppliers(c.Context(), procurementAccount(c))
	return procurementResponse(c, fiber.Map{"items": rows}, err)
}
func (h *Handler) procurementSupplier(c fiber.Ctx) error {
	var in db.Supplier
	archive := c.Method() == fiber.MethodDelete
	if !archive && c.Bind().JSON(&in) != nil {
		return procurementResponse(c, nil, usecase.ErrProcurement)
	}
	row, err := h.Inventory.SaveSupplier(c.Context(), procurementAccount(c), c.Params("id"), in, archive)
	return procurementResponse(c, row, err)
}
func (h *Handler) procurementPurchases(c fiber.Ctx) error {
	rows, err := h.Inventory.Purchases(c.Context(), procurementAccount(c))
	return procurementResponse(c, fiber.Map{"items": rows}, err)
}
func (h *Handler) procurementPurchase(c fiber.Ctx) error {
	row, err := h.Inventory.Purchase(c.Context(), procurementAccount(c), c.Params("id"))
	return procurementResponse(c, row, err)
}
func (h *Handler) procurementCreate(c fiber.Ctx) error {
	var in db.Purchase
	if c.Bind().JSON(&in) != nil {
		return procurementResponse(c, nil, usecase.ErrProcurement)
	}
	row, err := h.Inventory.CreatePurchase(c.Context(), procurementAccount(c), userID(c), in)
	if err == nil {
		c.Status(201)
	}
	return procurementResponse(c, row, err)
}
func (h *Handler) procurementAction(kind string) fiber.Handler {
	return func(c fiber.Ctx) error {
		var in usecase.PurchaseAction
		if c.Bind().JSON(&in) != nil {
			return procurementResponse(c, nil, usecase.ErrProcurement)
		}
		row, err := h.Inventory.ApplyPurchase(c.Context(), procurementAccount(c), userID(c), c.Params("id"), kind, in)
		return procurementResponse(c, row, err)
	}
}

func (h *Handler) procurementPayables(c fiber.Ctx) error {
	rows, err := h.Inventory.SupplierPayables(c.Context(), procurementAccount(c))
	return procurementResponse(c, fiber.Map{"items": rows}, err)
}

func (h *Handler) purchaseDocuments(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	rows, e := h.Inventory.ListPurchaseDocuments(c.Context(), procurementAccount(c), c.Params("id"))
	return procurementResponse(c, fiber.Map{"items": rows}, e)
}
func (h *Handler) purchaseDocumentSave(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	var in usecase.PurchaseDocumentInput
	if len(c.Body()) > 3000000 || c.Bind().JSON(&in) != nil {
		return c.SendStatus(400)
	}
	row, e := h.Inventory.SavePurchaseDocument(c.Context(), procurementAccount(c), c.Params("id"), userID(c), in)
	return procurementResponse(c, row, e)
}
func (h *Handler) purchaseDocumentGet(c fiber.Ctx) error {
	c.Set("Cache-Control", "private, no-store")
	row, e := h.Inventory.GetPurchaseDocument(c.Context(), procurementAccount(c), c.Params("id"), c.Params("docId"))
	return procurementResponse(c, row, e)
}
