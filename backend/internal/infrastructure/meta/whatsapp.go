package meta

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"github.com/meta-super-app/backend/internal/usecase"
	"gorm.io/gorm"
)

// SendWhatsAppMessage sends a text message via WhatsApp Business API
func whatsappTextPayload(recipientPhone, text string) ([]byte, error) {
	return json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                recipientPhone,
		"type":              "text",
		"text": map[string]string{
			"body": text,
		},
	})
}
func (g *GraphConnector) sendWhatsAppMessage(ctx context.Context, phoneNumberID, accessToken, recipientPhone, text string) error {
	payload, err := whatsappTextPayload(recipientPhone, text)
	if err != nil {
		return err
	}
	return g.executeWhatsAppRequest(ctx, phoneNumberID, accessToken, payload)
}

// SendWhatsAppMedia sends a media message (image/video/audio) via WhatsApp Business API
func whatsappMediaPayload(recipientPhone, mediaType, mediaURL string) ([]byte, error) {
	waType := strings.ToLower(strings.TrimSpace(mediaType))
	switch waType {
	case "voice", "void":
		waType = "audio"
	case "vedio":
		waType = "video"
	case "file":
		waType = "document"
	case "image", "video", "audio", "document":
	default:
		return nil, errors.New("unsupported WhatsApp media type")
	}
	return json.Marshal(map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                recipientPhone,
		"type":              waType,
		waType: map[string]string{
			"link": mediaURL,
		},
	})
}
func (g *GraphConnector) sendWhatsAppMedia(ctx context.Context, phoneNumberID, accessToken, recipientPhone, mediaType, mediaURL string) error {
	payload, err := whatsappMediaPayload(recipientPhone, mediaType, mediaURL)
	if err != nil {
		return err
	}
	return g.executeWhatsAppRequest(ctx, phoneNumberID, accessToken, payload)
}

func (g *GraphConnector) executeWhatsAppRequest(ctx context.Context, phoneNumberID, accessToken string, payload []byte) error {
	_, e := g.executeWhatsAppRequestID(ctx, phoneNumberID, accessToken, payload)
	return e
}
func (g *GraphConnector) executeWhatsAppRequestID(ctx context.Context, phoneNumberID, accessToken string, payload []byte) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://graph.facebook.com/"+g.cfg.Version+"/"+phoneNumberID+"/messages", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken)

	resp, err := g.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}

	var envelope struct {
		Error    *graphError `json:"error"`
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	decodeErr := json.Unmarshal(body, &envelope)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || envelope.Error != nil {
		return "", graphResponseError(resp.StatusCode, envelope.Error)
	}
	if decodeErr != nil || len(envelope.Messages) != 1 || strings.TrimSpace(envelope.Messages[0].ID) == "" {
		return "", errors.New("WhatsApp message not confirmed by provider")
	}
	return strings.TrimSpace(envelope.Messages[0].ID), nil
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
	if !connection.IsConnected || connection.WABAID == "" || waba == "" || connection.WABAID != waba {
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
				if !allowAutoReply || g.automation == nil || page.AccessToken == "" {
					continue
				}
				directSet, _ := g.automation.FindReplySetByTrigger(ctx, accountID, textBody)
				var rule *domain.AutomationRule
				setID := ""
				seenKey := "whatsapp:" + phoneNumberID + ":" + senderPhone
				cooldown := 24 * time.Hour
				firstOnly := false
				if directSet != nil && directSet.AccountID == accountID && directSet.ID != "" {
					setID = directSet.ID
					seenKey += ":reply-set-name:" + setID
					cooldown = 2 * time.Second
				} else {
					rules, e := g.automation.GetKeywordRules(ctx, phoneNumberID)
					if e != nil {
						continue
					}
					for _, kr := range rules {
						if kr.AccountID == accountID && kr.PageID == phoneNumberID && kr.IsActive && kr.ID != "" && kr.ReplySetID != "" && matchesKeywords(textBody, []string{kr.TriggerValue}) {
							selected := kr
							rule = &selected
							setID = kr.ReplySetID
							seenKey += ":rule:" + kr.ID
							firstOnly = kr.FirstMessageOnly
							if kr.CooldownSeconds > 0 {
								cooldown = time.Duration(kr.CooldownSeconds) * time.Second
								if cooldown < 3*time.Second {
									cooldown = 3 * time.Second
								}
							}
							break
						}
					}
				}
				if setID == "" {
					continue
				}
				attemptAt := time.Now().Round(time.Microsecond)
				if !g.claimWhatsAppReply(ctx, accountID, seenKey, firstOnly, cooldown, attemptAt) {
					continue
				}
				if rule != nil {
					claimed, claimErr := g.claimAutoReplyOnce(ctx, accountID, "whatsapp", phoneNumberID, senderPhone, setID, attemptAt)
					if claimErr != nil || !claimed {
						g.releaseWhatsAppReply(ctx, accountID, seenKey, attemptAt)
						g.mu.Lock()
						delete(g.inFlight, seenKey)
						g.mu.Unlock()
						if claimErr != nil {
							slog.Warn("automatic reply guard unavailable")
						}
						continue
					}
				}
				// In-memory lock complements the durable claim, including test mode.
				sent, sendErr := g.sendWhatsAppReplySet(ctx, accountID, phoneNumberID, page.AccessToken, senderPhone, setID, rule)
				if sendErr == nil {
					g.releaseWhatsAppReply(ctx, accountID, seenKey, attemptAt)
				}
				g.mu.Lock()
				delete(g.inFlight, seenKey)
				g.mu.Unlock()
				if sendErr != nil {
					slog.Warn("WhatsApp automatic reply unconfirmed", "phone_number_id", phoneNumberID, "sent_some", sent)
				}

			}
		}
	}
	return nil
}

