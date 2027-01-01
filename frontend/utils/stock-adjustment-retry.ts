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

// A missing location is unknown, not zero; count first rather than imply a received balance.
export function stockMovementMode(configured:boolean,hasVariants:boolean,hasQuantity:boolean,hasAllocation:boolean):'count'|'received'{
 return !configured||(hasVariants&&hasQuantity&&!hasAllocation)?'count':'received'
}
export function validStockMovementQuantity(value:unknown,reason:'received'|'damaged'|'count',available=0,allowZero=false){
 return typeof value==='number'&&Number.isInteger(value)&&value>=((reason==='count'||allowZero)?0:1)&&value<=1000000&&(reason!=='damaged'||value<=available)
}
