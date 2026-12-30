package repository

import (
	"context"
	"sort"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	"github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
)

func automationAudit(tx *gorm.DB, ctx context.Context, account, target, action, detail string) error {
	actor := domain.AuditActor(ctx)
	if actor == "" {
		return nil
	}
	if scoped := domain.AuditWorkspace(ctx); scoped != "" && scoped != account {
		return gorm.ErrRecordNotFound
	}
	return tx.Create(&database.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: account, ActorID: actor, TargetID: target, Action: action, Detail: detail}).Error
}
func automationScope(tx *gorm.DB, ctx context.Context) *gorm.DB {
	if a := domain.AuditWorkspace(ctx); a != "" {
		return tx.Where("account_id=?", a)
	}
	return tx
}

// Ensure Gorm implements AutomationRepository
// var _ domain.AutomationRepository = (*GormRepository)(nil)

func (r *GormRepository) CreateRule(ctx context.Context, rule *domain.AutomationRule) error {
	id := uuid.New().String()
	rule.ID = id
	model := database.AutomationRuleModel{
		ID:           id,
		AccountID:    rule.AccountID,
		PageID:       rule.PageID,
		TriggerType:  rule.TriggerType,
		TriggerName:  rule.TriggerName,
		TriggerValue: rule.TriggerValue,
		ProductID: func() *string {
			if rule.ProductID == "" {
				return nil
			}
			return &rule.ProductID
		}(),
		ReplySetID:       rule.ReplySetID,
		FlowID:           rule.FlowID,
		FlowName:         rule.FlowName,
		CommentReplyText: rule.CommentReplyText,
		FirstMessageOnly: rule.FirstMessageOnly,
		CooldownSeconds:  rule.CooldownSeconds,
		IsActive:         rule.IsActive,
	}

	if err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Create(&model).Error; e != nil {
			return e
		}
		return automationAudit(tx, ctx, rule.AccountID, id, "automation_rule_created", "")
	}); err != nil {
		return err
	}

	rule.CreatedAt = model.CreatedAt
	rule.UpdatedAt = model.UpdatedAt
	return nil
}

func (r *GormRepository) GetRulesByAccountID(ctx context.Context, accountID string) ([]domain.AutomationRule, error) {
	var models []database.AutomationRuleModel
	if err := r.db.WithContext(ctx).Where("account_id = ?", accountID).Find(&models).Error; err != nil {
		return nil, err
	}

	var rules []domain.AutomationRule
	for _, m := range models {
		rules = append(rules, toDomainAutomationRule(m))
	}
	return rules, nil
}

func (r *GormRepository) GetRuleByID(ctx context.Context, id string) (*domain.AutomationRule, error) {
	var model database.AutomationRuleModel
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&model).Error; err != nil {
		return nil, err
	}
	rule := toDomainAutomationRule(model)
	return &rule, nil
}

func (r *GormRepository) GetRulesByPageAndTrigger(ctx context.Context, pageID, triggerType, triggerValue string) ([]domain.AutomationRule, error) {
	var models []database.AutomationRuleModel
	if err := r.db.WithContext(ctx).Where("page_id = ? AND trigger_type = ? AND trigger_value = ? AND is_active = ?", pageID, triggerType, triggerValue, true).Find(&models).Error; err != nil {
		return nil, err
	}

	var rules []domain.AutomationRule
	for _, m := range models {
		rules = append(rules, toDomainAutomationRule(m))
	}
	return rules, nil
}

func (r *GormRepository) GetRulesByPageAndType(ctx context.Context, pageID, triggerType string) ([]domain.AutomationRule, error) {
	var models []database.AutomationRuleModel
	if err := r.db.WithContext(ctx).Where("page_id = ? AND trigger_type = ? AND is_active = ?", pageID, triggerType, true).Find(&models).Error; err != nil {
		return nil, err
	}

	var rules []domain.AutomationRule
	for _, m := range models {
		rules = append(rules, toDomainAutomationRule(m))
	}
	return rules, nil
}

func (r *GormRepository) UpdateRule(ctx context.Context, rule *domain.AutomationRule) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&database.AutomationRuleModel{}).Where("account_id=? AND id = ?", rule.AccountID, rule.ID).Updates(map[string]interface{}{
			"trigger_type":  rule.TriggerType,
			"trigger_name":  rule.TriggerName,
			"trigger_value": rule.TriggerValue,
			"product_id": func() *string {
				if rule.ProductID == "" {
					return nil
				} else {
					return &rule.ProductID
				}
			}(),
			"reply_set_id":       rule.ReplySetID,
			"flow_name":          rule.FlowName,
			"comment_reply_text": rule.CommentReplyText,
			"first_message_only": rule.FirstMessageOnly,
			"cooldown_seconds":   rule.CooldownSeconds,
			"is_active":          rule.IsActive,
		})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return automationAudit(tx, ctx, rule.AccountID, rule.ID, "automation_rule_updated", "")
	})
}

