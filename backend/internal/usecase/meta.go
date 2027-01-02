package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/meta-super-app/backend/internal/domain"
)

var ErrPageNotFound = errors.New("meta page not found")

type Meta struct {
	connector domain.MetaConnector
	billing   domain.BillingRepository
}

func NewMeta(connector domain.MetaConnector, billing ...domain.BillingRepository) *Meta {
	var b domain.BillingRepository
	if len(billing) > 0 {
		b = billing[0]
	}
	return &Meta{connector: connector, billing: b}
}
func (u *Meta) AuthorizationURL(ctx context.Context, userID, accountID string, permissions []string) (string, error) {
	return u.connector.AuthorizationURL(ctx, userID, accountID, permissions)
}
func (u *Meta) CompleteAuthorization(ctx context.Context, state, code string) (*domain.MetaOAuthResult, error) {
	if state == "" || code == "" {
		return nil, errors.New("invalid oauth callback")
	}
	result, err := u.connector.CompleteAuthorization(ctx, state, code)
	return result, err
}
func (u *Meta) AttachAccount(ctx context.Context, accountID, accessToken string) error {
	if accountID == "" || accessToken == "" {
		return errors.New("accountID and accessToken are required")
	}
	return u.connector.AttachAccount(ctx, accountID, accessToken)
}
func (u *Meta) ListPages(ctx context.Context, userID, accountID string) ([]domain.MetaPage, error) {
	return u.connector.ListPages(ctx, userID, accountID)
}
func (u *Meta) ListSavedPages(ctx context.Context, userID, accountID string) ([]domain.MetaPage, error) {
	if saved, ok := u.connector.(interface {
		ListSavedPages(context.Context, string) ([]domain.MetaPage, error)
	}); ok {
		return saved.ListSavedPages(ctx, accountID)
	}
	return u.ListPages(ctx, userID, accountID)
}

func (u *Meta) WhatsAppDiagnostics(ctx context.Context, accountID string) (*domain.MetaWhatsAppDiagnostics, error) {
	return u.connector.WhatsAppDiagnostics(ctx, accountID)
}
func (u *Meta) WhatsAppSignupConfig(ctx context.Context) domain.MetaWhatsAppSignupConfig {
	return u.connector.WhatsAppSignupConfig(ctx)
}
func (u *Meta) CompleteWhatsAppSignup(ctx context.Context, accountID string, input domain.MetaWhatsAppSignupInput) ([]domain.MetaPage, error) {
	if accountID == "" || input.Code == "" {
		return nil, errors.New("WhatsApp signup code is required")
	}
	items, err := u.connector.CompleteWhatsAppSignup(ctx, accountID, input)
	return items, err
}
func (u *Meta) ConnectWhatsAppDirect(ctx context.Context, accountID string, input domain.MetaWhatsAppDirectInput) ([]domain.MetaPage, error) {
	if accountID == "" || strings.TrimSpace(input.AccessToken) == "" {
		return nil, errors.New("WhatsApp access token is required")
	}
	return u.connector.ConnectWhatsAppDirect(ctx, accountID, input)
}
func (u *Meta) PagePicture(ctx context.Context, accountID, pageID string) (*domain.MetaPagePicture, error) {
	if pageID == "" {
		return nil, ErrPageNotFound
	}
	return u.connector.PagePicture(ctx, accountID, pageID)
}
func (u *Meta) ConnectPage(ctx context.Context, userID, accountID, pageID string) (*domain.MetaPage, error) {
	if pageID == "" {
		return nil, ErrPageNotFound
	}

	// Quota check: verify max pages allowed by workspace subscription plan
	if u.billing != nil {
		sub, err := u.billing.GetSubscription(ctx, accountID)
		maxPages := 1 // Default free tier limit
		if err == nil && sub != nil {
			if sub.PlanID == "free" {
				maxPages = 1
			} else if (sub.Status == "active" || sub.Status == "trialing") && sub.Plan != nil && sub.Plan.MaxPages > 0 {
				maxPages = sub.Plan.MaxPages
			} else if sub.Status == "expired" {
				maxPages = 1
			}
		}

		// 1. Direct query of connected pages from database/connector state (excluding pageID)
		connectedCount, countErr := u.connector.CountConnectedPages(ctx, accountID, pageID)
		if countErr != nil || connectedCount == 0 {
			// Fallback: check via ListPages
			pages, listErr := u.connector.ListPages(ctx, userID, accountID)
			if listErr == nil {
				activeInList := 0
				for _, p := range pages {
					if p.Connected && p.ID != pageID {
						activeInList++
					}
				}
				if activeInList > connectedCount {
					connectedCount = activeInList
				}
			}
		}

		if connectedCount >= maxPages {
			return nil, fmt.Errorf("plan_limit_exceeded: Your current plan allows maximum %d connected Facebook page(s). Please upgrade to connect more pages.", maxPages)
		}
	}

	page, err := u.connector.ConnectPage(ctx, userID, accountID, pageID)
	return page, err
}
func (u *Meta) DisconnectPage(ctx context.Context, userID, accountID, pageID string) (*domain.MetaPage, error) {
	if pageID == "" {
		return nil, ErrPageNotFound
	}
	page, err := u.connector.DisconnectPage(ctx, userID, accountID, pageID)
	return page, err
}
func (u *Meta) ListPosts(ctx context.Context, userID, accountID, pageID string) ([]domain.MetaPost, error) {
	if pageID == "" {
		return nil, ErrPageNotFound
	}
	return u.connector.ListPosts(ctx, userID, accountID, pageID)
}
func (u *Meta) ListAdAccounts(ctx context.Context, userID, accountID string) ([]domain.MetaAdAccount, error) {
	return u.connector.ListAdAccounts(ctx, userID, accountID)
}
func (u *Meta) CampaignAdAccountID(ctx context.Context, accountID, campaignID string) (string, error) {
	lookup, ok := u.connector.(interface {
		CampaignAdAccountID(context.Context, string, string) (string, error)
	})
	if !ok {
		return "", errors.New("direct campaign lookup is unavailable")
	}
	return lookup.CampaignAdAccountID(ctx, accountID, campaignID)
}

