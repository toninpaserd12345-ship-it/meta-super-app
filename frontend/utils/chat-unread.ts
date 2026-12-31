export type ReadCursor={pageId:string;senderId:string;seqId:number}
export type ChatReadMessage={inbound?:boolean;seq_id?:number;platform:string;mid?:string;type:string}
export const isInbound=(m:ChatReadMessage)=>m.inbound===true&&['facebook','instagram','whatsapp'].includes(m.platform)
export function unreadCount(messages:ChatReadMessage[],lastRead:number){
 const ids=new Set<string>()
 let n=0
 for(const m of messages){
  if(!isInbound(m)||m.seq_id&&m.seq_id<=lastRead)continue
  if(m.mid){if(ids.has(m.mid))continue;ids.add(m.mid)}
  n++
 }
 return n
}
export function latestInboundSeq(messages:ChatReadMessage[]){
 return messages.reduce((max,m)=>isInbound(m)&&Number.isSafeInteger(m.seq_id)&&Number(m.seq_id)>max?Number(m.seq_id):max,0)
}
