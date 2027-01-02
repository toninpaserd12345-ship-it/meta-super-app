package domain

import "context"

type actorContextKey struct{}

func WithAuditActor(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, actorContextKey{}, id)
}
func AuditActor(ctx context.Context) string { v, _ := ctx.Value(actorContextKey{}).(string); return v }
func WorkspaceRoleRank(r Role) int {
	switch r {
	case RoleOwner:
		return 5
	case RoleAdmin:
		return 4
	case RoleManager:
		return 3
	case RoleMember:
		return 2
	case RoleSales:
		return 2
	case RoleViewer:
		return 1
	}
	return 0
}
func CanManageWorkspaceRole(actor, target Role) bool {
	return WorkspaceRoleRank(target) > 0 && target != RoleOwner && WorkspaceRoleRank(actor) > WorkspaceRoleRank(target)
}

type workspaceAuditContextKey struct{}

func WithWorkspaceAudit(ctx context.Context, account, actor string) context.Context {
	return context.WithValue(WithAuditActor(ctx, actor), workspaceAuditContextKey{}, account)
}
func AuditWorkspace(ctx context.Context) string {
	v, _ := ctx.Value(workspaceAuditContextKey{}).(string)
	return v
}
