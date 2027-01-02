package httpx

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/mail"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/helmet"
	"github.com/gofiber/fiber/v3/middleware/logger"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"
	"github.com/gofiber/fiber/v3/middleware/responsetime"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/usecase"
)

type Handler struct {
	anousith      *usecase.Anousith
	bookings      usecase.ShipmentBookings
	auth          *usecase.Auth
	meta          *usecase.Meta
	team          *usecase.Team
	billing       *usecase.Billing
	Storage       *usecase.StorageUseCase
	Reply         *usecase.Reply
	Automation    *usecase.Automation
	Product       *usecase.Product
	ProductShares *usecase.ProductShares
	Stream        *usecase.ChatStream
	Leads         *usecase.Leads
	Inventory     *usecase.Inventory
	Orders        *usecase.Orders
	AdAnalyzer    *usecase.AdAnalyzer
	Notifications *usecase.NotificationPreferences
	OrderPush     *usecase.OrderPush
	ChatMedia     *usecase.ChatMedia
	admin         *usecase.Admin

	tokens                         domain.TokenService
	metaMode, metaFrontendRedirect string
	// facebookLoginUserID, facebookLoginAccountID string (Removed)
	ticketMu sync.Mutex
	tickets  map[string]loginTicket
}

type loginTicket struct {
	Result    *usecase.LoginOutput
	AccountID string
	IsConnect bool
	ExpiresAt time.Time
}

type facebookLoginExchange struct {
	*usecase.LoginOutput
	AccountID string `json:"accountId,omitempty"`
	IsConnect bool   `json:"isConnect"`
}

func NewHandler(auth *usecase.Auth, meta *usecase.Meta, team *usecase.Team, billing *usecase.Billing, storage *usecase.StorageUseCase, reply *usecase.Reply, automation *usecase.Automation, product *usecase.Product, stream *usecase.ChatStream, leads *usecase.Leads, inventory *usecase.Inventory, orders *usecase.Orders, adAnalyzer *usecase.AdAnalyzer, notifications *usecase.NotificationPreferences, tokens domain.TokenService, metaMode, metaFrontendRedirect string, admin ...*usecase.Admin) *Handler {
	var adminUC *usecase.Admin
	if len(admin) > 0 {
		adminUC = admin[0]
	}
	return &Handler{auth: auth, meta: meta, team: team, billing: billing, Storage: storage, Reply: reply, Automation: automation, Product: product, Stream: stream, Leads: leads, Inventory: inventory, Orders: orders, AdAnalyzer: adAnalyzer, Notifications: notifications, admin: adminUC, tokens: tokens, metaMode: metaMode, metaFrontendRedirect: metaFrontendRedirect, tickets: make(map[string]loginTicket)}
}

func (h *Handler) SetAdmin(admin *usecase.Admin) {
	h.admin = admin
}

