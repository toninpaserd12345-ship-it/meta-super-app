<script setup lang="ts">
import { businessDateKey, formatBusinessDateTime, formatBusinessDate } from '~/utils/business-time'
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale()
if(!can('analytics:read')||!can('settings:update'))throw createError({statusCode:403})
type Bundle={id:string;reference:string;itemCount:number|null;reportedKip:number|null;reportedThb:number|null;reportedUsd:number|null;reportedFee:number|null;reportedCodFee:number|null;confirmed:number|null;transferred:number|null;consolidatedDate:string;confirmDate:string;transferDate:string}
type Item={id:string;tracking:string;itemName:string;valueKip:number|null;realKip:number|null;valueThb:number|null;realThb:number|null;valueUsd:number|null;realUsd:number|null;packagePrice:number|null;chargeOnShop?:number|null;feePayerSource?:string;feePayerObservedAt?:string;servicePaymentStatus?:string;originReceiveDate:string;sendCompleteDate:string}
type TransferMinuteEvidence={groups:({minute:string;count:number;kip:number|null;thb:number|null;usd:number|null})[]|null;unknownTime:number;covered:number;total:number;complete:boolean}
type Evidence={transferMinutes?:TransferMinuteEvidence;batches:{total:number;rows:Bundle[]};batch?:Bundle;items?:{total:number;rows:Item[]};references?:Record<string,{orderId?:string;orderNumber?:string;kind:string}>;checkedAt:string;detailSource?:string;detailObservedAt?:string}
const today=businessDateKey(),route=useRoute()
const start=businessDateKey(new Date(today+'T00:00:00+07:00').getTime()-30*86400000)
const from=ref(typeof route.query.from==='string'&&/^\d{4}-\d{2}-\d{2}$/.test(route.query.from)?route.query.from:start),through=ref(typeof route.query.through==='string'&&/^\d{4}-\d{2}-\d{2}$/.test(route.query.through)?route.query.through:today),mode=ref<'all'|'unconfirmed'|'confirmed'|'transferred'>('all')
const offset=ref(0),detailOffset=ref(0)
const list=shallowRef<Evidence>(),detail=shallowRef<Evidence>(),selected=ref<Bundle>(),busy=ref(false),problem=ref('')
const mounted=ref(false)
const confirmOpen=ref(false),confirming=ref(false),confirmationNotice=ref(""),confirmationAttempted=ref(false)
onMounted(()=>{mounted.value=true})
let revision=0
const rangeValid=computed(()=>!!from.value&&!!through.value&&from.value<=through.value&&through.value<=today&&(Date.parse(through.value)-Date.parse(from.value))<=30*86400000)
const label=l
const tr=(lo:string,th:string,en:string)=>label({lo,th,en})
const modes=computed(()=>[{value:'all',text:tr('ທັງໝົດ','ทั้งหมด','All')},{value:'unconfirmed',text:tr('ລໍຢືນຢັນ','รอยืนยัน','Awaiting confirmation')},{value:'confirmed',text:tr('ລໍໂອນ','รอโอน','Awaiting transfer')},{value:'transferred',text:tr('ໂອນແລ້ວ','โอนแล้ว','Transferred')}])
const money=(n:number|null|undefined,c='LAK')=>n==null?'—':n.toLocaleString('en-US',{maximumFractionDigits:c==='LAK'?0:2})+' '+c
const codReduction=(item:Item)=>typeof item.valueKip==='number'&&typeof item.realKip==='number'&&Number.isSafeInteger(item.valueKip)&&Number.isSafeInteger(item.realKip)&&item.valueKip>0&&item.realKip>=0&&item.valueKip>=item.realKip?item.valueKip-item.realKip:null
const reductionLabel=(item:Item)=>{const n=codReduction(item);return n==null?tr('ຍອດຫັກລໍກວດ','ยอดหักรอตรวจ','Reduction unverified'):n===0?tr('COD ບໍ່ຖືກຫັກ','COD ไม่ถูกหัก','No COD reduction'):n===item.packagePrice?tr('ຍອດຫັກກົງຄ່າຝາກ · ລໍກວດ','ยอดหักตรงค่าฝาก · รอตรวจ','Reduction matches parcel fee · review'):tr('ຍອດຫັກອື່ນ · ລໍກວດ','ยอดหักอื่น · รอตรวจ','Other reduction · review')}
const status=(b:Bundle)=>!([0,1].includes(b.confirmed??-1)&&[0,1].includes(b.transferred??-1))||b.transferred===1&&b.confirmed!==1?tr('ລໍກວດສະຖານະ','รอตรวจสถานะ','Status unverified'):b.transferred===1?tr('ໂອນແລ້ວ','โอนแล้ว','Transferred'):b.confirmed===1?tr('ລໍໂອນ','รอโอน','Awaiting transfer'):tr('ລໍຢືນຢັນ','รอยืนยัน','Awaiting confirmation')
const displayDate=(value:string)=>/^\d{4}-\d{2}-\d{2}$/.test(value)?formatBusinessDate(value):formatBusinessDateTime(value)
const statusDate=(b:Bundle)=>b.transferred===1&&b.confirmed===1?b.transferDate:b.confirmed===1&&b.transferred===0?b.confirmDate:b.confirmed===0&&b.transferred===0?b.consolidatedDate:''
const groups=computed(()=>{
 const rows=list.value?.batches.rows||[]
 const kinds=['unconfirmed','confirmed','transferred'] as const
 return kinds.map(kind=>{
  const matching=rows.filter(row=>row.confirmed!==null&&row.transferred!==null&&(kind==='transferred'?row.transferred===1&&row.confirmed===1:kind==='confirmed'?row.confirmed===1&&row.transferred===0:row.confirmed===0&&row.transferred===0))
  const total=(field:'reportedKip'|'reportedThb'|'reportedUsd')=>matching.every(row=>row[field]!==null)?matching.reduce((sum,row)=>sum+(row[field]||0),0):null
  return {kind,count:matching.length,kip:total('reportedKip'),thb:total('reportedThb'),usd:total('reportedUsd')}
 })
})
const unknownCount=computed(()=>Math.max(0,(list.value?.batches.rows.length||0)-groups.value.reduce((sum,g)=>sum+g.count,0)))
const groupName=(kind:string)=>kind==='unconfirmed'?tr('ລໍຢືນຢັນ','รอยืนยัน','Awaiting confirmation'):kind==='confirmed'?tr('ລໍໂອນ','รอโอน','Awaiting transfer'):tr('ໂອນແລ້ວ','โอนแล้ว','Transferred')
const tone=(b:Bundle)=>b.transferred===1&&b.confirmed===1?'success':b.confirmed===1&&b.transferred===0?'warning':'neutral'
function reset(){revision++;confirmOpen.value=false;confirmationNotice.value="";confirmationAttempted.value=false;list.value=undefined;detail.value=undefined;selected.value=undefined;offset.value=0;detailOffset.value=0;busy.value=false;problem.value=''}
watch([from,through,mode,()=>activeAccount.value?.id],reset)
async function selectMode(value:typeof mode.value){
 if(mode.value===value)return
 const loaded=!!list.value
 mode.value=value
 await nextTick()
 if(loaded)await fetchEvidence()
}
function backToList(){detail.value=undefined;selected.value=undefined;detailOffset.value=0;problem.value='';confirmationNotice.value="";confirmationAttempted.value=false;if(!list.value)void fetchEvidence()}
async function fetchEvidence(batch?:Bundle,next=0){
 const workspace=activeAccount.value?.id;if(!mounted.value||!workspace||busy.value||!rangeValid.value)return
 const key=++revision;busy.value=true;problem.value=''
 if(batch){selected.value=batch;detail.value=undefined;confirmationNotice.value="";confirmationAttempted.value=false}else{selected.value=undefined;detail.value=undefined;list.value=undefined}
 try{
  const response=await $fetch<Evidence>('/api/anousith/cod-evidence',{headers:{'X-Packdee-Workspace':workspace},query:{from:from.value,through:through.value,mode:mode.value,offset:next,...(batch?{batchId:batch.id}:{})},retry:0})
  if(key!==revision||activeAccount.value?.id!==workspace)return
  if(batch){if(!response.batch||response.batch.id!==batch.id)throw new Error("Unverified statement");selected.value=response.batch;detail.value=response;detailOffset.value=next}else{list.value=response;offset.value=next}
 }catch(e){if(key===revision){const err=e as {data?:{data?:{code?:string};code?:string};statusCode?:number};const code=err.data?.data?.code||err.data?.code||err.statusCode;problem.value=tr('ດຶງບິນ COD ບໍ່ສຳເລັດ. ກວດການເຊື່ອມ Anousith ແລ້ວລອງໃໝ່.','ดึงบิล COD ไม่สำเร็จ ตรวจการเชื่อม Anousith แล้วลองใหม่','Could not load carrier statements. Check the Anousith connection and retry.')+(code?' ('+code+')':'')}}
 finally{if(key===revision)busy.value=false}
}

