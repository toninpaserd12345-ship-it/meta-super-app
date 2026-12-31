package usecase

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
)

var (
	ErrInvalidReplySetCode = errors.New("reply set code must be 2-60 characters and use only A-Z, 0-9, hyphen or underscore")
	ErrReplySetCodeExists  = errors.New("reply set code already exists in this workspace")
	ErrReplySetNameExists  = errors.New("reply set name already exists in this workspace")
	ErrInvalidReplyItems   = errors.New("invalid reply messages")
)

var replySetCodePattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,59}$`)

type Reply struct {
	repo domain.ReplyRepository
}

func NewReply(repo domain.ReplyRepository) *Reply {
	return &Reply{repo: repo}
}

func (u *Reply) CreateSet(ctx context.Context, accountID, createdBy, source, code, name string) (*domain.ReplySet, error) {
	return u.createSet(ctx, accountID, createdBy, source, code, name, nil)
}

// CreateSetWithItems validates the entire draft before creating anything.
// Legacy callers may still create an empty set via CreateSet.
func (u *Reply) CreateSetWithItems(ctx context.Context, accountID, createdBy, source, code, name string, items []domain.ReplyItem) (*domain.ReplySet, error) {
	if len(items) == 0 || len(items) > 100 || utf8.RuneCountInString(strings.TrimSpace(name)) > 120 || strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("%w: enter a name and 1–100 messages", ErrInvalidReplyItems)
	}
	normalized := append([]domain.ReplyItem(nil), items...)
	enabled := false
	for i := range normalized {
		item := &normalized[i]
		if err := normalizeReplyItem(item, i); err != nil {
			return nil, err
		}
		if item.IsEnabled {
			enabled = true
			if item.Type != "text" {
				parsed, err := url.Parse(strings.TrimSpace(item.Content))
				if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
					return nil, fmt.Errorf("%w: media in message %d must use a valid HTTPS URL", ErrInvalidReplyItems, i+1)
				}
			} else if utf8.RuneCountInString(item.Content) > 2000 {
				return nil, fmt.Errorf("%w: text in message %d exceeds 2000 characters", ErrInvalidReplyItems, i+1)
			}
		}
		item.ID = ""
		item.ReplySetID = ""
		item.OrderIndex = i
	}
	if !enabled {
		return nil, fmt.Errorf("%w: at least one message must be enabled", ErrInvalidReplyItems)
	}
	return u.createSet(ctx, accountID, createdBy, source, code, name, normalized)
}

func (u *Reply) createSet(ctx context.Context, accountID, createdBy, source, code, name string, items []domain.ReplyItem) (*domain.ReplySet, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("set name cannot be empty")
	}
	if err := u.ensureNameAvailable(ctx, accountID, name, ""); err != nil {
		return nil, err
	}
	code = normalizeReplySetCode(code)
	if code == "" {
		code = generatedReplySetCode(name)
	}
	if !replySetCodePattern.MatchString(code) {
		return nil, ErrInvalidReplySetCode
	}
	if err := u.ensureCodeAvailable(ctx, accountID, code, ""); err != nil {
		return nil, err
	}

	set := &domain.ReplySet{
		AccountID: accountID,
		CreatedBy: createdBy,
		Source:    source,
		Code:      code,
		Name:      name,
		Items:     items,
	}

	if err := u.repo.CreateSet(ctx, set); err != nil {
		return nil, err
	}

	return set, nil
}

func (u *Reply) GetSets(ctx context.Context, accountID string) ([]domain.ReplySet, error) {
	return u.repo.GetSetsByAccountID(ctx, accountID)
}

// FindSetByTrigger resolves a customer-entered Reply Set name. Matching is
// exact after trimming whitespace and is case-insensitive, so a name never
// fires on an unrelated sentence or partial word. Code remains a backwards-
// compatible alias for Reply Sets created by earlier releases.
func (u *Reply) FindSetByTrigger(ctx context.Context, accountID, trigger string) (*domain.ReplySet, error) {
	trigger = strings.TrimSpace(trigger)
	if trigger == "" {
		return nil, nil
	}
	sets, err := u.repo.GetSetsByAccountID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	var matched *domain.ReplySet
	for index := range sets {
		if strings.EqualFold(strings.TrimSpace(sets[index].Name), trigger) {
			if matched != nil {
				return nil, ErrReplySetNameExists
			}
			set := sets[index]
			matched = &set
		}
	}
	if matched != nil {
		return matched, nil
	}
	// Backwards compatibility for customers who already received an old code.
	for index := range sets {
		if strings.EqualFold(sets[index].Code, trigger) {
			set := sets[index]
			return &set, nil
		}
	}

	// Also support command-like triggers with prefixes: /code, #code, :code
	stripped := strings.TrimSpace(strings.TrimLeft(trigger, "/#:!#"))
	if stripped != "" && stripped != trigger {
		for index := range sets {
			if strings.EqualFold(strings.TrimSpace(sets[index].Name), stripped) || (sets[index].Code != "" && strings.EqualFold(sets[index].Code, stripped)) {
				set := sets[index]
				return &set, nil
			}
		}
	}

	return nil, nil
}

func (u *Reply) GetSet(ctx context.Context, setID string, accountID string) (*domain.ReplySet, error) {
	set, err := u.repo.GetSetByID(ctx, setID)
	if err != nil {
		return nil, err
	}

	// Ensure the set belongs to this account
	if set.AccountID != accountID {
		return nil, fmt.Errorf("unauthorized to access this set")
	}

	return set, nil
}

func (u *Reply) UpdateSet(ctx context.Context, setID string, accountID string, code string, name string) error {
	set, err := u.GetSet(ctx, setID, accountID)
	if err != nil {
		return err
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("set name cannot be empty")
	}
	if err := u.ensureNameAvailable(ctx, accountID, name, setID); err != nil {
		return err
	}
	code = normalizeReplySetCode(code)
	if code == "" {
		code = set.Code
	}
	if code == "" {
		code = generatedReplySetCode(name)
	}
	if !replySetCodePattern.MatchString(code) {
		return ErrInvalidReplySetCode
	}
	if err := u.ensureCodeAvailable(ctx, accountID, code, setID); err != nil {
		return err
	}

	set.Code = code
	set.Name = name
	return u.repo.UpdateSet(ctx, set)
}

func normalizeReplySetCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func generatedReplySetCode(name string) string {
	var builder strings.Builder
	lastSeparator := false
	for _, char := range strings.ToUpper(name) {
		if (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') {
			builder.WriteRune(char)
			lastSeparator = false
		} else if builder.Len() > 0 && !lastSeparator {
			builder.WriteByte('-')
			lastSeparator = true
		}
	}
	base := strings.Trim(builder.String(), "-")
	if len(base) > 46 {
		base = strings.TrimRight(base[:46], "-")
	}
	if len(base) < 2 {
		base = "REPLY"
	}
	return base + "-" + strings.ToUpper(uuid.NewString()[:8])
}

func (u *Reply) ensureCodeAvailable(ctx context.Context, accountID, code, excludeID string) error {
	sets, err := u.repo.GetSetsByAccountID(ctx, accountID)
	if err != nil {
		return err
	}
	for _, set := range sets {
		if set.ID != excludeID && strings.EqualFold(set.Code, code) {
			return ErrReplySetCodeExists
		}
	}
	return nil
}

func (u *Reply) ensureNameAvailable(ctx context.Context, accountID, name, excludeID string) error {
	sets, err := u.repo.GetSetsByAccountID(ctx, accountID)
	if err != nil {
		return err
	}
	for _, set := range sets {
		if set.ID != excludeID && strings.EqualFold(strings.TrimSpace(set.Name), name) {
			return ErrReplySetNameExists
		}
	}
	return nil
}

func (u *Reply) DeleteSet(ctx context.Context, setID string, accountID string) error {
	_, err := u.GetSet(ctx, setID, accountID) // check permission
	if err != nil {
		return err
	}

	return u.repo.DeleteSet(ctx, setID)
}

func normalizeReplyItem(item *domain.ReplyItem, index int) error {
	switch strings.ToLower(strings.TrimSpace(item.Type)) {
	case "voice", "void", "audio":
		item.Type = "audio"
	case "video", "vedio":
		item.Type = "video"
	case "image", "photo", "picture":
		item.Type = "image"
	case "text":
		item.Type = "text"
	default:
		return fmt.Errorf("%w: unsupported type at message %d", ErrInvalidReplyItems, index+1)
	}
	if item.IsEnabled && strings.TrimSpace(item.Content) == "" {
		return fmt.Errorf("%w: empty message %d", ErrInvalidReplyItems, index+1)
	}
	return nil
}

func (u *Reply) UpdateItems(ctx context.Context, setID string, accountID string, items []domain.ReplyItem) error {
	_, err := u.GetSet(ctx, setID, accountID) // check permission
	if err != nil {
		return err
	}

	for i := range items {
		if err := normalizeReplyItem(&items[i], i); err != nil {
			return err
		}
	}

	return u.repo.UpdateItems(ctx, setID, items)
}

func (u *Reply) GetReplySetItems(ctx context.Context, setID string, accountID string) ([]domain.ReplyItem, error) {
	set, err := u.GetSet(ctx, setID, accountID)
	if err != nil {
		return nil, err
	}
	return set.Items, nil
}
