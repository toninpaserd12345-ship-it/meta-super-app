package usecase

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

type ChatEvent struct {
	Inbound     bool   `json:"inbound"`
	SeqID       uint64 `json:"seq_id,omitempty"`
	MID         string `json:"mid,omitempty"`
	ProviderMID string `json:"provider_mid,omitempty"`
	AccountID   string `json:"account_id"`
	PageID      string `json:"page_id"`
	SenderID    string `json:"sender_id"`
	SenderName  string `json:"sender_name"`
	SenderPic   string `json:"sender_pic"`
	Message     string `json:"message"`
	Type        string `json:"type"` // "text", "image", etc.
	Timestamp   string `json:"timestamp"`
	Platform    string `json:"platform"` // "facebook" or "whatsapp" or "system"
}

type ChatReadState struct {
	PageID   string `json:"pageId"`
	SenderID string `json:"senderId"`
	SeqID    uint64 `json:"seqId"`
}

var ErrChatReadCursor = errors.New("invalid chat read cursor")

type chatReadRepository interface {
	ReadCursors(context.Context, string, string) ([]ChatReadState, error)
	MarkRead(context.Context, string, string, ChatReadState) (ChatReadState, error)
}

func (s *ChatStream) ReadCursors(ctx context.Context, account, actor string) ([]ChatReadState, error) {
	if r, ok := s.repo.(chatReadRepository); ok {
		return r.ReadCursors(ctx, account, actor)
	}
	return nil, errors.New("chat read state unavailable")
}
func (s *ChatStream) MarkRead(ctx context.Context, account, actor string, cursor ChatReadState) (ChatReadState, error) {
	if r, ok := s.repo.(chatReadRepository); ok {
		return r.MarkRead(ctx, account, actor, cursor)
	}
	return ChatReadState{}, errors.New("chat read state unavailable")
}

type ChatRepository interface {
	SaveMessage(ctx context.Context, msg ChatEvent) error
	GetRecentMessages(ctx context.Context, accountID string, limit int) ([]ChatEvent, error)
}

type ChatStream struct {
	mu      sync.RWMutex
	clients map[string]map[chan ChatEvent]bool
	repo    ChatRepository
}

func NewChatStream(repo ChatRepository) *ChatStream {
	return &ChatStream{
		clients: make(map[string]map[chan ChatEvent]bool),
		repo:    repo,
	}
}

func (s *ChatStream) Subscribe(accountID string) chan ChatEvent {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.clients[accountID]; !ok {
		s.clients[accountID] = make(map[chan ChatEvent]bool)
	}

	ch := make(chan ChatEvent, 10)
	s.clients[accountID][ch] = true
	return ch
}

func (s *ChatStream) Unsubscribe(accountID string, ch chan ChatEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if clients, ok := s.clients[accountID]; ok {
		delete(clients, ch)
		close(ch)
		if len(clients) == 0 {
			delete(s.clients, accountID)
		}
	}
}

type durableInboundRepository interface {
	SaveInboundOnce(context.Context, ChatEvent) (ChatEvent, bool, error)
}

// Persist the provider event before notifying clients. The chat repository
// owns the durable deduplication, even when chat and core use different DBs.
func (s *ChatStream) PersistInboundOnce(ctx context.Context, event ChatEvent) (supported, inserted bool, err error) {
	if s == nil {
		return false, false, nil
	}
	repo, ok := s.repo.(durableInboundRepository)
	if !ok {
		return false, false, nil
	}
	saved, inserted, err := repo.SaveInboundOnce(ctx, event)
	if err != nil || !inserted {
		return true, inserted, err
	}
	s.publish(saved.AccountID, saved)
	return true, true, nil
}

func (s *ChatStream) PersistWhatsAppOutboundOnce(ctx context.Context, event ChatEvent) (bool, bool, error) {
	if s == nil {
		return false, false, nil
	}
	repo, ok := s.repo.(interface {
		SaveWhatsAppOutboundOnce(context.Context, ChatEvent) (ChatEvent, bool, error)
	})
	if !ok {
		return false, false, nil
	}
	saved, inserted, e := repo.SaveWhatsAppOutboundOnce(ctx, event)
	if e == nil && inserted {
		s.publish(saved.AccountID, saved)
	}
	return true, inserted, e
}

type confirmedChatRepository interface {
	SaveConfirmedOutbound(context.Context, ChatEvent) (ChatEvent, bool, error)
	FindConfirmedOutbound(context.Context, ChatEvent) (ChatEvent, bool, error)
}

func (s *ChatStream) CanPersistConfirmedOutbound() bool {
	if s == nil {
		return false
	}
	_, ok := s.repo.(confirmedChatRepository)
	return ok
}

