package httpx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/usecase"
)

func (h *Handler) chatStream(c fiber.Ctx) error {
	accountID := c.Locals("accountID").(string)
	if accountID == "" {
		return c.SendStatus(fiber.StatusUnauthorized)
	}

	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-store, no-cache, must-revalidate")
	c.Set("X-Accel-Buffering", "no")
	c.Set("Connection", "keep-alive")
	c.Set("Transfer-Encoding", "chunked")

	ch := h.Stream.Subscribe(accountID)
	r, w := io.Pipe()

	go func() {
		defer h.Stream.Unsubscribe(accountID, ch)
		defer w.Close()

		fmt.Fprintf(w, "retry: 3000\nevent: connected\ndata: {\"status\":\"ok\"}\n\n")
		heartbeat := time.NewTicker(20 * time.Second)
		defer heartbeat.Stop()

		for {
			select {
			case event, ok := <-ch:
				if !ok {
					return
				}
				data, _ := json.Marshal(event)
				if _, err := fmt.Fprintf(w, "event: message\ndata: %s\n\n", data); err != nil {
					return
				}
			case <-heartbeat.C:
				if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil {
					return
				}
			}
		}
	}()

	return c.SendStream(r)
}

func (h *Handler) resolveReplySet(ctx context.Context, accountID, replySetID, message string) (*domain.ReplySet, *domain.Product, error) {
	// 1. Explicit replySetID
	if replySetID != "" && h.Reply != nil {
		set, err := h.Reply.GetSet(ctx, replySetID, accountID)
		if err == nil && set != nil {
			var prod *domain.Product
			if h.Automation != nil && h.Product != nil {
				flows, _ := h.Automation.GetFlows(ctx, accountID)
				for _, f := range flows {
					if f.ReplySetID == set.ID && f.ProductID != "" {
						p, _ := h.Product.GetProduct(ctx, "", accountID, f.ProductID)
						if p != nil {
							prod = p
							break
						}
					}
				}
			}
			return set, prod, nil
		}
	}

	raw := strings.TrimSpace(message)
	if raw == "" {
		return nil, nil, nil
	}

	clean := strings.TrimSpace(strings.TrimLeft(raw, "/#:!# "))
	triggers := []string{raw}
	if clean != "" && clean != raw {
		triggers = append(triggers, clean)
	}

	// 2. Direct match by Reply Set name or code
	if h.Reply != nil {
		for _, trig := range triggers {
			set, err := h.Reply.FindSetByTrigger(ctx, accountID, trig)
			if err == nil && set != nil {
				var prod *domain.Product
				if h.Automation != nil && h.Product != nil {
					flows, _ := h.Automation.GetFlows(ctx, accountID)
					for _, f := range flows {
						if f.ReplySetID == set.ID && f.ProductID != "" {
							p, _ := h.Product.GetProduct(ctx, "", accountID, f.ProductID)
							if p != nil {
								prod = p
								break
							}
						}
					}
				}
				return set, prod, nil
			}
		}
	}

	// 3. Match by Product code / name / ID
	if h.Product != nil {
		products, prodErr := h.Product.ListProducts(ctx, "", accountID)
		if prodErr == nil {
			var flows []domain.AutomationFlow
			if h.Automation != nil {
				flows, _ = h.Automation.GetFlows(ctx, accountID)
			}
			for _, trig := range triggers {
				trigLower := strings.ToLower(trig)
				cleanTrig := strings.TrimSpace(strings.TrimLeft(trigLower, "/#:!# "))
				for _, prod := range products {
					cleanProdCode := strings.TrimSpace(strings.TrimLeft(strings.ToLower(prod.Code), "/#:!# "))
					codeMatch := (prod.Code != "" && strings.EqualFold(prod.Code, trigLower)) || (cleanTrig != "" && cleanProdCode != "" && cleanTrig == cleanProdCode)
					nameMatch := strings.EqualFold(prod.Name, trigLower) || strings.EqualFold(prod.Name, cleanTrig)
					idMatch := strings.EqualFold(prod.ID, trigLower) || strings.EqualFold(prod.ID, cleanTrig)
					if codeMatch || nameMatch || idMatch {
						// 3a. If product is linked to an active automation flow
						for _, f := range flows {
							if f.IsActive && f.ProductID == prod.ID && f.ReplySetID != "" {
								if h.Reply != nil {
									set, err := h.Reply.GetSet(ctx, f.ReplySetID, accountID)
									if err == nil && set != nil {
										pCopy := prod
										return set, &pCopy, nil
									}
								}
							}
						}

						// 3b. Product matched directly without linked flow: synthesize a Reply Set on the fly
						pCopy := prod
						synthSet := &domain.ReplySet{
							ID:        "synth-product:" + prod.ID,
							AccountID: accountID,
							Name:      prod.Name,
							Code:      prod.Code,
						}
						return synthSet, &pCopy, nil
					}
				}
			}
		}
	}

	return nil, nil, nil
}

