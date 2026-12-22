import type { Permission } from '~/types/auth'

export type NavigationSectionKey = 'sell' | 'operate' | 'grow' | 'manage'

export interface NavigationItem {
  labelKey: string
  icon: string
  to: string
  claim?: Permission
  sectionKey: NavigationSectionKey
  mobilePrimary?: boolean
}

export interface NavigationSection {
  key: NavigationSectionKey
  title: { lo: string; th: string; en: string }
}

export const navigationSections: NavigationSection[] = [
  { key: 'sell', title: { lo: 'ຂາຍ', th: 'ขาย', en: 'Sell' } },
  { key: 'operate', title: { lo: 'ຈັດການຮ້ານ', th: 'จัดการร้าน', en: 'Operate' } },
  { key: 'grow', title: { lo: 'ເຕີບໂຕ', th: 'เติบโต', en: 'Grow' } },
  { key: 'manage', title: { lo: 'ຕັ້ງຄ່າ', th: 'ตั้งค่า', en: 'Manage' } },
]

export const appNavigation: NavigationItem[] = [
  { labelKey: 'nav.chat', icon: 'mdi-message-text-outline', to: '/live-chat', claim: 'pages:read', sectionKey: 'sell', mobilePrimary: true },
  { labelKey: 'nav.orders', icon: 'mdi-receipt-text-outline', to: '/orders', claim: 'pages:read', sectionKey: 'sell', mobilePrimary: true },

  { labelKey: 'nav.products', icon: 'mdi-package-variant-closed', to: '/products', claim: 'pages:read', sectionKey: 'operate', mobilePrimary: true },
  { labelKey: 'nav.warehouses', icon: 'mdi-warehouse', to: '/warehouses', claim: 'pages:read', sectionKey: 'operate' },
  { labelKey: 'nav.replies', icon: 'mdi-message-flash-outline', to: '/replies', claim: 'pages:read', sectionKey: 'operate' },
  { labelKey: 'nav.automation', icon: 'mdi-connection', to: '/auto-replies', claim: 'pages:read', sectionKey: 'operate', mobilePrimary: true },

  { labelKey: 'nav.overview', icon: 'mdi-view-dashboard-outline', to: '/', claim: 'dashboard:read', sectionKey: 'grow' },
  { labelKey: 'nav.leads', icon: 'mdi-account-multiple-outline', to: '/leads', claim: 'customers:read', sectionKey: 'grow' },
  { labelKey: 'nav.ads', icon: 'mdi-bullhorn-outline', to: '/ads', claim: 'pages:read', sectionKey: 'grow' },
  { labelKey: 'nav.adsBattle', icon: 'mdi-chart-box-outline', to: '/ads-battle', claim: 'pages:read', sectionKey: 'grow' },
  { labelKey: 'nav.adsStrategy', icon: 'mdi-chart-timeline-variant', to: '/ads-intelligence', claim: 'pages:read', sectionKey: 'grow' },

  { labelKey: 'nav.channels', icon: 'mdi-facebook', to: '/meta-pages', claim: 'pages:read', sectionKey: 'manage' },
  { labelKey: 'nav.settings', icon: 'mdi-cog-outline', to: '/settings', claim: 'settings:read', sectionKey: 'manage' },
]
