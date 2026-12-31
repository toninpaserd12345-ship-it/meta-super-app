import type { Permission } from '~/types/auth'

export interface NavigationItem {
  labelKey: string
  icon: string
  to: string
  claim?: Permission
  anyClaims?: readonly Permission[]
  sectionKey?: 'core' | 'content' | 'automation'
}

export interface NavigationSection {
  key: 'core' | 'content' | 'automation'
  titleKey: string
}

export const navigationSections: NavigationSection[] = [
  { key: 'core', titleKey: 'nav.groups.core' },
  { key: 'content', titleKey: 'nav.groups.commerce' },
  { key: 'automation', titleKey: 'nav.groups.automation' },
]

export const appNavigation: NavigationItem[] = [
  // Core workflows kept in the current product scope.
  { labelKey: 'nav.overview', icon: 'mdi-view-dashboard-outline', to: '/', claim: 'dashboard:read', sectionKey: 'core' },
  { labelKey: 'nav.chat', icon: 'mdi-forum-outline', to: '/live-chat', claim: 'pages:read', sectionKey: 'core' },
  { labelKey: 'nav.orders', icon: 'mdi-receipt-text-outline', to: '/orders', claim: 'orders:read', sectionKey: 'content' },
  { labelKey: 'nav.pos', icon: 'mdi-cash-register', to: '/pos', claim: 'orders:create', sectionKey: 'content' },
  { labelKey: 'nav.products', icon: 'mdi-package-variant-closed', to: '/products', claim: 'pages:read', sectionKey: 'content' },
  { labelKey: 'nav.warehouses', icon: 'mdi-warehouse', to: '/warehouses', anyClaims: ['pages:read', 'orders:create'], sectionKey: 'content' },
  { labelKey: 'nav.operations', icon: 'mdi-view-list-outline', to: '/orders/operations', claim: 'orders:read', sectionKey: 'core' },
  { labelKey: 'nav.leads', icon: 'mdi-account-group-outline', to: '/leads', claim: 'customers:read', sectionKey: 'core' },
  { labelKey: 'nav.channels', icon: 'mdi-web', to: '/meta-pages', claim: 'pages:read', sectionKey: 'automation' },
  { labelKey: 'nav.replies', icon: 'mdi-message-text-outline', to: '/replies', claim: 'pages:read', sectionKey: 'automation' },
  { labelKey: 'nav.automation', icon: 'mdi-lightning-bolt-outline', to: '/auto-replies', claim: 'pages:read', sectionKey: 'automation' },
]

// Use the same permission and active-route rules on compact and desktop navigation.
export function visibleNavigation(can: (claim: Permission) => boolean) {
  return appNavigation.filter(item => (!item.claim || can(item.claim)) &&
    (!item.anyClaims || item.anyClaims.some(can)))
}
export function navigationActive(path: string, current: string) {
  if (current === '/orders/owner-overview') return path === '/'
  if (current === '/orders/operations') return path === '/orders/operations'
  return path === '/' ? current === '/' : current === path || current.startsWith(path + '/')
}
