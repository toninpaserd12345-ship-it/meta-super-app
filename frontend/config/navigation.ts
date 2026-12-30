import type { Permission } from '~/types/auth'

export interface NavigationItem {
  labelKey: string
  icon: string
  to: string
  claim?: Permission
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
  { labelKey: 'nav.orders', icon: 'mdi-receipt-text-outline', to: '/orders', claim: 'orders:read', sectionKey: 'core' },
  { labelKey: 'nav.pos', icon: 'mdi-cash-register', to: '/pos', claim: 'orders:create', sectionKey: 'core' },
  { labelKey: 'nav.products', icon: 'mdi-package-variant-closed', to: '/products', claim: 'pages:read', sectionKey: 'content' },
  { labelKey: 'nav.channels', icon: 'mdi-facebook', to: '/meta-pages', claim: 'pages:read', sectionKey: 'content' },
  { labelKey: 'nav.replies', icon: 'mdi-message-text-fast-outline', to: '/replies', claim: 'pages:read', sectionKey: 'automation' },
  { labelKey: 'nav.automation', icon: 'mdi-robot-happy-outline', to: '/auto-replies', claim: 'pages:read', sectionKey: 'automation' },
]