func (u *Meta) ListCampaigns(ctx context.Context, userID, accountID, adAccountID string) ([]domain.MetaCampaign, error) {
	if adAccountID == "" {
		return nil, errors.New("ad account is required")
	}
	return u.connector.ListCampaigns(ctx, userID, accountID, adAccountID)
}
func (u *Meta) ListAds(ctx context.Context, userID, accountID, campaignID string) ([]domain.MetaAd, error) {
	if campaignID == "" {
		return nil, errors.New("campaign is required")
	}
	return u.connector.ListAds(ctx, userID, accountID, campaignID)
}
func (u *Meta) FinanceSpend(ctx context.Context, user, account, from, through string) (*domain.MetaFinanceSpend, error) {
	if _, _, err := ownerWindow(OwnerOverviewFilter{From: from, Through: through, Currency: "LAK"}, time.Now()); err != nil {
		return nil, err
	}
	source, ok := u.connector.(interface {
		FinanceSpend(context.Context, string, string, string, string) (*domain.MetaFinanceSpend, error)
	})
	if !ok {
		return nil, errors.New("Meta finance spend not available")
	}
	return source.FinanceSpend(ctx, user, account, from, through)
}
func (u *Meta) AdsInsights(ctx context.Context, userID, accountID, adAccountID, level, since, until string) (*domain.MetaInsightsReport, error) {
	if adAccountID == "" {
		return nil, errors.New("ad account is required")
	}
	level = strings.ToLower(strings.TrimSpace(level))
	if level != "campaign" && level != "adset" && level != "ad" {
		return nil, errors.New("insights level must be campaign, adset, or ad")
	}
	start, err := time.Parse("2006-01-02", since)
	if err != nil {
		return nil, errors.New("invalid insights start date")
	}
	stop, err := time.Parse("2006-01-02", until)
	if err != nil || stop.Before(start) || stop.Sub(start) > 366*24*time.Hour {
		return nil, errors.New("invalid insights date range")
	}
	return u.connector.AdsInsights(ctx, userID, accountID, adAccountID, level, since, until)
}
func (u *Meta) Demographics(ctx context.Context, userID, accountID, adAccountID, level, since, until string) (*domain.MetaDemographicsReport, error) {
	if strings.TrimSpace(adAccountID) == "" {
		return nil, errors.New("ad account is required")
	}
	return u.connector.Demographics(ctx, userID, accountID, adAccountID, level, since, until)
}
func (u *Meta) AudienceAnalysis(ctx context.Context, userID, accountID, adAccountID, adSetID string) (*domain.MetaAudienceAnalysis, error) {
	if strings.TrimSpace(adAccountID) == "" || strings.TrimSpace(adSetID) == "" {
		return nil, errors.New("ad account and ad set are required")
	}
	return u.connector.AudienceAnalysis(ctx, userID, accountID, adAccountID, adSetID)
}
func (u *Meta) UpdateAdEntityStatus(ctx context.Context, userID, accountID, entityType, entityID, status string) error {
	entityType = strings.ToLower(strings.TrimSpace(entityType))
	status = strings.ToUpper(strings.TrimSpace(status))
	if entityType != "campaign" && entityType != "adset" && entityType != "ad" {
		return errors.New("unsupported ad entity type")
	}
	if entityID == "" || (status != "ACTIVE" && status != "PAUSED") {
		return errors.New("invalid ad status update")
	}
	return u.connector.UpdateAdEntityStatus(ctx, userID, accountID, entityID, status)
}
func (u *Meta) UpdateAdEntityBudget(ctx context.Context, userID, accountID, entityType, entityID string, dailyBudget int64) error {
	entityType = strings.ToLower(strings.TrimSpace(entityType))
	if entityType != "campaign" && entityType != "adset" {
		return errors.New("budget update only supported for campaign and adset")
	}
	if entityID == "" || dailyBudget <= 0 {
		return errors.New("invalid ad budget update")
	}
	return u.connector.UpdateAdEntityBudget(ctx, userID, accountID, entityID, dailyBudget)
}
func (u *Meta) VerifyWebhook(token string) bool { return u.connector.VerifyWebhook(token) }
func (u *Meta) ReceiveWebhook(ctx context.Context, body []byte, signature string) error {
	return u.connector.ReceiveWebhook(ctx, body, signature)
}

