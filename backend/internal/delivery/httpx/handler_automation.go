package httpx

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/usecase"
)

type createAutomationRequest struct {
	PageID       string `json:"pageId"`
	TriggerType  string `json:"triggerType"`
	TriggerValue string `json:"triggerValue"`
	TriggerName  string `json:"triggerName"`
	ProductID    string `json:"productId"`
	ReplySetID   string `json:"replySetId"`
}

type automationTargetScope struct {
	AccountID  string `json:"accountId"`
	CampaignID string `json:"campaignId"`
}

type createAutomationFlowRequest struct {
	Activate         bool                             `json:"activate,omitempty"`
	Name             string                           `json:"name"`
	PageID           string                           `json:"pageId"`
	ProductID        string                           `json:"productId"`
	ReplySetID       string                           `json:"replySetId"`
	CommentReplyText string                           `json:"commentReplyText"`
	FirstMessageOnly bool                             `json:"firstMessageOnly"`
	CooldownSeconds  int                              `json:"cooldownSeconds"`
	Targets          []domain.AutomationTarget        `json:"targets"`
	TargetScopes     map[string]automationTargetScope `json:"targetScopes,omitempty"`
}

type updateAutomationFlowStatusRequest struct {
	IsActive bool `json:"isActive"`
}

type updateAutomationRequest struct {
	TriggerType  string `json:"triggerType"`
	TriggerValue string `json:"triggerValue"`
	TriggerName  string `json:"triggerName"`
	ProductID    string `json:"productId"`
	ReplySetID   string `json:"replySetId"`
	IsActive     bool   `json:"isActive"`
}

func (h *Handler) GetAutomationRules(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)

	rules, err := h.Automation.GetRules(c.Context(), accountID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"items": rules})
}

func (h *Handler) CreateAutomationRule(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)

	var req createAutomationRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if err := h.validateAutomationReferences(c, accountID, req.ProductID, req.ReplySetID); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	rule, err := h.Automation.CreateRule(c.Context(), accountID, req.PageID, req.TriggerType, req.TriggerValue, req.TriggerName, req.ProductID, req.ReplySetID)
	if err != nil {
		return automationError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(rule)
}

func (h *Handler) UpdateAutomationRule(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	id := c.Params("id")

	var req updateAutomationRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if err := h.validateAutomationReferences(c, accountID, req.ProductID, req.ReplySetID); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	err := h.Automation.UpdateRule(c.Context(), id, accountID, req.TriggerType, req.TriggerValue, req.TriggerName, req.ProductID, req.ReplySetID, req.IsActive)
	if err != nil {
		return automationError(c, err)
	}

	return c.SendStatus(fiber.StatusOK)
}

func (h *Handler) DeleteAutomationRule(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	id := c.Params("id")

	err := h.Automation.DeleteRule(c.Context(), id, accountID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	return c.SendStatus(fiber.StatusNoContent)
}

func (h *Handler) GetAutomationFlows(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	flows, err := h.Automation.GetFlows(c.Context(), accountID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"items": flows})
}

func (h *Handler) CreateAutomationFlow(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	var req createAutomationFlowRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if err := h.validateAutomationReferences(c, accountID, req.ProductID, req.ReplySetID); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if err := h.validateAutomationPage(c, accountID, req.PageID); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if err := h.validateAutomationTargets(c, accountID, req, nil); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	flow := &domain.AutomationFlow{AccountID: accountID, Name: req.Name, PageID: req.PageID, ProductID: req.ProductID, ReplySetID: req.ReplySetID, CommentReplyText: req.CommentReplyText, FirstMessageOnly: req.FirstMessageOnly, CooldownSeconds: req.CooldownSeconds, Targets: req.Targets}
	if err := h.Automation.CreateFlow(c.Context(), flow); err != nil {
		return automationError(c, err)
	}
	if req.PageID != "" && h.meta != nil {
		go func(pID, accID string) {
			subCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_, _ = h.meta.ConnectPage(subCtx, "", accID, pID)
		}(req.PageID, accountID)
	}
	return c.Status(fiber.StatusCreated).JSON(flow)
}

