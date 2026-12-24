package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/repository"
	"github.com/meta-super-app/backend/internal/usecase"
)

type activationMeta struct{ domain.MetaConnector }

func (activationMeta) ListPages(context.Context, string, string) ([]domain.MetaPage, error) {
	return []domain.MetaPage{{ID: "page", Connected: true, TokenReady: true}}, nil
}

func (activationMeta) ListAdAccounts(context.Context, string, string) ([]domain.MetaAdAccount, error) {
	return []domain.MetaAdAccount{{ID: "unavailable"}, {ID: "accessible"}}, nil
}

func (activationMeta) ListCampaigns(_ context.Context, _, _, account string) ([]domain.MetaCampaign, error) {
	if account == "unavailable" {
		return nil, errors.New("ad account unavailable")
	}
	return []domain.MetaCampaign{{ID: "campaign"}}, nil
}

func (activationMeta) ConnectPage(context.Context, string, string, string) (*domain.MetaPage, error) {
	return &domain.MetaPage{ID: "page"}, nil
}

func TestActivateAutomationWithUnavailableAdAccount(t *testing.T) {
	ctx := context.Background()
	repo := repository.NewMemory("")
	automation := usecase.NewAutomation(repo)
	reply := &domain.ReplySet{ID: "reply", AccountID: "shop", Items: []domain.ReplyItem{{IsEnabled: true, Content: "Hello"}}}
	if err := repo.CreateSet(ctx, reply); err != nil {
		t.Fatal(err)
	}
	products := usecase.NewProduct(repo)
	product, err := products.SaveProduct(ctx, "", "shop", domain.Product{Name: "Product", Price: "100 LAK"})
	if err != nil {
		t.Fatal(err)
	}
	flow := &domain.AutomationFlow{
		AccountID: "shop", Name: "Campaign reply", PageID: "page", ReplySetID: reply.ID, ProductID: product.ID,
		Targets: []domain.AutomationTarget{{Type: "campaign", Value: "campaign"}},
	}
	if err := automation.CreateFlow(ctx, flow); err != nil {
		t.Fatal(err)
	}
	if err := automation.SetFlowStatus(ctx, flow.ID, "shop", false); err != nil {
		t.Fatal(err)
	}

	handler := &Handler{Automation: automation, Product: products, Reply: usecase.NewReply(repo), meta: usecase.NewMeta(activationMeta{})}
	app := fiber.New()
	app.Patch("/api/v1/automations/:id/status", func(c fiber.Ctx) error {
		c.Locals("accountID", "shop")
		return handler.UpdateAutomationFlowStatus(c)
	})
	rejected := httptest.NewRequest("PATCH", "/api/v1/automations/"+flow.ID+"/status", strings.NewReader(`{"isActive":true,"targetScopes":{"campaign:campaign":{"accountId":"unavailable"}}}`))
	rejected.Header.Set("Content-Type", "application/json")
	blocked, err := app.Test(rejected)
	if err != nil {
		t.Fatal(err)
	}
	blocked.Body.Close()
	if blocked.StatusCode != 400 {
		t.Fatalf("unverifiable campaign scope returned %d, want 400", blocked.StatusCode)
	}
	before, err := automation.GetFlow(ctx, flow.ID, "shop")
	if err != nil || before.IsActive {
		t.Fatalf("unverifiable scope changed automation status: %v", err)
	}

	req := httptest.NewRequest("PATCH", "/api/v1/automations/"+flow.ID+"/status", strings.NewReader(`{"isActive":true}`))
	req.Header.Set("Content-Type", "application/json")
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("activation returned %d: %s", res.StatusCode, body)
	}
	saved, err := automation.GetFlow(ctx, flow.ID, "shop")
	if err != nil {
		t.Fatal(err)
	}
	if !saved.IsActive {
		t.Fatal("flow was not activated in the repository")
	}

	if err := automation.SetFlowStatus(ctx, flow.ID, "shop", false); err != nil {
		t.Fatal(err)
	}
	app.Put("/api/v1/automations/:id", func(c fiber.Ctx) error {
		c.Locals("accountID", "shop")
		return handler.UpdateAutomationFlow(c)
	})
	for _, tc := range []struct {
		target string
		status int
	}{
		{target: "missing-campaign", status: 400},
		{target: "campaign", status: 200},
	} {
		body, err := json.Marshal(createAutomationFlowRequest{
			Name: "Updated campaign reply", Activate: true, PageID: flow.PageID,
			ProductID: flow.ProductID, ReplySetID: flow.ReplySetID,
			Targets:      []domain.AutomationTarget{{Type: "campaign", Value: tc.target}},
			TargetScopes: map[string]automationTargetScope{"campaign:" + tc.target: {AccountID: "accessible"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("PUT", "/api/v1/automations/"+flow.ID, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := app.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		response, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != tc.status {
			t.Fatalf("PUT target %q returned %d: %s", tc.target, res.StatusCode, response)
		}
		current, err := automation.GetFlow(ctx, flow.ID, "shop")
		if err != nil {
			t.Fatal(err)
		}
		wantActive := tc.status == 200
		wantName := flow.Name
		if wantActive {
			wantName = "Updated campaign reply"
		}
		if current.IsActive != wantActive || current.Name != wantName || current.Targets[0].Value != "campaign" {
			t.Fatalf("unexpected saved flow for %q: %+v", tc.target, current)
		}
	}
}