func (h *Handler) App() *fiber.App {
	app := fiber.New(fiber.Config{
		AppName:      "Meta Super App API",
		ErrorHandler: errorHandler,
		BodyLimit:    64 << 20, // 64MB limit to comfortably handle videos and audio files
		ReadTimeout:  120_000_000_000,
		WriteTimeout: 120_000_000_000,
		IdleTimeout:  120_000_000_000,
	})
	app.Use(logger.New(logger.Config{
		// Never log request/response bodies or authorization headers. Login bodies,
		// JWTs, Meta access tokens and webhook payloads may contain secrets.
		Next: func(c fiber.Ctx) bool {
			return strings.HasPrefix(c.Path(), "/checkout/") || strings.HasPrefix(c.Path(), "/status/")
		}, Format: "${time} ${ip} ${status} ${latency} ${method} ${path}\n",
	}), recover.New(), requestid.New(), responsetime.New(), helmet.New(), cors.New(cors.Config{AllowOrigins: []string{"*"}, AllowHeaders: []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Account-ID"}}))
	app.Use(func(c fiber.Ctx) error { c.Set(fiber.HeaderCacheControl, "no-store"); return c.Next() })
	app.Get("/health", func(c fiber.Ctx) error { return c.JSON(fiber.Map{"status": "ok"}) })
	app.Post("/auth/login", h.login)
	app.Post("/api/v1/admin/auth/login", h.adminLogin)
	app.Post("/auth/facebook/start", h.startFacebookLogin)
	app.Post("/auth/facebook/exchange", h.exchangeFacebookLogin)
	app.Get("/api/v1/meta/oauth/callback", h.completeMetaOAuth)

	app.Get("/api/v1/meta/webhook", h.verifyMetaWebhook)
	app.Post("/api/v1/meta/webhook", h.receiveMetaWebhook)
	app.Post("/product-share/view", h.viewProductShare)
	app.Get("/checkout/:token", h.checkout)
	app.Post("/checkout/:token", h.checkout)
	app.Get("/status/:token", func(c fiber.Ctx) error {
		c.Set("Cache-Control", "no-store")
		status, e := h.Orders.Status(c.Context(), c.Params("token"))
		if e != nil {
			return c.SendStatus(404)
		}
		return c.SendString(status)
	})
	auth := app.Group("", authenticate(h.tokens))
	auth.Get("/auth/me", h.me)
	auth.Get("/api/v1/accounts", h.accounts)
	auth.Get("/api/v1/chat/history", requireAccount(h.auth, domain.ClaimPagesRead, domain.ClaimChatRead), h.getChatHistory)
	auth.Get("/api/v1/chat/whatsapp-attachment", requireAccount(h.auth, domain.ClaimPagesRead, domain.ClaimChatRead), h.getWhatsAppAttachment)
	auth.Get("/api/v1/chat/comments", requireAccount(h.auth, domain.ClaimPagesRead, domain.ClaimChatRead), h.listInboxComments)
	auth.Post("/api/v1/chat/comments/reply", requireAccount(h.auth, domain.ClaimPagesConnect, domain.ClaimChatSend), h.replyInboxComment)
	auth.Post("/api/v1/chat/read", requireAccount(h.auth, domain.ClaimPagesRead, domain.ClaimChatRead), h.markChatRead)
	auth.Post("/api/v1/chat/send", requireAccount(h.auth, domain.ClaimPagesConnect, domain.ClaimChatSend), h.sendChatMessage)
	auth.Get("/api/v1/chat/media", requireAccount(h.auth, domain.ClaimPagesConnect, domain.ClaimChatSend), h.listChatMedia)
	auth.Post("/api/v1/chat/media", requireAccount(h.auth, domain.ClaimPagesConnect, domain.ClaimChatSend), h.uploadChatMedia)
	auth.Get("/api/v1/chat/stream", requireAccount(h.auth, domain.ClaimPagesRead, domain.ClaimChatRead), h.chatStream)
	auth.Get("/api/v1/leads", requireAccount(h.auth, "customers:read"), h.listLeads)
	auth.Get("/api/v1/leads/settings", requireAccount(h.auth, "settings:read"), h.leadSettings)
	auth.Get("/api/v1/leads/capi/health", requireAccount(h.auth, "settings:read"), h.capiHealth)
	auth.Put("/api/v1/leads/settings", requireAccount(h.auth, "settings:update"), h.saveLeadSettings)
	auth.Get("/api/v1/settings/notifications", requireAccount(h.auth, "dashboard:read"), h.notificationPreferences)
	auth.Put("/api/v1/settings/notifications", requireAccount(h.auth, "dashboard:read"), h.saveNotificationPreferences)
	auth.Patch("/api/v1/leads/:id/read", requireAccount(h.auth, "customers:update"), h.markLeadRead)
	auth.Put("/api/v1/leads/:id/status", requireAccount(h.auth, "customers:update"), h.updateLeadStatus)
	auth.Put("/api/v1/leads/:id/details", requireAccount(h.auth, "customers:update"), h.updateLeadDetails)

	// Storage
	auth.Post("/api/v1/storage/upload", requireAccount(h.auth, domain.ClaimPagesConnect), h.UploadFile)

	// Quick Replies
	auth.Get("/api/v1/replies", requireAccount(h.auth, domain.ClaimPagesRead, domain.ClaimChatRead), h.GetReplySets)
	auth.Get("/api/v1/replies/:id", requireAccount(h.auth, domain.ClaimPagesRead), h.GetReplySet)
	auth.Post("/api/v1/replies", requireAccount(h.auth, domain.ClaimPagesConnect), h.CreateReplySet)
	auth.Put("/api/v1/replies/:id", requireAccount(h.auth, domain.ClaimPagesConnect), h.UpdateReplySet)
	auth.Delete("/api/v1/replies/:id", requireAccount(h.auth, domain.ClaimPagesConnect), h.DeleteReplySet)
	auth.Put("/api/v1/replies/:id/items", requireAccount(h.auth, domain.ClaimPagesConnect), h.UpdateReplyItems)

	// Post/Ad Automation
	auth.Get("/api/v1/automation/rules", requireAccount(h.auth, domain.ClaimPagesRead), h.GetAutomationRules)
	auth.Post("/api/v1/automation/rules", requireAccount(h.auth, domain.ClaimPagesConnect), h.CreateAutomationRule)
	auth.Put("/api/v1/automation/rules/:id", requireAccount(h.auth, domain.ClaimPagesConnect), h.UpdateAutomationRule)
	auth.Delete("/api/v1/automation/rules/:id", requireAccount(h.auth, domain.ClaimPagesConnect), h.DeleteAutomationRule)
	auth.Get("/api/v1/automations", requireAccount(h.auth, domain.ClaimPagesRead), h.GetAutomationFlows)
	auth.Post("/api/v1/automations", requireAccount(h.auth, domain.ClaimPagesConnect), h.CreateAutomationFlow)
	auth.Put("/api/v1/automations/:id", requireAccount(h.auth, domain.ClaimPagesConnect), h.UpdateAutomationFlow)
	auth.Patch("/api/v1/automations/:id/status", requireAccount(h.auth, domain.ClaimPagesConnect), h.UpdateAutomationFlowStatus)
	auth.Delete("/api/v1/automations/:id", requireAccount(h.auth, domain.ClaimPagesConnect), h.DeleteAutomationFlow)

	auth.Get("/api/v1/meta/pages", requireAccount(h.auth, domain.ClaimPagesRead, domain.ClaimChatRead), h.metaPages)
	auth.Get("/api/v1/meta/whatsapp/signup/config", requireAccount(h.auth, domain.ClaimPagesRead), h.whatsAppSignupConfig)
	auth.Post("/api/v1/meta/whatsapp/signup/complete", requireAccount(h.auth, domain.ClaimPagesConnect), h.completeWhatsAppSignup)
	auth.Post("/api/v1/meta/whatsapp/direct-connect", requireAccount(h.auth, domain.ClaimPagesConnect), h.connectWhatsAppDirect)
	auth.Get("/api/v1/meta/pages/:pageID/picture", requireAccount(h.auth, domain.ClaimPagesRead), h.metaPagePicture)
	auth.Post("/api/v1/meta/oauth/start", requireAccount(h.auth, domain.ClaimPagesConnect), h.startMetaOAuth)
	auth.Post("/api/v1/meta/pages/connect", requireAccount(h.auth, domain.ClaimPagesConnect), h.connectMetaPage)
	auth.Post("/api/v1/meta/pages/disconnect", requireAccount(h.auth, domain.ClaimPagesConnect), h.disconnectMetaPage)
	auth.Get("/api/v1/meta/pages/:pageID/posts", requireAccount(h.auth, domain.ClaimPagesRead), h.metaPosts)
	auth.Get("/api/v1/meta/ad-accounts", requireAccount(h.auth, domain.ClaimPagesRead), h.metaAdAccounts)
	auth.Get("/api/v1/meta/ad-accounts/:adAccountID/campaigns", requireAccount(h.auth, domain.ClaimPagesRead), h.metaCampaigns)
	auth.Get("/api/v1/meta/ad-accounts/:adAccountID/insights", requireAccount(h.auth, domain.ClaimPagesRead), h.metaAdsInsights)
	auth.Get("/api/v1/meta/ad-accounts/:adAccountID/demographics", requireAccount(h.auth, domain.ClaimPagesRead), h.metaDemographics)
	auth.Get("/api/v1/meta/ad-accounts/:adAccountID/audience/:adSetID", requireAccount(h.auth, domain.ClaimPagesRead), h.metaAudienceAnalysis)
	auth.Get("/api/v1/meta/campaigns/:campaignID/ads", requireAccount(h.auth, domain.ClaimPagesRead), h.metaAds)
	auth.Patch("/api/v1/meta/ads/:entityType/:entityID/status", requireAccount(h.auth, domain.ClaimPagesConnect), h.metaAdStatus)
	auth.Patch("/api/v1/meta/ads/:entityType/:entityID/budget", requireAccount(h.auth, domain.ClaimPagesConnect), h.updateAdEntityBudget)
	auth.Get("/api/v1/meta/ad-accounts/:adAccountID/strategy-settings", requireAccount(h.auth, domain.ClaimPagesRead), h.getAdStrategySettings)
	auth.Post("/api/v1/meta/ad-accounts/:adAccountID/strategy-settings", requireAccount(h.auth, domain.ClaimPagesConnect), h.saveAdStrategySettings)
	auth.Get("/api/v1/meta/ad-accounts/:adAccountID/strategy-settings/history", requireAccount(h.auth, domain.ClaimPagesRead), h.getAdStrategySettingsHistory)
	auth.Get("/api/v1/meta/ad-accounts/:adAccountID/performance-analysis", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.getAdPerformanceAnalysis)
	auth.Get("/api/v1/products", requireAccount(h.auth, domain.ClaimPagesRead, "orders:create"), h.products)
	auth.Post("/api/v1/products", requireAccount(h.auth, domain.ClaimPagesConnect), h.unrestrictedWarehouse, h.saveProduct)
	auth.Delete("/api/v1/products/:id", requireAccount(h.auth, domain.ClaimPagesConnect), h.unrestrictedWarehouse, h.deleteProduct)
	auth.Get("/api/v1/products/:id/share", requireAccount(h.auth, domain.ClaimPagesConnect), h.unrestrictedWarehouse, h.productShare)
	auth.Post("/api/v1/products/:id/share", requireAccount(h.auth, domain.ClaimPagesConnect), h.unrestrictedWarehouse, h.productShare)
	auth.Post("/api/v1/products/:id/share/revoke", requireAccount(h.auth, domain.ClaimPagesConnect), h.unrestrictedWarehouse, h.revokeProductShare)
	auth.Get("/api/v1/products/:id/stock", requireAccount(h.auth, domain.ClaimPagesRead, "orders:create"), h.warehouseOperation, h.getProductStocks)
	auth.Get("/api/v1/products/:id/stock/history", requireAccount(h.auth, domain.ClaimPagesRead), h.warehouseOperation, h.stockHistory)
	auth.Post("/api/v1/products/:id/stock/adjust", requireAccount(h.auth, domain.ClaimPagesConnect), h.warehouseOperation, h.adjustStock)
	auth.Post("/api/v1/products/:id/stock", requireAccount(h.auth, domain.ClaimPagesConnect), h.warehouseOperation, h.setProductStock)

	// Warehouses & Shops
	auth.Get("/api/v1/warehouses/:id/stock", requireAccount(h.auth, domain.ClaimPagesRead, "orders:create"), h.warehouseOperation, h.locationStocks)
	auth.Post("/api/v1/stock-reservations", requireAccount(h.auth, domain.ClaimPagesConnect, "orders:create"), h.warehouseOperation, h.holdStock)
	auth.Delete("/api/v1/stock-reservations/:id", requireAccount(h.auth, domain.ClaimPagesConnect, "orders:create"), h.warehouseOperation, h.releaseStock)
	auth.Post("/api/v1/stock-transfers", requireAccount(h.auth, domain.ClaimPagesConnect), h.warehouseOperation, h.stockTransfer)
	auth.Get("/api/v1/warehouses", requireAccount(h.auth, domain.ClaimPagesRead, "orders:create"), h.warehouseOperation, h.listWarehouses)
	auth.Post("/api/v1/warehouses", requireAccount(h.auth, domain.ClaimPagesConnect), h.unrestrictedWarehouse, h.createWarehouse)
	auth.Put("/api/v1/warehouses/:id/anousith-origin", requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.updateWarehouseAnousithOrigin)
	auth.Put("/api/v1/warehouses/:id", requireAccount(h.auth, domain.ClaimPagesConnect), h.unrestrictedWarehouse, h.updateWarehouse)
	auth.Delete("/api/v1/warehouses/:id", requireAccount(h.auth, domain.ClaimPagesConnect), h.unrestrictedWarehouse, h.deleteWarehouse)

	auth.Get("/api/v1/anousith/history", requireAccount(h.auth, "orders:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantHistory))
	auth.Post("/api/v1/anousith/history", requireAccount(h.auth, "orders:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantHistory))
	auth.Get("/api/v1/anousith/finance-report", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantFinanceReport))
	auth.Get("/api/v1/anousith/cod-evidence", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantCODEvidence))
	auth.Post("/api/v1/anousith/cod-confirm/:id", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), requireAccount(h.auth, "orders:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantCODConfirm))
	auth.Get("/api/v1/anousith/inbox", requireAccount(h.auth, "orders:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantInbox))
	auth.Get("/api/v1/anousith/requested", requireAccount(h.auth, "orders:read"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantParcels))
	auth.Get("/api/v1/anousith/verification", requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantVerification))
	auth.Get("/api/v1/anousith/branches", requireAccount(h.auth, "orders:read"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantDirectory))
	auth.Get("/api/v1/anousith", requireAccount(h.auth, "orders:read"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantStatus))
	auth.Post("/api/v1/anousith/adopt", requireAccount(h.auth, "orders:create"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantAdoptExternal))
	auth.Post("/api/v1/anousith", requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantLogin))
	auth.Delete("/api/v1/anousith", requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantDisconnect))
	auth.Post("/api/v1/orders/:id/shipment/book", requireAccount(h.auth, "orders:update"), h.unrestrictedWarehouse, h.carrierHandler(h.merchantCreate, func() bool { return h.Orders != nil }))
	auth.Post("/api/v1/orders/:id/anousith/selected-tracking", requireAccount(h.auth, "orders:update"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantRefreshSelection))
	auth.Get("/api/v1/orders/:id/anousith/route-sync", requireAccount(h.auth, "orders:update"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantRouteSync))
	auth.Post("/api/v1/orders/:id/anousith/route-sync", requireAccount(h.auth, "orders:update"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantRouteSync))
	auth.Get("/api/v1/orders/:id/anousith/leg-costs", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantLegCosts))
	auth.Get("/api/v1/orders/:id/anousith/redispatch", requireAccount(h.auth, "orders:read"), h.warehouseOperation, h.merchantHandler(h.merchantRedispatch))
	auth.Get("/api/v1/orders/:id/anousith/redispatch-preview", requireAccount(h.auth, "orders:update"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantRedispatchPreview))
	auth.Post("/api/v1/orders/:id/anousith/redispatch", requireAccount(h.auth, "orders:update"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantRedispatch))
	auth.Post("/api/v1/orders/:id/anousith/link-external", requireAccount(h.auth, "orders:update"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantLinkExternal))
	auth.Post("/api/v1/orders/:id/anousith", requireAccount(h.auth, "orders:update"), h.unrestrictedWarehouse, h.merchantHandler(h.merchantTracking))
	// Orders Management & Stock Deduction
	auth.Get("/api/v1/order-notifications/followups", requireAccount(h.auth, "orders:read"), h.warehouseOperation, h.orderFollowupCounts)
	auth.Get("/api/v1/order-notifications", requireAccount(h.auth, "orders:read"), h.orderPushKey)
	auth.Put("/api/v1/order-notifications", requireAccount(h.auth, "orders:read"), h.warehouseOperation, h.orderPushSubscribe)
	auth.Delete("/api/v1/order-notifications", requireAccount(h.auth, "orders:read"), h.orderPushRevoke)
	auth.Get("/api/v1/orders", requireAccount(h.auth, "orders:read"), h.warehouseOperation, h.listOrders)
	auth.Post("/api/v1/orders", requireAccount(h.auth, "orders:create"), h.warehouseOperation, h.createOrder)
	auth.Post("/api/v1/orders/invite", requireAccount(h.auth, domain.ClaimPagesConnect, domain.ClaimChatSend), requireAccount(h.auth, "orders:create"), h.unrestrictedWarehouse, h.invite)
	auth.Get("/api/v1/orders/bound/:lead", requireAccount(h.auth, domain.ClaimPagesRead, domain.ClaimChatRead), h.unrestrictedWarehouse, func(c fiber.Ctx) error {
		id, e := h.Orders.Bound(c.Context(), c.Locals("accountID").(string), c.Params("lead"))
		if e != nil {
			return c.SendStatus(404)
		}
		return c.JSON(fiber.Map{"productId": id})
	})
	auth.Post("/api/v1/orders/import-spend", requireAccount(h.auth, domain.ClaimPagesConnect), h.unrestrictedWarehouse, func(c fiber.Ctx) error {
		var in usecase.SpendImport
		if c.Bind().JSON(&in) != nil {
			return c.SendStatus(400)
		}
		if h.Orders.ImportReport(c.Context(), h.meta, userID(c), c.Locals("accountID").(string), in) != nil {
			return c.SendStatus(422)
		}
		return c.SendStatus(204)
	})
	auth.Get("/api/v1/orders/profit", requireAccount(h.auth, "analytics:read"), h.unrestrictedWarehouse, func(c fiber.Ctx) error {
		if c.Query("since") != "" || c.Query("until") != "" {
			rows, e := h.Orders.PeriodProfit(c.Context(), c.Locals("accountID").(string), c.Query("since"), c.Query("until"))
			if e != nil {
				return c.SendStatus(422)
			}
			return c.JSON(rows)
		}
		rows, e := h.Orders.Profit(c.Context(), c.Locals("accountID").(string))
		if e != nil {
			return c.SendStatus(500)
		}
		return c.JSON(rows)
	})
	auth.Put("/api/v1/orders/spend", requireAccount(h.auth, domain.ClaimPagesConnect), h.unrestrictedWarehouse, h.saveSpend)
	h.registerProcurement(auth)
	auth.Get("/api/v1/orders/stock-insights", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.stockInsights)
	auth.Get("/api/v1/orders/carrier-performance", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.carrierPerformance)
	auth.Get("/api/v1/orders/owner-overview", requireAccount(h.auth, "orders:read"), requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.ownerOverview)
	auth.Put("/api/v1/orders/finance-ad-preferences", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.financeAdPreferences)
	auth.Get("/api/v1/orders/finance-ad-spend", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.financeAdSpend)
	auth.Get("/api/v1/orders/profit-statement", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.profitStatement)
	auth.Get("/api/v1/orders/ad-profit", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.commerceAttribution)
	auth.Get("/api/v1/orders/staff-performance", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "users:read"), h.unrestrictedWarehouse, h.staffPerformance)
	auth.Post("/api/v1/orders/staff-commission", requireAccount(h.auth, "settings:update"), requireAccount(h.auth, "users:update"), h.unrestrictedWarehouse, h.staffCommission)
	auth.Get("/api/v1/orders/cash-closes", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.listCashCloses)
	auth.Post("/api/v1/orders/cash-closes", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.closeCashDay)
	auth.Get("/api/v1/orders/cash-export", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.exportCash)
	auth.Get("/api/v1/orders/cash-overview", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.cashOverview)
	auth.Post("/api/v1/orders/cash-events", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.recordMoney)
	auth.Get("/api/v1/orders/cod-advances", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.listCODAdvances)
	auth.Post("/api/v1/orders/cod-advances", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.recordCODAdvance)
	auth.Get("/api/v1/orders/cod-remittances", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.listCODRemittances)
	auth.Post("/api/v1/orders/cod-remittances", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.recordCODRemittance)
	auth.Get("/api/v1/orders/return-inspections", requireAccount(h.auth, "orders:read"), h.warehouseOperation, h.listReturnInspections)
	auth.Post("/api/v1/orders/:id/return-inspections", requireAccount(h.auth, "orders:update"), h.warehouseOperation, h.inspectReturn)
	auth.Get("/api/v1/orders/customer-insights", requireAccount(h.auth, "analytics:read"), requireAccount(h.auth, "customers:read"), requireAccount(h.auth, "settings:update"), h.unrestrictedWarehouse, h.customerInsight)
	auth.Get("/api/v1/orders/customer-overview", requireAccount(h.auth, "customers:read"), requireAccount(h.auth, "orders:read"), h.unrestrictedWarehouse, h.customerOverview)
	auth.Get("/api/v1/orders/customer-history", requireAccount(h.auth, "orders:read"), h.warehouseOperation, h.customerHistory)
	auth.Get("/api/v1/orders/:id", requireAccount(h.auth, "orders:read"), h.warehouseOperation, h.getOrder)
	auth.Put("/api/v1/orders/:id/packing", requireAccount(h.auth, "orders:update"), h.warehouseOperation, h.updateOrderPacking)
	auth.Put("/api/v1/orders/:id/status", requireAccount(h.auth, domain.ClaimPagesConnect), h.warehouseOperation, h.updateOrderStatus)
	auth.Put("/api/v1/orders/:id/items", requireAccount(h.auth, "orders:update"), h.warehouseOperation, h.amendOrderItems)
	auth.Put("/api/v1/orders/:id/recipient", requireAccount(h.auth, "orders:update"), h.warehouseOperation, h.updateOrderRecipient)
	auth.Put("/api/v1/orders/:id/cancel", requireAccount(h.auth, "orders:delete"), h.warehouseOperation, h.cancelOrder)
	auth.Delete("/api/v1/orders/:id", requireAccount(h.auth, "orders:delete"), h.warehouseOperation, h.deleteOrder)
	auth.Get("/api/v1/team/warehouse-scopes", requireAccount(h.auth, "users:read"), requireAccount(h.auth, "users:update"), h.warehouseScopeSettings)
	auth.Put("/api/v1/team/warehouse-scopes/:userID", requireAccount(h.auth, "users:read"), requireAccount(h.auth, "users:update"), h.setWarehouseScope)
	// Team Management
	auth.Get("/api/v1/team", requireAccount(h.auth, "users:read"), h.teamList)
	auth.Post("/api/v1/team/invite", requireAccount(h.auth, "users:invite"), h.unrestrictedWarehouse, h.teamInvite)
	auth.Put("/api/v1/team/:userID", requireAccount(h.auth, "users:update"), h.unrestrictedWarehouse, h.teamUpdateRole)
	auth.Delete("/api/v1/team/:userID", requireAccount(h.auth, "users:remove"), h.unrestrictedWarehouse, h.teamRemove)

	// Billing
	auth.Get("/api/v1/billing/plans", requireAccount(h.auth, "dashboard:read"), h.billingPlans)
	auth.Get("/api/v1/billing/subscription", requireAccount(h.auth, "billing:read"), h.billingSubscription)
	auth.Post("/api/v1/billing/checkout", requireAccount(h.auth, "billing:read"), h.billingCheckout)
	auth.Post("/api/v1/billing/start-trial", requireAccount(h.auth, "billing:read"), h.billingStartTrial)
	auth.Post("/api/v1/billing/select-free", requireAccount(h.auth, "billing:read"), h.billingSelectFree)
	auth.Get("/api/v1/onboarding/status", requireAccount(h.auth, "dashboard:read"), h.onboardingStatus)

	// Super Admin Platform API
	adminGroup := app.Group("/api/v1/admin", authenticate(h.tokens), requireSuperAdmin(h.admin))
	adminGroup.Get("/overview", h.adminOverview)
	adminGroup.Get("/tenants", h.adminListTenants)
	adminGroup.Get("/pages", h.adminListPages)
	adminGroup.Get("/users", h.adminListUsers)
	adminGroup.Put("/tenants/:id/status", h.adminSetTenantStatus)
	adminGroup.Delete("/tenants/:id", h.adminDeleteTenant)
	adminGroup.Get("/transactions", h.adminListTransactions)
	adminGroup.Post("/transactions/:id/approve", h.adminApproveTransaction)
	adminGroup.Post("/transactions/:id/reject", h.adminRejectTransaction)
	adminGroup.Get("/plans", h.adminListPlans)
	adminGroup.Post("/plans", h.adminSavePlan)
	adminGroup.Put("/plans/:id", h.adminSavePlan)
	adminGroup.Delete("/plans/:id", h.adminDeletePlan)
	adminGroup.Put("/tenants/:id/plan", h.adminSetTenantPlan)

	return app
}

func (h *Handler) products(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	if h.Orders == nil {
		return warehouseScopeError(c, usecase.ErrWarehouseScopeDenied)
	}
	scope, err := h.Orders.WarehouseScope(ctx, c.Locals("accountID").(string), userID(c))
	if err != nil {
		return warehouseScopeError(c, err)
	}
	items, err := h.Product.ListProducts(ctx, userID(c), c.Locals("accountID").(string))
	if err != nil {
		return usecaseError(c, err)
	}
	for i := range items {
		if scope.Restricted {
			items[i].Quantity = nil
			var variants []map[string]json.RawMessage
			if json.Unmarshal([]byte(items[i].Variants), &variants) == nil {
				for _, variant := range variants {
					delete(variant, "quantity")
				}
				data, err := json.Marshal(variants)
				if err != nil {
					return usecaseError(c, err)
				}
				items[i].Variants = string(data)
			} else {
				items[i].Variants = ""
			}
		}
		if !accountCan(c, "analytics:read") {
			items[i].Cost = nil
			items[i].PackagingCost = 0
			items[i].ShippingCostStore = 0
			items[i].TargetProfit = 0
		}
		if items[i].ImageUrl != "" {
			items[i].ImageUrl = h.Storage.GetPublicURL(items[i].ImageUrl)
		}
	}
	return c.JSON(fiber.Map{"items": items, "storage": "database", "warehouseRestricted": scope.Restricted})
}

func (h *Handler) saveProduct(c fiber.Ctx) error {
	var body domain.Product
	if err := c.Bind().JSON(&body); err != nil {
		return fail(c, 400, "invalid_request", "Product is invalid.")
	}

	if body.ImageUrl != "" {
		body.ImageUrl = h.Storage.StripPublicURL(body.ImageUrl)
	}

	ctx, cancel := requestContext(c)
	defer cancel()
	item, err := h.Product.SaveProduct(ctx, userID(c), c.Locals("accountID").(string), body)
	if err != nil {
		return fail(c, 400, "product_failed", err.Error())
	}
	if item.ImageUrl != "" {
		item.ImageUrl = h.Storage.GetPublicURL(item.ImageUrl)
	}
	return c.JSON(fiber.Map{"item": item})
}

func (h *Handler) deleteProduct(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	accountID := c.Locals("accountID").(string)
	productID := c.Params("id")
	rules, err := h.Automation.GetRules(ctx, accountID)
	if err != nil {
		return usecaseError(c, err)
	}
	for _, rule := range rules {
		if rule.ProductID == productID {
			return fail(c, fiber.StatusConflict, "product_in_use", "This product is used by an Automation. Remove or change that Automation before deleting the product.")
		}
	}
	if err = h.Product.DeleteProduct(ctx, userID(c), accountID, productID); err != nil {
		if strings.Contains(err.Error(), "not found") {
			return fail(c, fiber.StatusNotFound, "product_not_found", "The product was not found in this workspace.")
		}
		return usecaseError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) login(c fiber.Ctx) error {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return fail(c, 400, "invalid_request", "Request body is invalid.")
	}
	if _, err := mail.ParseAddress(body.Email); err != nil || len(body.Password) < 8 || len(body.Password) > 128 {
		return fail(c, 400, "validation_error", "A valid email and password are required.")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	result, err := h.auth.Login(ctx, usecase.LoginInput{Email: body.Email, Password: body.Password})
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(result)
}
func (h *Handler) startFacebookLogin(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	authorizationURL, err := h.meta.AuthorizationURL(ctx, "", "", nil)
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(fiber.Map{"authorizationUrl": authorizationURL})
}
func (h *Handler) exchangeFacebookLogin(c fiber.Ctx) error {
	var body struct {
		Ticket string `json:"ticket"`
	}
	if err := c.Bind().JSON(&body); err != nil || body.Ticket == "" {
		return fail(c, 400, "invalid_ticket", "Login ticket is required.")
	}
	h.ticketMu.Lock()
	item, ok := h.tickets[body.Ticket]
	delete(h.tickets, body.Ticket)
	h.ticketMu.Unlock()
	if !ok || time.Now().After(item.ExpiresAt) {
		return fail(c, 401, "invalid_ticket", "Login ticket is invalid or expired.")
	}
	return c.JSON(facebookLoginExchange{LoginOutput: item.Result, AccountID: item.AccountID, IsConnect: item.IsConnect})
}
func (h *Handler) me(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	user, err := h.auth.Me(ctx, userID(c))
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(user)
}
func (h *Handler) accounts(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	user, err := h.auth.Me(ctx, userID(c))
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(fiber.Map{"items": user.Accounts})
}
func (h *Handler) metaPages(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	if !accountCan(c, domain.ClaimPagesRead) && c.Query("source") != "saved" {
		return fail(c, 403, "permission_denied", "Channel setup is not available for this role.")
	}
	if c.Query("source") == "saved" {
		pages, err := h.meta.ListSavedPages(ctx, userID(c), c.Locals("accountID").(string))
		if err != nil {
			return usecaseError(c, err)
		}
		if !accountCan(c, domain.ClaimPagesRead) {
			// Sales agents need channel identity, not account setup or permission diagnostics.
			type channel struct {
				ID          string `json:"id"`
				Name        string `json:"name"`
				Category    string `json:"category"`
				PhoneNumber string `json:"phoneNumber,omitempty"`
			}
			items := make([]channel, 0, len(pages))
			for _, p := range pages {
				items = append(items, channel{p.ID, p.Name, p.Category, p.PhoneNumber})
			}
			return c.JSON(fiber.Map{"items": items})
		}
		return c.JSON(fiber.Map{"items": pages, "mode": h.metaMode})
	}
	pages, err := h.meta.ListPages(ctx, userID(c), c.Locals("accountID").(string))
	if err != nil {
		return usecaseError(c, err)
	}
	diagnostics, diagnosticsErr := h.meta.WhatsAppDiagnostics(ctx, c.Locals("accountID").(string))
	if diagnosticsErr != nil {
		slog.Warn("unable to load WhatsApp diagnostics", "error", diagnosticsErr)
	}
	return c.JSON(fiber.Map{"items": pages, "mode": h.metaMode, "whatsappDiagnostics": diagnostics})
}
func (h *Handler) whatsAppSignupConfig(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	return c.JSON(h.meta.WhatsAppSignupConfig(ctx))
}
func (h *Handler) completeWhatsAppSignup(c fiber.Ctx) error {
	var body domain.MetaWhatsAppSignupInput
	if err := c.Bind().JSON(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "invalid_request", "WhatsApp signup result is invalid.")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	items, err := h.meta.CompleteWhatsAppSignup(ctx, c.Locals("accountID").(string), body)
	if err != nil {
		slog.Error("WhatsApp Embedded Signup failed", "error", err)
		return fail(c, fiber.StatusBadGateway, "whatsapp_signup_failed", err.Error())
	}
	return c.JSON(fiber.Map{"items": items})
}
func (h *Handler) connectWhatsAppDirect(c fiber.Ctx) error {
	var body domain.MetaWhatsAppDirectInput
	if err := c.Bind().JSON(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "invalid_request", "WhatsApp direct connection input is invalid.")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	items, err := h.meta.ConnectWhatsAppDirect(ctx, c.Locals("accountID").(string), body)
	if err != nil {
		slog.Error("WhatsApp direct connect failed", "error", err)
		return fail(c, fiber.StatusBadGateway, "whatsapp_connect_failed", err.Error())
	}
	return c.JSON(fiber.Map{"items": items})
}
func (h *Handler) metaPagePicture(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	picture, err := h.meta.PagePicture(ctx, c.Locals("accountID").(string), c.Params("pageID"))
	if err != nil {
		return usecaseError(c, err)
	}
	c.Set(fiber.HeaderContentType, picture.ContentType)
	c.Set(fiber.HeaderCacheControl, "no-store, no-cache, must-revalidate")
	c.Set(fiber.HeaderPragma, "no-cache")
	return c.Send(picture.Data)
}
func (h *Handler) startMetaOAuth(c fiber.Ctx) error {
	var body struct {
		Permissions []string `json:"permissions"`
	}
	if len(c.Body()) > 0 {
		if err := c.Bind().JSON(&body); err != nil {
			return fail(c, 400, "invalid_request", "Permission selection is invalid.")
		}
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	authorizationURL, err := h.meta.AuthorizationURL(ctx, userID(c), c.Locals("accountID").(string), body.Permissions)
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(fiber.Map{"authorizationUrl": authorizationURL})
}
func (h *Handler) completeMetaOAuth(c fiber.Ctx) error {
	redirect := h.metaFrontendRedirect
	c.Set("Cache-Control", "no-store")
	c.Set("Referrer-Policy", "no-referrer")
	if c.Query("error") != "" || c.Query("error_description") != "" {
		return c.Redirect().To(redirect + "?meta=error&reason=" + url.QueryEscape("Facebook authorization was not completed."))
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	result, err := h.meta.CompleteAuthorization(ctx, c.Query("state"), c.Query("code"))
	if err != nil {
		slog.Error("meta oauth callback failed", "stage", metaOAuthFailureReason(err))
		return c.Redirect().To(redirect + "?meta=error&reason=" + url.QueryEscape(metaOAuthFailureReason(err)))
	}
	var login *usecase.LoginOutput
	var errLogin error
	if result.UserID != "" {
		login, errLogin = h.auth.LoginByUserID(ctx, result.UserID)
	} else {
		login, errLogin = h.auth.LoginOrCreateByFacebook(ctx, result.FacebookID, result.Name, result.Email)
	}
	if errLogin != nil {
		slog.Error("facebook app login failed")
		return c.Redirect().To(redirect + "?meta=error")
	}
	targetAccountID := result.AccountID
	isConnect := result.AccountID != ""
	if targetAccountID == "" && login != nil && login.User != nil && len(login.User.Accounts) > 0 {
		targetAccountID = login.User.Accounts[0].Account.ID
	}
	if targetAccountID != "" && result.AccessToken != "" {
		if isConnect {
			if err := h.meta.AttachAccount(ctx, targetAccountID, result.AccessToken); err != nil {
				slog.Warn("failed to attach meta authorization to account", "account_id", targetAccountID, "error", err)
			}
		} else {
			// At login: Import in background so sign-in redirect is instant and doesn't freeze the browser
			go func(accID, token string) {
				bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				if err := h.meta.AttachAccount(bgCtx, accID, token); err != nil {
					slog.Warn("background attach meta account failed", "account_id", accID, "error", err)
				}
			}(targetAccountID, result.AccessToken)
		}
	}
	bytes := make([]byte, 32)
	if _, err = rand.Read(bytes); err != nil {
		return fail(c, 500, "ticket_failed", "Login could not be completed.")
	}
	ticket := base64.RawURLEncoding.EncodeToString(bytes)
	h.ticketMu.Lock()
	for key, item := range h.tickets {
		if time.Now().After(item.ExpiresAt) {
			delete(h.tickets, key)
		}
	}
	h.tickets[ticket] = loginTicket{Result: login, AccountID: targetAccountID, IsConnect: isConnect, ExpiresAt: time.Now().Add(2 * time.Minute)}
	h.ticketMu.Unlock()
	redirectURL := redirect + "?ticket=" + url.QueryEscape(ticket)
	if isConnect {
		redirectURL += "&meta=connected"
	}
	return c.Redirect().To(redirectURL)
}

// metaOAuthFailureReason deliberately exposes only the failed OAuth stage.
// Raw exchange errors can contain credentials and must not enter logs or redirects.
func metaOAuthFailureReason(err error) string {
	message := err.Error()
	switch {
	case strings.Contains(message, "load Facebook login profile"):
		return "Facebook profile could not be verified."
	case strings.Contains(message, "oauth state"):
		return "The Facebook connection session expired. Start Reconnect Facebook again."
	case strings.Contains(message, "exchange authorization code"):
		return "Meta could not exchange the Facebook authorization. Check the OAuth redirect URI and try again."
	case strings.Contains(message, "exchange long-lived token"):
		return "Meta could not renew the Facebook access token. Reconnect Facebook and approve the requested access."
	case strings.Contains(message, "debug access token"), strings.Contains(message, "access token is invalid"):
		return "Meta returned an invalid Facebook access token. Reconnect Facebook and approve the requested access."
	case strings.Contains(message, "load Facebook Pages"):
		return "Meta authorized Facebook, but Page access could not be loaded. Confirm that Pages are selected in Edit settings."
	case strings.Contains(message, "encrypt Meta access token"), strings.Contains(message, "save encrypted Meta authorization"):
		return "Facebook authorized successfully, but the server could not save the connection."
	default:
		return "Facebook authorization could not be completed. Please try Reconnect Facebook again."
	}
}
func (h *Handler) verifyMetaWebhook(c fiber.Ctx) error {
	if c.Query("hub.mode") != "subscribe" || !h.meta.VerifyWebhook(c.Query("hub.verify_token")) {
		return fail(c, fiber.StatusForbidden, "webhook_verification_failed", "Webhook verification failed.")
	}
	challenge := c.Query("hub.challenge")
	if challenge == "" {
		return fail(c, fiber.StatusBadRequest, "challenge_required", "Webhook challenge is required.")
	}
	return c.SendString(challenge)
}
func (h *Handler) receiveMetaWebhook(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	body := append([]byte(nil), c.Body()...)
	if err := h.meta.ReceiveWebhook(ctx, body, c.Get("X-Hub-Signature-256")); err != nil {
		slog.Warn("meta webhook rejected", "error", err)
		if errors.Is(err, domain.ErrMetaWebhookRetry) {
			return fail(c, fiber.StatusServiceUnavailable, "webhook_retry", "Webhook processing temporarily unavailable.")
		}
		return fail(c, fiber.StatusUnauthorized, "invalid_webhook", "Webhook signature or payload is invalid.")
	}
	return c.SendStatus(fiber.StatusOK)
}
func (h *Handler) connectMetaPage(c fiber.Ctx) error {
	var body struct {
		PageID string `json:"pageId"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return fail(c, 400, "invalid_request", "Page selection is invalid.")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	page, err := h.meta.ConnectPage(ctx, userID(c), c.Locals("accountID").(string), body.PageID)
	if err != nil {
		slog.Error("meta page subscription failed", "page_id", body.PageID, "error", err)
		if strings.HasPrefix(err.Error(), "plan_limit_exceeded") {
			return fail(c, fiber.StatusForbidden, "plan_limit_exceeded", err.Error())
		}
		if errors.Is(err, usecase.ErrPageNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return fail(c, fiber.StatusNotFound, "meta_page_not_found", "The Meta Page was not found in this workspace.")
		}
		return fail(c, fiber.StatusBadGateway, "meta_subscription_failed", "Meta rejected the Page Webhook subscription: "+err.Error())
	}
	return c.JSON(fiber.Map{"page": page})
}
func (h *Handler) disconnectMetaPage(c fiber.Ctx) error {
	var body struct {
		PageID string `json:"pageId"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return fail(c, 400, "invalid_request", "Page selection is invalid.")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	page, err := h.meta.DisconnectPage(ctx, userID(c), c.Locals("accountID").(string), body.PageID)
	if err != nil {
		slog.Error("meta page unsubscription failed", "page_id", body.PageID, "error", err)
		if errors.Is(err, usecase.ErrPageNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			return fail(c, fiber.StatusNotFound, "meta_page_not_found", "The Meta Page was not found in this workspace.")
		}
		return fail(c, fiber.StatusBadGateway, "meta_unsubscription_failed", "Meta rejected the Page Webhook unsubscription: "+err.Error())
	}
	return c.JSON(fiber.Map{"page": page})
}

func (h *Handler) metaPosts(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	posts, err := h.meta.ListPosts(ctx, userID(c), c.Locals("accountID").(string), c.Params("pageID"))
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(fiber.Map{"items": posts})
}
func (h *Handler) metaAdAccounts(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	items, err := h.meta.ListAdAccounts(ctx, userID(c), c.Locals("accountID").(string))
	if err != nil {
		return usecaseError(c, err)
	}
	if h.Orders != nil {
		if e := h.Orders.RecordObservedAdAccounts(ctx, c.Locals("accountID").(string), items); e != nil {
			return fail(c, 500, "ad_coverage_storage", "Could not save account coverage.")
		}
	}
	return c.JSON(fiber.Map{"items": items})
}
func (h *Handler) metaCampaigns(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	items, err := h.meta.ListCampaigns(ctx, userID(c), c.Locals("accountID").(string), c.Params("adAccountID"))
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(fiber.Map{"items": items})
}
func (h *Handler) metaAds(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	items, err := h.meta.ListAds(ctx, userID(c), c.Locals("accountID").(string), c.Params("campaignID"))
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(fiber.Map{"items": items})
}
func (h *Handler) metaAdsInsights(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 60*time.Second)
	defer cancel()
	report, err := h.meta.AdsInsights(ctx, userID(c), c.Locals("accountID").(string), c.Params("adAccountID"), c.Query("level", "campaign"), c.Query("since"), c.Query("until"))
	if err != nil {
		if errors.Is(err, domain.ErrMetaReconnectRequired) {
			return usecaseError(c, err)
		}
		slog.Warn("Meta Ads Insights request failed", "ad_account_id", c.Params("adAccountID"), "level", c.Query("level"), "error", err)
		return fail(c, fiber.StatusBadGateway, "meta_insights_failed", "Meta could not load Ads Insights. Confirm ads_read access, the selected ad account, and the date range, then retry.")
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(report)
}
func (h *Handler) metaDemographics(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 60*time.Second)
	defer cancel()
	report, err := h.meta.Demographics(ctx, userID(c), c.Locals("accountID").(string), c.Params("adAccountID"), c.Query("level", "account"), c.Query("since"), c.Query("until"))
	if err != nil {
		if errors.Is(err, domain.ErrMetaReconnectRequired) {
			return usecaseError(c, err)
		}
		slog.Warn("Meta demographics request failed", "ad_account_id", c.Params("adAccountID"), "error", err)
		return fail(c, fiber.StatusBadGateway, "meta_demographics_failed", "Meta could not load demographics breakdown. Confirm ads_read access, then retry.")
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(report)
}
func (h *Handler) metaAudienceAnalysis(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	analysis, err := h.meta.AudienceAnalysis(ctx, userID(c), c.Locals("accountID").(string), c.Params("adAccountID"), c.Params("adSetID"))
	if err != nil {
		if errors.Is(err, domain.ErrMetaReconnectRequired) {
			return usecaseError(c, err)
		}
		slog.Warn("Meta audience analysis request failed", "ad_account_id", c.Params("adAccountID"), "adset_id", c.Params("adSetID"), "error", err)
		return fail(c, fiber.StatusBadGateway, "meta_audience_failed", "Meta could not load this audience. Confirm ads_read access and that the Ad Set belongs to the selected account.")
	}
	c.Set(fiber.HeaderCacheControl, "no-store")
	return c.JSON(analysis)
}
func (h *Handler) metaAdStatus(c fiber.Ctx) error {
	var body struct {
		Status string `json:"status"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "invalid_request", "Status selection is invalid.")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	if err := h.meta.UpdateAdEntityStatus(ctx, userID(c), c.Locals("accountID").(string), c.Params("entityType"), c.Params("entityID"), body.Status); err != nil {
		if errors.Is(err, domain.ErrMetaReconnectRequired) {
			return usecaseError(c, err)
		}
		slog.Warn("Meta ad status update failed", "entity_type", c.Params("entityType"), "entity_id", c.Params("entityID"), "error", err)
		return fail(c, fiber.StatusBadGateway, "meta_ads_update_failed", "Meta could not change this status. Confirm that the account granted ads_management and that you can manage this ad account.")
	}
	return c.JSON(fiber.Map{"id": c.Params("entityID"), "status": strings.ToUpper(body.Status)})
}

func (h *Handler) updateAdEntityBudget(c fiber.Ctx) error {
	var body struct {
		DailyBudget int64 `json:"dailyBudget"`
	}
	if err := c.Bind().JSON(&body); err != nil || body.DailyBudget <= 0 {
		return fail(c, fiber.StatusBadRequest, "invalid_request", "Daily budget is invalid or must be greater than zero.")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	if err := h.meta.UpdateAdEntityBudget(ctx, userID(c), c.Locals("accountID").(string), c.Params("entityType"), c.Params("entityID"), body.DailyBudget); err != nil {
		if errors.Is(err, domain.ErrMetaReconnectRequired) {
			return usecaseError(c, err)
		}
		slog.Warn("Meta ad budget update failed", "entity_type", c.Params("entityType"), "entity_id", c.Params("entityID"), "error", err)
		return fail(c, fiber.StatusBadGateway, "meta_budget_update_failed", "Meta could not change this budget. Confirm ads_management permission and that this entity supports budget changes.")
	}
	return c.JSON(fiber.Map{"id": c.Params("entityID"), "dailyBudget": body.DailyBudget})
}

func (h *Handler) getAdStrategySettings(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()

	targetTime := time.Now()
	if tStr := c.Query("at"); tStr != "" {
		if pt, err := time.Parse("2006-01-02", tStr); err == nil {
			targetTime = pt
		}
	}
	settings, err := h.AdAnalyzer.GetActiveStrategySettings(ctx, c.Locals("accountID").(string), c.Params("adAccountID"), targetTime)
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(settings)
}

func (h *Handler) saveAdStrategySettings(c fiber.Ctx) error {
	var input usecase.SaveStrategySettingsInput
	if err := c.Bind().JSON(&input); err != nil {
		return fail(c, fiber.StatusBadRequest, "invalid_request", "Invalid strategy settings payload.")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	settings, err := h.AdAnalyzer.SaveStrategySettings(ctx, c.Locals("accountID").(string), c.Params("adAccountID"), input)
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(settings)
}

func (h *Handler) getAdStrategySettingsHistory(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	history, err := h.AdAnalyzer.ListStrategySettingsHistory(ctx, c.Locals("accountID").(string), c.Params("adAccountID"))
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(fiber.Map{"items": history})
}

// The old analysis combined unverified order attribution, guessed cost and
// cross-currency spend. The shared commerce attribution report supersedes it.
func (h *Handler) getAdPerformanceAnalysis(c fiber.Ctx) error {
	c.Set(fiber.HeaderCacheControl, "no-store")
	return fail(c, fiber.StatusGone, "analysis_replaced", "Use /api/v1/orders/ad-profit with from, through and currency for evidence-backed financial attribution")
}