const canConfirm=computed(()=>can('orders:update')&&selected.value?.confirmed===0&&selected.value?.transferred===0&&detail.value?.detailSource==='live'&&detail.value?.items?.total===selected.value?.itemCount&&!busy.value&&!confirming.value&&!confirmationAttempted.value)
async function confirmStatement(){
 const b=selected.value,workspace=activeAccount.value?.id
 if(!b||!workspace||!canConfirm.value||!confirmOpen.value)return
 confirmOpen.value=false;confirming.value=true;confirmationAttempted.value=true;confirmationNotice.value=""
 const key=revision
 try{
  const response=await $fetch<{state:'confirmed'|'unverified';batch?:Bundle}>('/api/anousith/cod-confirm/'+encodeURIComponent(b.id),{method:'POST',headers:{'X-Packdee-Workspace':workspace},body:{workspace,from:from.value,through:through.value,confirm:true,statement:{reference:b.reference,itemCount:b.itemCount,reportedKip:b.reportedKip,reportedThb:b.reportedThb,reportedUsd:b.reportedUsd,reportedFee:b.reportedFee,reportedCodFee:b.reportedCodFee}},retry:0})
  if(key!==revision||workspace!==activeAccount.value?.id)return
  if(response.state==='confirmed'&&response.batch?.id===b.id&&response.batch.confirmed===1){selected.value=response.batch;list.value=undefined;confirmationNotice.value=tr('Anousith ຢືນຢັນແລ້ວ. ຍອດນີ້ຍັງລໍກວດທະນາຄານ.','Anousith ยืนยันแล้ว ยอดนี้ยังรอตรวจธนาคาร','Confirmed by Anousith. Bank settlement remains separate.')}
  else confirmationNotice.value=tr('ຍັງກວດຜົນບໍ່ໄດ້. ກວດໃນ Anousith, ຫ້າມກົດຊ້ຳ.','ยังตรวจผลไม่ได้ ตรวจใน Anousith ห้ามกดซ้ำ','Confirmation not verified. Check Anousith; do not repeat.')
 }catch(e){if(key===revision){const err=e as {data?:{code?:string}}
  confirmationNotice.value=err.data?.code==='carrier_cod'?tr('ກວດບັນຊີຮັບເງິນ COD ໃນ Anousith ກ່ອນ.','ตรวจบัญชีรับ COD ใน Anousith ก่อน','Verify the COD payout account in Anousith first.'):tr('ຢືນຢັນບໍ່ສຳເລັດ ຫຼືຜົນຍັງບໍ່ຊັດ. ກວດ Web Anousith ກ່ອນ.','ยืนยันไม่สำเร็จหรือยังไม่ทราบผล ตรวจ Web Anousith ก่อน','Confirmation failed or is uncertain. Check Anousith first.')
 }}finally{confirming.value=false}
}
function referenceLabel(kind?:string){
 return kind==='linked'?tr('ບິນ Packdee','บิล Packdee','Packdee order'):kind==='redispatch'?tr('ພັດສະດຸສົ່ງຕໍ່','พัสดุส่งต่อ','Redispatch reference'):kind==='unresolved'?tr('ກວດສອບ','ตรวจสอบ','Unresolved'):tr('ບິນນອກລະບົບ','บิลนอกระบบ','Carrier history only')
}
</script>
<template>
 <section class="provider-cod">
  <AppPageHeader :title="tr('ບິນ COD ຈາກ Anousith','บิล COD จาก Anousith','Anousith COD statements')"><AppBackButton/></AppPageHeader>
  <AppFinanceNav/>
  <div class="provider-note"><v-icon icon="mdi-information-outline" size="20"/><span>{{tr('ຂໍ້ມູນຈາກຂົນສົ່ງແທ້. ຍອດໂອນທີ່ລາຍງານຍັງບໍ່ແມ່ນເງິນເຂົ້າທະນາຄານທີ່ກວດແລ້ວ.','ข้อมูลจากขนส่งจริง ยอดโอนที่รายงานไม่ใช่ยอดธนาคารที่ตรวจแล้ว','Carrier-reported evidence only. Transferred status is not a verified bank receipt.')}}</span></div>
  <div v-if="!selected" class="provider-controls">
   <div class="provider-segment" role="group" :aria-label="tr('ສະຖານະ','สถานะ','Status')"><button v-for="m in modes" :key="m.value" type="button" :aria-pressed="mode===m.value" :class="{active:mode===m.value}" :disabled="!mounted||busy" @click="selectMode(m.value as typeof mode)">{{m.text}}</button></div>
   <div class="provider-dates"><label>{{tr('ຈາກ','จาก','From')}}<input v-model="from" type="date" :max="through" :disabled="busy"/></label><label>{{tr('ເຖິງ','ถึง','Through')}}<input v-model="through" type="date" :max="today" :disabled="busy"/></label></div>
   <small>{{(mode==='all'||mode==='unconfirmed')?tr('ວັນສ້າງບິນ','วันที่สร้างบิล','Statement creation date'):tr('ວັນຢືນຢັນບິນ (ຕາມ Anousith)','วันที่ยืนยันบิล (ตาม Anousith)','Confirmation date (Anousith filter)')}} · {{tr('ສູງສຸດ 31 ມື້','สูงสุด 31 วัน','Up to 31 days')}}</small>
   <v-btn color="primary" prepend-icon="mdi-sync" :loading="busy" :disabled="!mounted||!rangeValid||!activeAccount?.id||busy" @click="fetchEvidence()">{{tr('ດຶງບິນ COD','ดึงบิล COD','Load COD statements')}}</v-btn>
  </div>
  <v-alert v-if="problem" type="warning" density="compact">{{problem}}</v-alert>
  <v-skeleton-loader v-if="busy" type="article" aria-busy="true"/>
  <template v-if="!selected&&list&&!busy">
   <div class="provider-meta"><strong>{{list.batches.total.toLocaleString('en-US')}} {{tr('ບິນ','บิล','statements')}}</strong><small>{{formatBusinessDateTime(list.checkedAt)}}</small></div>
   <div v-if="mode==='all'&&list.batches.rows.length" class="provider-summary">
    <small class="provider-summary-label">{{tr('ສະຫຼຸບບິນໜ້ານີ້','สรุปบิลหน้านี้','Visible page totals')}}</small>
    <div v-for="g in groups" :key="g.kind" class="provider-summary-card"><small>{{groupName(g.kind)}} · {{g.count}}</small><strong>{{money(g.kip)}}</strong><small v-if="g.thb">{{money(g.thb,'THB')}}</small><small v-if="g.usd">{{money(g.usd,'USD')}}</small></div>
   </div>
   <AppCODTransferGroups v-if="list.transferMinutes" :evidence="list.transferMinutes"/>
   <small v-if="mode==='all'&&unknownCount">{{tr('ສະຖານະລໍກວດ','สถานะรอตรวจ','Status unverified')}}: {{unknownCount}}</small>
   <p v-if="!list.batches.rows.length" class="provider-empty">{{tr('ບໍ່ມີບິນໃນຊ່ວງນີ້','ไม่มีบิลในช่วงนี้','No statements in this period.')}}</p>
   <button v-for="b in list.batches.rows" :key="b.id" class="provider-row" type="button" @click="fetchEvidence(b)">
    <div><strong>{{b.reference}}</strong><small>{{b.itemCount??'—'}} {{tr('ພັດສະດຸ','พัสดุ','parcels')}} · {{displayDate(statusDate(b))}}</small><span class="provider-badge" :data-tone="tone(b)">{{status(b)}}</span></div>
    <div class="provider-amount"><strong>{{money(b.reportedKip)}}</strong><small v-if="b.reportedThb">{{money(b.reportedThb,'THB')}}</small><small v-if="b.reportedUsd">{{money(b.reportedUsd,'USD')}}</small></div><v-icon icon="mdi-chevron-right" size="19"/>
   </button>
   <div class="provider-pagination" v-if="list.batches.total>100"><v-btn variant="text" :disabled="offset===0" @click="fetchEvidence(undefined,offset-100)">{{tr('ກ່ອນໜ້າ','ก่อนหน้า','Previous')}}</v-btn><span>{{offset+1}}–{{Math.min(offset+100,list.batches.total)}}</span><v-btn variant="text" :disabled="offset+100>=list.batches.total" @click="fetchEvidence(undefined,offset+100)">{{tr('ຖັດໄປ','ถัดไป','Next')}}</v-btn></div>
  </template>
  <template v-if="selected">
   <v-btn variant="text" prepend-icon="mdi-arrow-left" :disabled="busy||confirming" @click="backToList">{{tr('ກັບບິນທັງໝົດ','กลับบิลทั้งหมด','Back to statements')}}</v-btn>
   <div class="provider-detail"><span class="provider-badge" :data-tone="tone(selected)">{{status(selected)}}</span><strong>{{selected.reference}}</strong><h2>{{money(selected.reportedKip)}}</h2><small v-if="selected.reportedThb">{{money(selected.reportedThb,'THB')}}</small><small v-if="selected.reportedUsd">{{money(selected.reportedUsd,'USD')}}</small><small>{{tr('ວັນໂອນ','วันที่โอน','Transfer date')}}: {{displayDate(selected.transferDate)}}</small><div class="provider-fees"><span>{{tr('Fee ລາຍງານ','Fee ที่รายงาน','Reported fee')}}: {{selected.reportedFee?.toLocaleString('en-US',{maximumFractionDigits:2})??'—'}}</span><span>{{tr('ຄ່າ COD ລາຍງານ','ค่า COD ที่รายงาน','Reported COD fee')}}: {{selected.reportedCodFee?.toLocaleString('en-US',{maximumFractionDigits:2})??'—'}}</span></div><small>{{tr('ບໍ່ຫັກຄ່າໃດໆຊ້ຳຈົນກວ່າກວດຍອດທະນາຄານ','ไม่หักค่าธรรมเนียมซ้ำจนกว่าจะตรวจยอดธนาคาร','Do not deduct fees again until the bank evidence is reconciled.')}}</small></div>
   <div v-if="selected.confirmed===0&&selected.transferred===0" class="provider-detail">
     <v-btn v-if="can('orders:update')" color="primary" :loading="confirming" :disabled="!canConfirm" @click="confirmOpen=true">{{tr('ຢືນຢັນບິນ COD','ยืนยันบิล COD','Confirm COD statement')}}</v-btn>
     <small v-if="!canConfirm&&!confirming&&!confirmationAttempted">{{tr('ຕ້ອງກວດພັດສະດຸສົດຄົບກ່ອນຢືນຢັນ','ต้องตรวจพัสดุสดครบก่อนยืนยัน','Live parcel evidence required before confirmation.')}}</small>
     <a :href="'https://app.anousith.express/nextday/cod?tab=all_cod&get_page=1&BillId='+encodeURIComponent(selected.id)" target="_blank" rel="noopener noreferrer">{{tr('ກວດໃນ Anousith','ตรวจใน Anousith','Check in Anousith')}} ↗</a>
   </div>
   <v-alert v-if="confirmationNotice" :type="selected.confirmed===1?'success':'warning'" density="compact">{{confirmationNotice}}</v-alert>
   <v-dialog v-model="confirmOpen" max-width="440"><v-card>
    <v-card-title>{{tr('ຢືນຢັນບິນ COD','ยืนยันบิล COD','Confirm COD statement')}}</v-card-title>
    <v-card-text><strong>{{selected.reference}}</strong><p>{{selected.itemCount}} {{tr('ພັດສະດຸ','พัสดุ','parcels')}}</p><p>{{money(selected.reportedKip)}}<span v-if="selected.reportedThb"> · {{money(selected.reportedThb,'THB')}}</span><span v-if="selected.reportedUsd"> · {{money(selected.reportedUsd,'USD')}}</span></p><p>{{tr('ການຢືນຢັນຈະສົ່ງໄປ Anousith ເພື່ອລໍໂອນ. ບໍ່ແມ່ນຢືນຢັນເງິນເຂົ້າທະນາຄານ.','ยืนยันกับ Anousith เพื่อรอโอน ไม่ใช่ยืนยันเงินเข้าธนาคาร','Confirms the carrier statement for settlement, not a bank receipt.')}}</p></v-card-text>
    <v-card-actions><v-btn variant="text" @click="confirmOpen=false">{{tr('ຍົກເລີກ','ยกเลิก','Cancel')}}</v-btn><v-spacer/><v-btn color="primary" :disabled="!canConfirm" @click="confirmStatement">{{tr('ຢືນຢັນແທ້','ยืนยันจริง','Confirm with Anousith')}}</v-btn></v-card-actions>
   </v-card></v-dialog>
   <v-btn v-if="problem&&!busy" color="primary" variant="outlined" @click="fetchEvidence(selected,detailOffset)">{{tr('ລອງໃໝ່','ลองใหม่','Retry')}}</v-btn>
   <template v-if="detail?.items&&!busy"><small v-if="detail.detailSource==='carrier_snapshot'" class="provider-note">{{tr('ຂໍ້ມູນພັດສະດຸຈາກປະຫວັດ Anousith ທີ່ Sync ໄວ້ (API ລາຍລະອຽດຂັດຂ້ອງ)','ข้อมูลพัสดุจากประวัติ Anousith ที่ซิงค์ไว้ (API รายละเอียดขัดข้อง)','Previously synced Anousith parcel evidence (live detail unavailable)')}} · {{formatBusinessDateTime(detail.detailObservedAt)}}</small><div class="provider-meta"><strong>{{detail.items.total}} {{tr('ພັດສະດຸ','พัสดุ','parcels')}}</strong><small v-if="detail.detailSource==='live'">{{tr('ດຶງສົດຈາກ Anousith','ข้อมูลสดจาก Anousith','Live from Anousith')}} · {{formatBusinessDateTime(detail.checkedAt)}}</small><small v-else>{{formatBusinessDateTime(detail.checkedAt)}}</small></div>
    <div v-for="item in detail.items.rows" :key="item.id" class="provider-item">
     <div><strong>{{item.tracking}}</strong><small>{{item.itemName||'—'}}</small><span class="provider-badge" data-tone="neutral">{{referenceLabel(detail.references?.[item.tracking]?.kind)}}</span></div>
     <div class="provider-amount"><small>{{tr('COD ລາຍງານ','COD ที่รายงาน','Reported COD')}}</small><strong>{{money(item.valueKip)}}</strong><small v-if="item.valueThb!==null&&item.valueThb!==0">{{money(item.valueThb,'THB')}}</small><small v-if="item.valueUsd!==null&&item.valueUsd!==0">{{money(item.valueUsd,'USD')}}</small><small>{{tr('ຍອດຈິງທີ່ຂົນສົ່ງລາຍງານ','ยอดจริงที่ขนส่งรายงาน','Carrier real value')}}: {{money(item.realKip)}}</small><small v-if="item.realThb!==null&&item.realThb!==0">{{money(item.realThb,'THB')}}</small><small v-if="item.realUsd!==null&&item.realUsd!==0">{{money(item.realUsd,'USD')}}</small><small>{{tr('ຄ່າຝາກ','ค่าฝาก','Parcel fee')}}: {{money(item.packagePrice)}}</small><small>{{item.chargeOnShop===1?tr('ຈ່າຍຕົ້ນທາງ','ชำระต้นทาง','Origin payment'):item.chargeOnShop===0?tr('ຈ່າຍປາຍທາງ','ชำระปลายทาง','Destination payment'):tr('ລໍກວດຄ່າບໍລິການ','รอตรวจค่าบริการ','Service fee unverified')}}<span v-if="item.feePayerSource==='carrier_snapshot'"> · {{tr('ຈາກບິນທີ່ Sync','จากบิลที่ซิงค์','Synced bill')}}</span></small><small data-testid="cod-fee-reduction">{{reductionLabel(item)}}<span v-if="codReduction(item)!==null">: {{money(codReduction(item))}}</span></small></div>
     <NuxtLink v-if="detail.references?.[item.tracking]?.orderId" :to="{path:'/orders',query:{order:detail.references[item.tracking]?.orderId}}">{{detail.references[item.tracking]?.orderNumber}}</NuxtLink>
     <NuxtLink v-else :to="{path:'/orders/carrier-inbox',query:{tracking:item.tracking}}">{{tr('ເບິ່ງບິນ','ดูบิล','View parcel')}}</NuxtLink>
    </div>
    <div class="provider-pagination" v-if="detail.items.total>100"><v-btn variant="text" :disabled="detailOffset===0" @click="fetchEvidence(selected,detailOffset-100)">{{tr('ກ່ອນໜ້າ','ก่อนหน้า','Previous')}}</v-btn><span>{{detailOffset+1}}–{{Math.min(detailOffset+100,detail.items.total)}}</span><v-btn variant="text" :disabled="detailOffset+100>=detail.items.total" @click="fetchEvidence(selected,detailOffset+100)">{{tr('ຖັດໄປ','ถัดไป','Next')}}</v-btn></div>
   </template>
  </template>
  <NuxtLink class="provider-return" to="/orders/cod-remittances">{{tr('ໄປກວດຍອດໂອນທະນາຄານ','ไปกระทบยอดธนาคาร','Open bank reconciliation')}} →</NuxtLink>
 </section>
