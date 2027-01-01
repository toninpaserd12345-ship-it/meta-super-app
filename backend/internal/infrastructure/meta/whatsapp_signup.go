package meta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm/clause"
)

func (g *GraphConnector) WhatsAppSignupConfig(_ context.Context) domain.MetaWhatsAppSignupConfig {
	return domain.MetaWhatsAppSignupConfig{
		AppID:    g.cfg.AppID,
		ConfigID: strings.TrimSpace(g.cfg.WhatsAppConfigID),
		Version:  g.cfg.Version,
		Enabled:  g.cfg.AppID != "" && strings.TrimSpace(g.cfg.WhatsAppConfigID) != "",
	}
}

// CompleteWhatsAppSignup exchanges the one-time Embedded Signup code,
// subscribes this app to the selected WABA, and stores each phone credential
// encrypted and scoped to the current workspace.
func (g *GraphConnector) CompleteWhatsAppSignup(ctx context.Context, accountID string, input domain.MetaWhatsAppSignupInput) ([]domain.MetaPage, error) {
	if strings.TrimSpace(g.cfg.WhatsAppConfigID) == "" {
		return nil, errors.New("WhatsApp Embedded Signup is not configured on the server")
	}
	if g.db == nil {
		return nil, errors.New("WhatsApp connections require database storage")
	}
	input.Code = strings.TrimSpace(input.Code)
	input.BusinessID = strings.TrimSpace(input.BusinessID)
	input.WABAID = strings.TrimSpace(input.WABAID)
	input.PhoneNumberID = strings.TrimSpace(input.PhoneNumberID)
	if input.Code == "" {
		return nil, errors.New("WhatsApp signup did not return an authorization code")
	}

	query := url.Values{
		"client_id":     {g.cfg.AppID},
		"client_secret": {g.cfg.AppSecret},
		"code":          {input.Code},
	}
	var tokenResponse struct {
		AccessToken string `json:"access_token"`
	}
	if err := g.getJSON(ctx, "https://graph.facebook.com/"+g.cfg.Version+"/oauth/access_token?"+query.Encode(), &tokenResponse); err != nil {
		return nil, fmt.Errorf("exchange WhatsApp signup code: %w", err)
	}
	if tokenResponse.AccessToken == "" {
		return nil, errors.New("Meta returned an empty WhatsApp access token")
	}

	// If WABA ID wasn't delivered via postMessage, extract it from debug_token granular scopes
	if input.WABAID == "" {
		dbg, err := g.debugToken(ctx, tokenResponse.AccessToken)
		if err == nil && dbg != nil {
			for _, gs := range dbg.Data.GranularScopes {
				if (gs.Scope == "whatsapp_business_management" || gs.Scope == "whatsapp_business_messaging") && len(gs.TargetIDs) > 0 {
					input.WABAID = strings.TrimSpace(gs.TargetIDs[0])
					break
				}
			}
			if input.WABAID == "" {
				for _, gs := range dbg.Data.GranularScopes {
					if len(gs.TargetIDs) > 0 {
						input.WABAID = strings.TrimSpace(gs.TargetIDs[0])
						break
					}
				}
			}
		}
	}
	if input.WABAID == "" {
		return nil, errors.New("WhatsApp signup did not return a WABA ID and could not resolve from token")
	}

	encryptedToken := g.encryptToken(tokenResponse.AccessToken)
	if encryptedToken == "" {
		return nil, errors.New("unable to encrypt WhatsApp access token")
	}

	var subscribedAt *time.Time
	if err := g.subscribeWhatsAppBusinessAccount(ctx, input.WABAID, tokenResponse.AccessToken); err != nil {
		slog.Warn("WhatsApp webhook subscription not confirmed", "waba_id", input.WABAID)
	} else {
		now := time.Now()
		subscribedAt = &now
	}

	phones, err := g.whatsAppPhoneNumbers(ctx, input.WABAID, tokenResponse.AccessToken)
	if err != nil {
		slog.Warn("load WhatsApp phone numbers returned error", "waba_id", input.WABAID, "error", err)
	}
	if len(phones) == 0 && input.PhoneNumberID != "" {
		var singlePhone whatsAppPhone
		pQuery := url.Values{"fields": {"id,display_phone_number,verified_name"}, "access_token": {tokenResponse.AccessToken}}
		if err := g.getJSON(ctx, "https://graph.facebook.com/"+g.cfg.Version+"/"+url.PathEscape(input.PhoneNumberID)+"?"+pQuery.Encode(), &singlePhone); err == nil && singlePhone.ID != "" {
			phones = append(phones, singlePhone)
		}
	}
	if len(phones) == 0 {
		return nil, errors.New("the selected WhatsApp account has no accessible phone number")
	}

	pages := make([]domain.MetaPage, 0, len(phones))
	for _, phone := range phones {
		if input.PhoneNumberID != "" && phone.ID != input.PhoneNumberID {
			continue
		}
		pictureURL := g.whatsAppProfilePicture(ctx, phone.ID, tokenResponse.AccessToken)
		model := database.MetaWhatsAppConnectionModel{
			PhoneNumberID:      phone.ID,
			AccountID:          accountID,
			BusinessID:         input.BusinessID,
			WABAID:             input.WABAID,
			DisplayPhoneNumber: phone.DisplayPhoneNumber,
			VerifiedName:       phone.VerifiedName,
			PictureURL:         pictureURL,
			AccessToken:        encryptedToken,
			IsConnected:        true, WebhookSubscribedAt: subscribedAt,
		}
		if err := g.saveWhatsAppConnection(ctx, model); err != nil {
			return nil, fmt.Errorf("save WhatsApp connection: %w", err)
		}
		page := graphPage{MetaPage: domain.MetaPage{
			ID:            phone.ID,
			Name:          firstNonEmpty(phone.VerifiedName, phone.DisplayPhoneNumber, "WhatsApp"),
			Category:      "WhatsApp",
			PictureURL:    pictureURL,
			PhoneNumber:   phone.DisplayPhoneNumber,
			TokenReady:    true,
			Connected:     true,
			WebhookStatus: whatsappWebhookStatus(model),
		}, AccessToken: tokenResponse.AccessToken}
		g.cachePage(accountID, page)
		pages = append(pages, page.MetaPage)
	}
	if len(pages) == 0 {
		return nil, errors.New("the selected WhatsApp phone number was not returned by Meta")
	}
	return pages, nil
}

