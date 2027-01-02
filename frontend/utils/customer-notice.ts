type Copy = {lo:string;th:string;en:string}
type Notice = { label:Copy; hint?:Copy; tone:'neutral'|'success'|'warning' }
const states:Record<string,Notice> = {
  pending:{label:{lo:'ລໍຖ້າສົ່ງ',th:'รอส่ง',en:'Queued'},tone:'neutral'},
  attempted:{label:{lo:'ຍັງບໍ່ຢືນຢັນການສົ່ງ',th:'ยังไม่ยืนยันการส่ง',en:'Send unconfirmed'},hint:{lo:'ກວດໃນ Chat ກ່ອນ. ຢ່າສົ່ງຊ້ຳ.',th:'ตรวจในแชตก่อน อย่าส่งซ้ำ',en:'Check the conversation before sending again.'},tone:'warning'},
  needs_review:{label:{lo:'ຕ້ອງກວດການສົ່ງ',th:'ต้องตรวจสอบการส่ง',en:'Needs review'},hint:{lo:'ກວດ Tracking ແລະ Chat ກ່ອນ. ຢ່າສົ່ງຊ້ຳ.',th:'ตรวจเลขพัสดุและแชตก่อน อย่าส่งซ้ำ',en:'Check tracking and the conversation before sending again.'},tone:'warning'},
  sent:{label:{lo:'ສົ່ງຂໍ້ຄວາມແລ້ວ',th:'ส่งข้อความแล้ว',en:'Message sent'},tone:'success'},
  window_closed:{label:{lo:'ໝົດເວລາສົ່ງຂໍ້ຄວາມ',th:'หมดช่วงเวลาส่งข้อความ',en:'Messaging window closed'},hint:{lo:'ລໍລູກຄ້າຕອບກັບ ຫຼືໃຊ້ຊ່ອງທາງທີ່ອະນຸຍາດ.',th:'รอลูกค้าตอบหรือใช้ช่องทางที่ได้รับอนุญาต',en:'Wait for a customer reply or use an authorized channel.'},tone:'warning'},
  manual:{label:{lo:'ຕ້ອງແຈ້ງເອງ',th:'ต้องแจ้งเอง',en:'Manual delivery'},hint:{lo:'ກວດໃບຝາກ ແລະຊ່ອງທາງລູກຄ້າກ່ອນສົ່ງ.',th:'ตรวจใบฝากและช่องทางลูกค้าก่อนส่ง',en:'Verify the bill and customer channel before sharing.'},tone:'neutral'},
  skipped:{label:{lo:'ບໍ່ໄດ້ສົ່ງ',th:'ไม่ได้ส่ง',en:'Not sent'},tone:'neutral'}
}
const unknown:Notice={label:{lo:'ບໍ່ຮູ້ສະຖານະການສົ່ງ',th:'ไม่ทราบสถานะการส่ง',en:'Send status unknown'},tone:'warning'}
export function customerNotice(state?:string):Notice {
  return state && Object.hasOwn(states,state) ? states[state]! : unknown
}
export function officialNoticeBill(order:{carrierSyncState?:string;deliveryTracking?:string;deliveryCourier?:string;carrierBillUrl?:string;carrierRegistryVerified?:boolean}):string {
  if(order.carrierRegistryVerified!==true||order.carrierSyncState!=='synced'||order.deliveryCourier!=='Anousith Express'||!/^\d{8,30}$/.test(order.deliveryTracking||''))return ''
  const expected='https://app.anousith.express/landing/search_tracking/bill_share?tacking_number='+order.deliveryTracking
  return order.carrierBillUrl===expected?expected:''
}
