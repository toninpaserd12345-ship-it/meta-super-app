package meta

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const commentBindingLifetime = 24 * time.Hour

func canonicalCommentPost(page, post string) string {
	page, post = strings.TrimSpace(page), strings.TrimSpace(post)
	if page == "" || post == "" {
		return ""
	}
	if strings.Contains(post, "_") {
		if !strings.HasPrefix(post, page+"_") || strings.TrimPrefix(post, page+"_") == "" {
			return ""
		}
		return post
	}
	return page + "_" + post
}
func newCommentBinding(account, ad, campaign, adset, story string, at time.Time) (database.MetaAdPostBinding, bool) {
	page, post, ok := strings.Cut(story, "_")
	if !ok || page == "" || post == "" || account == "" || ad == "" {
		return database.MetaAdPostBinding{}, false
	}
	return database.MetaAdPostBinding{AccountID: account, AdID: ad, PageID: page, PostID: story, CampaignID: campaign, AdSetID: adset, VerifiedAt: at}, true
}
func (g *GraphConnector) saveCommentCampaign(ctx context.Context, account, campaign string, at time.Time, bindings []database.MetaAdPostBinding) error {
	return g.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Only invalidate the old cache after the entire provider list succeeded.
		if err := tx.Where("account_id = ? AND campaign_id = ? AND verified_at <= ?", account, campaign, at).Delete(&database.MetaAdPostBinding{}).Error; err != nil {
			return err
		}
		if len(bindings) == 0 {
			return nil
		}
		unique := make(map[string]database.MetaAdPostBinding, len(bindings))
		for _, b := range bindings {
			unique[b.AdID] = b
		}
		bindings = bindings[:0]
		for _, b := range unique {
			bindings = append(bindings, b)
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "account_id"}, {Name: "ad_id"}}, DoUpdates: clause.AssignmentColumns([]string{"page_id", "post_id", "campaign_id", "ad_set_id", "verified_at"}), Where: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "meta_ad_post_bindings.verified_at <= EXCLUDED.verified_at"}}}}).CreateInBatches(bindings, 100).Error
	})
}

// Select a single current flow. A story can be reused across ads with distinct
// product rules; in that case never guess or fall through to another product.
func (g *GraphConnector) cachedCommentRule(ctx context.Context, account, page, post string) (*domain.AutomationRule, bool) {
	canonical := canonicalCommentPost(page, post)
	if canonical == "" {
		return nil, true
	}
	var rules []database.AutomationRuleModel
	if err := g.db.WithContext(ctx).Where("account_id = ? AND page_id = ? AND is_active = ?", account, page, true).Order("id").Find(&rules).Error; err != nil {
		return nil, true
	}
	var bindings []database.MetaAdPostBinding
	if err := g.db.WithContext(ctx).Where("account_id = ? AND page_id = ? AND post_id = ? AND verified_at >= ?", account, page, canonical, time.Now().Add(-commentBindingLifetime)).Find(&bindings).Error; err != nil {
		return nil, true
	}
	var hits []database.AutomationRuleModel
	for _, r := range rules {
		if r.TriggerType == "post" && canonicalCommentPost(page, r.TriggerValue) == canonical {
			return ptrRule(r), false
		}
	}
	for _, r := range rules {
		for _, b := range bindings {
			if (r.TriggerType == "campaign" && r.TriggerValue == b.CampaignID) || (r.TriggerType == "ad" && r.TriggerValue == b.AdID) || (r.TriggerType == "adset" && r.TriggerValue == b.AdSetID) {
				hits = append(hits, r)
				break
			}
		}
	}
	if len(hits) == 0 {
		return nil, false
	}
	first := hits[0]
	for _, r := range hits[1:] {
		if first.FlowID == "" || r.FlowID != first.FlowID || r.ReplySetID != first.ReplySetID || ptrString(r.ProductID) != ptrString(first.ProductID) {
			return nil, true
		}
	}
	return ptrRule(first), false
}
func ptrRule(r database.AutomationRuleModel) *domain.AutomationRule {
	v := ruleModelToDomain(r)
	return &v
}
func ptrString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// Resolve active campaign/ad stories periodically, not on each inbound comment.
// A failed or partial refresh never becomes positive evidence.
func (g *GraphConnector) RefreshCommentTargets(ctx context.Context) error {
	if g.db == nil {
		return nil
	}
	type target struct{ AccountID, PageID, TriggerType, TriggerValue string }
	var targets []target
	if err := g.db.WithContext(ctx).Table("automation_rule_models AS r").Select("DISTINCT r.account_id,r.page_id,r.trigger_type,r.trigger_value").Joins("JOIN meta_page_token_models p ON p.account_id=r.account_id AND p.page_id=r.page_id AND p.is_connected=true").Where("r.is_active=true AND r.trigger_type IN ?", []string{"campaign", "ad"}).Order("r.account_id,r.page_id,r.trigger_type,r.trigger_value").Scan(&targets).Error; err != nil {
		return err
	}
	seen := map[string]bool{}
	var errs []error
	for _, t := range targets {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		key := t.AccountID + ":" + t.TriggerType + ":" + t.TriggerValue
		if seen[key] {
			continue
		}
		seen[key] = true
		if t.TriggerType == "campaign" {
			_, err := g.ListAds(ctx, "", t.AccountID, t.TriggerValue)
			if err != nil {
				errs = append(errs, err)
			}
			continue
		}
		if err := g.refreshCommentAd(ctx, t.AccountID, t.TriggerValue); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
func (g *GraphConnector) refreshCommentAd(ctx context.Context, account, ad string) error {
	token, err := g.userToken(ctx, account)
	if err != nil || token == "" {
		return err
	}
	var response struct {
		ID         string `json:"id"`
		CampaignID string `json:"campaign_id"`
		AdSetID    string `json:"adset_id"`
		Creative   struct {
			StoryID string `json:"effective_object_story_id"`
		} `json:"creative"`
	}
	query := url.Values{"fields": {"id,campaign_id,adset_id,creative{effective_object_story_id}"}, "access_token": {token}}
	at := time.Now().UTC()
	if err = g.getJSON(ctx, "https://graph.facebook.com/"+g.cfg.Version+"/"+url.PathEscape(ad)+"?"+query.Encode(), &response); err != nil {
		return err
	}
	if response.ID != ad {
		return domain.ErrCommentInvalid
	}
	b, ok := newCommentBinding(account, ad, response.CampaignID, response.AdSetID, response.Creative.StoryID, at)
	if !ok {
		return g.db.WithContext(ctx).Where("account_id=? AND ad_id=? AND verified_at<=?", account, ad, at).Delete(&database.MetaAdPostBinding{}).Error
	}
	return g.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "account_id"}, {Name: "ad_id"}}, DoUpdates: clause.AssignmentColumns([]string{"page_id", "post_id", "campaign_id", "ad_set_id", "verified_at"}), Where: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "meta_ad_post_bindings.verified_at <= EXCLUDED.verified_at"}}}}).Create(&b).Error
}