// ConnectWhatsAppDirect connects a WhatsApp Business Account directly using a System User
// or permanent access token, bypassing Embedded Signup popups.
func (g *GraphConnector) ConnectWhatsAppDirect(ctx context.Context, accountID string, input domain.MetaWhatsAppDirectInput) ([]domain.MetaPage, error) {
	if g.db == nil {
		return nil, errors.New("WhatsApp connections require database storage")
	}
	token := strings.TrimSpace(input.AccessToken)
	if token == "" {
		return nil, errors.New("Meta WhatsApp access token is required")
	}
	wabaID := strings.TrimSpace(input.WABAID)
	phoneID := strings.TrimSpace(input.PhoneNumberID)

	// If WABA ID is not provided, attempt to detect from token
	if wabaID == "" {
		dbg, err := g.debugToken(ctx, token)
		if err == nil && dbg != nil {
			for _, gs := range dbg.Data.GranularScopes {
				if (gs.Scope == "whatsapp_business_management" || gs.Scope == "whatsapp_business_messaging") && len(gs.TargetIDs) > 0 {
					wabaID = strings.TrimSpace(gs.TargetIDs[0])
					break
				}
			}
			if wabaID == "" {
				for _, gs := range dbg.Data.GranularScopes {
					if len(gs.TargetIDs) > 0 {
						wabaID = strings.TrimSpace(gs.TargetIDs[0])
						break
					}
				}
			}
		}
	}

	encryptedToken := g.encryptToken(token)
	if encryptedToken == "" {
		return nil, errors.New("unable to encrypt WhatsApp access token")
	}

	// Subscribe webhook if WABA ID is present; lack of confirmation is visible.
	var subscribedAt *time.Time
	if wabaID != "" {
		if err := g.subscribeWhatsAppBusinessAccount(ctx, wabaID, token); err != nil {
			slog.Warn("WhatsApp webhook subscription not confirmed", "waba_id", wabaID)
		} else {
			now := time.Now()
			subscribedAt = &now
		}
	}

	// Fetch phone numbers under this WABA
	var phones []whatsAppPhone
	if wabaID != "" {
		pList, err := g.whatsAppPhoneNumbers(ctx, wabaID, token)
		if err == nil {
			phones = pList
		} else {
			slog.Warn("fetch WhatsApp phone numbers failed", "waba_id", wabaID, "error", err)
		}
	}

	// If phones list is empty and phoneID is provided, fetch direct phone
	if len(phones) == 0 && phoneID != "" {
		var singlePhone whatsAppPhone
		pQuery := url.Values{"fields": {"id,display_phone_number,verified_name"}, "access_token": {token}}
		if err := g.getJSON(ctx, "https://graph.facebook.com/"+g.cfg.Version+"/"+url.PathEscape(phoneID)+"?"+pQuery.Encode(), &singlePhone); err == nil && singlePhone.ID != "" {
			phones = append(phones, singlePhone)
		}
	}

	if len(phones) == 0 {
		return nil, errors.New("no accessible WhatsApp phone number found for this token and WABA ID")
	}

	pages := make([]domain.MetaPage, 0, len(phones))
	for _, phone := range phones {
		if phoneID != "" && phone.ID != phoneID {
			continue
		}
		pictureURL := g.whatsAppProfilePicture(ctx, phone.ID, token)
		model := database.MetaWhatsAppConnectionModel{
			PhoneNumberID:      phone.ID,
			AccountID:          accountID,
			WABAID:             wabaID,
			DisplayPhoneNumber: phone.DisplayPhoneNumber,
			VerifiedName:       phone.VerifiedName,
			PictureURL:         pictureURL,
			AccessToken:        encryptedToken,
			IsConnected:        true, WebhookSubscribedAt: subscribedAt,
		}
		if err := g.saveWhatsAppConnection(ctx, model); err != nil {
			return nil, fmt.Errorf("save WhatsApp connection: %w", err)
		}
		page := graphPage{MetaPage: domain.MetaPage{
			ID:            phone.ID,
			Name:          firstNonEmpty(phone.VerifiedName, phone.DisplayPhoneNumber, "WhatsApp"),
			Category:      "WhatsApp",
			PictureURL:    pictureURL,
			PhoneNumber:   phone.DisplayPhoneNumber,
			TokenReady:    true,
			Connected:     true,
			WebhookStatus: whatsappWebhookStatus(model),
		}, AccessToken: token}
		g.cachePage(accountID, page)
		pages = append(pages, page.MetaPage)
	}

	if len(pages) == 0 {
		return nil, errors.New("the specified WhatsApp phone number was not found")
	}
	return pages, nil
}

