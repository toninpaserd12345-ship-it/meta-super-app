<script setup lang="ts">
import { businessDateKey, formatBusinessDate } from "~/utils/business-time"
import type {Order,ItemsResponse} from '~/types/automation'
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale()
if(!can('analytics:read')||!can('settings:update'))throw createError({statusCode:403})
type Batch={id:string;provider:string;reference:string;bankReference:string;transferredAt:string;grossLak:number;freightLak:number;feeLak:number;netLak:number;lines:{orderId:string}[];bankNetLak?:number;advanceNetLak?:number;advanceDeductionsLak?:number;externalNetLak?:number;supplemental?:{id:string;tracking:string;source:string;netLak:number}[]}
type Line={orderId:string;grossLak:number|string;freightLak:number|string;feeLak:number|string}
type Advance={id:string;orderId:string;tracking:string;reference:string;grossLak:number;recoveredLak:number;occurredAt:string}
type Supplement={key:number;source:'merchant_advance'|'external';advanceId:string;tracking:string;reference:string;evidenceNote:string;grossLak:number|string;freightLak:number|string;feeLak:number|string}
const advances=shallowRef<Advance[]>([]),supplemental=ref<Supplement[]>([])
let supplementKey=0
const orders=shallowRef<Order[]>([]),batches=shallowRef<Batch[]>([])
const advanceOrder=ref(''),advanceRef=ref(''),advanceDate=ref(businessDateKey()),advanceGross=ref<number|string>(''),advanceNote=ref(''),advanceConfirm=ref(false)
const returnOrders=computed(()=>orders.value.filter(o=>o.deliveryCourier==='Anousith Express'&&o.isCod&&o.currency==='LAK'&&o.carrierSubmittedAt&&o.carrierSyncState==='synced'&&o.origin!=='carrier_import'&&!o.codRecordedGrossLak&&['ORIGIN_BRANCH_RECEIVED_FORWARD','TRANSIT_TO_DEST_BRANCH','DEST_BRANCH_RECEIVED_FORWARD','DEST_BRANCH_RECEIVED_BACKWARD','TRANSIT_TO_ORIGIN_BRANCH','ORIGIN_BRANCH_RECEIVED_BACKWARD','COMPLETED'].includes(o.carrierTrackingStatus||'')))
const openAdvances=computed(()=>advances.value.filter(x=>x.grossLak>x.recoveredLak))
const advanceSelected=computed(()=>returnOrders.value.find(o=>o.id===advanceOrder.value))
const validAdvance=computed(()=>!!advanceSelected.value&&!!advanceRef.value.trim()&&!!advanceNote.value.trim()&&!!advanceDate.value&&advanceConfirm.value&&int(advanceGross.value)&&Number(advanceGross.value)>0&&Number(advanceGross.value)<=Math.max(0,Number(advanceSelected.value?.codAmount||0)-Number(advanceSelected.value?.codMerchantAdvanceLak||0)))
watch([advanceOrder,advanceRef,advanceDate,advanceGross,advanceNote],()=>advanceConfirm.value=false)
function addSupplement(){if(supplemental.value.length+selected.value.length>=100)return;supplemental.value.push({key:++supplementKey,source:'merchant_advance',advanceId:'',tracking:'',reference:'',evidenceNote:'',grossLak:'',freightLak:0,feeLak:0})}
function chooseAdvance(x:Supplement){const a=openAdvances.value.find(a=>a.id===x.advanceId);x.tracking=a?.tracking||'';x.grossLak=a?a.grossLak-a.recoveredLak:''}
const supplementNet=(x:Supplement)=>Number(x.grossLak||0)-Number(x.freightLak||0)-Number(x.feeLak||0)
const supplementTotal=computed(()=>supplemental.value.reduce((s,x)=>s+supplementNet(x),0))
const supplementsValid=computed(()=>supplemental.value.every(x=>!!x.reference.trim()&&!!x.evidenceNote.trim()&&!!x.tracking.trim()&&int(x.grossLak)&&Number(x.grossLak)>0&&int(x.freightLak)&&int(x.feeLak)&&supplementNet(x)>=0&&(x.source==='external'||!!x.advanceId)))

