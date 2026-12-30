package usecase

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"sort"

	"github.com/google/uuid"
	"github.com/meta-super-app/backend/internal/domain"
	db "github.com/meta-super-app/backend/internal/infrastructure/database"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrWarehouseScopeDenied   = errors.New("warehouse scope access denied")
	ErrWarehouseScopeInvalid  = errors.New("invalid warehouse scope")
	ErrWarehouseScopeConflict = errors.New("warehouse scope has changed")
)

const maxWarehouseScopeIDs = 100

type WarehouseScope struct {
	account      string
	Restricted   bool     `json:"restricted"`
	WarehouseIDs []string `json:"warehouseIds"`
}

type WarehouseScopeInput struct {
	Mode         string   `json:"mode"`
	WarehouseIDs []string `json:"warehouseIds"`
	// Previous values are checked while holding the membership lock.
	PreviousMode         string   `json:"previousMode"`
	PreviousWarehouseIDs []string `json:"previousWarehouseIds"`
}

type WarehouseScopeMember struct {
	UserID       string      `json:"userId"`
	Name         string      `json:"name"`
	Role         domain.Role `json:"role"`
	Mode         string      `json:"mode"`
	WarehouseIDs []string    `json:"warehouseIds"`
}
type WarehouseScopeWarehouse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type WarehouseScopeSettings struct {
	Members    []WarehouseScopeMember    `json:"members"`
	Warehouses []WarehouseScopeWarehouse `json:"warehouses"`
}

func scopeIDs(mode string, ids []string) ([]string, error) {
	if (mode != "restricted" && mode != "unrestricted") ||
		(mode == "unrestricted" && len(ids) != 0) || (mode == "restricted" && (len(ids) == 0 || len(ids) > maxWarehouseScopeIDs)) {
		return nil, ErrWarehouseScopeInvalid
	}
	result := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed == uuid.Nil || seen[parsed.String()] {
			return nil, ErrWarehouseScopeInvalid
		}
		id = parsed.String()
		seen[id] = true
		result = append(result, id)
	}
	sort.Strings(result)
	return result, nil
}

func scopeMembership(tx *gorm.DB, account, user string, lock string) (db.MembershipModel, error) {
	var member db.MembershipModel
	if account == "" || user == "" {
		return member, ErrWarehouseScopeDenied
	}
	q := tx.Where("account_id=? AND user_id=?", account, user)
	if lock != "" {
		q = q.Clauses(clause.Locking{Strength: lock})
	}
	err := q.Take(&member).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return member, ErrWarehouseScopeDenied
	}
	return member, err
}

func warehousePolicy(tx *gorm.DB, memberID string) (db.WarehouseScopePolicy, bool, error) {
	var policy db.WarehouseScopePolicy
	err := tx.Where("membership_id=?", memberID).Take(&policy).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return policy, false, nil
	}
	return policy, err == nil, err
}

// ResolveWarehouseScope must follow the usual workspace and action authorization.
// A missing membership or a database error fails closed.
func ResolveWarehouseScope(ctx context.Context, store *gorm.DB, account, user string) (WarehouseScope, error) {
	return resolveWarehouseScope(store.WithContext(ctx), account, user, false)
}

// ResolveWarehouseScopeForMutation must run inside the transaction performing
// the write. It holds a shared membership lock until the transaction ends.
func ResolveWarehouseScopeForMutation(ctx context.Context, tx *gorm.DB, account, user string) (WarehouseScope, error) {
	return resolveWarehouseScope(tx.WithContext(ctx), account, user, true)
}

func (u *Orders) WarehouseScope(ctx context.Context, account, user string) (WarehouseScope, error) {
	return ResolveWarehouseScope(ctx, u.db, account, user)
}

func resolveWarehouseScope(tx *gorm.DB, account, user string, lock bool) (WarehouseScope, error) {
	result := WarehouseScope{account: account, Restricted: true, WarehouseIDs: []string{}}
	strength := ""
	if lock {
		strength = "SHARE"
	}
	member, err := scopeMembership(tx, account, user, strength)
	if err != nil {
		return result, err
	}
	policy, exists, err := warehousePolicy(tx, member.ID)
	if err != nil {
		return result, err
	}
	result.Restricted = exists
	if !exists || len(policy.WarehouseIDs) == 0 {
		return result, nil
	}
	q := tx.Model(&db.WarehouseModel{}).Where("account_id=? AND is_active=? AND id IN ?", account, true, policy.WarehouseIDs)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "SHARE"})
	}
	err = q.Order("id").Pluck("id", &result.WarehouseIDs).Error
	return result, err
}