func (h *Handler) UpdateAutomationFlow(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	var req createAutomationFlowRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if err := h.validateAutomationReferences(c, accountID, req.ProductID, req.ReplySetID); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if err := h.validateAutomationPage(c, accountID, req.PageID); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	existing, err := h.Automation.GetFlow(c.Context(), c.Params("id"), accountID)
	if err != nil {
		return automationError(c, err)
	}
	if err := h.validateAutomationTargets(c, accountID, req, existing); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	flow := &domain.AutomationFlow{ID: c.Params("id"), AccountID: accountID, Name: req.Name, PageID: req.PageID, ProductID: req.ProductID, ReplySetID: req.ReplySetID, CommentReplyText: req.CommentReplyText, FirstMessageOnly: req.FirstMessageOnly, CooldownSeconds: req.CooldownSeconds, Targets: req.Targets}
	update := h.Automation.UpdateFlow
	if req.Activate {
		update = h.Automation.UpdateAndActivateFlow
	}
	if err := update(c.Context(), flow); err != nil {
		return automationError(c, err)
	}
	if req.PageID != "" && h.meta != nil {
		go func(pID, accID string) {
			subCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			_, _ = h.meta.ConnectPage(subCtx, "", accID, pID)
		}(req.PageID, accountID)
	}
	return c.JSON(flow)
}

func (h *Handler) UpdateAutomationFlowStatus(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	var req updateAutomationFlowStatusRequest
	if err := c.Bind().JSON(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid request body"})
	}
	if req.IsActive {
		flow, err := h.Automation.GetFlow(c.Context(), c.Params("id"), accountID)
		if err != nil {
			return automationError(c, err)
		}
		if err := h.validateAutomationPage(c, accountID, flow.PageID); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}
		if err := h.validateAutomationReferences(c, accountID, flow.ProductID, flow.ReplySetID); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}

	}
	if err := h.Automation.SetFlowStatus(c.Context(), c.Params("id"), accountID, req.IsActive); err != nil {
		return automationError(c, err)
	}
	if req.IsActive && h.meta != nil {
		if flow, err := h.Automation.GetFlow(c.Context(), c.Params("id"), accountID); err == nil && flow != nil && flow.PageID != "" {
			go func(pID, accID string) {
				subCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				_, _ = h.meta.ConnectPage(subCtx, "", accID, pID)
			}(flow.PageID, accountID)
		}
	}
	return c.SendStatus(fiber.StatusOK)
}