const provider=ref(''),search=ref(''),reference=ref(''),bankReference=ref(''),transferDate=ref(businessDateKey()),net=ref<number|string>(''),confirm=ref(false)
const billRoute=useRoute()
const selectedBatch=computed(()=>typeof billRoute.query.batch==='string'?billRoute.query.batch:'')
const view=ref<'pending'|'recorded'|'advance'>(billRoute.query.view==='recorded'?'recorded':billRoute.query.view==='advance'?'advance':'pending')
const visibleBatches=computed(()=>selectedBatch.value?batches.value.filter(b=>b.id===selectedBatch.value):batches.value)
const views=computed(()=>[{value:'pending' as const,label:l({lo:'ລໍຮັບເງິນ',th:'รอรับเงิน',en:'Outstanding'})},{value:'recorded' as const,label:l({lo:'ປະຫວັດຮັບເງິນ',th:'ประวัติรับเงิน',en:'Recorded'})},{value:'advance' as const,label:l({lo:'ເງິນສຳຮອງ',th:'เงินสำรอง',en:'Advances'})}])
const loaded=ref(false),limit=ref(50)
const selected=ref<Line[]>([]),busy=ref(false),saving=ref(false),error=ref(''),success=ref('')
const base='/api/proxy/api/v1/orders'
let revision=0
const outstanding=(o:Order)=>Math.max(0,Number(o.codAmount||0)-Number(o.codRecordedGrossLak||0))
const baseEligible=(o:Order)=>o.origin!=='carrier_import'&&!o.externalImportedAt&&o.isCod&&o.currency==='LAK'&&o.fulfillmentStatus==='delivered'&&o.paymentStatus!=='refunded'&&!o.codMerchantAdvanceLak&&outstanding(o)>0&&!!o.deliveryCourier
const eligible=computed(()=>orders.value.filter(o=>baseEligible(o)&&(o.deliveryCourier!=='Anousith Express'||o.carrierRegistryState==='delivered')))
const reviewOrders=computed(()=>orders.value.filter(o=>baseEligible(o)&&o.deliveryCourier==='Anousith Express'&&o.carrierRegistryState!=='delivered'))
const reviewOutstanding=computed(()=>reviewOrders.value.reduce((sum,o)=>sum+outstanding(o),0))
const providers=computed(()=>[...new Set(['Anousith Express',...eligible.value.map(o=>o.deliveryCourier)])])
const matching=computed(()=>eligible.value.filter(o=>o.deliveryCourier===provider.value&&(!search.value||[o.orderNumber,o.deliveryTracking,o.customerPhone].some(x=>String(x||'').toLowerCase().includes(search.value.toLowerCase())))))
const candidates=computed(()=>matching.value.slice(0,limit.value))
const grossOutstanding=computed(()=>eligible.value.reduce((sum,o)=>sum+outstanding(o),0))
watch([provider,search],()=>{limit.value=50})
watch(view,()=>{confirm.value=false})
const lineOrder=(id:string)=>eligible.value.find(o=>o.id===id)
function toggle(o:Order){
 if(!eligible.value.some(x=>x.id===o.id))return
 if(selected.value.some(x=>x.orderId===o.id))selected.value=selected.value.filter(x=>x.orderId!==o.id)
 else if(selected.value.length<100)selected.value.push({orderId:o.id,grossLak:outstanding(o),freightLak:0,feeLak:0})
}
watch(provider,()=>{selected.value=[];supplemental.value=[];confirm.value=false})
watch([()=>selected.value,()=>supplemental.value,reference,bankReference,transferDate,net],()=>{confirm.value=false},{deep:true})
const int=(n:number|string)=>n!==''&&Number.isSafeInteger(Number(n))&&Number(n)>=0
const totals=computed(()=>selected.value.reduce((r,x)=>({gross:r.gross+Number(x.grossLak||0),freight:r.freight+Number(x.freightLak||0),fee:r.fee+Number(x.feeLak||0)}),{gross:0,freight:0,fee:0}))
const expected=computed(()=>totals.value.gross-totals.value.freight-totals.value.fee+supplementTotal.value)
const valid=computed(()=>!!provider.value&&!!reference.value.trim()&&!!bankReference.value.trim()&&!!transferDate.value&&confirm.value&&selected.value.length+supplemental.value.length>0&&supplementsValid.value&&int(net.value)&&Number(net.value)>0&&Number(net.value)===expected.value&&selected.value.every(x=>!!lineOrder(x.orderId)&&int(x.grossLak)&&Number(x.grossLak)>0&&Number(x.grossLak)<=outstanding(lineOrder(x.orderId)!)&&int(x.freightLak)&&int(x.feeLak)&&Number(x.freightLak)+Number(x.feeLak)<=Number(x.grossLak)))
const money=(x:number)=>x.toLocaleString('en-US')+' LAK'
async function load(){
 const workspace=activeAccount.value?.id
 if(!workspace)return
 const key=++revision;busy.value=true;error.value=''
 try{
   const headers={'X-Packdee-Workspace':workspace}
   const [o,b,a]=await Promise.all([$fetch<ItemsResponse<Order>>(base,{headers,retry:0}),$fetch<{items:Batch[]}>(base+'/cod-remittances',{headers,retry:0}),$fetch<{items:Advance[]}>(base+'/cod-advances',{headers,retry:0})])
   if(key!==revision||workspace!==activeAccount.value?.id)return
   orders.value=o.items||[];batches.value=b.items||[];advances.value=a.items||[];loaded.value=true
 selected.value=selected.value.filter(x=>eligible.value.some(o=>o.id===x.orderId))
   if(view.value==='advance'&&typeof billRoute.query.order==='string'&&returnOrders.value.some(o=>o.id===billRoute.query.order)&&!advanceOrder.value)advanceOrder.value=billRoute.query.order
   if(!provider.value&&providers.value.length===1)provider.value=providers.value[0]||''
 }catch{if(key===revision)error.value=l({lo:'ໂຫຼດບິນ COD ບໍ່ສຳເລັດ.',th:'โหลดบิล COD ไม่สำเร็จ',en:'Unable to load COD records.'})}
 finally{if(key===revision)busy.value=false}
}
async function save(){
 const workspace=activeAccount.value?.id
 if(!workspace||!valid.value||saving.value)return
 saving.value=true;error.value='';success.value=''
 try{
  const body={provider:provider.value,reference:reference.value.trim(),bankReference:bankReference.value.trim(),transferDate:transferDate.value,netLak:Number(net.value),confirmed:true,items:selected.value.map(x=>({orderId:x.orderId,grossLak:Number(x.grossLak),freightLak:Number(x.freightLak),feeLak:Number(x.feeLak)})),supplemental:supplemental.value.map(x=>({source:x.source,reference:x.reference.trim(),tracking:x.tracking.trim(),evidenceNote:x.evidenceNote.trim(),advanceId:x.source==='merchant_advance'?x.advanceId:'',grossLak:Number(x.grossLak),freightLak:Number(x.freightLak),feeLak:Number(x.feeLak)}))}
  await $fetch(base+'/cod-remittances',{method:'POST',headers:{'X-Packdee-Workspace':workspace},body,retry:0})
  if(workspace!==activeAccount.value?.id)return
  success.value=l({lo:'ບັນທຶກການຮັບເງິນແລ້ວ.',th:'บันทึกรับเงินเรียบร้อย',en:'Receipt evidence recorded.'})
  selected.value=[];supplemental.value=[];reference.value='';bankReference.value='';net.value='';confirm.value=false;await load()
 }catch{error.value=l({lo:'ບັນທຶກບໍ່ສຳເລັດ. ກວດເລກບິນ, ລາຍການຊ້ຳ ແລະຍອດໂອນ.',th:'บันทึกไม่สำเร็จ ตรวจเลขบิล รายการซ้ำและยอดโอน',en:'Not recorded. Check reference, duplicate items and bank amount.'})}
 finally{saving.value=false}
}
async function saveAdvance(){
 const workspace=activeAccount.value?.id
 if(!workspace||!validAdvance.value||saving.value)return
 saving.value=true;error.value='';success.value=''
 try{
  await $fetch(base+'/cod-advances',{method:'POST',headers:{'X-Packdee-Workspace':workspace},retry:0,body:{orderId:advanceOrder.value,reference:advanceRef.value.trim(),date:advanceDate.value,grossLak:Number(advanceGross.value),evidenceNote:advanceNote.value.trim(),confirmed:true}})
  if(workspace!==activeAccount.value?.id)return
  advanceOrder.value='';advanceRef.value='';advanceGross.value='';advanceNote.value='';advanceConfirm.value=false
  success.value=l({lo:'ບັນທຶກເງິນສຳຮອງແລ້ວ',th:'บันทึกเงินสำรองแล้ว',en:'Advance recorded'});await load()
 }catch{error.value=l({lo:'ບັນທຶກບໍ່ໄດ້. ກວດບິນຕີກັບແລະຫຼັກຖານ.',th:'บันทึกไม่ได้ ตรวจบิลตีกลับและหลักฐานจริง',en:'Not recorded. Verify return and payment evidence.'})}
 finally{saving.value=false}
}
watch(()=>activeAccount.value?.id,()=>{revision++;loaded.value=false;orders.value=[];batches.value=[];advances.value=[];supplemental.value=[];advanceOrder.value='';advanceRef.value='';advanceGross.value='';advanceNote.value='';advanceConfirm.value=false;selected.value=[];provider.value='';reference.value='';bankReference.value='';net.value='';confirm.value=false;error.value='';success.value='';void load()})
onMounted(()=>void load())
</script>
<template>
 <section class="ledger">
  <AppPageHeader :title="l({lo:'ກວດຮັບເງິນ COD',th:'กระทบยอด COD',en:'COD remittances'})"><AppBackButton/></AppPageHeader>
  <AppFinanceNav/>
  <v-btn to="/orders/cod-provider" variant="tonal" color="primary" prepend-icon="mdi-sync">{{l({lo:"ເບິ່ງບິນ COD Anousith",th:"ดูบิล COD Anousith",en:"Anousith COD statements"})}}</v-btn>
  <AppWorkflowTabs v-model="view" :items="views" :label="l({lo:'COD',th:'COD',en:'COD'})" :disabled="saving"/>
  <div v-if="loaded" class="cod-summary"><div><small>{{l({lo:'ສົ່ງສຳເລັດ · ລໍຮັບເງິນ',th:'ส่งสำเร็จ · รอรับเงิน',en:'Delivered · outstanding'})}}</small><strong>{{money(grossOutstanding)}}</strong><small>{{eligible.length}} {{l({lo:'ອໍເດີ',th:'ออเดอร์',en:'orders'})}}</small></div><div><small>{{l({lo:'ບັນທຶກຮັບເງິນແລ້ວ',th:'บันทึกรับเงินแล้ว',en:'Recorded receipts'})}}</small><strong>{{money(batches.reduce((sum,b)=>sum+b.netLak,0))}}</strong><small>{{batches.length}} {{l({lo:'ບິນສະຫຼຸບ',th:'บิลสรุป',en:'batches'})}}</small></div></div>
  <NuxtLink v-if="loaded&&reviewOrders.length" :to="{path:'/orders',query:{registry:'review'}}" class="review-balance"><span>{{l({lo:'ລໍຢືນຢັນສະຖານະຂົນສົ່ງ',th:'รอยืนยันสถานะขนส่ง',en:'Carrier status under review'})}} · {{reviewOrders.length}}</span><strong>{{money(reviewOutstanding)}}</strong><small>{{l({lo:'ຍັງບໍ່ນັບເປັນ COD ຄ້າງຮັບ',th:'ยังไม่นับเป็น COD ค้างรับ',en:'Not included in outstanding COD'})}}</small></NuxtLink>
  <v-skeleton-loader v-if="busy&&!loaded" type="article" aria-busy="true"/>
  <div v-show="view==='pending'" class="sheet"><h2>{{l({lo:'ບັນທຶກຍອດໂອນຈາກຂົນສົ່ງ',th:'บันทึกยอดโอนจากขนส่ง',en:'Record carrier remittance'})}}</h2>
   <p class="muted">{{l({lo:'ໃຊ້ສະເພາະເມື່ອກວດເງິນເຂົ້າທະນາຄານແທ້ແລ້ວ. ບັນທຶກນີ້ບໍ່ແມ່ນຄຳສັ່ງໂອນເງິນ. ຮອງຮັບ LAK.',th:'ใช้เมื่อได้รับเงินจริงในธนาคาร การบันทึกไม่ใช่การโอนเงิน รองรับ LAK',en:'Record only money received and checked at the bank. This does not initiate a transfer. LAK only.'})}}</p>
   <div class="fields"><label>{{l({lo:'ຂົນສົ່ງ',th:'ขนส่ง',en:'Carrier'})}}<select v-model="provider"><option value="">{{l({lo:'ເລືອກຂົນສົ່ງ',th:'เลือกขนส่ง',en:'Select a carrier'})}}</option><option v-for="p in providers" :key="p" :value="p">{{p}}</option></select></label><label>{{l({lo:'ຄົ້ນບິນ ຫຼື Tracking',th:'ค้นหาบิลหรือ Tracking',en:'Search order or tracking'})}}<input v-model="search" type="search"></label></div>
   <p v-if="loaded&&!busy&&eligible.length&&!provider" class="muted">{{l({lo:'ເລືອກຂົນສົ່ງເພື່ອເບິ່ງບິນທີ່ກວດຮັບເງິນໄດ້',th:'เลือกขนส่งเพื่อดูบิลที่กระทบยอดได้',en:'Choose a carrier to review eligible bills'})}}</p>
   <p v-else-if="loaded&&!busy&&!candidates.length" class="muted">{{l({lo:'ບໍ່ມີ Order ສົ່ງສຳເລັດທີ່ຍັງຄ້າງເງິນ ໃນຕົວກອງນີ້.',th:'ไม่พบออเดอร์ส่งสำเร็จที่รอรับเงิน',en:'No matching delivered orders with outstanding COD.'})}}</p>
   <label v-for="o in candidates" :key="o.id" class="select-row">
    <input type="checkbox" :checked="selected.some(x=>x.orderId===o.id)" @change="toggle(o)"><span><strong>{{o.orderNumber}}</strong><small>{{o.deliveryTracking||'—'}} · {{o.customerName}}</small></span><strong>{{money(outstanding(o))}}</strong>
   </label>
   <v-btn v-if="candidates.length<matching.length" variant="text" block @click="limit+=50">{{l({lo:'ເບິ່ງເພີ່ມ',th:'ดูเพิ่มเติม',en:'Show more'})}} · {{candidates.length}} / {{matching.length}}</v-btn>
  </div>
  <section v-if="view==='pending'&&provider==='Anousith Express'" class="sheet">
   <h2>{{l({lo:'ເງິນອື່ນໃນບິນໂອນດຽວກັນ',th:'เงินประเภทอื่นในยอดโอนเดียวกัน',en:'Other funds in this transfer'})}}</h2>
   <p class="muted">{{l({lo:'ເງິນສຳຮອງຄືນ ແລະບິນນອກລະບົບ ບໍ່ແມ່ນຍອດຂາຍ. ກວດເອກະສານຈິງກ່ອນ.',th:'เงินคืนจากที่ร้านสำรองและบิลนอกระบบไม่ใช่ยอดขาย ต้องมีหลักฐานจริง',en:'Advance recovery and external bills are not sales. Verify actual evidence first.'})}}</p>
   <div v-for="x in supplemental" :key="x.key" class="line">
    <div class="fields">
    <label>{{l({lo:'ປະເພດເງິນ',th:'ประเภทเงิน',en:'Funding source'})}}<select v-model="x.source" @change="x.advanceId='';x.tracking='';x.grossLak=''"><option value="merchant_advance">{{l({lo:'ເງິນສຳຮອງຄືນ',th:'เงินสำรองคืน',en:'Advance recovery'})}}</option><option value="external">{{l({lo:'ບິນນອກ Packdee',th:'บิลนอก Packdee',en:'External-only bill'})}}</option></select></label>
    <label v-if="x.source==='merchant_advance'">{{l({lo:'ລາຍການເງິນສຳຮອງ',th:'รายการเงินสำรอง',en:'Advance'})}}<select v-model="x.advanceId" @change="chooseAdvance(x)"><option value="">—</option><option v-for="a in openAdvances" :key="a.id" :value="a.id">{{a.tracking}} · {{money(a.grossLak-a.recoveredLak)}}</option></select></label>
    <label>Tracking<input v-model.trim="x.tracking" :readonly="x.source==='merchant_advance'" inputmode="numeric"></label>
    <label>{{l({lo:'ເລກອ້າງອີງລາຍການ',th:'เลขอ้างอิงรายการจริง',en:'Statement line reference'})}}<input v-model.trim="x.reference" maxlength="120"></label>
    <label>{{l({lo:'ຫຼັກຖານແຫຼ່ງເງິນ',th:'หลักฐานที่มาของเงิน',en:'Funding evidence'})}}<input v-model.trim="x.evidenceNote" maxlength="500"></label>
    <label>{{l({lo:'ຍອດເຕັມ',th:'ยอดเต็ม',en:'Gross'})}} · LAK<NumericInput v-model="x.grossLak"  min="1" step="1"/></label>
    <label>{{l({lo:'ຄ່າສົ່ງຫັກ',th:'ค่าส่งหัก',en:'Freight'})}} · LAK<NumericInput v-model="x.freightLak"  min="0" step="1"/></label>
    <label>{{l({lo:'ຄ່າທຳນຽມຫັກ',th:'ค่าธรรมเนียมหัก',en:'Fee'})}} · LAK<NumericInput v-model="x.feeLak"  min="0" step="1"/></label>
    </div>
    <strong>{{money(supplementNet(x))}}</strong><v-btn variant="text" @click="supplemental=supplemental.filter(y=>y.key!==x.key)">{{l({lo:'ເອົາອອກ',th:'นำออก',en:'Remove'})}}</v-btn>
   </div><v-btn variant="outlined" @click="addSupplement">{{l({lo:'ເພີ່ມລາຍການ',th:'เพิ่มรายการ',en:'Add component'})}}</v-btn>
  </section>
  <section v-if="view==='advance'" class="sheet">
   <h2>{{l({lo:'ບັນທຶກເງິນຮ້ານສຳຮອງ',th:'บันทึกเงินที่ร้านสำรองจ่าย',en:'Record merchant advance'})}}</h2>
   <p class="muted">{{l({lo:'ບັນທຶກສະເພາະເງິນ COD ທີ່ຮ້ານຈ່າຍເອງ ບໍ່ແມ່ນລູກຄ້າຈ່າຍ. ບໍ່ແມ່ນຄຳສັ່ງໂອນ.',th:'บันทึกเฉพาะ COD ที่ร้านจ่ายเอง ไม่ใช่ลูกค้าจ่าย ไม่ใช่คำสั่งโอนเงิน',en:'Record only COD actually paid by the merchant, not the customer. This does not transfer funds.'})}}</p>
   <form @submit.prevent="saveAdvance"><div class="fields">
    <label>{{l({lo:'ບິນເດີມ',th:'บิลเดิม',en:'Original parcel'})}}<select v-model="advanceOrder" required><option value="">—</option><option v-for="o in returnOrders" :key="o.id" :value="o.id">{{o.deliveryTracking}} · {{o.orderNumber}}</option></select></label>
    <label>{{l({lo:'ເລກອ້າງອີງຈ່າຍ',th:'เลขอ้างอิงจ่ายเงิน',en:'Payment reference'})}}<input v-model.trim="advanceRef" maxlength="120" required></label>
    <label>{{l({lo:'ວັນຈ່າຍ',th:'วันที่จ่าย',en:'Payment date'})}}<input v-model="advanceDate" type="date" required></label>
    <label>{{l({lo:'ຈຳນວນ LAK',th:'ยอดเงิน LAK',en:'Amount LAK'})}}<NumericInput v-model="advanceGross"  min="1" step="1" required/></label>
    <label>{{l({lo:'ຫຼັກຖານຈ່າຍຈິງ',th:'หลักฐานจ่ายเงินจริง',en:'Payment evidence'})}}<input v-model.trim="advanceNote" maxlength="500" required></label>
   </div><label class="confirm"><input v-model="advanceConfirm" type="checkbox">{{l({lo:'ຢືນຢັນຈ່າຍຈິງແລ້ວ',th:'ยืนยันว่าจ่ายเงินจริงแล้ว',en:'I verified the actual outflow'})}}</label><v-btn type="submit" color="primary" :disabled="!returnOrders.length||!validAdvance||saving">{{l({lo:'ບັນທຶກ',th:'บันทึก',en:'Record'})}}</v-btn></form>
   <div v-for="a in advances" :key="a.id" class="batch"><div><strong>{{a.tracking}}</strong><small>{{a.reference}} · {{formatBusinessDate(a.occurredAt)}}</small><small>{{l({lo:'ຈ່າຍ',th:'จ่าย',en:'Paid'})}} {{money(a.grossLak)}} · {{l({lo:'ໄດ້ຄືນ',th:'ได้คืน',en:'Recovered'})}} {{money(a.recoveredLak)}}</small></div><strong>{{money(a.grossLak-a.recoveredLak)}}</strong></div>
  </section>
  <div v-if="(selected.length||supplemental.length)&&view==='pending'" class="sheet">
   <h2>{{l({lo:'ກະທົບຍອດ',th:'กระทบยอด',en:'Reconcile'})}} · {{selected.length}}</h2>
   <form @submit.prevent="save">
    <div class="fields"><label>{{l({lo:'ເລກບິນສະຫຼຸບ COD',th:'เลขบิลสรุป COD',en:'Carrier statement reference'})}}<input v-model.trim="reference" maxlength="120" required></label><label>{{l({lo:'ເລກອ້າງອີງເງິນໂອນ (ບໍ່ແມ່ນເລກບັນຊີ)',th:'เลขอ้างอิงการโอน (ไม่ใช่เลขบัญชี)',en:'Bank transfer reference (not account number)'})}}<input v-model.trim="bankReference" maxlength="120" required></label><label>{{l({lo:'ວັນທີເງິນເຂົ້າ',th:'วันที่เงินเข้า',en:'Date received'})}}<input v-model="transferDate" type="date" required></label></div>
    <div v-for="line in selected" :key="line.orderId" class="line"><strong>{{lineOrder(line.orderId)?.orderNumber}}</strong>
     <div class="fields"><label>{{l({lo:'COD ທີ່ເກັບໄດ້',th:'COD ที่เก็บได้',en:'Gross collected'})}} · LAK<NumericInput v-model="line.grossLak"  min="1" :max="outstanding(lineOrder(line.orderId)!)" step="1" required/></label><label>{{l({lo:'ຄ່າສົ່ງທີ່ຫັກຈາກຍອດ',th:'ค่าส่งที่หักจากยอด',en:'Freight deducted'})}} · LAK<NumericInput v-model="line.freightLak"  min="0" step="1" required/></label><label>{{l({lo:'ຄ່າທຳນຽມທີ່ຫັກ',th:'ค่าธรรมเนียมที่หัก',en:'Fees deducted'})}} · LAK<NumericInput v-model="line.feeLak"  min="0" step="1" required/></label></div>
     <v-btn variant="text" size="small" @click="selected=selected.filter(x=>x.orderId!==line.orderId)">{{l({lo:'ເອົາອອກ',th:'นำออก',en:'Remove'})}}</v-btn>
    </div>
    <div class="totals"><span>{{l({lo:'COD ລວມ',th:'COD รวม',en:'Gross'})}}</span><strong>{{money(totals.gross)}}</strong><span>{{l({lo:'ຫັກຄ່າສົ່ງ + ທຳນຽມ',th:'หักค่าส่ง + ค่าธรรมเนียม',en:'Deductions'})}}</span><strong>{{money(totals.freight+totals.fee)}}</strong><span>{{l({lo:'ຄຳນວນຍອດສຸດທິ',th:'ยอดสุทธิที่คำนวณ',en:'Expected net'})}}</span><strong>{{money(expected)}}</strong><span v-if="supplemental.length">{{l({lo:'ເງິນອື່ນ (ບໍ່ແມ່ນຍອດຂາຍ)',th:'เงินอื่น (ไม่ใช่ยอดขาย)',en:'Other funds (not revenue)'})}}</span><strong v-if="supplemental.length">{{money(supplementTotal)}}</strong></div>
    <label>{{l({lo:'ຍອດເງິນທີ່ເຂົ້າທະນາຄານແທ້',th:'ยอดเงินที่เข้าธนาคารจริง',en:'Actual bank receipt'})}} · LAK<NumericInput v-model="net"  min="1" step="1" required/></label>
    <p v-if="net!==''&&Number(net)!==expected" role="alert" class="muted">{{l({lo:'ຍອດບໍ່ກົງ, ກວດລາຍການກ່ອນບັນທຶກ.',th:'ยอดไม่ตรง ตรวจสอบก่อนบันทึก',en:'Net differs from the listed amount. Reconcile before saving.'})}}</p>
    <label class="confirm"><input v-model="confirm" type="checkbox">{{l({lo:'ຢືນຢັນວ່າກວດເງິນເຂົ້າແທ້ ແລະຍອດກົງກັບບິນ.',th:'ยืนยันว่าเงินเข้าจริงและยอดตรงบิล',en:'I verified the received funds and matching statement.'})}}</label>
    <v-btn type="submit" color="primary" :disabled="!valid||saving" :loading="saving">{{l({lo:'ບັນທຶກການຮັບເງິນ',th:'บันทึกรับเงิน',en:'Record receipt'})}}</v-btn>
   </form>
  </div>
  <div v-if="error||success" role="status" class="sheet">{{error||success}}</div>
  <div v-show="view==='recorded'" class="sheet"><h2>{{l({lo:'ປະຫວັດຍອດຮັບທີ່ບັນທຶກແລ້ວ',th:'ประวัติยอดรับที่บันทึก',en:'Recorded receipts'})}}</h2>
   <NuxtLink v-if="selectedBatch" :to="{path:'/orders/cod-remittances',query:{view:'recorded'}}">{{l({lo:"ເບິ່ງບິນທັງໝົດ",th:"ดูบิลทั้งหมด",en:"View all receipts"})}}</NuxtLink>
   <div v-for="b in visibleBatches" :key="b.id" class="batch"><div><strong>{{b.reference}} · {{b.provider}}</strong><small>{{formatBusinessDate(b.transferredAt)}} · {{b.lines?.length||0}} Order · {{l({lo:'Owner ຢືນຢັນ',th:'Owner ยืนยัน',en:'Owner confirmed'})}}</small></div><strong>{{money(b.bankNetLak||b.netLak)}}</strong><small v-if="b.supplemental?.length">COD: {{money(b.netLak)}} · {{l({lo:"ສຳຮອງຄືນ",th:"สำรองคืน",en:"Advance"})}} {{money(b.advanceNetLak||0)}} · {{l({lo:"ນອກລະບົບ",th:"นอกระบบ",en:"External"})}} {{money(b.externalNetLak||0)}}</small></div>
   <p v-if="loaded&&!visibleBatches.length&&!busy" class="muted">{{l({lo:'ຍັງບໍ່ມີຍອດຮັບທີ່ກວດບັນທຶກແລ້ວ.',th:'ยังไม่มียอดรับที่ตรวจและบันทึก',en:'No reconciled receipts recorded.'})}}</p>
  </div>
 </section>
