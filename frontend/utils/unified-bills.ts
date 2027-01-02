import type {Order} from '~/types/automation'
export type CarrierBill={_id?:string|number;trackingId:string;itemName?:string;receiverName?:string;receiverPhone?:string;itemStatus?:string;isCod?:number|string;isBackward?:number|null;requestedOnly?:boolean;statusOnly?:boolean;itemValueKIP?:number|null;itemValueTHB?:number|null;itemValueUSD?:number|null;packagePrice?:number|null;charge_on_shop?:number|null;dest_delivery_price?:number|null;width?:number|null;weight?:number|null;linkedOrderId?:string;linkedOrderNumber?:string;billSource?:string;observedAt?:string;parentTracking?:string;associationKind?:string;allocations?:{orderItemId:string;quantity:number}[];createdDate?:string;originReceiveDate?:string;destBranchId?:{branch_name:string};originBranchId?:{branch_name:string}}
export type CODBill={id:string;provider:string;reference:string;transferredAt:string;grossLak:number;freightLak:number;feeLak:number;netLak:number;lines?:{orderId:string}[]}
export type BillRow = {kind:'order';key:string;date:string;order:Order}|{kind:'parcel';key:string;date:string;parcel:CarrierBill}|{kind:'cod';key:string;date:string;batch:CODBill}
export function unifiedBills(orders:Order[],parcels:CarrierBill[],batches:CODBill[]):BillRow[]{
 const rows:BillRow[]=[]
 const seen=new Set<string>()
 function add(row:BillRow){if(!seen.has(row.key)){seen.add(row.key);rows.push(row)}}
 for(const order of orders)if(order.id)add({kind:'order',key:'order:'+order.id,date:order.createdAt||'',order})
 for(const parcel of parcels)if(parcel.trackingId||parcel._id!=null)add({kind:'parcel',key:'parcel:anousith:'+(parcel.trackingId||parcel._id),date:parcel.createdDate||parcel.originReceiveDate||'',parcel})
 for(const batch of batches)if(batch.id)add({kind:'cod',key:'cod:'+batch.id,date:batch.transferredAt||'',batch})
 return rows.sort((a,b)=>(Date.parse(b.date)||0)-(Date.parse(a.date)||0)||a.key.localeCompare(b.key))
}
export function billSearch(row:BillRow,query:string):boolean{
 const q=query.trim().toLowerCase();if(!q)return true
 const fields=row.kind==='order'?[row.order.orderNumber,row.order.deliveryTracking,row.order.customerName,row.order.customerPhone,row.order.deliveryCourier,...(row.order.items||[]).map(i=>i.productName)]:row.kind==='parcel'?[row.parcel.trackingId,row.parcel.linkedOrderNumber,row.parcel.receiverName,row.parcel.receiverPhone,row.parcel.itemName,'Anousith Express']:[row.batch.reference,row.batch.provider,...(row.batch.lines||[]).map(i=>i.orderId)]
 return fields.some(x=>String(x||'').toLowerCase().includes(q))
}

