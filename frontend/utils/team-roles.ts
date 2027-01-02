import type { AccountRole } from '../types/auth'

const ranks: Record<AccountRole, number> = { owner: 5, admin: 4, manager: 3, member: 2, sales: 2, viewer: 1 }
export const teamRoles = ['owner', 'admin', 'manager', 'sales', 'member', 'viewer'] as const
export function roleRank(role?: string): number {
  return role && Object.prototype.hasOwnProperty.call(ranks, role) ? ranks[role as AccountRole] : 0
}
export function canManageRole(actor: string | undefined, target: string): boolean {
  return roleRank(target) > 0 && target !== 'owner' && roleRank(actor) > roleRank(target)
}
export function assignableRoles(actor?: string): AccountRole[] {
  return teamRoles.filter(role => canManageRole(actor, role))
}
export function canManageMember(actor: string | undefined, actorId: string | number | undefined, target: { role: string; user: { id: string | number } }): boolean {
  return actorId != null && String(actorId) !== String(target.user.id) && canManageRole(actor, target.role)
}