// Apply scopes an existing query to its workspace and, for restricted users,
// the allowed active warehouses. Pass only code-owned table aliases/columns.
// Use warehouseColumn="id" for warehouses and "warehouse_id" for orders/stock.
func (s WarehouseScope) Apply(q *gorm.DB, table, warehouseColumn string) *gorm.DB {
	if s.account == "" {
		return q.Where("1 = 0")
	}
	q = q.Where(clause.Eq{Column: clause.Column{Table: table, Name: "account_id"}, Value: s.account})
	if !s.Restricted {
		return q
	}
	if len(s.WarehouseIDs) == 0 {
		return q.Where("1 = 0")
	}
	return q.Where(clause.IN{Column: clause.Column{Table: table, Name: warehouseColumn}, Values: warehouseScopeValues(s.WarehouseIDs)})
}

func warehouseScopeValues(ids []string) []interface{} {
	result := make([]interface{}, len(ids))
	for i, id := range ids {
		result[i] = id
	}
	return result
}

// Require checks a resolved warehouse after normal workspace validation.
// Check both source and destination for transfers or warehouse changes.
func (s WarehouseScope) Require(warehouse string) error {
	if s.account != "" {
		if !s.Restricted {
			return nil
		}
		for _, id := range s.WarehouseIDs {
			if id == warehouse && id != "" {
				return nil
			}
		}
	}
	return ErrWarehouseScopeDenied
}

func requireScopeManager(tx *gorm.DB, actor db.MembershipModel) error {
	role := domain.Role(actor.Role)
	if role != domain.RoleOwner && role != domain.RoleAdmin {
		return ErrWarehouseScopeDenied
	}
	// An administrator with restricted warehouse access cannot use management
	// as an alternate path to access or assign warehouses outside that scope.
	_, restricted, err := warehousePolicy(tx, actor.ID)
	if err == nil && restricted {
		return ErrWarehouseScopeDenied
	}
	return err
}

func (u *Orders) WarehouseScopeSettings(ctx context.Context, account, actor string) (WarehouseScopeSettings, error) {
	result := WarehouseScopeSettings{Members: []WarehouseScopeMember{}, Warehouses: []WarehouseScopeWarehouse{}}
	err := u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		member, err := scopeMembership(tx, account, actor, "")
		if err != nil {
			return err
		}
		if err = requireScopeManager(tx, member); err != nil {
			return err
		}
		var targets []struct{ ID, UserID, Role, Name string }
		if err = tx.Table("membership_models m").Joins("JOIN user_models u ON u.id=m.user_id").
			Where("m.account_id=?", account).Select("m.id,m.user_id,m.role,u.name").Order("u.name,m.id").Scan(&targets).Error; err != nil {
			return err
		}
		var ids []string
		for _, target := range targets {
			if domain.CanManageWorkspaceRole(domain.Role(member.Role), domain.Role(target.Role)) {
				ids = append(ids, target.ID)
			}
		}
		policies := map[string][]string{}
		if len(ids) > 0 {
			var all []db.WarehouseScopePolicy
			if err = tx.Where("membership_id IN ?", ids).Find(&all).Error; err != nil {
				return err
			}
			for _, policy := range all {
				policies[policy.MembershipID] = policy.WarehouseIDs
			}
		}
		for _, target := range targets {
			role := domain.Role(target.Role)
			if !domain.CanManageWorkspaceRole(domain.Role(member.Role), role) {
				continue
			}
			ids, exists := policies[target.ID]
			setting := WarehouseScopeMember{UserID: target.UserID, Name: target.Name, Role: role, Mode: "unrestricted", WarehouseIDs: []string{}}
			if exists {
				setting.Mode = "restricted"
				setting.WarehouseIDs = append(setting.WarehouseIDs, ids...)
			}
			result.Members = append(result.Members, setting)
		}
		return tx.Model(&db.WarehouseModel{}).Where("account_id=? AND is_active=?", account, true).Select("id,name").Order("name,id").Scan(&result.Warehouses).Error
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	return result, err
}