</template>
<style scoped>
.ledger{max-width:1100px;margin:auto;display:grid;gap:16px;padding-bottom:24px}.sheet{background:#fff;border:1px solid #dce2ea;border-radius:12px;padding:16px;min-width:0}.sheet h2{font-size:17px;margin:0 0 12px}.muted{font-size:13px;line-height:1.6;color:#5c6878}.fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,210px),1fr));gap:10px;margin:10px 0}label{display:grid;gap:5px;font-size:13px;min-width:0}input:not([type=checkbox]),select{width:100%;min-width:0;min-height:44px;border:1px solid #cbd5e1;border-radius:8px;padding:8px;background:#fff;font:inherit;color:inherit}input:focus,select:focus{outline:2px solid #0064e0;outline-offset:1px}.select-row,.batch{display:flex;align-items:center;gap:10px;padding:12px 0;border-bottom:1px solid #e4e8ed;font-size:14px}.select-row span,.batch div{flex:1;min-width:0;display:grid;gap:4px;overflow-wrap:anywhere}.select-row small,.batch small{font-size:12px;color:#5c6878}.select-row input,.confirm input{width:20px;height:20px;flex-shrink:0}.line{border-bottom:1px solid #e4e8ed;padding:12px 0}.totals{display:grid;grid-template-columns:1fr auto;gap:8px;margin:16px 0;padding:12px 0;border-bottom:1px solid #e4e8ed;font-size:14px}.totals strong,.batch>strong{font-variant-numeric:tabular-nums}.confirm{display:flex;align-items:center;gap:10px;margin:16px 0;min-height:44px}@media(max-width:639px){.sheet{padding:12px}.select-row>strong,.batch>strong{font-size:13px}}
.ledger :deep(.packdee-page-header){margin-bottom:0}.cod-summary{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));border:1px solid var(--color-border-subtle);border-radius:12px;background:var(--color-surface);padding:0}.cod-summary>div{display:grid;align-content:start;gap:6px;min-width:0;padding:14px}.cod-summary>div+div{border-inline-start:1px solid var(--color-border-subtle)}.cod-summary strong{font-size:20px;line-height:1.4;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}.cod-summary small{font-size:12px;color:var(--color-text-secondary)}.review-balance{display:grid;grid-template-columns:1fr auto;gap:4px 12px;align-items:center;padding:12px;border:1px solid var(--color-border-subtle);border-radius:12px;color:inherit;text-decoration:none;background:var(--color-surface)}.review-balance small{grid-column:1/-1;color:var(--color-text-secondary)}.review-balance strong{font-variant-numeric:tabular-nums}
</style>
