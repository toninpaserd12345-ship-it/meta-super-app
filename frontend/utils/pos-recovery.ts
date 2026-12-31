export type PendingPOS = {workspace:string;actor:string;body:Record<string,unknown> & {requestKey:string}}
export const posRecoveryKey=(workspace:string,actor:string)=>'packdee:pending-pos:'+encodeURIComponent(workspace)+':'+encodeURIComponent(actor)
export function restorePOS(raw:string|null,workspace:string,actor:string):PendingPOS|null{
 if(!raw)return null
 const p=JSON.parse(raw) as PendingPOS
 if(p.workspace!==workspace||p.actor!==actor||p.body?.pos!==true||typeof p.body.requestKey!=='string'||!p.body.requestKey||!Array.isArray(p.body.items)||!p.body.items.length)throw new Error('Invalid pending receipt')
 return p
}
export function checkoutErrorCode(e:any):string{return String(e?.data?.data?.code||e?.data?.code||'')}
export function clearRejectedPOS(status:number|undefined,wasPending:boolean,code:string){return !wasPending&&status===400&&code==='order_rejected'}
