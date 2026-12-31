export type PendingManualOrder={workspace:string;actor:string;payload:Record<string,unknown>;reservationClosed?:boolean}
export const manualRecoveryKey=(workspace:string,actor:string)=>'packdee:pending-manual-order:'+encodeURIComponent(workspace)+':'+encodeURIComponent(actor)
export function restoreManualOrder(raw:string|null,workspace:string,actor:string):PendingManualOrder|null{
 if(!raw)return null
 const p=JSON.parse(raw) as PendingManualOrder
 if(p.workspace!==workspace||p.actor!==actor||p.payload?.confirmed!==true||p.payload.pos||typeof p.payload.requestKey!=='string'||!p.payload.requestKey||!Array.isArray(p.payload.items)||!p.payload.items.length)throw new Error('Invalid pending order')
 return p
}
export function clearRejectedManual(status:number|undefined,code:string,wasPending:boolean,reservationClosed:boolean){
 return status===400&&((!wasPending&&code==='order_rejected')||(reservationClosed&&code==='reservation_unavailable'))
}