func (g *GraphConnector) subscribeWhatsAppBusinessAccount(ctx context.Context, wabaID, accessToken string) error {
	form := url.Values{"access_token": {accessToken}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://graph.facebook.com/"+g.cfg.Version+"/"+url.PathEscape(wabaID)+"/subscribed_apps", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := g.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	var envelope struct {
		Success bool        `json:"success"`
		Error   *graphError `json:"error"`
	}
	_ = json.Unmarshal(body, &envelope)
	if resp.StatusCode >= http.StatusBadRequest || envelope.Error != nil || !envelope.Success {
		return graphResponseError(resp.StatusCode, envelope.Error)
	}
	return nil
}

type whatsAppPhone struct {
	ID                 string `json:"id"`
	DisplayPhoneNumber string `json:"display_phone_number"`
	VerifiedName       string `json:"verified_name"`
}

func (g *GraphConnector) whatsAppPhoneNumbers(ctx context.Context, wabaID, accessToken string) ([]whatsAppPhone, error) {
	query := url.Values{"fields": {"id,display_phone_number,verified_name"}, "access_token": {accessToken}}
	var response struct {
		Data []whatsAppPhone `json:"data"`
	}
	if err := g.getJSON(ctx, "https://graph.facebook.com/"+g.cfg.Version+"/"+url.PathEscape(wabaID)+"/phone_numbers?"+query.Encode(), &response); err != nil {
		return nil, err
	}
	return response.Data, nil
}

