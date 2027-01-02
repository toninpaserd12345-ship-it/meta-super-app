export type PendingChatOrder={workspace:string;actor:string;conversation:string;payload:Record<string,unknown>;reservationClosed?:boolean;reviewedThrough?:number}
export const chatOrderKey=(workspace:string,actor:string)=>'packdee:pending-chat-order:'+encodeURIComponent(workspace)+':'+encodeURIComponent(actor)
export function restoreChatOrder(raw:string|null,workspace:string,actor:string):PendingChatOrder|null{
 if(!raw)return null
 const p=JSON.parse(raw) as PendingChatOrder
 if(p.workspace!==workspace||p.actor!==actor||p.payload?.confirmed!==true||typeof p.payload.requestKey!=='string'||!p.payload.requestKey||typeof p.payload.pageId!=='string'||!p.payload.pageId||typeof p.payload.senderId!=='string'||!p.payload.senderId||p.conversation!==JSON.stringify([p.payload.pageId,p.payload.senderId])||!Array.isArray(p.payload.items)||!p.payload.items.length)throw new Error('Invalid pending chat order')
 return p
}

export function chatOrderRejectionReason(error:unknown):string {
 const e=error as {data?:{reason?:unknown;data?:{reason?:unknown}}}
 const reason=e?.data?.data?.reason??e?.data?.reason
 return typeof reason==='string'&&['phone','stock','price','channel','delivery','validate','chat'].includes(reason)?reason:'unknown'
}
export const chatOrderRejectionLabels={
 chat:{lo:'ມີຂໍ້ຄວາມໃໝ່ · ກວດກ່ອນຢືນຢັນ',th:'มีข้อความใหม่ · ตรวจก่อนยืนยัน',en:'New customer messages. Review before confirming.'},
 phone:{lo:'ກວດເບີໂທຜູ້ຮັບຄືນໃໝ່',th:'ตรวจเบอร์โทรผู้รับ',en:'Check recipient phone.'},
 stock:{lo:'Stock ຫຼືສາງປ່ຽນແລ້ວ. ກວດຈຳນວນຄືນ.',th:'สต็อกหรือคลังเปลี่ยน ตรวจจำนวนอีกครั้ง',en:'Stock or warehouse changed. Review quantity.'},
 price:{lo:'ກວດລາຄາ, ສະກຸນເງິນ ແລະສີ/ຂະໜາດ',th:'ตรวจราคา สกุลเงิน สี/ขนาด',en:'Review price, currency and SKU.'},
 channel:{lo:'ກວດ Page/ຊ່ອງທາງລູກຄ້າຄືນໃໝ່',th:'ตรวจเพจหรือช่องทางลูกค้า',en:'Check the customer Page or channel.'},
 delivery:{lo:'ກວດວິທີສົ່ງ, ສາຂາ ແລະ COD',th:'ตรวจวิธีส่ง สาขาและ COD',en:'Check delivery method, branches and COD.'},
 validate:{lo:'ກວດລາຍລະອຽດ Order ຄືນໃໝ່',th:'ตรวจรายละเอียดออเดอร์',en:'Review the order details.'},
 unknown:{lo:'ອໍເດີບໍ່ຜ່ານ. ຍັງເກັບລາຍການເດີມໄວ້.',th:'ออเดอร์ไม่ผ่าน ยังเก็บรายการเดิมไว้',en:'Order rejected. Your draft is retained.'}
} as const
