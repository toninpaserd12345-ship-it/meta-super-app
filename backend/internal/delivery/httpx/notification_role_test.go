package httpx

import (
	"github.com/meta-super-app/backend/internal/domain"
	"testing"
)

func TestNotificationPermissionByRole(t *testing.T) {
	member := domain.DefaultRoleClaims[domain.RoleMember]
	allowed := func(kind string) bool {
		required := notificationPermission(kind)
		if required == "" {
			return false
		}
		for _, claim := range member {
			if claim == required {
				return true
			}
		}
		return false
	}
	if !allowed("new_lead") || !allowed("order_updates") || allowed("ad_performance") || allowed("weekly_summary") || allowed("connection_health") || allowed("unknown") {
		t.Fatal("personal operational notifications not scoped to staff permissions")
	}
}