// Claim before attempting a send. An unconfirmed delivery is not retried
// automatically: the provider may have accepted it before a response failed.
func (g *GraphConnector) claimWhatsAppReply(ctx context.Context, account, key string, firstOnly bool, cooldown time.Duration, now time.Time) bool {
	g.mu.Lock()
	if g.inFlight[key] {
		g.mu.Unlock()
		return false
	}
	if g.db == nil {
		if last, ok := g.firstReplies[key]; ok && (firstOnly || now.Sub(last) < cooldown) {
			g.mu.Unlock()
			return false
		}
	}
	g.inFlight[key] = true
	g.mu.Unlock()
	if g.db != nil {
		digest := sha256.Sum256([]byte(account + "\x00" + key))
		q := "INSERT INTO whatsapp_reply_guards (key,account_id,last_attempt_at,lease_until) VALUES (?,?,?,?) ON CONFLICT (key) DO NOTHING"
		args := []any{hex.EncodeToString(digest[:]), account, now, now.Add(2 * time.Minute)}
		if !firstOnly {
			q = "INSERT INTO whatsapp_reply_guards (key,account_id,last_attempt_at,lease_until) VALUES (?,?,?,?) ON CONFLICT (key) DO UPDATE SET last_attempt_at=EXCLUDED.last_attempt_at,lease_until=EXCLUDED.lease_until WHERE whatsapp_reply_guards.account_id=EXCLUDED.account_id AND whatsapp_reply_guards.last_attempt_at<=? AND whatsapp_reply_guards.lease_until<=?"
			args = append(args, now.Add(-cooldown), now)
		}
		res := g.db.WithContext(ctx).Exec(q, args...)
		if res.Error != nil || res.RowsAffected != 1 {
			g.mu.Lock()
			delete(g.inFlight, key)
			g.mu.Unlock()
			if res.Error != nil {
				slog.Warn("WhatsApp reply guard unavailable")
			}
			return false
		}
	}
	g.mu.Lock()
	g.firstReplies[key] = now
	g.mu.Unlock()
	return true
}

func (g *GraphConnector) releaseWhatsAppReply(ctx context.Context, account, key string, attempt time.Time) {
	if g.db == nil {
		return
	}
	digest := sha256.Sum256([]byte(account + "\x00" + key))
	// Timestamp is rounded by Postgres to microseconds; compare at that precision.
	if e := g.db.WithContext(ctx).Exec("UPDATE whatsapp_reply_guards SET lease_until=? WHERE key=? AND account_id=? AND last_attempt_at=? ", time.Now(), hex.EncodeToString(digest[:]), account, attempt.Round(time.Microsecond)).Error; e != nil {
		slog.Warn("WhatsApp reply lease release unavailable")
	}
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
		var payload []byte
		if item.Type == "text" {
			payload, err = whatsappTextPayload(recipientID, item.Content)
		} else {
			payload, err = whatsappMediaPayload(recipientID, item.Type, item.Content)
		}
		if err != nil {
			return sent, err
		}
		// Do not repeat a provider-accepted message after local persistence failure.
		mid, e := g.executeWhatsAppRequestID(ctx, phoneNumberID, accessToken, payload)
		if e != nil {
			return sent, e
		}
		sent = true
		event := usecase.ChatEvent{AccountID: accountID, PageID: phoneNumberID, SenderID: recipientID, Platform: "whatsapp", Inbound: false, MID: mid, Message: item.Content, Type: item.Type, Timestamp: strconv.FormatInt(time.Now().Unix(), 10)}
		durable, _, e := g.chatStream.PersistWhatsAppOutboundOnce(ctx, event)
		if e != nil {
			return sent, e
		}
		if !durable && g.chatStream != nil {
			g.chatStream.Broadcast(accountID, event)
		}
	}
	return sent, nil
}
