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
  { labelKey: 'nav.chat', icon: 'mdi-forum-outline', to: '/live-chat', anyClaims: ['pages:read','chat:read'], sectionKey: 'core' },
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
  const home=homeDestination(can)
  return appNavigation.filter(item => !(item.to==='/'&&(home==='/pos'||home==='/orders'||home==='/live-chat')) && (!item.claim || can(item.claim)) &&
    (!item.anyClaims || item.anyClaims.some(can)) && (!item.allClaims || item.allClaims.every(can)))
}
// The URL's historical /orders prefix does not determine which job owns a screen.
const orderRouteOwner: Record<string,string> = {
  '/orders/owner-overview':'/',
  '/orders/operations':'/orders/operations',
  '/orders/carrier-inbox':'/orders',
  '/orders/carrier-history':'/orders',
  '/orders/redispatch':'/orders',
  '/orders/cod-provider':'/orders/finance',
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
  '/ads':'/orders/operations',
  '/ads-intelligence':'/orders/operations',
  '/ads-battle':'/orders/operations',
  '/ads-playbook':'/orders/operations',
  '/automation-guide':'/auto-replies',
}
export function navigationActive(path: string, current: string, query?: {view?:unknown;origin?:unknown}) {
  if(current==='/orders'&&query?.view==='bills'&&query.origin==='pos')return path==='/pos'
  if(orderRouteOwner[current])return path===orderRouteOwner[current]
  if(path==='/orders')return current==='/orders'
  return path === '/' ? current === '/' : current === path || current.startsWith(path + '/')
}


// Route by the capabilities actually required by the destination, not a role name.
export function homeDestination(can:(claim:Permission)=>boolean,explicitSetup=false):string|null{
  if(explicitSetup&&can('pages:read'))return null
  if(can('orders:read')&&can('analytics:read')&&can('settings:update'))return '/orders/owner-overview'
  if(!can('pages:read')&&can('chat:read'))return '/live-chat'
  if(!can('pages:read')&&can('orders:create'))return '/pos'
  if(!can('pages:read')&&can('orders:read'))return '/orders'
  return null
}

// Semantic parent for cold deep links. Browser history is preferred only for
// a verified in-app visit in the same workspace.
const semanticParents:Record<string,string>={
 '/ads':'/orders/operations',
 '/ads-intelligence':'/ads',
 '/ads-battle':'/ads',
 '/ads-playbook':'/ads',
 '/automation-guide':'/auto-replies',
 '/orders/carrier-history':'/orders/carrier-inbox',
 '/orders/redispatch':'/orders',
 '/orders/cod-provider':'/orders/finance',
 '/orders/operations':'/',
 '/orders/carrier-inbox':'/orders',
 '/orders/returns':'/orders',
 '/orders/carrier-performance':'/orders/carrier-inbox',
 '/orders/customers':'/orders/operations',
 '/orders/customer-history':'/orders/customers',
 '/orders/customer-insights':'/orders/customers',
 '/orders/stock-insights':'/warehouses',
 '/orders/stock-transfer':'/warehouses',
 '/orders/procurement':'/warehouses',
 '/orders/finance':'/',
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
 return typeof back==='string'&&back===previous&&back!==current&&back.startsWith('/')&&!back.startsWith('//')&&!/^\/(login|register|onboarding|checkout|product-info|meta-oauth-complete|meta-oauth-loading)(?:[/?#]|$)/.test(back)
}

// Cold deep links and historical paths must never redirect a staff member
// to a screen they cannot use. Backend authorization remains authoritative.
export function navigationAllowed(destination:string,can:(claim:Permission)=>boolean):boolean{
 if(!sameAppHistory(destination,destination,'__current__'))return false
 const path=destination.split(/[?#]/)[0]!
 if(path==='/'||path==='/settings')return true
 if(['/ads','/ads-intelligence','/ads-battle','/ads-playbook','/automation-guide'].includes(path))return can('pages:read')
 if(path==='/settings/notifications')return can('dashboard:read')
 if(path==='/settings/billing')return can('billing:read')
 if(['/orders/owner-overview','/orders/finance','/orders/profit-statement','/orders/ad-profit','/orders/cod-provider','/orders/cod-remittances','/orders/stock-insights','/orders/staff-performance','/orders/carrier-performance','/orders/customer-insights'].includes(path))
  return can('orders:read')&&can('analytics:read')&&can('settings:update')&&(path!=='/orders/customer-insights'||can('customers:read'))
 if(['/orders/carrier-history','/orders/carrier-inbox'].includes(path))return can('orders:read')&&can('settings:update')
 if(['/orders/redispatch','/orders/returns','/orders/customer-history'].includes(path))return can('orders:read')
 if(path==='/orders/stock-transfer')return can('pages:connect')
 if(path==='/orders/procurement')return can('settings:update')
 if(path==='/settings/team'||path==='/settings/warehouse-access')return can('users:read')&&(path!=='/settings/warehouse-access'||can('users:update'))
 if(path==='/settings/shipping'||path==='/settings/anousith')return can('orders:read')||can('settings:update')
 if(path.startsWith('/settings/'))return can('settings:read')
 const match=appNavigation.find(x=>x.to===path)||appNavigation.find(x=>x.to!=='/'&&path.startsWith(x.to+'/'))
 return !!match&&visibleNavigation(can).some(x=>x.to===match.to)
}
export function safeBackTarget(current:string,fallback:string|undefined,can:(claim:Permission)=>boolean):string{
 let parent=fallback||navigationParent(current)||'/'
 const seen=new Set<string>()
 while(parent&&!seen.has(parent)){
  if(parent.split(/[?#]/)[0]!==current&&navigationAllowed(parent,can))return parent==='/'?homeDestination(can)||'/':parent
  seen.add(parent);parent=navigationParent(parent.split(/[?#]/)[0]!)||'/'
 }
 return homeDestination(can)||'/'
}


// Mark only detail entries that were opened from the current authorized list.
// Browser history.state survives a refresh; in-memory Maps do not.
export function detailHistoryMarker(scope:string,id:string,parent:string):string{
 return JSON.stringify({scope,id,parent})
}
export function detailHistoryBack(marker:unknown,back:unknown,scope:string,id:string,current:string):boolean{
 if(!scope||!id||typeof marker!=='string')return false
 try{
  const value=JSON.parse(marker)
  return value?.scope===scope&&value?.id===id&&typeof value.parent==='string'&&
    value.parent.split(/[?#]/)[0]===current.split(/[?#]/)[0]&&sameAppHistory(back,value.parent,current)
 }catch{return false}
}