func (h *Handler) resolvePageID(ctx context.Context, accountID, recipientID string) string {
	if recipientID != "" && h.Leads != nil {
		if lead, err := h.Leads.GetLeadBySender(ctx, accountID, recipientID); err == nil && lead != nil && lead.PageID != "" {
			return lead.PageID
		}
	}

	return ""
}

func (h *Handler) sendChatMessage(c fiber.Ctx) error {
	var body struct {
		PageID            string `json:"page_id"`
		RecipientID       string `json:"recipient_id"`
		Message           string `json:"message"`
		ReplySetID        string `json:"reply_set_id"`
		MediaURL          string `json:"media_url"`
		MediaType         string `json:"media_type"`
		MediaID           string `json:"media_id"`
		ButtonURL         string `json:"button_url"`
		ButtonTitle       string `json:"button_title"`
		Platform          string `json:"platform"`
		ClientMessageID   string `json:"client_message_id"`
		ReplySetAttemptID string `json:"reply_set_attempt_id"`
		ClientActionID    string `json:"client_action_id"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return fail(c, fiber.StatusBadRequest, "invalid_request", err.Error())
	}
	accountID := c.Locals("accountID").(string)
	if strings.TrimSpace(body.ClientMessageID) != "" && (body.ReplySetID != "" || body.MediaID != "" || body.MediaURL != "" || body.MediaType != "" || body.ButtonURL != "" || body.ButtonTitle != "") {
		return fail(c, 400, "invalid_message_id", "A queued message must be plain text.")
	}

	actionID := strings.TrimSpace(body.ClientActionID)
	if actionID != "" {
		id, err := uuid.Parse(actionID)
		if err != nil || id.String() != actionID || body.ClientMessageID != "" || body.ReplySetAttemptID != "" || body.ReplySetID != "" || body.MediaURL != "" || body.MediaType != "" || (body.MediaID == "" && body.ButtonURL == "") {
			return fail(c, 400, "invalid_chat_action", "Choose one saved media item or a native link button.")
		}
	}
	attemptID := strings.TrimSpace(body.ReplySetAttemptID)
	if attemptID != "" {
		id, err := uuid.Parse(attemptID)
		if err != nil || id.String() != attemptID || body.ClientMessageID != "" || body.MediaID != "" || body.MediaURL != "" || body.MediaType != "" || body.ButtonURL != "" || body.ButtonTitle != "" {
			return fail(c, 400, "invalid_reply_attempt", "Invalid Reply Set request.")
		}
	}

	// A sales-agent's dedicated permission must not be used to message arbitrary
	// identifiers or pass arbitrary media URLs. Existing admin capabilities stay unchanged.
	if !accountCan(c, domain.ClaimPagesConnect) && accountCan(c, domain.ClaimChatSend) {
		if strings.TrimSpace(body.PageID) == "" || strings.TrimSpace(body.RecipientID) == "" || body.MediaURL != "" || body.MediaType != "" || h.Stream == nil {
			return fail(c, 400, "chat_target_required", "Select a known customer and saved media.")
		}
		ok, e := h.Stream.CanReplyExisting(c.Context(), accountID, body.PageID, body.RecipientID, time.Now())
		if e != nil {
			return fail(c, 503, "chat_window_unavailable", "Cannot verify the conversation.")
		}
		if !ok {
			return fail(c, 403, "chat_window_closed", "Select a recent customer conversation.")
		}
	}
	if (body.ButtonURL != "" || body.ButtonTitle != "") && strings.TrimSpace(body.PageID) == "" {
		return fail(c, 400, "page_required", "Select the exact Page or WhatsApp channel.")
	}
	if strings.TrimSpace(body.PageID) == "" {
		body.PageID = h.resolvePageID(c.Context(), accountID, body.RecipientID)
	}
	if strings.TrimSpace(body.PageID) == "" {
		return fail(c, 400, "page_required", "Select the exact Page or WhatsApp channel.")
	}

	if !h.Stream.CanPersistConfirmedOutbound() {
		return fail(c, 503, "chat_storage_unavailable", "Chat storage unavailable. Nothing was sent.")
	}
	recordConfirmed := func(event usecase.ChatEvent) (usecase.ChatEvent, error) {
		// The client may disconnect after Meta accepted the message. Give the
		// isolated persistence operation a bounded independent context.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return h.Stream.PersistConfirmedOutbound(ctx, event)
	}
	// A new client UUID must not bypass an in-flight or ambiguous identical
	// action. The durable reply-attempt repository hashes the target and
	// serializes the short guard; the reserved namespace cannot be a Reply Set ID.
	claimAction := func(parts ...string) (bool, error) {
		if actionID == "" {
			actionID = uuid.NewString()
		}
		scope, err := json.Marshal(parts)
		if err != nil {
			return false, fail(c, 400, "invalid_chat_action", "Invalid send action.")
		}
		claimed, err := h.Stream.ClaimReplySet(c.Context(), accountID, body.PageID, body.RecipientID, "manual-chat-action:"+string(scope), actionID)
		if err != nil {
			return false, fail(c, 503, "outbox_unavailable", "Message queue unavailable. Nothing was sent.")
		}
		if !claimed {
			return false, fail(c, 409, "message_already_attempted", "This action was already attempted. Check the chat before another send.")
		}
		return true, nil
	}
	actionMID := func() string {
		if actionID != "" {
			return "packdee-action:" + actionID
		}
		return ""
	}
	if body.ButtonURL != "" || body.ButtonTitle != "" {
		target, err := url.Parse(body.ButtonURL)
		if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil || len(body.ButtonURL) > 2048 || strings.ContainsAny(body.ButtonURL, "\r\n\x00") ||
			strings.TrimSpace(body.ButtonTitle) == "" || utf8.RuneCountInString(body.ButtonTitle) > 20 || strings.TrimSpace(body.Message) == "" || !strings.Contains(body.Message, body.ButtonURL) || utf8.RuneCountInString(body.Message) > 640 ||
			body.MediaID != "" || body.MediaURL != "" || body.MediaType != "" || body.ReplySetID != "" {
			return fail(c, 400, "invalid_link_button", "Use a single HTTPS link and a short message.")
		}
		allowed, err := h.Stream.CanSendLinkButton(c.Context(), accountID, body.PageID, body.RecipientID, body.Platform, time.Now())
		if err != nil {
			return fail(c, 503, "chat_window_unavailable", "Cannot verify the conversation.")
		}
		if !allowed {
			return fail(c, 400, "chat_window_closed", "A recent customer message is required on this channel.")
		}
		if ok, e := claimAction("button", body.Platform, body.Message, body.ButtonURL); !ok {
			return e
		}
		providerMID, err := h.meta.SendNativeLinkButtonReceipt(c.Context(), accountID, body.PageID, body.RecipientID, body.Platform, body.Message, body.ButtonTitle, body.ButtonURL)
		if err != nil {
			return fail(c, 502, "button_unconfirmed", "Button not confirmed. Check the customer chat before sending again.")
		}
		confirmed, err := recordConfirmed(usecase.ChatEvent{AccountID: accountID, PageID: body.PageID, SenderID: body.RecipientID, Message: body.Message, MID: actionMID(), ProviderMID: providerMID, Type: "text", Timestamp: fmt.Sprintf("%d", time.Now().UnixMilli()), Platform: "system"})
		if err != nil {
			return fail(c, 502, "chat_record_unconfirmed", "Provider accepted the message but local recording is unconfirmed. Check the customer chat before sending again.")
		}
		return c.JSON(fiber.Map{"status": "success", "button_sent": true, "message_event": confirmed})
	}

	if body.MediaID != "" {
		if strings.TrimSpace(body.MediaURL) != "" || strings.TrimSpace(body.MediaType) != "" || strings.TrimSpace(body.ReplySetID) != "" || strings.TrimSpace(body.Message) != "" || body.ButtonTitle != "" || body.ButtonURL != "" || body.ReplySetAttemptID != "" {
			return fail(c, 400, "invalid_media", "Choose one saved media item.")
		}
		item, e := h.ChatMedia.Get(c.Context(), accountID, body.MediaID)
		if e != nil {
			return fail(c, 404, "media_not_found", "Media not found in this workspace.")
		}
		body.MediaURL, body.MediaType = item.URL, item.Kind
	}
	// Check if admin entered a code matching a Reply Set or requested a specific set
	var matchedSet *domain.ReplySet
	var matchedProd *domain.Product
	var resolveErr error
	if strings.TrimSpace(body.ClientMessageID) == "" {
		matchedSet, matchedProd, resolveErr = h.resolveReplySet(c.Context(), accountID, body.ReplySetID, body.Message)
	} else if body.ReplySetID != "" || body.MediaID != "" || body.MediaURL != "" || body.MediaType != "" || body.ButtonURL != "" || body.ButtonTitle != "" {
		return fail(c, 400, "invalid_message_id", "A queued message must be plain text.")
	}
	if resolveErr != nil {
		return fail(c, fiber.StatusBadRequest, "reply_set_not_found", resolveErr.Error())
	}
	if (strings.TrimSpace(body.ReplySetID) != "" || attemptID != "") && (matchedSet == nil || (body.ReplySetID != "" && matchedSet.ID != body.ReplySetID)) {
		return fail(c, fiber.StatusNotFound, "reply_set_not_found", "The selected Reply Set was not found in this workspace.")
	}
	if matchedSet != nil {
		var activeItems []domain.ReplyItem
		if strings.HasPrefix(matchedSet.ID, "synth-product:") && matchedProd != nil {
			// Synthesize product sequence: Image first (if available) + Product details and price
			if matchedProd.ImageUrl != "" {
				activeItems = append(activeItems, domain.ReplyItem{
					ID:         "synth-img-" + matchedProd.ID,
					ReplySetID: matchedSet.ID,
					Type:       "image",
					Content:    matchedProd.ImageUrl,
					OrderIndex: 1,
					IsEnabled:  true,
				})
			}
			productText := fmt.Sprintf("%s\n\n%s\n\nລາຄາ: %s", matchedProd.Name, matchedProd.Description, matchedProd.Price)
			activeItems = append(activeItems, domain.ReplyItem{
				ID:         "synth-txt-" + matchedProd.ID,
				ReplySetID: matchedSet.ID,
				Type:       "text",
				Content:    productText,
				OrderIndex: 2,
				IsEnabled:  true,
			})
		} else if h.Reply != nil {
			items, err := h.Reply.GetReplySetItems(c.Context(), matchedSet.ID, accountID)
			if err == nil && len(items) > 0 {
				for _, item := range items {
					if item.IsEnabled && strings.TrimSpace(item.Content) != "" {
						activeItems = append(activeItems, item)
					}
				}
				sort.Slice(activeItems, func(i, j int) bool {
					return activeItems[i].OrderIndex < activeItems[j].OrderIndex
				})

				if matchedProd != nil {
					for i := range activeItems {
						if activeItems[i].Type == "text" {
							activeItems[i].Content = strings.ReplaceAll(activeItems[i].Content, "{{product.name}}", matchedProd.Name)
							activeItems[i].Content = strings.ReplaceAll(activeItems[i].Content, "{{product.price}}", matchedProd.Price)
							activeItems[i].Content = strings.ReplaceAll(activeItems[i].Content, "{{product.description}}", matchedProd.Description)
						}
					}
				}
			}
		}

		if len(activeItems) > 0 {
			if strings.TrimSpace(body.PageID) == "" || strings.TrimSpace(body.RecipientID) == "" {
				return fail(c, fiber.StatusBadRequest, "missing_chat_target", "Page and recipient are required before sending a Reply Set.")
			}
			if attemptID == "" {
				attemptID = uuid.NewString()
			}
			claimed, err := h.Stream.ClaimReplySet(c.Context(), accountID, body.PageID, body.RecipientID, matchedSet.ID, attemptID)
			if err != nil {
				return fail(c, 503, "reply_queue_unavailable", "Reply Set queue unavailable. Nothing was sent.")
			}
			if !claimed {
				return fail(c, 409, "reply_already_attempted", "This Reply Set was recently attempted. Check the customer chat before sending again.")
			}
			sendCtx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			sentCount := 0
			events := make([]usecase.ChatEvent, 0, len(activeItems))
			for index, step := range activeItems {
				if sendCtx.Err() != nil {
					return fail(c, 502, "reply_set_send_failed", "Reply Set timed out. Check the customer chat before another send.")
				}
				var sendErr error
				var providerMID string
				if step.Type == "text" {
					providerMID, sendErr = h.meta.SendMessageReceipt(sendCtx, accountID, body.PageID, body.RecipientID, step.Content)
				} else {
					providerMID, sendErr = h.meta.SendMediaReceipt(sendCtx, accountID, body.PageID, body.RecipientID, step.Type, step.Content)
				}
				if sendErr != nil {
					slog.Error("failed to send reply set step", "reply_set_id", matchedSet.ID, "page_id", body.PageID, "recipient_id", body.RecipientID, "step", index+1, "type", step.Type, "error", sendErr)
					return fail(c, fiber.StatusBadGateway, "reply_set_send_failed", fmt.Sprintf("Reply Set stopped at item %d of %d. Check the customer chat before another send.", index+1, len(activeItems)))
				}
				sentCount++
				event, err := recordConfirmed(usecase.ChatEvent{AccountID: accountID, PageID: body.PageID, SenderID: body.RecipientID, Message: step.Content, ProviderMID: providerMID, Type: step.Type, Timestamp: fmt.Sprintf("%d", time.Now().UnixMilli()), Platform: "system"})
				if err != nil {
					return fail(c, 502, "chat_record_unconfirmed", fmt.Sprintf("Reply Set stopped at item %d of %d. Check customer chat before sending again.", index+1, len(activeItems)))
				}
				events = append(events, event)
			}

			return c.JSON(fiber.Map{
				"message_events": events,
				"status":         "success",
				"reply_set_sent": true,
				"reply_set_name": matchedSet.Name,
				"items_count":    sentCount,
			})
		}
		return fail(c, fiber.StatusBadRequest, "reply_set_empty", "This Reply Set has no enabled messages to send.")
	}

	if strings.TrimSpace(body.MediaURL) != "" {
		mType := strings.ToLower(strings.TrimSpace(body.MediaType))
		if mType == "voice" || mType == "void" {
			mType = "audio"
		} else if mType == "vedio" {
			mType = "video"
		} else if mType == "" {
			mType = "image"
		}
		if body.MediaID != "" {
			if ok, e := claimAction("media", body.MediaID); !ok {
				return e
			}
		}
		providerMID, err := h.meta.SendMediaReceipt(c.Context(), accountID, body.PageID, body.RecipientID, mType, body.MediaURL)
		if err != nil {
			return fail(c, fiber.StatusBadGateway, "send_unconfirmed", "Message not confirmed. Check the customer chat before sending again.")
		}
		if body.MediaID != "" {
			h.ChatMedia.Touch(c.Context(), accountID, body.MediaID)
		}
		confirmed, err := recordConfirmed(usecase.ChatEvent{AccountID: accountID, PageID: body.PageID, SenderID: body.RecipientID, Message: body.MediaURL, MID: actionMID(), ProviderMID: providerMID, Type: mType, Timestamp: fmt.Sprintf("%d", time.Now().UnixMilli()), Platform: "system"})
		if err != nil {
			return fail(c, 502, "chat_record_unconfirmed", "Provider accepted the message but local recording is unconfirmed. Check the customer chat before sending again.")
		}
		return c.JSON(fiber.Map{"status": "success", "message_event": confirmed})
	}

	if strings.TrimSpace(body.Message) == "" || strings.TrimSpace(body.RecipientID) == "" {
		return fail(c, 400, "invalid_message", "Message and recipient are required.")
	}
	clientID := strings.TrimSpace(body.ClientMessageID)
	if clientID != "" {
		id, err := uuid.Parse(clientID)
		if err != nil || id.String() != clientID {
			return fail(c, 400, "invalid_message_id", "Invalid message identifier.")
		}
		if h.Stream == nil {
			return fail(c, 503, "outbox_unavailable", "Message queue unavailable.")
		}
		claimed, err := h.Stream.ClaimClientMessage(c.Context(), accountID, body.PageID, body.RecipientID, clientID)
		if err != nil {
			return fail(c, 503, "outbox_unavailable", "Message queue unavailable.")
		}
		if !claimed {
			confirmed, found, e := h.Stream.FindConfirmedOutbound(c.Context(), usecase.ChatEvent{AccountID: accountID, PageID: body.PageID, SenderID: body.RecipientID, Message: body.Message, Type: "text", MID: "packdee-outbox:" + clientID})
			if e != nil {
				return fail(c, 503, "outbox_unavailable", "Cannot verify the earlier message.")
			}
			if found {
				return c.JSON(fiber.Map{"status": "success", "message_event": confirmed, "replayed": true})
			}
			return fail(c, 409, "message_already_attempted", "This message was already attempted. Check the chat before another send.")
		}
	}
	providerMID, err := h.meta.SendMessageReceipt(c.Context(), accountID, body.PageID, body.RecipientID, body.Message)
	if err != nil {
		return fail(c, fiber.StatusBadGateway, "send_unconfirmed", "Message not confirmed. Check the customer chat before sending again.")
	}
	event := usecase.ChatEvent{AccountID: accountID, PageID: body.PageID, SenderID: body.RecipientID, Message: body.Message, ProviderMID: providerMID, Type: "text", Timestamp: fmt.Sprintf("%d", time.Now().UnixMilli()), Platform: "system"}
	if clientID != "" {
		event.MID = "packdee-outbox:" + clientID
	}
	confirmed, err := recordConfirmed(event)
	if err != nil {
		return fail(c, 502, "chat_record_unconfirmed", "Provider accepted the message but local recording is unconfirmed. Check the customer chat before sending again.")
	}
	return c.JSON(fiber.Map{"status": "success", "message_event": confirmed})
}
