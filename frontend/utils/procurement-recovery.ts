export type ProcurementKind='create'|'receipts'|'payments'|'returns'
export type ProcurementPending={kind:ProcurementKind;purchaseId:string;key:string;digest:string}
export function procurementRecoveryScope(actor:string|number,workspace:string){return `packdee:procurement:v1:${encodeURIComponent(String(actor))}:${encodeURIComponent(workspace)}`}
export function readProcurementPending(storage:Pick<Storage,'getItem'>,scope:string):ProcurementPending|null{
 const raw=storage.getItem(scope)
 if(raw===null)return null
 const p=JSON.parse(raw) as ProcurementPending
 if(!p||!['create','receipts','payments','returns'].includes(p.kind)||typeof p.purchaseId!=='string'||(p.kind==='create'?p.purchaseId!=='':!p.purchaseId)||!/^[0-9a-f-]{36}$/i.test(p.key)||!/^[0-9a-f]{64}$/.test(p.digest))throw new Error('Invalid pending purchase operation; check the purchase history before retrying.')
 return p
}
export async function procurementDigest(kind:ProcurementKind,purchaseId:string,payload:unknown){
 const bytes=new TextEncoder().encode(JSON.stringify([kind,purchaseId,payload]))
 const hash=await crypto.subtle.digest('SHA-256',bytes)
 return Array.from(new Uint8Array(hash),b=>b.toString(16).padStart(2,'0')).join('')
}
export function sameProcurementPending(p:ProcurementPending,kind:ProcurementKind,purchaseId:string,digest:string){return p.kind===kind&&p.purchaseId===purchaseId&&p.digest===digest}
export function procurementConfirmed(p:ProcurementPending,purchase:{id:string;requestKey?:string;events?:{requestKey?:string}[]}){
 return p.kind==='create'?purchase.requestKey===p.key:purchase.id===p.purchaseId&&!!purchase.events?.some(e=>e.requestKey===p.key)
}
