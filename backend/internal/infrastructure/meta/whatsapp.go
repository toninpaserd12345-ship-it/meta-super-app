package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/gorm"
)

// SendWhatsAppMessage sends a text message via WhatsApp Business API
func (g *GraphConnector) sendWhatsAppMessage(ctx context.Context, phoneNumberID, accessToken, recipientPhone, text string) error {
	payload, err := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                recipientPhone,
		"type":              "text",
		"text": map[string]string{
			"body": text,
		},
	})
	if err != nil {
		return err
	}
	return g.executeWhatsAppRequest(ctx, phoneNumberID, accessToken, payload)
}

// SendWhatsAppMedia sends a media message (image/video/audio) via WhatsApp Business API
func (g *GraphConnector) sendWhatsAppMedia(ctx context.Context, phoneNumberID, accessToken, recipientPhone, mediaType, mediaURL string) error {
	// WhatsApp supports: image, video, audio, document.
	waType := mediaType
	if waType == "audio" {
		waType = "audio" // same
	} else if waType == "video" {
		waType = "video"
	} else {
		waType = "image"
	}

	payload, err := json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                recipientPhone,
		"type":              waType,
		waType: map[string]string{
			"link": mediaURL,
		},
	})
	if err != nil {
		return err
	}
	return g.executeWhatsAppRequest(ctx, phoneNumberID, accessToken, payload)
}

func (g *GraphConnector) executeWhatsAppRequest(ctx context.Context, phoneNumberID, accessToken string, payload []byte) error {
	return g.executeWhatsAppRequestReceipt(ctx, phoneNumberID, accessToken, payload, false)
}
func (g *GraphConnector) executeWhatsAppRequestReceipt(ctx context.Context, phoneNumberID, accessToken string, payload []byte, requireReceipt bool) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://graph.facebook.com/"+g.cfg.Version+"/"+phoneNumberID+"/messages", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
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
		Error    *graphError `json:"error"`
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	decodeErr := json.Unmarshal(body, &envelope)
	if resp.StatusCode >= 400 || envelope.Error != nil {
		return graphResponseError(resp.StatusCode, envelope.Error)
	}
	if requireReceipt && (decodeErr != nil || len(envelope.Messages) == 0 || strings.TrimSpace(envelope.Messages[0].ID) == "") {
		return errors.New("unconfirmed button response")
	}
	return nil
}

