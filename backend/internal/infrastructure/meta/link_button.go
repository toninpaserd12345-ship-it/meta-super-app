package meta

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Native CTA buttons are only attempted with the explicitly verified channel.
// Do not retry an ambiguous provider response using a text message.
func (g *GraphConnector) SendLinkButton(ctx context.Context, accountID, pageID, recipientID, platform, text, title, link string) error {
	target, e := url.Parse(link)
	if e != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil || strings.ContainsAny(link, "\r\n\x00") || len(link) > 2048 || strings.TrimSpace(title) == "" || utf8.RuneCountInString(title) > 20 || strings.TrimSpace(text) == "" || !strings.Contains(text, link) || accountID == "" || pageID == "" || recipientID == "" {
		return errors.New("invalid link button")
	}
	page, ok := g.findOutboundPage(accountID, pageID)
	if !ok || page.AccessToken == "" {
		return errors.New("meta page not found or not connected")
	}
	wa := page.Category == "WhatsApp"
	if (platform == "whatsapp" && !wa) || (platform == "facebook" && wa) {
		return errors.New("message channel mismatch")
	}
	if platform != "facebook" && platform != "whatsapp" {
		return g.SendMessage(ctx, accountID, pageID, recipientID, text)
	}
	// Fall back only before making a native request, if the provider's
	// message-size limit prevents a valid button payload.
	if wa {
		if utf8.RuneCountInString(text) > 1024 {
			return g.sendWhatsAppMessage(ctx, page.ID, page.AccessToken, recipientID, text)
		}
		payload, e := json.Marshal(map[string]any{"messaging_product": "whatsapp", "recipient_type": "individual", "to": recipientID, "type": "interactive", "interactive": map[string]any{"type": "cta_url", "body": map[string]string{"text": text}, "action": map[string]any{"name": "cta_url", "parameters": map[string]string{"display_text": title, "url": link}}}})
		if e != nil {
			return e
		}
		return g.executeWhatsAppRequestReceipt(ctx, page.ID, page.AccessToken, payload, true)
	}
	if utf8.RuneCountInString(text) > 640 {
		return g.SendMessage(ctx, accountID, pageID, recipientID, text)
	}
	payload, e := json.Marshal(map[string]any{"recipient": map[string]string{"id": recipientID}, "messaging_type": "RESPONSE", "message": map[string]any{"attachment": map[string]any{"type": "template", "payload": map[string]any{"template_type": "button", "text": text, "buttons": []map[string]string{{"type": "web_url", "url": link, "title": title}}}}}})
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, "https://graph.facebook.com/"+g.cfg.Version+"/"+url.PathEscape(page.ID)+"/messages?access_token="+url.QueryEscape(page.AccessToken), strings.NewReader(string(payload)))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	resp, e := g.client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	var envelope struct {
		Error     *graphError `json:"error"`
		MessageID string      `json:"message_id"`
	}
	if e = json.NewDecoder(resp.Body).Decode(&envelope); e != nil {
		return errors.New("unconfirmed button response")
	}
	if resp.StatusCode >= 400 || envelope.Error != nil {
		return graphResponseError(resp.StatusCode, envelope.Error)
	}
	if strings.TrimSpace(envelope.MessageID) == "" {
		return errors.New("unconfirmed button response")
	}
	return nil
}
