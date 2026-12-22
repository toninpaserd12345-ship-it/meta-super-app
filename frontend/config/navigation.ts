import type { Permission } from '~/types/auth'

export interface NavigationItem {
  labelKey: string
  icon: string
  to: string
  claim?: Permission
  sectionKey?: 'core' | 'crm' | 'marketing' | 'commerce' | 'automation'
}

export interface NavigationSection {
  key: 'core' | 'crm' | 'marketing' | 'commerce' | 'automation'
  titleKey: string
}

export const navigationSections: NavigationSection[] = [
  { key: 'core', titleKey: 'nav.groups.core' },
  { key: 'crm', titleKey: 'nav.groups.crm' },
  { key: 'marketing', titleKey: 'nav.groups.marketing' },
  { key: 'commerce', titleKey: 'nav.groups.commerce' },
  { key: 'automation', titleKey: 'nav.groups.automation' },
]

export const appNavigation: NavigationItem[] = [
  // Focused workspace: advanced modules remain available in code, but are
  // intentionally hidden until the core selling workflow is complete.
  { labelKey: 'nav.products', icon: 'mdi-package-variant-closed', to: '/products', claim: 'pages:read', sectionKey: 'core' },
  { labelKey: 'nav.channels', icon: 'mdi-facebook', to: '/meta-pages', claim: 'pages:read', sectionKey: 'core' },
  { labelKey: 'nav.replies', icon: 'mdi-message-text-fast-outline', to: '/replies', claim: 'pages:read', sectionKey: 'core' },
  { labelKey: 'nav.automation', icon: 'mdi-robot-outline', to: '/auto-replies', claim: 'pages:read', sectionKey: 'core' },
]
