package httpx

import (
	"errors"

	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/usecase"
)

// A workspace member may adjust their own notifications, not global settings.
func notificationPermission(kind string) domain.Permission {
	switch kind {
	case "new_lead":
		return "customers:read"
	case "order_updates":
		return "orders:read"
	case "ad_performance", "weekly_summary":
		return "analytics:read"
	case "connection_health":
		return domain.ClaimPagesConnect
	}
	return ""
}
func permittedNotifications(c fiber.Ctx, items []usecase.NotificationPreference) []usecase.NotificationPreference {
	out := []usecase.NotificationPreference{}
	for _, item := range items {
		if claim := notificationPermission(item.Type); claim != "" && accountCan(c, claim) {
			out = append(out, item)
		}
	}
	return out
}
func (h *Handler) notificationPreferences(c fiber.Ctx) error {
	ctx, cancel := requestContext(c)
	defer cancel()
	items, err := h.Notifications.List(ctx, c.Locals("accountID").(string), userID(c))
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(fiber.Map{"items": permittedNotifications(c, items)})
}

func (h *Handler) saveNotificationPreferences(c fiber.Ctx) error {
	var body struct {
		Items []usecase.NotificationPreference `json:"items"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "invalid_request", "Notification preferences are invalid.")
	}
	for _, item := range body.Items {
		claim := notificationPermission(item.Type)
		if claim == "" {
			return fail(c, 400, "invalid_request", "Notification type is invalid.")
		}
		if !accountCan(c, claim) {
			return fail(c, 403, "permission_denied", "This notification type is not available for your role.")
		}
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	items, err := h.Notifications.Save(ctx, c.Locals("accountID").(string), userID(c), body.Items)
	if errors.Is(err, usecase.ErrInvalidNotificationPreference) {
		return fail(c, fiber.StatusBadRequest, "invalid_request", "Notification type or frequency is invalid.")
	}
	if err != nil {
		return usecaseError(c, err)
	}
	return c.JSON(fiber.Map{"items": permittedNotifications(c, items)})
}