func (u *Orders) SetWarehouseScope(ctx context.Context, account, actor, target string, in WarehouseScopeInput) error {
	if actor == target {
		return ErrWarehouseScopeDenied
	}
	if id, err := uuid.Parse(target); err != nil || id == uuid.Nil {
		return ErrWarehouseScopeInvalid
	}
	ids, err := scopeIDs(in.Mode, in.WarehouseIDs)
	if err != nil {
		return err
	}
	previous, err := scopeIDs(in.PreviousMode, in.PreviousWarehouseIDs)
	if err != nil {
		return err
	}
	return u.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Match the team-role update lock order: target, then caller.
		member, err := scopeMembership(tx, account, target, "UPDATE")
		if err != nil {
			return err
		}
		caller, err := scopeMembership(tx, account, actor, "SHARE")
		if err != nil {
			return err
		}
		if err = requireScopeManager(tx, caller); err != nil {
			return err
		}
		if !domain.CanManageWorkspaceRole(domain.Role(caller.Role), domain.Role(member.Role)) {
			return ErrWarehouseScopeDenied
		}
		old, exists, err := warehousePolicy(tx, member.ID)
		if err != nil {
			return err
		}
		sort.Strings(old.WarehouseIDs)
		if !warehouseScopeMatches(exists, old.WarehouseIDs, in.PreviousMode, previous) {
			return ErrWarehouseScopeConflict
		}
		if len(ids) > 0 {
			var active []string
			if err = tx.Model(&db.WarehouseModel{}).Clauses(clause.Locking{Strength: "SHARE"}).
				Where("account_id=? AND is_active=? AND id IN ?", account, true, ids).Order("id").Pluck("id", &active).Error; err != nil {
				return err
			}
			if len(active) != len(ids) {
				return ErrWarehouseScopeInvalid
			}
		}
		if warehouseScopeMatches(exists, old.WarehouseIDs, in.Mode, ids) {
			return nil
		}
		if in.Mode == "unrestricted" {
			if err = tx.Delete(&db.WarehouseScopePolicy{}, "membership_id=?", member.ID).Error; err != nil {
				return err
			}
		} else {
			policy := db.WarehouseScopePolicy{MembershipID: member.ID, WarehouseIDs: ids}
			if err = tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&policy).Error; err != nil {
				return err
			}
		}
		modes, err := json.Marshal(map[string]string{"from": in.PreviousMode, "to": in.Mode})
		if err != nil {
			return err
		}
		events := []db.WorkspaceAuditEvent{{ID: uuid.NewString(), AccountID: account, ActorID: actor, Action: "warehouse_scope_updated", TargetID: target, Detail: string(modes)}}
		for _, previousID := range previous {
			if !slices.Contains(ids, previousID) {
				events = append(events, db.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: account, ActorID: actor, Action: "warehouse_scope_removed", TargetID: target, Detail: previousID})
			}
		}
		for _, id := range ids {
			if !slices.Contains(previous, id) {
				events = append(events, db.WorkspaceAuditEvent{ID: uuid.NewString(), AccountID: account, ActorID: actor, Action: "warehouse_scope_added", TargetID: target, Detail: id})
			}
		}
		return tx.Create(&events).Error
	})
}

func warehouseScopeMatches(restricted bool, current []string, mode string, expected []string) bool {
	if restricted != (mode == "restricted") || len(current) != len(expected) {
		return false
	}
	for i, id := range current {
		if id != expected[i] {
			return false
		}
	}
	return true
}

type warehouseActorKey struct{}

// WithWarehouseActor marks an authenticated request for warehouse enforcement.
// Internal jobs/public checkout use their existing separately authorized path.
func WithWarehouseActor(ctx context.Context, actor string) context.Context {
	return context.WithValue(ctx, warehouseActorKey{}, actor)
}

func requestWarehouseScope(ctx context.Context, tx *gorm.DB, account string, locked bool) (WarehouseScope, error) {
	actor, authenticated := ctx.Value(warehouseActorKey{}).(string)
	if !authenticated {
		return WarehouseScope{account: account}, nil
	}
	return resolveWarehouseScope(tx.WithContext(ctx), account, actor, locked)
}

func requireRequestWarehouses(ctx context.Context, tx *gorm.DB, account string, ids ...string) error {
	scope, err := requestWarehouseScope(ctx, tx, account, true)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = scope.Require(id); err != nil {
			return err
		}
	}
	return nil
}
