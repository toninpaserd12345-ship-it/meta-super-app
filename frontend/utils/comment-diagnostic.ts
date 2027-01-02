export type CommentDiagnostic={issue:string;metaCode?:number;metaSubcode?:number;httpStatus?:number;attemptedAt?:string}
type Localized={lo:string;th:string;en:string}
export const commentIssues:Record<string,Localized>={
 permission_denied:{lo:'Meta ບໍ່ອະນຸຍາດ. ກວດ Permission, Page Role ແລະ App Review.',th:'Meta ไม่อนุญาต ตรวจ Permission, Page Role และ App Review',en:'Meta denied access. Check permissions, Page role and App Review.'},
 token_invalid:{lo:'Token ຂອງ Page ໃຊ້ບໍ່ໄດ້. ເຊື່ອມ Facebook ໃໝ່.',th:'Token ของเพจใช้ไม่ได้ เชื่อม Facebook ใหม่',en:'Page access token is invalid. Reconnect Facebook.'},
 page_disconnected:{lo:'Page ຍັງບໍ່ເຊື່ອມຕໍ່. ກວດ Page ກ່ອນຕອບ.',th:'เพจยังไม่เชื่อมต่อ ตรวจเพจก่อนตอบ',en:'Page is not connected. Check the Page first.'},
 rate_limited:{lo:'Meta ຈຳກັດຈຳນວນການສົ່ງ. ຢຸດການສົ່ງຊ້ຳ ແລະກວດສະຖານະ.',th:'Meta จำกัดการส่ง หยุดส่งซ้ำและตรวจสถานะ',en:'Meta rate limit reached. Pause and verify the outcome.'},
 provider_restricted:{lo:'Meta ຈຳກັດການກະທຳນີ້. ກວດ Page ແລະນະໂຍບາຍ Meta.',th:'Meta จำกัดการดำเนินการนี้ ตรวจเพจและนโยบาย Meta',en:'Meta restricted this action. Check Page status and Meta policy.'},
 request_rejected:{lo:'Meta ປະຕິເສດຄຳຂໍ. ກວດ Comment ແລະສິດການຕອບ.',th:'Meta ปฏิเสธคำขอ ตรวจคอมเมนต์และสิทธิ์ตอบ',en:'Meta rejected the request. Check the comment and reply eligibility.'},
 provider_rejected:{lo:'Meta ຕອບ Error. ກວດລະຫັດ ແລະສະຖານະໃນ Facebook.',th:'Meta ส่งข้อผิดพลาด ตรวจรหัสและสถานะใน Facebook',en:'Meta returned an error. Check the code and Facebook outcome.'},
 provider_unavailable:{lo:'Meta ຂັດຂ້ອງ. ຍັງຢືນຢັນການສົ່ງບໍ່ໄດ້.',th:'Meta ขัดข้อง ยังยืนยันการส่งไม่ได้',en:'Meta is unavailable. Delivery is unconfirmed.'},
 transport_unknown:{lo:'ການເຊື່ອມຕໍ່ຂາດຕອນສົ່ງ. ກວດ Inbox ຫຼື Comment ແທ້ກ່ອນ.',th:'การเชื่อมต่อขาดขณะส่ง ตรวจ Inbox หรือคอมเมนต์จริงก่อน',en:'Connection failed during send. Check the actual Inbox or comment.'},
 provider_unconfirmed:{lo:'ບໍ່ມີໃບຢືນຢັນຈາກ Meta. ກວດການສົ່ງຈິງກ່ອນ.',th:'ไม่มีหลักฐานยืนยันจาก Meta ตรวจการส่งจริงก่อน',en:'No delivery receipt from Meta. Verify on Facebook first.'},
 window_closed:{lo:'ເກີນ 7 ວັນ ຫຼືບໍ່ຮູ້ເວລາ Comment. ບໍ່ສາມາດຕອບສ່ວນຕົວໄດ້.',th:'เกิน 7 วันหรือไม่ทราบเวลาคอมเมนต์ ไม่สามารถตอบส่วนตัวได้',en:'Private reply window expired or comment time is unverified.'},
 no_matching_rule:{lo:'ບໍ່ພົບກົດ Auto Reply ທີ່ກົງກັບ Comment. ກວດການຜູກ Post/Ads ຫຼືຕອບເອງ.',th:'ไม่พบกฎตอบกลับที่ตรงกับคอมเมนต์ ตรวจการผูกโพสต์/โฆษณาหรือตอบเอง',en:'No matching automation. Check post/ad bindings or reply manually.'},
 ambiguous_story:{lo:'ມີຫຼາຍກົດ ຫຼືການຈັບຄູ່ຍັງບໍ່ແນ່ນອນ. ກວດສິນຄ້າກ່ອນຕອບ.',th:'มีหลายกฎหรือการจับคู่ไม่แน่นอน ตรวจสินค้าก่อนตอบ',en:'Automation matching is ambiguous or unverified. Check the product before replying.'},
 cooldown:{lo:'Auto Reply ຢຸດຊົ່ວຄາວເພື່ອຫຼຸດການຕອບຊ້ຳ.',th:'หยุดตอบอัตโนมัติชั่วคราวเพื่อลดการตอบซ้ำ',en:'Automation paused by its cooldown to avoid repeated replies.'},
 busy:{lo:'ມີການຕອບກຳລັງດຳເນີນຢູ່. ກວດ Inbox ກ່ອນ.',th:'มีการตอบกำลังดำเนินการ ตรวจ Inbox ก่อน',en:'Another response was in progress. Check Inbox first.'},
 missing_product_text:{lo:'ບໍ່ມີຂໍ້ມູນສິນຄ້າທີ່ສົ່ງໄດ້. ກວດຊຸດຂໍ້ຄວາມ.',th:'ไม่มีข้อมูลสินค้าที่ส่งได้ ตรวจชุดข้อความ',en:'No usable product information. Check the reply set.'},
 sending:{lo:'ກຳລັງສົ່ງ ຫຼືຜົນຍັງບໍ່ຢືນຢັນ. ກົດໂຫຼດໃໝ່ເພື່ອກວດ.',th:'กำลังส่งหรือยังไม่ยืนยันผล กดโหลดใหม่เพื่อตรวจ',en:'Sending or awaiting confirmation. Refresh to verify.'},
}
export const unknownCommentIssue:Localized={lo:'ບິນຕອບເກົ່ານີ້ບໍ່ມີຂໍ້ຜິດພາດທີ່ບັນທຶກ. ກວດ Facebook ກ່ອນ.',th:'รายการตอบเดิมไม่มีข้อมูลข้อผิดพลาดที่บันทึกไว้ ตรวจ Facebook ก่อน',en:'No saved diagnostic for this older reply. Check Facebook first.'}
export function commentIssue(state:string,diagnostic?:CommentDiagnostic|null):Localized|null{
 if(state==='sent')return null
 if(diagnostic?.issue&&Object.hasOwn(commentIssues,diagnostic.issue))return commentIssues[diagnostic.issue]!
 return state==='unknown'||state==='sending'?unknownCommentIssue:null
}
export function commentNeedsReview(row:{publicState:string;privateState:string;publicDiagnostic?:CommentDiagnostic|null;privateDiagnostic?:CommentDiagnostic|null}):boolean{
 return [row.publicState,row.privateState].some(s=>s==='unknown'||s==='sending')||
 ['window_closed','permission_denied','token_invalid','page_disconnected','ambiguous_story','missing_product_text'].some(i=>i===row.publicDiagnostic?.issue||i===row.privateDiagnostic?.issue)
}