</template>
<style scoped>
.provider-cod{max-width:900px;margin:0 auto;display:grid;gap:12px}.provider-note,.provider-controls,.provider-detail,.provider-row,.provider-item{background:rgb(var(--v-theme-surface));border:1px solid rgba(var(--v-border-color),.16);border-radius:12px;padding:14px}.provider-note{display:flex;gap:10px;align-items:flex-start;color:inherit;font-size:13px}.provider-controls,.provider-detail{display:grid;gap:10px}.provider-segment{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:4px;background:rgba(var(--v-theme-primary),.05);padding:4px;border-radius:10px}.provider-segment button{min-height:44px;border-radius:8px;font-size:14px;padding:4px 6px}.provider-segment button.active{background:rgb(var(--v-theme-surface));color:rgb(var(--v-theme-primary));font-weight:700}.provider-dates{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}.provider-dates label{display:grid;gap:4px;font-size:13px;min-width:0}.provider-dates input{border:1px solid rgba(var(--v-border-color),.24);border-radius:8px;padding:10px;width:100%;min-height:44px;min-width:0}.provider-row,.provider-item{display:grid;grid-template-columns:minmax(0,1fr) auto 20px;gap:10px;text-align:left;align-items:center;width:100%}.provider-row strong,.provider-item strong{overflow-wrap:anywhere}.provider-row small,.provider-item small,.provider-detail small{display:block;line-height:1.5}.provider-amount{text-align:right;min-width:0}.provider-badge{display:inline-block;font-size:12px;border-radius:6px;padding:4px 7px;margin-top:5px;background:rgba(var(--v-theme-on-surface),.07)}.provider-badge[data-tone="success"]{background:rgba(28,126,63,.12);color:#197a3b}.provider-badge[data-tone="warning"]{background:#fff0d5;color:#986009}.provider-meta,.provider-pagination{display:flex;justify-content:space-between;align-items:center;gap:8px}.provider-detail h2{margin:0;font-size:24px}.provider-detail .provider-badge{justify-self:start}.provider-fees{display:flex;flex-wrap:wrap;gap:8px 14px;font-size:13px}.provider-item{grid-template-columns:minmax(0,1fr) minmax(0,1fr)}.provider-item a{grid-column:1/-1;justify-self:end;color:rgb(var(--v-theme-primary));font-size:13px}.provider-return{color:rgb(var(--v-theme-primary));min-height:44px;display:flex;align-items:center;justify-content:flex-end}.provider-summary{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:6px}.provider-summary-card{display:grid;gap:5px;border-radius:10px;padding:10px 8px;background:rgb(var(--v-theme-surface));border:1px solid rgba(var(--v-border-color),.15);min-width:0;overflow-wrap:anywhere}.provider-summary-card strong{font-size:13px;font-variant-numeric:tabular-nums}.provider-summary-label{grid-column:1/-1}.provider-empty{padding:20px;text-align:center;color:inherit}@media(max-width:480px){.provider-segment{grid-template-columns:repeat(2,minmax(0,1fr))}}@media(max-width:380px){.provider-row{grid-template-columns:minmax(0,1fr) minmax(0,0.7fr) 16px}.provider-row,.provider-item{padding:10px}}
</style>