// Provider acceptance must precede this call. Persist before notifying the UI;
// a lost HTTP response can be recovered from a confirmed exact client receipt.
func (s *ChatStream) PersistConfirmedOutbound(ctx context.Context, event ChatEvent) (ChatEvent, error) {
	if !s.CanPersistConfirmedOutbound() {
		return event, errors.New("chat persistence unavailable")
	}
	saved, inserted, err := s.repo.(confirmedChatRepository).SaveConfirmedOutbound(ctx, event)
	if err != nil {
		return event, err
	}
	if inserted {
		s.publish(saved.AccountID, saved)
	}
	return saved, nil
}
func (s *ChatStream) FindConfirmedOutbound(ctx context.Context, event ChatEvent) (ChatEvent, bool, error) {
	if !s.CanPersistConfirmedOutbound() {
		return event, false, errors.New("chat persistence unavailable")
	}
	return s.repo.(confirmedChatRepository).FindConfirmedOutbound(ctx, event)
}

func (s *ChatStream) Broadcast(accountID string, event ChatEvent) {
	// Save to DB first
	if s.repo != nil && event.Type != "lead_alert" {
		go s.repo.SaveMessage(context.Background(), event)
	}

	s.publish(accountID, event)
}

func (s *ChatStream) publish(accountID string, event ChatEvent) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if clients, ok := s.clients[accountID]; ok {
		for ch := range clients {
			select {
			case ch <- event:
			default:
				// Channel is full, drop message
			}
		}
	}
}

func (s *ChatStream) GetHistory(ctx context.Context, accountID string) ([]ChatEvent, error) {
	if s.repo != nil {
		events, err := s.repo.GetRecentMessages(ctx, accountID, 500)
		if err != nil {
			return nil, err
		}
		return collapseNoticeEchoes(events), nil
	}
	return []ChatEvent{}, nil
}

// Check the exact conversation's durable inbound sequence before a new order.
// A missing repository or read failure must not be mistaken for no new messages.
func (s *ChatStream) checkOrderReview(ctx context.Context, account, page, sender string, reviewed uint64) error {
	if s == nil || account == "" || page == "" || sender == "" {
		return ErrChatReviewUnavailable
	}
	r, ok := s.repo.(interface {
		LatestInboundSequence(context.Context, string, string, string) (uint64, error)
	})
	if !ok {
		return ErrChatReviewUnavailable
	}
	latest, err := r.LatestInboundSequence(ctx, account, page, sender)
	if err != nil {
		return ErrChatReviewUnavailable
	}
	if latest != reviewed {
		return ErrChatReviewChanged
	}
	return nil
}

// Only persisted channel evidence can identify a platform. A lead relation
// remains authoritative when there is no unique platform in chat storage.
func (s *ChatStream) customerPlatform(ctx context.Context, workspace, page, sender string) string {
	repo, ok := s.repo.(interface {
		CustomerPlatform(context.Context, string, string, string) string
	})
	if !ok {
		return ""
	}
	return repo.CustomerPlatform(ctx, workspace, page, sender)
}

// A conservative customer messaging window based on a real inbound text on the
// same tenant, verified channel and customer. No proactive messages outside it.
func (s *ChatStream) canSendBill(ctx context.Context, a, page, sender, platform string, now time.Time) (bool, error) {
	if s == nil || s.repo == nil || a == "" || page == "" || sender == "" || (platform != "facebook" && platform != "whatsapp") {
		return false, nil
	}
	if source, ok := s.repo.(interface {
		LatestInboundText(context.Context, string, string, string, string) (ChatEvent, error)
	}); ok {
		m, e := source.LatestInboundText(ctx, a, page, sender, platform)
		if e != nil {
			return false, e
		}
		if m.AccountID != a || m.PageID != page || m.SenderID != sender || m.Platform != platform {
			return false, nil
		}
		_, ok = window(m, now)
		return ok, nil
	}
	history, e := s.GetHistory(ctx, a)
	if e != nil {
		return false, e
	}
	for _, m := range history {
		if m.AccountID == a && m.PageID == page && m.SenderID == sender && m.Platform == platform {
			if _, ok := window(m, now); ok {
				return true, nil
			}
		}
	}
	return false, nil
}

