export interface PendingStockAdjustment {
 workspace:string
 actor:string
 productId:string
 body:Record<string,unknown> & {requestKey:string;warehouseId:string;reason:'received'|'damaged'|'count'}
}
export function stockAdjustmentStorageKey(workspace:string,actor:string){return 'packdee:pending-stock-adjustment:'+workspace+':'+actor}
export function restoreStockAdjustment(raw:string|null,workspace:string,actor:string):PendingStockAdjustment|null{
 if(!raw)return null
 try{
  const p=JSON.parse(raw) as PendingStockAdjustment
  if(p.workspace!==workspace||p.actor!==actor||typeof p.productId!=='string'||!p.productId||typeof p.body?.requestKey!=='string'||!p.body.requestKey||typeof p.body.warehouseId!=='string'||!p.body.warehouseId||!['received','damaged','count'].includes(p.body.reason))return null
  return p
 }catch{return null}
}
// If the write was confirmed but refreshing stock failed, never send a new
// movement just to refresh the UI. After an ambiguous write, definitive errors
// on a later retry do not establish that the first attempt did not commit.
export function clearRejectedStockAdjustment(status:number|undefined,wasPending:boolean){return !wasPending&&[400,403,409,422].includes(status??0)}
