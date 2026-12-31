import type { ExternalOrderAdoption } from '~/types/automation'

export type PendingCarrierAdoption = { workspace: string; actor: string; payload: ExternalOrderAdoption }
export const carrierAdoptionKey=(workspace:string,actor:string)=>'packdee:pending-carrier-adoption:'+encodeURIComponent(workspace)+':'+encodeURIComponent(actor)
const uuid=/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
export function restoreCarrierAdoption(raw:string|null,workspace:string,actor:string):PendingCarrierAdoption|null{
 if(!raw)return null
 const p=JSON.parse(raw) as PendingCarrierAdoption
 const x=p.payload
 if(!workspace||!actor||p.workspace!==workspace||p.actor!==actor||!x||x.confirmed!==true||!uuid.test(x.requestKey)||!uuid.test(x.warehouseId)||typeof x.tracking!=='string'||!x.tracking||x.tracking.length>100||!/^\d{4}-\d{2}-\d{2}$/.test(x.saleDate)||!['deduct_now','already_accounted'].includes(x.stockMode)||!Array.isArray(x.items)||!x.items.length||x.items.length>30||!Number.isSafeInteger(x.shippingFee)||x.shippingFee<0||!Number.isSafeInteger(x.discount)||x.discount<0)throw new Error('Invalid pending adoption')
 if(x.items.some(i=>!uuid.test(i.productId)||typeof i.color!=='string'||typeof i.size!=='string'||!Number.isSafeInteger(i.quantity)||i.quantity<1||i.quantity>1000000||!Number.isSafeInteger(i.unitPrice)||i.unitPrice<1||i.unitPrice>1e11))throw new Error('Invalid pending adoption item')
 return p
}
export function freshAdoptionRejected(status:number,code:string,wasPending:boolean){
 return !wasPending&&((status===409&&code==='conflict')||(status===404&&code==='unverified')||(status===422&&code==='reconnect'))
}