func (h *Handler) DeleteAutomationFlow(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	if err := h.Automation.DeleteFlow(c.Context(), c.Params("id"), accountID); err != nil {
		return automationError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// Validate newly selected targets using the workspace's Meta authorization.
// Existing bindings on the same Page have already been saved in this workspace.
// Scope hints narrow discovery for new bindings only.
func (h *Handler) validateAutomationTargets(c fiber.Ctx, accountID string, req createAutomationFlowRequest, existing *domain.AutomationFlow) error {
	ctx, cancel := context.WithTimeout(c.Context(), 45*time.Second)
	defer cancel()
	existingKeys := map[string]bool{}
	if existing != nil && existing.PageID == req.PageID {
		for _, target := range existing.Targets {
			existingKeys[target.Type+":"+target.Value] = true
		}
	}
	campaignTargets, adTargets := map[string]bool{}, map[string]bool{}
	collect := func(targets []domain.AutomationTarget) {
		for _, target := range targets {
			if target.Type == "campaign" {
				campaignTargets[target.Value] = true
			}
			if target.Type == "ad" {
				adTargets[target.Value] = true
			}
		}
	}
	collect(req.Targets)
	flows, err := h.Automation.GetFlows(ctx, accountID)
	if err != nil {
		return err
	}
	for _, flow := range flows {
		if flow.PageID == req.PageID && flow.IsActive && (existing == nil || flow.ID != existing.ID) {
			collect(flow.Targets)
		}
	}
	var posts []domain.MetaPost
	postsLoaded := false
	var accounts []domain.MetaAdAccount
	accountsLoaded := false
	campaignCache := map[string][]domain.MetaCampaign{}
	adCache := map[string][]domain.MetaAd{}
	loadAds := func(campaignID string) ([]domain.MetaAd, error) {
		if ads, loaded := adCache[campaignID]; loaded {
			return ads, nil
		}
		ads, err := h.meta.ListAds(ctx, userID(c), accountID, campaignID)
		if err != nil {
			return nil, fmt.Errorf("could not verify ad: %w", err)
		}
		adCache[campaignID] = ads
		return ads, nil
	}
	checkCampaignOverlap := func(campaignID string) error {
		if len(adTargets) == 0 {
			return nil
		}
		ads, err := loadAds(campaignID)
		if err != nil {
			return err
		}
		for _, ad := range ads {
			if adTargets[ad.ID] {
				return fmt.Errorf("campaign overlaps a selected or active ad target")
			}
		}
		return nil
	}
	for _, target := range req.Targets {
		key := target.Type + ":" + target.Value
		if existingKeys[key] {
			continue
		}
		switch target.Type {
		case "post":
			if !postsLoaded {
				var err error
				posts, err = h.meta.ListPosts(ctx, userID(c), accountID, req.PageID)
				if err != nil {
					return fmt.Errorf("could not verify post ownership: %w", err)
				}
				postsLoaded = true
			}
			found := false
			for _, post := range posts {
				if post.ID == target.Value {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("selected post is not available on this Page")
			}
		case "campaign", "ad":
			if !accountsLoaded {
				var err error
				accounts, err = h.meta.ListAdAccounts(ctx, userID(c), accountID)
				if err != nil {
					return fmt.Errorf("could not verify ad account: %w", err)
				}
				accountsLoaded = true
			}
			scope := req.TargetScopes[key]
			found := false
			var discoveryErr error
			for _, account := range accounts {
				if scope.AccountID != "" && scope.AccountID != account.ID {
					continue
				}
				campaigns, loaded := campaignCache[account.ID]
				if !loaded {
					var err error
					campaigns, err = h.meta.ListCampaigns(ctx, userID(c), accountID, account.ID)
					if err != nil {
						if scope.AccountID != "" {
							return fmt.Errorf("could not verify campaign: %w", err)
						}
						discoveryErr = fmt.Errorf("could not verify campaign: %w", err)
						continue
					}
					campaignCache[account.ID] = campaigns
				}
				for _, campaign := range campaigns {
					if target.Type == "campaign" && campaign.ID == target.Value {
						if err := checkCampaignOverlap(campaign.ID); err != nil {
							return err
						}
						found = true
						break
					}
					if target.Type != "ad" || (scope.CampaignID != "" && scope.CampaignID != campaign.ID) {
						continue
					}
					ads, err := loadAds(campaign.ID)
					if err != nil {
						if scope.CampaignID != "" {
							return err
						}
						discoveryErr = err
						continue
					}
					for _, ad := range ads {
						if ad.ID == target.Value {
							if campaignTargets[campaign.ID] {
								return fmt.Errorf("ad overlaps a selected or active campaign target")
							}
							found = true
							break
						}
					}
					if found {
						break
					}
				}
				if found {
					break
				}
			}
			// A known campaign can be absent from an account's campaign list.
			// Verify its owner using the workspace token and the same account allowlist.
			if !found && target.Type == "campaign" {
				owner, err := h.meta.CampaignAdAccountID(ctx, accountID, target.Value)
				if err == nil && owner != "" {
					owner = strings.TrimPrefix(owner, "act_")
					for _, account := range accounts {
						if scope.AccountID != "" && scope.AccountID != account.ID {
							continue
						}
						if strings.TrimPrefix(account.ID, "act_") == owner {
							if err := checkCampaignOverlap(target.Value); err != nil {
								return err
							}
							found = true
							break
						}
					}
				}
			}
			if !found {
				if discoveryErr != nil {
					return discoveryErr
				}
				return fmt.Errorf("selected ad target is not accessible to this workspace (%s ID %q)", target.Type, target.Value)
			}
		}
	}
	return nil
}

func (h *Handler) validateAutomationPage(c fiber.Ctx, accountID, pageID string) error {
	if h.meta == nil {
		return fmt.Errorf("Meta connection is unavailable")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	pages, err := h.meta.ListPages(ctx, userID(c), accountID)
	if err != nil {
		return fmt.Errorf("could not verify Page connection: %w", err)
	}
	for _, page := range pages {
		if page.ID == strings.TrimSpace(pageID) && page.Connected && page.TokenReady {
			return nil
		}
	}
	return fmt.Errorf("the selected Page is not connected to this account")
}

func (h *Handler) validateAutomationReferences(c fiber.Ctx, accountID, productID, replySetID string) error {
	productID, replySetID = strings.TrimSpace(productID), strings.TrimSpace(replySetID)
	if replySetID == "" {
		return fmt.Errorf("replySetId is required")
	}
	ctx, cancel := requestContext(c)
	defer cancel()
	replySet, err := h.Reply.GetSet(ctx, replySetID, accountID)
	if err != nil {
		return fmt.Errorf("the selected Reply Set does not belong to this account")
	}
	hasEnabledItem := false
	for _, item := range replySet.Items {
		if item.IsEnabled {
			if strings.TrimSpace(item.Content) == "" {
				return fmt.Errorf("an enabled Reply Set message is empty")
			}
			hasEnabledItem = true
		}
	}
	if !hasEnabledItem {
		return fmt.Errorf("the selected Reply Set needs at least one enabled message")
	}

	if productID != "" {
		products, err := h.Product.ListProducts(ctx, userID(c), accountID)
		if err != nil {
			return fmt.Errorf("could not verify the selected Product: %w", err)
		}
		for _, product := range products {
			if product.ID == productID {
				return nil
			}
		}
		return fmt.Errorf("the selected Product does not belong to this account")
	}
	return nil
}

func automationError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, usecase.ErrInvalidAutomationRule):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	case errors.Is(err, usecase.ErrAutomationRuleConflict):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
	default:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
}