func (g *GraphConnector) whatsAppProfilePicture(ctx context.Context, phoneID, accessToken string) string {
	query := url.Values{"fields": {"profile_picture_url"}, "access_token": {accessToken}}
	var response struct {
		Data []struct {
			PictureURL string `json:"profile_picture_url"`
		} `json:"data"`
	}
	if err := g.getJSON(ctx, "https://graph.facebook.com/"+g.cfg.Version+"/"+url.PathEscape(phoneID)+"/whatsapp_business_profile?"+query.Encode(), &response); err == nil && len(response.Data) > 0 {
		return response.Data[0].PictureURL
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (g *GraphConnector) cachePage(accountID string, page graphPage) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.sessions[accountID] == nil {
		g.sessions[accountID] = &graphSession{Pages: make(map[string]graphPage)}
	}
	if g.sessions[accountID].Pages == nil {
		g.sessions[accountID].Pages = make(map[string]graphPage)
	}
	g.sessions[accountID].Pages[page.ID] = page
}

func (g *GraphConnector) persistedWhatsAppPages(accountID string) (map[string]graphPage, error) {
	result := make(map[string]graphPage)
	if g.db == nil {
		return result, nil
	}
	var models []database.MetaWhatsAppConnectionModel
	if err := g.db.Where("account_id = ?", accountID).Find(&models).Error; err != nil {
		return nil, err
	}
	for _, model := range models {
		token := g.decryptToken(model.AccessToken)
		result[model.PhoneNumberID] = graphPage{MetaPage: domain.MetaPage{
			ID:            model.PhoneNumberID,
			Name:          firstNonEmpty(model.VerifiedName, model.DisplayPhoneNumber, "WhatsApp"),
			Category:      "WhatsApp",
			PictureURL:    model.PictureURL,
			PhoneNumber:   model.DisplayPhoneNumber,
			TokenReady:    token != "",
			Connected:     model.IsConnected,
			WebhookStatus: whatsappWebhookStatus(model), LastInboundAt: whatsappLastInbound(model),
		}, AccessToken: token}
	}
	return result, nil
}

// Local subscription success is not a verified message delivery.
func whatsappWebhookStatus(model database.MetaWhatsAppConnectionModel) string {
	if !model.IsConnected {
		return "disconnected"
	}
	if model.LastInboundAt != nil {
		return "received"
	}
	if model.WebhookSubscribedAt != nil {
		return "awaiting_inbound"
	}
	return "unverified"
}
func whatsappLastInbound(model database.MetaWhatsAppConnectionModel) int64 {
	if model.LastInboundAt == nil {
		return 0
	}
	return model.LastInboundAt.Unix()
}

// A phone is globally unique. A second workspace must never overwrite the
// first workspace's credential or silently redirect its inbound messages.
func (g *GraphConnector) saveWhatsAppConnection(ctx context.Context, model database.MetaWhatsAppConnectionModel) error {
	result := g.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "phone_number_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"business_id", "waba_id", "display_phone_number", "verified_name", "picture_url", "access_token", "is_connected", "webhook_subscribed_at", "last_inbound_at", "updated_at"}),
		Where:     clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "meta_whats_app_connection_models.account_id = EXCLUDED.account_id"}}},
	}).Create(&model)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("WhatsApp phone belongs to another workspace")
	}
	return nil
}