func commentPublicText(custom string, delivered bool) string {
	if !delivered {
		return "ຂອບໃຈທີ່ສົນໃຈ! ສາມາດທັກ Inbox ເພື່ອສອບຖາມໄດ້ເລີຍເຈົ້າ."
	}
	if text := strings.TrimSpace(custom); text != "" && utf8.RuneCountInString(text) <= 2000 {
		return text
	}
	return "ສະບາຍດີ! ທາງຮ້ານໄດ້ແຈ້ງລາຍລະອຽດໃຫ້ທາງ Inbox ແລ້ວເດີ້ ກວດເບິ່ງແຊັດໄດ້ເລີຍເຈົ້າ."
}
func (g *GraphConnector) commentProductText(ctx context.Context, rule *domain.AutomationRule, items []domain.ReplyItem) string {
	var texts []string
	for _, i := range items {
		if i.IsEnabled && i.Type == "text" && strings.TrimSpace(i.Content) != "" && !strings.Contains(i.Content, "{{product.") {
			texts = append(texts, strings.TrimSpace(i.Content))
		}
	}
	if text := strings.Join(texts, "\n\n"); text != "" && utf8.RuneCountInString(text) <= 2000 {
		return text
	}
	// If the configured sequence contains only media or is too long, send actual
	// customer-facing product fields instead of the public acknowledgement.
	if rule.ProductID == "" || g.productRepo == nil {
		return ""
	}
	p, err := g.productRepo.GetProduct(ctx, rule.AccountID, rule.ProductID)
	if err != nil || p == nil || strings.TrimSpace(p.Name) == "" {
		return ""
	}
	text := strings.TrimSpace(p.Name)
	if price := strings.TrimSpace(p.Price); price != "" {
		text += "\nລາຄາ: " + price
	} else if p.SalePrice != nil && *p.SalePrice > 0 && p.Currency != "" {
		text += "\nລາຄາ: " + formatProductNumber(p.SalePrice) + " " + p.Currency
	}
	if d := strings.TrimSpace(p.Description); d != "" {
		text += "\n" + d
	}
	return truncateRunes(text, 2000)
}