// Sales-agent sends are restricted to recent inbound evidence in their workspace.
func (s *ChatStream) CanReplyExisting(ctx context.Context, a, page, sender string, now time.Time) (bool, error) {
	if s == nil || s.repo == nil || a == "" || page == "" || sender == "" {
		return false, nil
	}
	validate := func(m ChatEvent) bool {
		if !m.Inbound || m.MID == "" || m.AccountID != a || m.PageID != page || m.SenderID != sender {
			return false
		}
		switch m.Type {
		case "text", "image", "video", "audio", "file", "wa_attachment":
		default:
			return false
		}
		stamp, err := strconv.ParseInt(m.Timestamp, 10, 64)
		if err != nil || stamp <= 0 {
			return false
		}
		var at time.Time
		switch m.Platform {
		case "facebook", "instagram":
			at = time.UnixMilli(stamp)
		case "whatsapp":
			at = time.Unix(stamp, 0)
		default:
			return false
		}
		return !at.After(now) && now.Before(at.Add(24*time.Hour-time.Minute))
	}
	if source, ok := s.repo.(interface {
		LatestInboundMessage(context.Context, string, string, string) (ChatEvent, error)
	}); ok {
		m, err := source.LatestInboundMessage(ctx, a, page, sender)
		return validate(m), err
	}
	history, err := s.GetHistory(ctx, a)
	if err != nil {
		return false, err
	}
	for _, m := range history {
		if validate(m) {
			return true, nil
		}
	}
	return false, nil
}

// CanSendLinkButton requires a recent inbound message on the exact workspace,
// Page, recipient and platform; use the same conservative window as bill notices.
func (s *ChatStream) CanSendLinkButton(ctx context.Context, a, page, sender, platform string, now time.Time) (bool, error) {
	return s.canSendBill(ctx, a, page, sender, platform, now)
}

// Remove only a local automated notice shadow when a matching provider echo
// exists. Keep actual provider MIDs, inbound messages and ordinary repeated text.
func collapseNoticeEchoes(events []ChatEvent) []ChatEvent {
	type key struct{ a, p, s, text string }
	valid := func(e ChatEvent) bool {
		return e.Platform == "system" && !e.Inbound && e.Type == "text" &&
			(strings.HasPrefix(e.Message, "ສະບາຍດີ! ໃບຝາກພັດສະດຸ Anousith ຂອງທ່ານ\n") ||
				strings.HasPrefix(e.Message, "ຂອບໃຈທີ່ອຸດໜູນຮ້ານ! ອໍເດີຂອງທ່ານສ້າງສຳເລັດແລ້ວ.\n"))
	}
	index := map[key][]int64{}
	for _, e := range events {
		if valid(e) && (e.MID != "" || e.ProviderMID != "") {
			if ts, err := strconv.ParseInt(e.Timestamp, 10, 64); err == nil && ts > 0 {
				k := key{e.AccountID, e.PageID, e.SenderID, e.Message}
				index[k] = append(index[k], ts)
			}
		}
	}
	result := make([]ChatEvent, 0, len(events))
	for _, e := range events {
		shadow := false
		if valid(e) && e.MID == "" && e.ProviderMID == "" {
			if ts, err := strconv.ParseInt(e.Timestamp, 10, 64); err == nil && ts > 0 {
				for _, echo := range index[key{e.AccountID, e.PageID, e.SenderID, e.Message}] {
					d := echo - ts
					if d >= -120000 && d <= 120000 {
						shadow = true
						break
					}
				}
			}
		}
		if !shadow {
			result = append(result, e)
		}
	}
	return result
}

type chatOutboundClaimRepository interface {
	ClaimClientMessage(context.Context, string, string, string, string) (bool, error)
}

func (s *ChatStream) ClaimClientMessage(ctx context.Context, account, page, recipient, clientID string) (bool, error) {
	if s == nil || account == "" || page == "" || recipient == "" || clientID == "" {
		return false, errors.New("invalid message scope")
	}
	if r, ok := s.repo.(chatOutboundClaimRepository); ok {
		return r.ClaimClientMessage(ctx, account, page, recipient, clientID)
	}
	return false, errors.New("message queue unavailable")
}

type chatReplySetClaimRepository interface {
	ClaimReplySet(context.Context, string, string, string, string, string) (bool, error)
}

func (s *ChatStream) ClaimReplySet(ctx context.Context, account, page, recipient, setID, attemptID string) (bool, error) {
	if s == nil || account == "" || page == "" || recipient == "" || setID == "" || attemptID == "" {
		return false, errors.New("invalid reply set scope")
	}
	if r, ok := s.repo.(chatReplySetClaimRepository); ok {
		return r.ClaimReplySet(ctx, account, page, recipient, setID, attemptID)
	}
	return false, errors.New("reply queue unavailable")
}

type inboundAttachmentRepository interface {
	WhatsAppAttachment(context.Context, string, string, string) (ChatEvent, error)
}

func (s *ChatStream) WhatsAppAttachment(ctx context.Context, account, page, mid string) (ChatEvent, error) {
	if s == nil || account == "" || page == "" || mid == "" || len(page) > 50 || len(mid) > 120 {
		return ChatEvent{}, errors.New("invalid attachment scope")
	}
	repo, ok := s.repo.(inboundAttachmentRepository)
	if !ok {
		return ChatEvent{}, errors.New("attachment unavailable")
	}
	return repo.WhatsAppAttachment(ctx, account, page, mid)
}
