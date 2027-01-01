import {businessDateKey} from './business-time'
import type {Order} from '~/types/automation'
export type OwnerOrderScope={from:string;through:string;currency:string;channel:string;warehouse:string}
// Mirrors the owner overview's exact created_at, currency, raw customer_platform and warehouse cohort.
// The report period is not the order's dispatch date.
export function parseOwnerOrderScope(query:Record<string,unknown>,today:string):OwnerOrderScope|null {
 const {from,through,currency,channel='',warehouse=''}=query
 if(typeof from!=='string'||typeof through!=='string'||businessDateKey(from)!==from||businessDateKey(through)!==through||from>through||through>today||Date.parse(through)-Date.parse(from)>365*86400000)return null
 if(typeof currency!=='string'||!['LAK','THB','USD'].includes(currency)||typeof channel!=='string'||!['','facebook','whatsapp','instagram','unknown'].includes(channel)||typeof warehouse!=='string'||warehouse&&!/^[0-9a-f-]{36}$/i.test(warehouse))return null
 return {from,through,currency,channel,warehouse}
}
export function matchesOwnerOrderScope(o:Pick<Order,'createdAt'|'currency'|'customerPlatform'|'warehouseId'>,s:OwnerOrderScope):boolean {
 const day=businessDateKey(o.createdAt)
 if(!day||day<s.from||day>s.through||o.currency!==s.currency||s.warehouse&&o.warehouseId!==s.warehouse)return false
 const platform=o.customerPlatform||''
 return !s.channel||(s.channel==='unknown'?!['facebook','whatsapp','instagram'].includes(platform):platform===s.channel)
}
