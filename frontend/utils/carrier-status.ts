import type {Order} from '~/types/automation'
type Label={lo:string;th:string;en:string}
export const carrierStatusLabels:Record<string,Label>={
 REQUESTED:{lo:'ລໍຖ້າສາຂາກົດຮັບ',th:'รอสาขากดรับ',en:'Awaiting branch acceptance'},
 LOCKED:{lo:'LOCKED',th:'LOCKED',en:'LOCKED'},
 ORIGIN_BRANCH_RECEIVED_FORWARD:{lo:'ສາຂາຕົ້ນທາງຮັບແລ້ວ',th:'สาขาต้นทางรับแล้ว',en:'Accepted at origin'},
 TRANSIT_TO_DEST_BRANCH:{lo:'ກຳລັງຂົນສົ່ງ',th:'กำลังขนส่ง',en:'In transit to destination'},
 DEST_BRANCH_RECEIVED_FORWARD:{lo:'ຮອດສາຂາປາຍທາງ',th:'ถึงสาขาปลายทาง',en:'At destination branch'},
 COMPLETED:{lo:'ສົ່ງສຳເລັດ',th:'ส่งสำเร็จ',en:'Delivered'},
 COMPLETION_REVIEW:{lo:'ລໍກວດວ່າສົ່ງຫຼືຕີກັບ',th:'รอตรวจว่าส่งสำเร็จหรือตีกลับ',en:'Completion direction unverified'},
 DEST_BRANCH_RECEIVED_BACKWARD:{lo:'ລໍຕີກັບຢູ່ປາຍທາງ',th:'รอตีกลับที่ปลายทาง',en:'Return pending at destination'},
 TRANSIT_TO_ORIGIN_BRANCH:{lo:'ກຳລັງຕີກັບ',th:'กำลังตีกลับ',en:'Returning to origin'},
 ORIGIN_BRANCH_RECEIVED_BACKWARD:{lo:'ຕີກັບຮອດສາຂາຕົ້ນທາງ',th:'ตีกลับถึงสาขาต้นทาง',en:'Return at origin branch'},
 RETURN_COMPLETED:{lo:'ພັດສະດຸຕີກັບສຳເລັດ',th:'พัสดุตีกลับสำเร็จ',en:'Carrier return completed'},
}
export function carrierStatusKey(order:Pick<Order,'deliveryCourier'|'carrierTrackingStatus'|'carrierSyncState'|'fulfillmentStatus'|'carrierRegistryVerified'|'carrierRegistryState'>):string{
 if(order.carrierRegistryVerified===false||order.deliveryCourier!=='Anousith Express'||order.carrierSyncState!=='synced')return ''
 if(order.carrierTrackingStatus==='COMPLETED'){
  if(order.carrierRegistryState==='returning')return 'RETURN_COMPLETED'
  if(order.carrierRegistryState!=='delivered')return 'COMPLETION_REVIEW'
 }
 if(order.carrierTrackingStatus)return order.carrierTrackingStatus
 return ''
}