// This is the exact multipleItemStatus filter captured from Anousith's
// branch-received tab. It includes return movement; LOCKED is not in it.
export const branchReceivedStates=['TRANSIT_TO_DEST_BRANCH','TRANSIT_TO_ORIGIN_BRANCH','DEST_BRANCH_RECEIVED_FORWARD','ORIGIN_BRANCH_RECEIVED_BACKWARD','DEST_BRANCH_RECEIVED_BACKWARD','ORIGIN_BRANCH_RECEIVED_FORWARD'] as const
export function isBranchReceivedStatus(status:string|undefined):boolean {
 return branchReceivedStates.some(value=>value===status)
}
export function isBranchWaitingStatus(status:string|undefined):boolean {
 return status==='REQUESTED'
}
export function isCurrentCarrierBill(p:Pick<CarrierBill,'itemStatus'|'requestedOnly'>):boolean {
 return isBranchWaitingStatus(p.itemStatus)||isBranchReceivedStatus(p.itemStatus)||p.itemStatus==='COMPLETED'||p.itemStatus==='RETURN_COMPLETED'
}
export function billStageMatches(row:BillRow,stage:BillStage):boolean {
 if(stage==='all')return true
 if(stage==='accepted')return row.kind==='parcel'&&isBranchReceivedStatus(row.parcel.itemStatus)
 if(stage==='waiting')return row.kind==='parcel'&&isBranchWaitingStatus(row.parcel.itemStatus)
 return billStage(row)===stage
}
export function carrierParcelStatusKey(p:{itemStatus?:string;isBackward?:number|null}):string {
 const raw=p.itemStatus||''
 if(raw==='COMPLETED')return p.isBackward===1?'RETURN_COMPLETED':p.isBackward===0?'COMPLETED':'COMPLETION_REVIEW'
 return raw
}
export type BillStage='all'|'waiting'|'preparing'|'accepted'|'transit'|'destination'|'completed'|'returned'|'review'|'other'
export function billStage(row:BillRow):BillStage{
 // Only provider-derived parcel rows enter carrier status lanes.
 if(row.kind!=='parcel')return 'other'
 const p=row.parcel,state=p.itemStatus||''
 if(p.isBackward===1||state.includes('BACKWARD')||state==='TRANSIT_TO_ORIGIN_BRANCH'||state==='RETURN_COMPLETED')return 'returned'
 if(state==='COMPLETED')return carrierParcelStatusKey(p)==='COMPLETED'?'completed':'review'
 if(state==='ORIGIN_BRANCH_RECEIVED_FORWARD')return 'accepted'
 if(state==='TRANSIT_TO_DEST_BRANCH')return 'transit'
 if(state==='DEST_BRANCH_RECEIVED_FORWARD')return 'destination'
 if(state==='REQUESTED'||p.requestedOnly)return 'waiting'
 if(state==='LOCKED')return 'preparing'
 return 'other'
}
export function unifiedVisibleBill(row:BillRow,kind:string,rows:BillRow[]):boolean{
 if(kind!=='all')return row.kind===kind
 if(row.kind!=='order')return true
 const o=row.order
 return !rows.some(r=>r.kind==='parcel'&&r.parcel.linkedOrderId===o.id&&r.parcel.trackingId===o.deliveryTracking&&o.deliveryCourier==='Anousith Express'&&o.carrierSyncState==='synced')
}
// A POS receipt history must never include delivery or other-channel bills.
export function salesHistoryOrders(orders:Order[],workspace:string|undefined,posOnly:boolean):Order[]{
 return workspace?orders.filter(o=>o.accountId===workspace&&(!posOnly||o.origin==='pos')):[]
}

// Carrier evidence is authoritative. Internal order data is an enrichment,
// not a replacement for the provider recipient, status, COD or timestamps.
export function linkedCarrierOrder(p:CarrierBill, orders:Order[]):Order|undefined {
 if(!p.linkedOrderId||!p.trackingId||p.billSource==='carrier_replacement')return
 return orders.find(o=>o.id===p.linkedOrderId&&o.deliveryCourier==='Anousith Express'&&o.deliveryTracking===p.trackingId&&o.carrierSyncState==='synced'&&(!p._id||!o.carrierParcelId||String(p._id)===o.carrierParcelId))
}
export function carrierReceiptState(p:CarrierBill|undefined):'confirmed'|'waiting'|'unverified' {
 if(!p)return 'unverified'
 if(p.itemStatus==='LOCKED')return 'unverified'
 if(p.originReceiveDate&&!p.statusOnly&&!p.requestedOnly&&Number.isFinite(Date.parse(p.originReceiveDate))){return isBranchReceivedStatus(p.itemStatus)||p.itemStatus==='COMPLETED'?'confirmed':'unverified'}
 // A request is not an acknowledgment by the branch.
 if(p.itemStatus==='REQUESTED')return 'waiting'
 return 'unverified'
}
export function carrierHandoffRows(orders:Order[],parcels:CarrierBill[],day:string,dateKey:(date:string)=>string,basis:'issued'|'handoff'='handoff') {
 return orders.filter(o=>{const at=basis==='issued'?o.carrierSubmittedAt:o.dispatchHandoffAt;return o.deliveryCourier==='Anousith Express'&&o.carrierSyncState==='synced'&&o.deliveryTracking&&at&&dateKey(at)===day}).map(order=>{
  const parcel=parcels.find(p=>linkedCarrierOrder(p,[order])===order)
  const replacements=parcels.filter(p=>p.linkedOrderId===order.id&&p.parentTracking===order.deliveryTracking&&p.associationKind==='carrier_rekey')
  let state=carrierReceiptState(parcel)
  if(replacements.length){
   // If both old and new bills were accepted, flag the potential duplicate,
   // never report two sales or two confirmed handoffs.
   const complete=!!order.items?.length&&order.items.every(i=>replacements.filter(p=>carrierReceiptState(p)==='confirmed').reduce((n,p)=>n+(p.allocations||[]).filter(a=>a.orderItemId===i.id).reduce((m,a)=>m+a.quantity,0),0)===i.quantity)
   state=state==='confirmed'?'unverified':complete?'confirmed':'unverified'
  }
  return {order,parcel,state,replacements}
 })
}
