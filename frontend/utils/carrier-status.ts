import type {Order} from '~/types/automation'
type Label={lo:string;th:string;en:string}
export const carrierStatusLabels:Record<string,Label>={
 REQUESTED:{lo:'ລໍຖ້າສາຂາກົດຮັບ',th:'รอสาขากดรับ',en:'Awaiting branch acceptance'},
 LOCKED:{lo:'ກຽມຂົນສົ່ງ',th:'เตรียมขนส่ง',en:'Preparing shipment'},
 ORIGIN_BRANCH_RECEIVED_FORWARD:{lo:'ສາຂາຕົ້ນທາງຮັບແລ້ວ',th:'สาขาต้นทางรับแล้ว',en:'Accepted at origin'},
 TRANSIT_TO_DEST_BRANCH:{lo:'ກຳລັງຂົນສົ່ງ',th:'กำลังขนส่ง',en:'In transit to destination'},
 DEST_BRANCH_RECEIVED_FORWARD:{lo:'ຮອດສາຂາປາຍທາງ',th:'ถึงสาขาปลายทาง',en:'At destination branch'},
 COMPLETED:{lo:'ສົ່ງສຳເລັດ',th:'ส่งสำเร็จ',en:'Delivered'},
 DEST_BRANCH_RECEIVED_BACKWARD:{lo:'ລໍຕີກັບຢູ່ປາຍທາງ',th:'รอตีกลับที่ปลายทาง',en:'Return pending at destination'},
 TRANSIT_TO_ORIGIN_BRANCH:{lo:'ກຳລັງຕີກັບ',th:'กำลังตีกลับ',en:'Returning to origin'},
 ORIGIN_BRANCH_RECEIVED_BACKWARD:{lo:'ຕີກັບຮອດສາຂາຕົ້ນທາງ',th:'ตีกลับถึงสาขาต้นทาง',en:'Return at origin branch'},
 RETURN_COMPLETED:{lo:'ພັດສະດຸຕີກັບສຳເລັດ',th:'พัสดุตีกลับสำเร็จ',en:'Carrier return completed'},
}
export function carrierStatusKey(order:Pick<Order,'deliveryCourier'|'carrierTrackingStatus'|'carrierSyncState'|'fulfillmentStatus'>):string{
 if(order.deliveryCourier!=='Anousith Express')return ''
 if(order.carrierTrackingStatus==='COMPLETED'&&order.fulfillmentStatus==='returned')return 'RETURN_COMPLETED'
 if(order.carrierTrackingStatus)return order.carrierTrackingStatus
 if(order.carrierSyncState==='synced'&&['pending','confirmed'].includes(order.fulfillmentStatus))return 'REQUESTED'
 return ''
}
