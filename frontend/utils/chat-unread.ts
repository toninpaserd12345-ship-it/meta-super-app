export type ReadCursor={pageId:string;senderId:string;seqId:number}
export type ChatReadMessage={inbound?:boolean;seq_id?:number;platform:string;mid?:string;type:string}
export const isInbound=(m:ChatReadMessage)=>m.inbound===true&&['facebook','instagram','whatsapp'].includes(m.platform)
export function unreadCount(messages:ChatReadMessage[],lastRead:number){
 const mids=new Map<string,number|undefined>()
 let n=0
 for(const m of messages){
  if(!isInbound(m))continue
  if(m.mid){mids.set(m.mid,mergeChatSeq(mids.get(m.mid),m.seq_id));continue}
  if(!m.seq_id||m.seq_id>lastRead)n++
 }
 return n+Array.from(mids.values()).filter(seq=>!seq||seq>lastRead).length
}
export function latestInboundSeq(messages:ChatReadMessage[]){
 return messages.reduce((max,m)=>isInbound(m)&&Number.isSafeInteger(m.seq_id)&&Number(m.seq_id)>max?Number(m.seq_id):max,0)
}

export function normalizeChatTime(value:string|number|undefined):number{
 if(!value)return 0
 if(value==='now')return Date.now()
 const n=Number(value)
 if(Number.isFinite(n)&&n>0)return n<100000000000?n*1000:n
 const parsed=Date.parse(String(value))
 return Number.isFinite(parsed)?parsed:0
}
// Replayed webhook copies cannot move a message forward after it was read.
export function mergeChatSeq(before?:number,after?:number){return before&&after?Math.min(before,after):before||after}
export const isOutgoing=(m:ChatReadMessage)=>m.platform==='system'||m.inbound===false&&!!m.mid