func (r *GormRepository) CreateFlow(ctx context.Context, flow *domain.AutomationFlow) error {
	if flow.ID == "" {
		flow.ID = uuid.New().String()
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for index := range flow.Targets {
			target := &flow.Targets[index]
			target.ID = uuid.New().String()
			productID := (*string)(nil)
			if flow.ProductID != "" {
				value := flow.ProductID
				productID = &value
			}
			model := database.AutomationRuleModel{
				ID: target.ID, AccountID: flow.AccountID, PageID: flow.PageID,
				TriggerType: target.Type, TriggerName: target.Name, TriggerValue: target.Value,
				ProductID: productID, ReplySetID: flow.ReplySetID, FlowID: flow.ID,
				FlowName: flow.Name, CommentReplyText: flow.CommentReplyText, FirstMessageOnly: flow.FirstMessageOnly,
				CooldownSeconds: flow.CooldownSeconds, IsActive: flow.IsActive,
			}
			if err := tx.Create(&model).Error; err != nil {
				return err
			}
			// GORM applies default:true to zero-valued booleans on insert.
			// Restore the explicit delivery/status values inside this transaction.
			if !flow.IsActive || !flow.FirstMessageOnly {
				if err := tx.Model(&model).Updates(map[string]interface{}{
					"is_active": flow.IsActive, "first_message_only": flow.FirstMessageOnly,
				}).Error; err != nil {
					return err
				}
			}
			if index == 0 {
				flow.CreatedAt, flow.UpdatedAt = model.CreatedAt, model.UpdatedAt
			}
		}
		return automationAudit(tx, ctx, flow.AccountID, flow.ID, "automation_flow_created", "")
	})
}

func (r *GormRepository) GetFlowsByAccountID(ctx context.Context, accountID string) ([]domain.AutomationFlow, error) {
	rules, err := r.GetRulesByAccountID(ctx, accountID)
	if err != nil {
		return nil, err
	}
	groups := make(map[string]*domain.AutomationFlow)
	order := make([]string, 0)
	for _, rule := range rules {
		flowID := rule.FlowID
		if flowID == "" {
			flowID = rule.ID
		}
		flow := groups[flowID]
		if flow == nil {
			name := rule.FlowName
			if name == "" {
				name = rule.TriggerName
				if name == "" {
					name = "Imported automation"
				}
			}
			firstMessageOnly := rule.FirstMessageOnly
			if rule.FlowID == "" {
				firstMessageOnly = true
			}
			flow = &domain.AutomationFlow{ID: flowID, AccountID: rule.AccountID, Name: name, PageID: rule.PageID, ProductID: rule.ProductID, ReplySetID: rule.ReplySetID, CommentReplyText: rule.CommentReplyText, FirstMessageOnly: firstMessageOnly, CooldownSeconds: rule.CooldownSeconds, IsActive: rule.IsActive, CreatedAt: rule.CreatedAt, UpdatedAt: rule.UpdatedAt}
			groups[flowID] = flow
			order = append(order, flowID)
		}
		flow.Targets = append(flow.Targets, domain.AutomationTarget{ID: rule.ID, Type: rule.TriggerType, Value: rule.TriggerValue, Name: rule.TriggerName})
		if rule.UpdatedAt.After(flow.UpdatedAt) {
			flow.UpdatedAt = rule.UpdatedAt
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return groups[order[i]].CreatedAt.After(groups[order[j]].CreatedAt) })
	flows := make([]domain.AutomationFlow, 0, len(order))
	for _, id := range order {
		flows = append(flows, *groups[id])
	}
	return flows, nil
}