export type PrivateCommentWindow='open'|'expired'|'unverified'
export function privateCommentWindow(value:string|null|undefined,now=Date.now()):PrivateCommentWindow {
 if(!value||!/(Z|[+-]\d{2}:\d{2})$/i.test(value))return 'unverified'
 const at=Date.parse(value)
 if(!Number.isFinite(at)||at>now)return 'unverified'
 return now-at>=7*86400000?'expired':'open'
}
type CommentWorkRow={publicState:string;privateState:string;commentAt:string|null;publicDiagnostic?:CommentDiagnostic|null;privateDiagnostic?:CommentDiagnostic|null}
export function commentWorkLane(row:CommentWorkRow,now=Date.now()):'review'|'pending'|'sent'|'closed' {
 const window=privateCommentWindow(row.commentAt,now)
 if(row.publicState==='unknown'||row.publicState==='sending'||row.privateState==='unknown'||row.privateState==='sending')return 'review'
 const privateDiag=window==='expired'&&row.privateState==='pending'&&row.privateDiagnostic?.issue==='window_closed'?null:row.privateDiagnostic
 if(commentNeedsReview({...row,publicDiagnostic:row.publicState==='sent'?null:row.publicDiagnostic,privateDiagnostic:row.privateState==='sent'?null:privateDiag}))return 'review'
 if(row.privateState==='pending'&&window==='unverified')return 'review'
 if(row.publicState==='pending'||row.privateState==='pending'&&window==='open')return 'pending'
 if(row.publicState==='sent'||row.privateState==='sent')return 'sent'
 return 'closed'
}
export function commentDisplayState(state:string,kind:'public'|'private',at:string|null,now=Date.now()):string {
 if(state!=='pending'||kind==='public')return state
 const window=privateCommentWindow(at,now)
 return window==='open'?state:window
}
