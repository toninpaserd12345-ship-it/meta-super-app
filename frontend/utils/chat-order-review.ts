// An open order is a snapshot, not a live auto-edit. New customer messages
// require review before the final irreversible order submission.
type ReviewMessage={id:string;mid?:string;provider_mid?:string;platform:string;type:string;inbound?:boolean;message:string;timestamp:string}
export type ChatOrderReview={scope:string;floor:number;seen:string[];through:number}
const at=(s:string)=>{const n=Number(s);return Number.isFinite(n)&&n>0?n<1e11?n*1000:n:Date.parse(s)}
const inbound=(m:ReviewMessage)=>m.inbound===true&&['facebook','instagram','whatsapp'].includes(m.platform)
const key=(m:ReviewMessage)=>m.provider_mid||m.mid||m.id
export function snapshotChatOrderReview(scope:string,messages:ReviewMessage[],now=Date.now()):ChatOrderReview{
 const floor=now-2*3600000
 const current=messages.filter(m=>inbound(m)&&at(m.timestamp)>=floor&&at(m.timestamp)<=now+60000)
 return {scope,floor,seen:[...new Set(current.map(key))],through:Math.max(0,...current.map(m=>at(m.timestamp)))}
}
export function newChatOrderMessages(review:ChatOrderReview|null,scope:string,messages:ReviewMessage[]):ReviewMessage[]{
 if(!review||review.scope!==scope)return []
 const known=new Set(review.seen)
 const latest=new Map<string,ReviewMessage>()
 for(const m of messages){
  if(!inbound(m)||!key(m)||known.has(key(m))||!Number.isFinite(at(m.timestamp))||at(m.timestamp)<review.floor)continue
  latest.set(key(m),m)
 }
 return [...latest.values()].sort((a,b)=>at(a.timestamp)-at(b.timestamp))
}
