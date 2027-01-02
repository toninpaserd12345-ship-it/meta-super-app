import type { Order } from '~/types/automation'
import { businessDateKey } from './business-time'
export type PackingLane='packing'|'packed'|'handedOff'
export const packingLabels={
 packing:{lo:'ລໍແພັກ',th:'รอแพ็ก',en:'To pack'},
 packed:{lo:'ແພັກແລ້ວ',th:'แพ็กแล้ว',en:'Packed'},
 handedOff:{lo:'ສົ່ງມອບແລ້ວ',th:'ส่งมอบแล้ว',en:'Shop handed over'}
} as const
export function packingLane(o:Order):PackingLane|null{
 if(o.origin==='pos')return null
 if(['returned','cancelled'].includes(o.fulfillmentStatus)||o.paymentStatus==='refunded')return null
 const accepted=o.deliveryCourier==='Anousith Express'
  ? o.carrierRegistryVerified!==false&&o.carrierSyncState==='synced'&&['ORIGIN_BRANCH_RECEIVED_FORWARD','TRANSIT_TO_DEST_BRANCH','DEST_BRANCH_RECEIVED_FORWARD','COMPLETED','DEST_BRANCH_RECEIVED_BACKWARD','TRANSIT_TO_ORIGIN_BRANCH','ORIGIN_BRANCH_RECEIVED_BACKWARD','RETURN_COMPLETED'].includes(o.carrierTrackingStatus||'')
  : !!o.dispatchHandoffAt||['shipping','delivered'].includes(o.fulfillmentStatus)
 if(o.dispatchHandoffAt||accepted)return 'handedOff'
 if(['shipping','delivered'].includes(o.fulfillmentStatus))return null
 return o.packedAt?'packed':'packing'
}
export function scheduledDispatchDate(o:Order):string{
 return o.dispatchDate||businessDateKey(o.createdAt)
}
export function matchesDispatchDate(o:Order,date:string,today:string):boolean{
 if(!date)return true
 const scheduled=scheduledDispatchDate(o)
 return !scheduled||scheduled===date||date===today&&packingLane(o)!=='handedOff'&&!!scheduled&&scheduled<date
}
