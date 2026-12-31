export interface ReturnLine {orderItemId:string;sellable:number;damaged:number;lost:number}
export interface ReturnPayload {requestKey:string;confirmed:true;note:string;items:ReturnLine[]}
export interface PendingReturn {workspace:string;actor:string;orderId:string;payload:ReturnPayload}
export function returnPayload(key:string,note:string,lines:ReturnLine[]):ReturnPayload {
 return {requestKey:key,confirmed:true,note:note.trim(),items:lines.filter(x=>+x.sellable+ +x.damaged+ +x.lost>0).map(x=>({orderItemId:x.orderItemId,sellable:+x.sellable,damaged:+x.damaged,lost:+x.lost}))}
}
export function returnPendingKey(workspace:string,actor:string){return 'packdee:pending-return:'+workspace+':'+actor}
export function restorePendingReturn(raw:string|null,workspace:string,actor:string):PendingReturn|null{
 if(!raw)return null
 try {
  const p=JSON.parse(raw) as PendingReturn
  if(p.workspace!==workspace||p.actor!==actor||typeof p.orderId!=='string'||!p.orderId||typeof p.payload?.requestKey!=='string'||!p.payload.requestKey||p.payload.confirmed!==true||typeof p.payload.note!=='string'||!p.payload.note.trim()||!Array.isArray(p.payload.items)||!p.payload.items.length||!p.payload.items.every(i=>typeof i.orderItemId==='string'&&[i.sellable,i.damaged,i.lost].every(n=>Number.isInteger(n)&&n>=0)))return null
  return p
 }catch{return null}
}
// After an ambiguous first response, even later errors cannot prove the original
// transaction never committed. Keep the same request ID until a verified result.
export function releaseAfterFailure(status:number|undefined,alreadyPending:boolean){
 return !alreadyPending&&[400,403,409,422].includes(status??0)
}