func (r *GormRepository) GetFlowByID(ctx context.Context, id string) (*domain.AutomationFlow, error) {
	var model database.AutomationRuleModel
	query := r.db.WithContext(ctx).Where("flow_id = ?", id).First(&model)
	if query.Error != nil {
		query = r.db.WithContext(ctx).Where("id = ? AND (flow_id = '' OR flow_id IS NULL)", id).First(&model)
	}
	if query.Error != nil {
		return nil, query.Error
	}
	flows, err := r.GetFlowsByAccountID(ctx, model.AccountID)
	if err != nil {
		return nil, err
	}
	for index := range flows {
		if flows[index].ID == id {
			return &flows[index], nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *GormRepository) UpdateFlow(ctx context.Context, flow *domain.AutomationFlow) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Where("account_id=? AND flow_id = ?", flow.AccountID, flow.ID).Delete(&database.AutomationRuleModel{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			if err := tx.Where("account_id=? AND id = ? AND (flow_id = '' OR flow_id IS NULL)", flow.AccountID, flow.ID).Delete(&database.AutomationRuleModel{}).Error; err != nil {
				return err
			}
		}
		for index := range flow.Targets {
			target := &flow.Targets[index]
			target.ID = uuid.New().String()
			var productID *string
			if flow.ProductID != "" {
				value := flow.ProductID
				productID = &value
			}
			model := database.AutomationRuleModel{
				ID: target.ID, AccountID: flow.AccountID, PageID: flow.PageID,
				TriggerType: target.Type, TriggerName: target.Name, TriggerValue: target.Value,
				ProductID: productID, ReplySetID: flow.ReplySetID, FlowID: flow.ID,
				FlowName: flow.Name, CommentReplyText: flow.CommentReplyText, FirstMessageOnly: flow.FirstMessageOnly,
				CooldownSeconds: flow.CooldownSeconds, IsActive: flow.IsActive, CreatedAt: flow.CreatedAt,
			}
			if err := tx.Create(&model).Error; err != nil {
				return err
			}
			// GORM applies default:true to zero-valued booleans on insert.
			// Restore the explicit delivery/status values inside this transaction.
			if !flow.IsActive || !flow.FirstMessageOnly {
				if err := tx.Model(&model).Updates(map[string]interface{}{
					"is_active": flow.IsActive, "first_message_only": flow.FirstMessageOnly,
				}).Error; err != nil {
					return err
				}
			}
			if index == 0 {
				flow.UpdatedAt = model.UpdatedAt
			}
		}
		return automationAudit(tx, ctx, flow.AccountID, flow.ID, "automation_flow_updated", "")
	})
}

func (r *GormRepository) UpdateFlowStatus(ctx context.Context, id string, active bool) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := automationScope(tx.Model(&database.AutomationRuleModel{}), ctx)
		res := q.Where("flow_id=?", id).Update("is_active", active)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			res = automationScope(tx.Model(&database.AutomationRuleModel{}), ctx).Where("id=? AND (flow_id='' OR flow_id IS NULL)", id).Update("is_active", active)
			if res.Error != nil {
				return res.Error
			}
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		action := "automation_paused"
		if active {
			action = "automation_activated"
		}
		return automationAudit(tx, ctx, domain.AuditWorkspace(ctx), id, action, "")
	})
}
func (r *GormRepository) DeleteFlow(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := automationScope(tx, ctx).Where("flow_id=?", id).Delete(&database.AutomationRuleModel{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			res = automationScope(tx, ctx).Where("id=? AND (flow_id='' OR flow_id IS NULL)", id).Delete(&database.AutomationRuleModel{})
			if res.Error != nil {
				return res.Error
			}
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return automationAudit(tx, ctx, domain.AuditWorkspace(ctx), id, "automation_flow_deleted", "")
	})
}
func (r *GormRepository) DeleteRule(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := automationScope(tx, ctx).Where("id=?", id).Delete(&database.AutomationRuleModel{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return automationAudit(tx, ctx, domain.AuditWorkspace(ctx), id, "automation_rule_deleted", "")
	})
}

func toDomainAutomationRule(m database.AutomationRuleModel) domain.AutomationRule {
	return domain.AutomationRule{
		ID:           m.ID,
		AccountID:    m.AccountID,
		PageID:       m.PageID,
		TriggerType:  m.TriggerType,
		TriggerName:  m.TriggerName,
		TriggerValue: m.TriggerValue,
		ProductID: func() string {
			if m.ProductID == nil {
				return ""
			}
			return *m.ProductID
		}(),
		ReplySetID:       m.ReplySetID,
		FlowID:           m.FlowID,
		FlowName:         m.FlowName,
		CommentReplyText: m.CommentReplyText,
		FirstMessageOnly: m.FirstMessageOnly,
		CooldownSeconds:  m.CooldownSeconds,
		IsActive:         m.IsActive,
		CreatedAt:        m.CreatedAt,
		UpdatedAt:        m.UpdatedAt,
	}
}