// WhatsApp Webhook Payload Structures
type WhatsAppAttachment struct {
	ID       string `json:"id"`
	Caption  string `json:"caption,omitempty"`
	Filename string `json:"filename,omitempty"`
	MIMEType string `json:"mime_type,omitempty"`
}
type WhatsAppWebhookEvent struct {
	Object string `json:"object"`
	Entry  []struct {
		ID      string `json:"id"`
		Changes []struct {
			Field string `json:"field"`
			Value struct {
				MessagingProduct string `json:"messaging_product"`
				Metadata         struct {
					DisplayPhoneNumber string `json:"display_phone_number"`
					PhoneNumberID      string `json:"phone_number_id"`
				} `json:"metadata"`
				Contacts []struct {
					Profile struct {
						Name string `json:"name"`
					} `json:"profile"`
					WaID string `json:"wa_id"`
				} `json:"contacts"`
				Messages []struct {
					From      string `json:"from"`
					ID        string `json:"id"`
					Timestamp string `json:"timestamp"`
					Text      struct {
						Body string `json:"body"`
					} `json:"text"`
					Type     string             `json:"type"`
					Image    WhatsAppAttachment `json:"image"`
					Video    WhatsAppAttachment `json:"video"`
					Audio    WhatsAppAttachment `json:"audio"`
					Document WhatsAppAttachment `json:"document"`
					Sticker  WhatsAppAttachment `json:"sticker"`
					Button   struct {
						Text string `json:"text"`
					} `json:"button"`
					Interactive struct {
						ButtonReply struct {
							Title string `json:"title"`
						} `json:"button_reply"`
						ListReply struct {
							Title string `json:"title"`
						} `json:"list_reply"`
					} `json:"interactive"`
				} `json:"messages"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

// Webhook routing reads the saved connection rather than a potentially stale
// in-memory cached channel, particularly after a pause or workspace change.
func (g *GraphConnector) whatsappInboundPage(ctx context.Context, phone, waba string) (string, graphPage, bool, error) {
	if phone == "" {
		return "", graphPage{}, false, nil
	}
	if g.db == nil {
		a, p, ok := g.findPage(phone)
		return a, p, ok, nil
	}
	var connection database.MetaWhatsAppConnectionModel
	err := g.db.WithContext(ctx).Where("phone_number_id=?", phone).Take(&connection).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", graphPage{}, false, nil
	}
	if err != nil {
		return "", graphPage{}, false, err
	}
	if !connection.IsConnected || (connection.WABAID != "" && waba != "" && connection.WABAID != waba) {
		return "", graphPage{}, false, nil
	}
	token := g.decryptToken(connection.AccessToken)
	return connection.AccountID, graphPage{MetaPage: domain.MetaPage{ID: phone, Category: "WhatsApp", Connected: true, TokenReady: token != ""}, AccessToken: token}, true, nil
}

// processWhatsAppWebhook is called from ReceiveWebhook when object == "whatsapp_business_account"
func (g *GraphConnector) processWhatsAppWebhook(ctx context.Context, body []byte) error {
	var event WhatsAppWebhookEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return fmt.Errorf("invalid whatsapp webhook payload: %w", err)
	}

	for _, entry := range event.Entry {
		for _, change := range entry.Changes {
			if change.Field != "messages" || change.Value.MessagingProduct != "whatsapp" {
				continue
			}

			phoneNumberID := change.Value.Metadata.PhoneNumberID
			accountID, page, found, routeErr := g.whatsappInboundPage(ctx, phoneNumberID, entry.ID)
			if routeErr != nil {
				return fmt.Errorf("%w: %v", domain.ErrMetaWebhookRetry, routeErr)
			}
			if !found || !strings.EqualFold(page.Category, "WhatsApp") || !page.Connected {
				slog.Warn("WhatsApp webhook ignored for an unknown or disabled phone", "phone_number_id", phoneNumberID)
				continue
			}
			for _, message := range change.Value.Messages {
				senderPhone := message.From
				textBody := strings.TrimSpace(message.Text.Body)

				if senderPhone == "" || message.ID == "" {
					continue
				}
				eventType := "text"
				allowAutoReply := message.Type == "text" && textBody != ""
				if !allowAutoReply {
					eventType = "wa_event"
					switch message.Type {
					case "button":
						textBody = strings.TrimSpace(message.Button.Text)
					case "interactive":
						textBody = firstNonEmpty(message.Interactive.ButtonReply.Title, message.Interactive.ListReply.Title)
					case "image", "video", "audio", "document", "sticker":
						eventType = "wa_attachment"
						items := map[string]WhatsAppAttachment{"image": message.Image, "video": message.Video, "audio": message.Audio, "document": message.Document, "sticker": message.Sticker}
						ref := items[message.Type]
						raw, _ := json.Marshal(struct {
							Kind string `json:"kind"`
							WhatsAppAttachment
						}{message.Type, ref})
						textBody = string(raw)
					default:
						textBody = ""
					}
					if eventType == "wa_event" && strings.TrimSpace(textBody) == "" {
						// Persist a useful reference for non-text provider events rather than losing the conversation.
						textBody = "[WhatsApp " + message.Type + "]"
					}
				}
				senderName := ""
				for _, contact := range change.Value.Contacts {
					if contact.WaID == senderPhone {
						senderName = strings.TrimSpace(contact.Profile.Name)
						break
					}
				}
				event := usecase.ChatEvent{AccountID: accountID, PageID: phoneNumberID, SenderID: senderPhone, SenderName: senderName, Message: textBody, Type: eventType, Inbound: true, MID: message.ID, Timestamp: message.Timestamp, Platform: "whatsapp"}
				durable, accepted, persistErr := g.chatStream.PersistInboundOnce(ctx, event)
				if persistErr != nil {
					return fmt.Errorf("%w: %v", domain.ErrMetaWebhookRetry, persistErr)
				}
				if durable && !accepted {
					continue
				}
				if !durable {
					key := "whatsapp-mid:" + phoneNumberID + ":" + message.ID
					claimed, err := g.claimWebhookEvent(ctx, key)
					if err != nil {
						return fmt.Errorf("%w: %v", domain.ErrMetaWebhookRetry, err)
					}
					if !claimed {
						continue
					}
					now := time.Now()
					g.mu.Lock()
					expires, duplicate := g.recentEvents[key]
					if !duplicate || !now.Before(expires) {
						g.recentEvents[key] = now.Add(24 * time.Hour)
						duplicate = false
					}
					g.mu.Unlock()
					if duplicate {
						continue
					}
				}
				if durable && accepted && g.db != nil {
					// Update only current active phone, and only after durable chat persistence.
					if e := g.db.WithContext(ctx).Model(&database.MetaWhatsAppConnectionModel{}).Where("phone_number_id=? AND account_id=? AND is_connected=true", phoneNumberID, accountID).Update("last_inbound_at", time.Now()).Error; e != nil {
						slog.Warn("WhatsApp inbound diagnostic update unavailable")
					}
				}
				if !durable && g.chatStream != nil {
					g.chatStream.Broadcast(accountID, event)
				}
				if !allowAutoReply {
					continue
				}
				var directSet *domain.ReplySet
				if g.automation != nil {
					directSet, _ = g.automation.FindReplySetByTrigger(ctx, accountID, textBody)
				}
				seenKey := "whatsapp:" + phoneNumberID + ":" + senderPhone
				if directSet != nil {
					seenKey += ":reply-set-name:" + directSet.ID
				}
				g.mu.Lock()
				lastReply, alreadyReplied := g.firstReplies[seenKey]
				busy := g.inFlight[seenKey]
				cooldown := 24 * time.Hour
				if directSet != nil {
					cooldown = 2 * time.Second
				}
				if !busy && (!alreadyReplied || time.Since(lastReply) >= cooldown) {
					g.inFlight[seenKey] = true
				} else {
					busy = true
				}
				g.mu.Unlock()

				slog.Info("WhatsApp message received", "phone_number_id", phoneNumberID)

				if g.automation != nil && !busy && directSet != nil && page.AccessToken != "" {
					sent, sendErr := g.sendWhatsAppReplySet(ctx, accountID, phoneNumberID, page.AccessToken, senderPhone, directSet.ID, nil)
					if sendErr != nil {
						slog.Error("send WhatsApp Reply Set by name", "reply_set_id", directSet.ID, "error", sendErr)
					}
					if sent {
						g.mu.Lock()
						g.firstReplies[seenKey] = time.Now()
						g.mu.Unlock()
					}
				} else if g.automation != nil && !busy && page.AccessToken != "" {
					keywordRules, err := g.automation.GetKeywordRules(ctx, phoneNumberID)
					if err == nil {
						sent := false
						for _, kr := range keywordRules {
							if matchesKeywords(textBody, []string{kr.TriggerValue}) {
								slog.Info("WhatsApp automation triggered!", "rule_id", kr.ID)
								sent, err = g.sendWhatsAppReplySet(ctx, accountID, phoneNumberID, page.AccessToken, senderPhone, kr.ReplySetID, &kr)
								if err != nil {
									slog.Error("send WhatsApp automatic reply", "rule_id", kr.ID, "error", err)
								}
								if sent {
									g.mu.Lock()
									g.firstReplies[seenKey] = time.Now()
									g.mu.Unlock()
								}
								break
							}
						}
					}
				}
				if !busy {
					g.mu.Lock()
					delete(g.inFlight, seenKey)
					g.mu.Unlock()
				}
			}
		}
	}
	return nil
}

func (g *GraphConnector) sendWhatsAppReplySet(ctx context.Context, accountID, phoneNumberID, accessToken, recipientID, replySetID string, rule *domain.AutomationRule) (bool, error) {
	items, err := g.automation.GetReplySetItems(ctx, replySetID, accountID)
	if err != nil {
		return false, err
	}
	sent := false
	for _, item := range g.resolveReplyItemsContext(ctx, rule, items) {
		if !item.IsEnabled {
			continue
		}
		if sent {
			time.Sleep(1500 * time.Millisecond)
		}
		if item.Type == "text" {
			err = g.sendWhatsAppMessage(ctx, phoneNumberID, accessToken, recipientID, item.Content)
		} else {
			err = g.sendWhatsAppMedia(ctx, phoneNumberID, accessToken, recipientID, item.Type, item.Content)
		}
		if err != nil {
			slog.Error("whatsapp reply set step failed", "phone_number_id", phoneNumberID, "recipient", recipientID, "type", item.Type, "error", err)
			continue
		}
		sent = true
	}
	return sent, nil
}
