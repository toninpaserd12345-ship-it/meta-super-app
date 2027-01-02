type Row={spend?:number; purchasesCount?:number; messagesCount?:number}
type Point=Row&{date:string;results?:number}
export function metric(value:unknown):number|null{
 return typeof value==='number'&&Number.isFinite(value)&&value>=0?value:null
}
export function purchaseCount(row:Row&{results?:{type?:string;value?:number}}):number|null{
 return metric(row.purchasesCount)??(/purchase/i.test(row.results?.type||'')?metric(row.results?.value):null)
}
export function total(values:(number|null)[]):number|null{
 return values.length&&values.every(v=>v!==null)?values.reduce<number>((s,v)=>s+(v??0),0):null
}
export function dailyEvidence(items:{trend?:Point[]}[],from:string,through:string){
 if(!items.length||items.some(item=>!item.trend?.length))return []
 const maps=items.map(item=>new Map(item.trend!.map(p=>[p.date,p])))
 // Keep only dates actually observed for every selected row; no extrapolation.
 return [...maps[0]!.keys()].filter(date=>date>=from&&date<=through&&maps.every(m=>m.has(date))).sort().map(date=>{
  const points=maps.map(m=>m.get(date)!)
  return {date,spend:total(points.map(p=>metric(p.spend))),purchases:total(points.map(p=>metric(p.purchasesCount)))}
 })
}
export function normalizedAdAccount(value:string|undefined){
 const id=(value||'').trim().replace(/^act_/,'')
 return /^\d+$/.test(id)?id:null
}
type Buyer={id:string;adAccount?:string;adId?:string;verifiedAd?:string;campaignId?:string;paymentStatus?:string;fulfillmentStatus?:string;items?:{productId?:string}[]}
export function eligibleBuyer(order:Buyer,account:string,product:string,entityIds:Set<string>,level:string){
 const target=normalizedAdAccount(account)
 if(!target||!order.verifiedAd||order.adId&&order.adId!==order.verifiedAd||normalizedAdAccount(order.adAccount)!==target||order.paymentStatus!=='paid'||order.fulfillmentStatus!=='delivered')return false
 if(product==='unlinked'||product!=='all'&&!order.items?.some(item=>item.productId===product))return false
 // No ad-set attribution on order; don't claim matched buyers at that level.
 if(level==='adset')return false
 const key=level==='campaign'?order.campaignId:order.verifiedAd
 return !!key&&entityIds.has(key)
}
export function csvCell(value:unknown){
 let s=String(value??'')
 if(/^[\s]*[=+\-@\t\r\n]/.test(s))s="'"+s
 return '"'+s.replaceAll('"','""')+'"'
}
