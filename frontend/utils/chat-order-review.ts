// An open order is a snapshot, not a live auto-edit. New customer messages
// require review before the final irreversible order submission.
type ReviewMessage={id:string;seq_id?:number;review_seq?:number;mid?:string;provider_mid?:string;platform:string;type:string;inbound?:boolean;message:string;timestamp:string}
export type ChatOrderReview={scope:string;floor:number;seen:string[];through:number;seqThrough:number}
const at=(s:string)=>{const n=Number(s);return Number.isFinite(n)&&n>0?n<1e11?n*1000:n:Date.parse(s)}
const inbound=(m:ReviewMessage)=>m.inbound===true&&['facebook','instagram','whatsapp'].includes(m.platform)
const key=(m:ReviewMessage)=>m.provider_mid||m.mid||m.id
const sequence=(m:ReviewMessage)=>Math.max(...[m.seq_id,m.review_seq].map(x=>Number.isSafeInteger(x)&&Number(x)>0?Number(x):0))
export function reviewedInboundSequence(review:ChatOrderReview|null,scope:string,messages:ReviewMessage[]) {
 if(!review||review.scope!==scope)return 0
 const known=new Set(review.seen)
 return Math.max(review.seqThrough||0,...messages.filter(m=>inbound(m)&&known.has(key(m))).map(sequence))
}
export function snapshotChatOrderReview(scope:string,messages:ReviewMessage[],now=Date.now()):ChatOrderReview{
 const floor=now-2*3600000
 const current=messages.filter(m=>inbound(m)&&!!key(m)&&Number.isFinite(at(m.timestamp))&&at(m.timestamp)<=now+60000)
 return {scope,floor,seen:[...new Set(current.map(key))],through:Math.max(0,...current.map(m=>at(m.timestamp))),seqThrough:Math.max(0,...current.map(m=>sequence(m)))}
}
export function newChatOrderMessages(review:ChatOrderReview|null,scope:string,messages:ReviewMessage[]):ReviewMessage[]{
 if(!review||review.scope!==scope)return []
 const known=new Set(review.seen)
 const latest=new Map<string,ReviewMessage>()
 for(const m of messages){
  if(!inbound(m)||!key(m)||known.has(key(m))||!Number.isFinite(at(m.timestamp))||(at(m.timestamp)<review.floor&&sequence(m)<=(review.seqThrough||0)))continue
  latest.set(key(m),m)
 }
 return [...latest.values()].sort((a,b)=>at(a.timestamp)-at(b.timestamp))
}
