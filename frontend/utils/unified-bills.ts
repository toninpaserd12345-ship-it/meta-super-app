import type {Order} from '~/types/automation'
export type CarrierBill={_id?:string|number;trackingId:string;itemName?:string;receiverName?:string;receiverPhone?:string;itemStatus?:string;isCod?:number|string;isBackward?:number;requestedOnly?:boolean;statusOnly?:boolean;itemValueKIP?:number|null;itemValueTHB?:number|null;itemValueUSD?:number|null;packagePrice?:number|null;charge_on_shop?:number|null;dest_delivery_price?:number|null;width?:number|null;weight?:number|null;linkedOrderId?:string;linkedOrderNumber?:string;billSource?:string;createdDate?:string;originReceiveDate?:string;destBranchId?:{branch_name:string};originBranchId?:{branch_name:string}}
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

export type BillStage='all'|'waiting'|'accepted'|'completed'|'returned'|'other'
export function billStage(row:BillRow):BillStage{
 if(row.kind==='cod')return 'other'
 const p=row.kind==='parcel'?row.parcel:undefined
 const o=row.kind==='order'?row.order:undefined
 const state=p?.itemStatus||o?.carrierTrackingStatus||''
 if(p?.isBackward===1||state.includes('BACKWARD')||state==='TRANSIT_TO_ORIGIN_BRANCH'||state==='RETURN_COMPLETED'||o?.fulfillmentStatus==='returned')return 'returned'
 if(state==='COMPLETED'||(!state&&o?.fulfillmentStatus==='delivered'))return 'completed'
 if(['ORIGIN_BRANCH_RECEIVED_FORWARD','TRANSIT_TO_DEST_BRANCH','DEST_BRANCH_RECEIVED_FORWARD'].includes(state))return 'accepted'
 if(['REQUESTED','LOCKED'].includes(state)||p?.requestedOnly||(!state&&o?.carrierSyncState==='synced'&&['pending','confirmed'].includes(o.fulfillmentStatus)))return 'waiting'
 return 'other'
}

// A POS receipt history must never include delivery or other-channel bills.
export function salesHistoryOrders(orders:Order[],workspace:string|undefined,posOnly:boolean):Order[]{
 return workspace?orders.filter(o=>o.accountId===workspace&&(!posOnly||o.origin==='pos')):[]
}
