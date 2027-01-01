import type { Permission } from '~/types/auth'

export interface NavigationItem {
  labelKey: string
  icon: string
  to: string
  claim?: Permission
  anyClaims?: readonly Permission[]
  allClaims?: readonly Permission[]
  sectionKey?: 'core' | 'content' | 'inventory' | 'finance' | 'automation'
}

export interface NavigationSection {
  key: 'core' | 'content' | 'inventory' | 'finance' | 'automation'
  titleKey: string
}

export const navigationSections: NavigationSection[] = [
  { key: 'core', titleKey: 'nav.groups.core' },
  { key: 'content', titleKey: 'nav.groups.commerce' },
  { key: 'inventory', titleKey: 'nav.groups.inventory' },
  { key: 'finance', titleKey: 'nav.groups.finance' },
  { key: 'automation', titleKey: 'nav.groups.automation' },
]

export const appNavigation: NavigationItem[] = [
  // Core workflows kept in the current product scope.
  { labelKey: 'nav.overview', icon: 'mdi-view-dashboard-outline', to: '/', claim: 'dashboard:read', sectionKey: 'core' },
  { labelKey: 'nav.chat', icon: 'mdi-forum-outline', to: '/live-chat', claim: 'pages:read', sectionKey: 'core' },
  { labelKey: 'nav.orders', icon: 'mdi-receipt-text-outline', to: '/orders', claim: 'orders:read', sectionKey: 'content' },
  { labelKey: 'nav.pos', icon: 'mdi-cash-register', to: '/pos', claim: 'orders:create', sectionKey: 'content' },
  { labelKey: 'nav.products', icon: 'mdi-package-variant-closed', to: '/products', claim: 'pages:read', sectionKey: 'inventory' },
  { labelKey: 'nav.warehouses', icon: 'mdi-warehouse', to: '/warehouses', anyClaims: ['pages:read', 'orders:create'], sectionKey: 'inventory' },
  { labelKey: 'nav.operations', icon: 'mdi-view-list-outline', to: '/orders/operations', claim: 'orders:read', sectionKey: 'core' },
  { labelKey: 'nav.leads', icon: 'mdi-account-group-outline', to: '/leads', claim: 'customers:read', sectionKey: 'core' },
  { labelKey: 'nav.customers', icon: 'mdi-account-multiple-outline', to: '/orders/customers', allClaims: ['customers:read', 'orders:read'], sectionKey: 'core' },
  { labelKey: 'nav.finance', icon: 'mdi-wallet-outline', to: '/orders/finance', allClaims: ['analytics:read', 'settings:update'], sectionKey: 'finance' },
  { labelKey: 'nav.channels', icon: 'mdi-web', to: '/meta-pages', claim: 'pages:read', sectionKey: 'automation' },
  { labelKey: 'nav.replies', icon: 'mdi-message-text-outline', to: '/replies', claim: 'pages:read', sectionKey: 'automation' },
  { labelKey: 'nav.automation', icon: 'mdi-lightning-bolt-outline', to: '/auto-replies', claim: 'pages:read', sectionKey: 'automation' },
]

// Use the same permission and active-route rules on compact and desktop navigation.
export function visibleNavigation(can: (claim: Permission) => boolean) {
  return appNavigation.filter(item => (!item.claim || can(item.claim)) &&
    (!item.anyClaims || item.anyClaims.some(can)) && (!item.allClaims || item.allClaims.every(can)))
}
// The URL's historical /orders prefix does not determine which job owns a screen.
const orderRouteOwner: Record<string,string> = {
  '/orders/owner-overview':'/',
  '/orders/operations':'/orders/operations',
  '/orders/carrier-inbox':'/orders',
  '/orders/returns':'/orders',
  '/orders/carrier-performance':'/orders',
  '/orders/customers':'/orders/customers',
  '/orders/customer-history':'/orders/customers',
  '/orders/customer-insights':'/orders/customers',
  '/orders/stock-insights':'/warehouses',
  '/orders/stock-transfer':'/warehouses',
  '/orders/procurement':'/warehouses',
  '/orders/finance':'/orders/finance',
  '/orders/cod-remittances':'/orders/finance',
  '/orders/profit-statement':'/orders/finance',
  '/orders/ad-profit':'/orders/finance',
  '/orders/staff-performance':'/orders/operations',
}
export function navigationActive(path: string, current: string) {
  if(orderRouteOwner[current])return path===orderRouteOwner[current]
  if(path==='/orders')return current==='/orders'
  return path === '/' ? current === '/' : current === path || current.startsWith(path + '/')
}


// Route by the capabilities actually required by the destination, not a role name.
export function homeDestination(can:(claim:Permission)=>boolean,explicitSetup=false):string|null{
  if(explicitSetup&&can('pages:read'))return null
  if(can('orders:read')&&can('analytics:read')&&can('settings:update'))return '/orders/owner-overview'
  if(!can('pages:read')&&can('orders:create'))return '/pos'
  if(!can('pages:read')&&can('orders:read'))return '/orders'
  return null
}

// Semantic parent for cold deep links. Browser history is preferred only for
// a verified in-app visit in the same workspace.
const semanticParents:Record<string,string>={
 '/orders/operations':'/orders/owner-overview',
 '/orders/carrier-inbox':'/orders',
 '/orders/returns':'/orders',
 '/orders/carrier-performance':'/orders/carrier-inbox',
 '/orders/customers':'/orders/operations',
 '/orders/customer-history':'/orders/customers',
 '/orders/customer-insights':'/orders/customers',
 '/orders/stock-insights':'/warehouses',
 '/orders/stock-transfer':'/warehouses',
 '/orders/procurement':'/warehouses',
 '/orders/finance':'/orders/owner-overview',
 '/orders/cod-remittances':'/orders/finance',
 '/orders/profit-statement':'/orders/finance',
 '/orders/ad-profit':'/orders/finance',
 '/orders/staff-performance':'/orders/operations',
 '/settings/warehouse-access':'/settings/team',
 '/settings/anousith':'/settings/shipping',
}
export function navigationParent(path:string):string|null{
 if(semanticParents[path])return semanticParents[path]!
 if(path.startsWith('/settings/'))return '/settings'
 if(path.startsWith('/replies/'))return '/replies'
 return null
}
export function sameAppHistory(back:unknown,previous:string|null,current:string):boolean{
 return typeof back==='string'&&back===previous&&back!==current&&back.startsWith('/')&&!back.startsWith('//')&&!/^\/(login|register|onboarding|checkout|meta-oauth-complete)(?:[/?#]|$)/.test(back)
}