func (u *Meta) SendMessage(ctx context.Context, accountID, pageID, recipientID, text string) error {
	return u.connector.SendMessage(ctx, accountID, pageID, recipientID, text)
}

func (u *Meta) SendLinkButton(ctx context.Context, accountID, pageID, recipientID, platform, text, title, link string) error {
	if native, ok := u.connector.(linkButtonSender); ok {
		return native.SendLinkButton(ctx, accountID, pageID, recipientID, platform, text, title, link)
	}
	return u.connector.SendMessage(ctx, accountID, pageID, recipientID, text)
}

// Unlike automated notices, an explicitly requested button must not fall back to text.
func (u *Meta) SendNativeLinkButton(ctx context.Context, accountID, pageID, recipientID, platform, text, title, link string) error {
	native, ok := u.connector.(linkButtonSender)
	if !ok {
		return errors.New("native link button unavailable")
	}
	return native.SendLinkButton(ctx, accountID, pageID, recipientID, platform, text, title, link)
}

func (u *Meta) SendSenderAction(ctx context.Context, accountID, pageID, recipientID, action string) error {
	return u.connector.SendSenderAction(ctx, accountID, pageID, recipientID, action)
}

func (u *Meta) SendMedia(ctx context.Context, accountID, pageID, recipientID, mediaType, mediaURL string) error {
	return u.connector.SendMedia(ctx, accountID, pageID, recipientID, mediaType, mediaURL)
}

func (u *Meta) WhatsAppMedia(ctx context.Context, account, page, reference string) (domain.WhatsAppMedia, error) {
	source, ok := u.connector.(interface {
		WhatsAppMedia(context.Context, string, string, string) (domain.WhatsAppMedia, error)
	})
	if !ok {
		return domain.WhatsAppMedia{}, errors.New("WhatsApp attachment unavailable")
	}
	return source.WhatsAppMedia(ctx, account, page, reference)
}

// The production Graph connector returns its exact provider receipt so an
// HTTP acknowledgement and message_echoes can refer to one persisted message.
func (u *Meta) SendMessageReceipt(ctx context.Context, a, p, r, text string) (string, error) {
	if c, ok := u.connector.(interface {
		SendMessageReceipt(context.Context, string, string, string, string) (string, error)
	}); ok {
		return c.SendMessageReceipt(ctx, a, p, r, text)
	}
	return "", u.SendMessage(ctx, a, p, r, text)
}
func (u *Meta) SendMediaReceipt(ctx context.Context, a, p, r, kind, media string) (string, error) {
	if c, ok := u.connector.(interface {
		SendMediaReceipt(context.Context, string, string, string, string, string) (string, error)
	}); ok {
		return c.SendMediaReceipt(ctx, a, p, r, kind, media)
	}
	return "", u.SendMedia(ctx, a, p, r, kind, media)
}
func (u *Meta) SendNativeLinkButtonReceipt(ctx context.Context, a, p, r, platform, text, title, link string) (string, error) {
	if c, ok := u.connector.(interface {
		SendLinkButtonReceipt(context.Context, string, string, string, string, string, string, string) (string, error)
	}); ok {
		return c.SendLinkButtonReceipt(ctx, a, p, r, platform, text, title, link)
	}
	return "", u.SendNativeLinkButton(ctx, a, p, r, platform, text, title, link)
}
