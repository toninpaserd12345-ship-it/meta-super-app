import type {Order} from '~/types/automation'
export type CarrierBill={_id?:string|number;trackingId:string;itemName?:string;receiverName?:string;receiverPhone?:string;itemStatus?:string;isCod?:number|string;isBackward?:number;requestedOnly?:boolean;statusOnly?:boolean;itemValueKIP?:number|null;itemValueTHB?:number|null;itemValueUSD?:number|null;packagePrice?:number|null;linkedOrderId?:string;linkedOrderNumber?:string;billSource?:string;createdDate?:string;originReceiveDate?:string;destBranchId?:{branch_name:string};originBranchId?:{branch_name:string}}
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
