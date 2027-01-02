<script setup lang="ts">
import {businessDateKey,formatBusinessDateTime} from '~/utils/business-time'
import {carrierForecastFee} from '~/utils/carrier-forecast'
import {compareCarrierCOD} from "~/utils/carrier-cod-reconciliation"
const props=defineProps<{from:string;through:string;autoLoad?:boolean;refreshKey?:{from:string;through:string}}>()
const emit=defineEmits<{forecastFee:[value:number|null]}>()
const {activeAccount}=useAuth(),{l}=useLocale()
const tr=(lo:string,th:string,en:string)=>l({lo,th,en})
type Report={origin:number|null;transit:number|null;destination:number|null;completed:number|null;originFeeKip:number|null;destinationFeeKip:number|null;outstandingKip:number|null;outstandingThb:number|null;outstandingUsd:number|null;collectedKip:number|null;collectedThb:number|null;collectedUsd:number|null}
type CODGroup={count:number;kip:number|null;thb:number|null;usd:number|null}
type TransferMinuteEvidence={groups:({minute:string;count:number;kip:number|null;thb:number|null;usd:number|null})[]|null;unknownTime:number;covered:number;total:number;complete:boolean}
type CODSummary={transferMinutes?:TransferMinuteEvidence;total:number;covered:number;complete:boolean;unconfirmed:CODGroup;awaitingTransfer:CODGroup;transferred:CODGroup;unknown:number}
type ReturnReference={count:number;knownFeeCount:number;unknownFeeCount:number;packageFeeKip:number;shopPayerFeeKip:number;receiverPayerFeeKip:number;unknownPayerFeeKip:number;partial:boolean;fetchedAt?:string}
type DestinationFees={completedCodCount:number;knownDestinationCount:number;noCodReductionCount:number;noCodReductionKip:number;matchingReductionCount:number;matchingReductionKip:number;otherReductionCount:number;otherReductionFeeKip:number;unknownCount:number;partial:boolean;fetchedAt?:string}
type NonCODFees={codCount:number;codKnownFeeCount:number;codPackageFeeKip:number;count:number;knownFeeCount:number;unknownFeeCount:number;packageFeeKip:number;originFeeKip:number;destinationFeeKip:number;unknownPayerFeeKip:number;partial:boolean;fetchedAt?:string}
type Evidence={nonCodFees?:NonCODFees;destinationFees?:DestinationFees;returnedParcels?:ReturnReference;report:Report;cod?:CODSummary;codUnavailable?:boolean;from:string;through:string;checkedAt:string}
const data=shallowRef<Evidence>(),detailSnapshot=shallowRef<Evidence>(),busy=ref(false),error=ref('')
watch(data,value=>emit('forecastFee',carrierForecastFee(value?.report)),{immediate:true,flush:'sync'})
let epoch=0
const rangeValid=computed(()=>!!props.from&&!!props.through&&props.from<=props.through&&props.through<=businessDateKey()&&Date.parse(props.through)-Date.parse(props.from)<=30*86400000)
let interval:ReturnType<typeof setInterval>|undefined,lastAttempt=0,lastDetailAttempt=0,stopped=false
function refreshVisible(){if(!props.autoLoad||document.visibilityState!=='visible'||props.through!==businessDateKey()||busy.value||stopped||Date.now()-lastAttempt<55000)return;void load(Date.now()-lastDetailAttempt>=300000)}
watch([()=>props.from,()=>props.through,()=>activeAccount.value?.id,()=>props.autoLoad,()=>props.refreshKey],()=>{epoch++;data.value=undefined;detailSnapshot.value=undefined;busy.value=false;error.value='';stopped=false;lastDetailAttempt=0;if(props.autoLoad)void load(true)})
onMounted(()=>{if(props.autoLoad)void load(true);interval=setInterval(refreshVisible,60000);document.addEventListener('visibilitychange',refreshVisible)})
onBeforeUnmount(()=>{epoch++;clearInterval(interval);document.removeEventListener('visibilitychange',refreshVisible)})
async function load(details=true){
 const workspace=activeAccount.value?.id;if(!workspace||busy.value||!rangeValid.value)return
 const key=++epoch;lastAttempt=Date.now();if(details)lastDetailAttempt=lastAttempt;stopped=false;busy.value=true;error.value=''
 try{
  const result=await $fetch<Evidence>('/api/anousith/finance-report',{query:{from:props.from,through:props.through,summaryOnly:!details},headers:{'X-Packdee-Workspace':workspace},retry:0})
  if(key!==epoch||activeAccount.value?.id!==workspace)return
  if(result.from!==props.from||result.through!==props.through||!result.report)throw Error('Report date mismatch')
  if(details)detailSnapshot.value=result
  // Detail evidence has its own checked timestamp; fast live refresh replaces
  // only the primary report, preserving the last same-period detail snapshot.
  data.value=details||!detailSnapshot.value?result:{...detailSnapshot.value,...result}
 }catch(e){if(key===epoch){const err=e as {data?:{code?:string;data?:{code?:string}};statusCode?:number};error.value=String(err.data?.code||err.data?.data?.code||err.statusCode||'unavailable');data.value=undefined;detailSnapshot.value=undefined;stopped=true}}finally{if(key===epoch)busy.value=false}
}
const money=(n:number|null,c='LAK')=>n==null?'—':n.toLocaleString('en-US',{maximumFractionDigits:c==='LAK'?0:2})+' '+c
const count=(n:number|null)=>n==null?'—':n.toLocaleString('en-US')
const codGroups=computed(()=>data.value?.cod?[{label:tr('ລໍຢືນຢັນ','รอยืนยัน','Awaiting confirmation'),value:data.value.cod.unconfirmed},{label:tr('ລໍໂອນ','รอโอน','Awaiting transfer'),value:data.value.cod.awaitingTransfer},{label:tr('ໂອນແລ້ວ','โอนแล้ว','Transferred'),value:data.value.cod.transferred}]:[])

const codComparison=computed(()=>detailSnapshot.value?compareCarrierCOD(detailSnapshot.value.report,detailSnapshot.value.cod):[])
const stages=computed(()=>data.value?[{label:tr('ຕົ້ນທາງ','ต้นทาง','Origin'),count:data.value.report.origin,icon:'mdi-warehouse'},{label:tr('ກຳລັງຂົນສົ່ງ','กำลังขนส่ง','In transit'),count:data.value.report.transit,icon:'mdi-truck-outline'},{label:tr('ຮອດປາຍທາງ','ถึงปลายทาง','Destination'),count:data.value.report.destination,icon:'mdi-map-marker-outline'},{label:tr('ສົ່ງສຳເລັດ','ส่งสำเร็จ','Delivered'),count:data.value.report.completed,icon:'mdi-check-circle-outline'}]:[])
</script>
<template>
 <section class="carrier-report" aria-label="Anousith" data-testid="carrier-finance-report">
  <div class="report-head"><div><h3>{{tr('ບັນຊີຂົນສົ່ງ Anousith','บัญชีขนส่ง Anousith','Anousith account report')}}</h3><small>{{tr('ລາຍງານຝາກພັດສະດຸ ແລະ COD','รายงานฝากพัสดุและ COD','Parcel service and COD report')}}</small></div><small class="report-live">{{tr('Sync ອັດຕະໂນມັດ','ซิงค์อัตโนมัติ','Auto-sync')}}</small></div>
  <p class="report-note">{{tr('ລວມບິນນອກ Packdee · ບໍ່ແມ່ນຍອດທະນາຄານ','รวมบิลนอก Packdee · ไม่ใช่ยอดธนาคาร','Includes external bills · Not bank receipts')}}</p>
  <small v-if="!rangeValid">{{tr('ເລືອກຊ່ວງບໍ່ເກີນ 31 ມື້','เลือกช่วงไม่เกิน 31 วัน','Select a period of up to 31 days.')}}</small>
  <v-alert v-if="error" type="warning" density="compact">{{tr('ດຶງລາຍງານບໍ່ໄດ້. ກວດການເຊື່ອມ Anousith.','ดึงรายงานไม่ได้ ตรวจการเชื่อม Anousith','Carrier report unavailable. Check the Anousith connection.')}} ({{error}})</v-alert>
  <p v-if="busy" role="status">{{tr("ກຳລັງດຶງຄ່າສົ່ງຈາກ Anousith…","กำลังดึงค่าขนส่งจาก Anousith…","Loading actual Anousith freight…")}}</p>
  <template v-if="data">
   <div class="report-fee-total" data-testid="carrier-freight-total"><small>{{tr('ຄ່າຂົນສົ່ງລວມຈາກ Anousith','ค่าขนส่งรวมจาก Anousith','Total carrier freight')}}</small><strong>{{money(carrierForecastFee(data.report))}}</strong><small class="carrier-date-range">{{data.from}} – {{data.through}}</small><small v-if="carrierForecastFee(data.report)===0">{{tr('Anousith ລາຍງານຄ່າສົ່ງ 0 ໃນຊ່ວງນີ້','Anousith รายงานค่าส่ง 0 ในช่วงนี้','Anousith reports zero freight in this period.')}}</small><small>{{tr('ຕາມລາຍງານ Anousith · ບໍ່ແມ່ນລາຍຈ່າຍຮ້ານທັງໝົດ','ตามรายงาน Anousith · ไม่ใช่ต้นทุนร้านทั้งหมด','From the carrier report · not all shop expense')}}</small><small>{{formatBusinessDateTime(data.checkedAt)}} ICT</small></div>
   <dl class="report-fees"><dt>{{tr('ຄ່າບໍລິການຕົ້ນທາງ','ค่าบริการต้นทาง','Origin service fee')}}</dt><dd>{{money(data.report.originFeeKip)}}</dd><dt>{{tr('ຄ່າບໍລິການປາຍທາງ','ค่าบริการปลายทาง','Destination service fee')}}</dt><dd>{{money(data.report.destinationFeeKip)}}</dd></dl>
   <div class="report-metrics">
    <div><small>{{tr('COD ເກັບໄດ້ຈິງ','COD เก็บได้จริง','Carrier collected COD')}}</small><strong>{{money(data.report.collectedKip)}}</strong><small v-if="data.report.collectedThb">{{money(data.report.collectedThb,'THB')}}</small><small v-if="data.report.collectedUsd">{{money(data.report.collectedUsd,'USD')}}</small></div>
    <div><small>{{tr('COD ຍັງບໍ່ສຳເລັດ','COD ยังไม่ส่งสำเร็จ','Undelivered COD')}}</small><strong>{{money(data.report.outstandingKip)}}</strong><small v-if="data.report.outstandingThb">{{money(data.report.outstandingThb,'THB')}}</small><small v-if="data.report.outstandingUsd">{{money(data.report.outstandingUsd,'USD')}}</small></div>
   </div>
   <details class="carrier-detail-group">
    <summary>{{tr('ລາຍລະອຽດ COD / ຄ່າຝາກ','รายละเอียด COD / ค่าฝาก','COD and fee details')}} <small v-if="detailSnapshot">{{formatBusinessDateTime(detailSnapshot.checkedAt)}} ICT</small></summary>
   <details v-if="data.nonCodFees" class="report-stages-details" data-testid="non-cod-freight-evidence">
    <summary>{{tr('ແຍກຄ່າຝາກ COD / ບໍ່ COD','แยกค่าฝาก COD / ไม่ใช่ COD','COD / non-COD fee breakdown')}}</summary>
    <dl class="report-fees">
     <dt>COD · {{count(data.nonCodFees.codCount)}}</dt><dd>{{money(data.nonCodFees.codKnownFeeCount?data.nonCodFees.codPackageFeeKip:null)}}</dd>
     <dt>{{tr('ບໍ່ແມ່ນ COD','ไม่ใช่ COD','Non-COD')}} · {{count(data.nonCodFees.count)}}</dt><dd>{{money(data.nonCodFees.knownFeeCount?data.nonCodFees.packageFeeKip:null)}}</dd>
     <dt>{{tr('ບໍ່ COD · ຈ່າຍຕົ້ນທາງ','ไม่ใช่ COD · จ่ายต้นทาง','Non-COD · origin fee')}}</dt><dd>{{money(data.nonCodFees.knownFeeCount?data.nonCodFees.originFeeKip:null)}}</dd>
     <dt>{{tr('ບໍ່ COD · ຈ່າຍປາຍທາງ','ไม่ใช่ COD · จ่ายปลายทาง','Non-COD · destination fee')}}</dt><dd>{{money(data.nonCodFees.knownFeeCount?data.nonCodFees.destinationFeeKip:null)}}</dd>
     <dt v-if="data.nonCodFees.unknownPayerFeeKip">{{tr('ລໍກວດຜູ້ຈ່າຍ','รอตรวจผู้จ่าย','Payer unverified')}}</dt><dd v-if="data.nonCodFees.unknownPayerFeeKip">{{money(data.nonCodFees.unknownPayerFeeKip)}}</dd>
    </dl>
    <small>{{tr('ອ້າງອີງບິນ Sync ຕາມວັນຝາກ','อ้างอิงบิลซิงค์ตามวันฝาก','Synced bill reference by acceptance date')}} · {{data.nonCodFees.knownFeeCount+data.nonCodFees.codKnownFeeCount}}/{{data.nonCodFees.count+data.nonCodFees.codCount}} · {{tr('ບໍ່ບວກໃສ່ຍອດລວມຊ້ຳ','ไม่บวกซ้ำในยอดรวม','Do not add to total again')}}</small>
    <small v-if="!data.nonCodFees.partial&&!data.nonCodFees.unknownFeeCount&&data.nonCodFees.codKnownFeeCount===data.nonCodFees.codCount&&data.report.originFeeKip!==null&&data.report.destinationFeeKip!==null&&data.nonCodFees.packageFeeKip+data.nonCodFees.codPackageFeeKip===data.report.originFeeKip+data.report.destinationFeeKip">{{tr('ຍອດລວມກົງກັບ Anousith','ยอดรวมตรงกับ Anousith','Total agrees with Anousith')}}</small>
    <small v-if="data.nonCodFees.partial||data.nonCodFees.unknownFeeCount||data.nonCodFees.codKnownFeeCount!==data.nonCodFees.codCount">{{tr('ຂໍ້ມູນຍັງບໍ່ຄົບ','ข้อมูลยังไม่ครบ','Incomplete evidence')}}</small>
   </details>
   <details v-if="data.destinationFees" class="report-stages-details" data-testid="destination-fee-evidence" open>
    <summary>{{tr('ຄ່າປາຍທາງແລະຍອດຫັກ COD','ค่าปลายทางและยอดหัก COD','Destination fees and COD reductions')}}</summary>
    <dl class="report-fees">
     <dt>{{tr('COD ບໍ່ຖືກຫັກ','COD ไม่ถูกหัก','No COD reduction')}} · {{count(data.destinationFees.noCodReductionCount)}}</dt><dd>{{money(data.destinationFees.knownDestinationCount?data.destinationFees.noCodReductionKip:null)}}</dd>
     <dt>{{tr('ຍອດຫັກກົງຄ່າສົ່ງ · ລໍກວດ','ยอดหักตรงค่าส่ง · รอตรวจ','Reduction matches fee · review')}} · {{count(data.destinationFees.matchingReductionCount)}}</dt><dd>{{money(data.destinationFees.knownDestinationCount?data.destinationFees.matchingReductionKip:null)}}</dd>
     <dt>{{tr('ຍອດຫັກອື່ນ · ລໍກວດ','ยอดหักอื่น · รอตรวจ','Other reduction · review')}} · {{count(data.destinationFees.otherReductionCount)}}</dt><dd>{{money(data.destinationFees.knownDestinationCount?data.destinationFees.otherReductionFeeKip:null)}}</dd>
    </dl>
    <small class="report-note">{{tr('ອ້າງອີງບິນ COD ສົ່ງສຳເລັດຕາມວັນຝາກ · ບໍ່ແມ່ນຄ່າໃຊ້ຈ່າຍເພີ່ມ','อ้างอิงบิล COD ส่งสำเร็จตามวันฝาก · ไม่ใช่รายจ่ายเพิ่ม','Completed COD parcel evidence by acceptance date · not additional expense')}} · {{data.destinationFees.completedCodCount}} {{tr('ບິນ','บิล','bills')}}</small>
    <small v-if="data.destinationFees.fetchedAt" class="report-note">{{tr('Sync ຫຼ້າສຸດ','ซิงค์ล่าสุด','Last sync')}} · {{formatBusinessDateTime(data.destinationFees.fetchedAt)}}</small>
    <small v-if="data.destinationFees.partial||data.destinationFees.unknownCount" class="report-note">{{tr('ຫຼັກຖານຍັງບໍ່ຄົບ','หลักฐานยังไม่ครบ','Incomplete evidence')}} · {{count(data.destinationFees.unknownCount)}}</small>
   </details>

   <div v-if="data.cod" class="cod-overview"><div class="cod-overview-title"><strong>{{tr('ບິນ COD','บิล COD','COD statements')}} · {{count(data.cod.total)}}</strong><small>{{tr('ຕາມວັນສ້າງບິນ','ตามวันที่สร้างบิล','By statement creation date')}}</small></div>
    <div class="cod-groups"><div v-for="g in codGroups" :key="g.label"><small>{{g.label}} · {{g.value.count}}</small><strong>{{money(g.value.kip)}}</strong><small v-if="g.value.thb">{{money(g.value.thb,'THB')}}</small><small v-if="g.value.usd">{{money(g.value.usd,'USD')}}</small></div></div>
    <details class="report-stages-details" data-testid="carrier-cod-reference-comparison"><summary>{{tr('ທຽບຍອດບັນຊີກັບບິນ COD','เทียบยอดบัญชีกับบิล COD','Compare account and statements')}}</summary>
    <p v-if="!codComparison.length" class="report-note">{{tr('ຂໍ້ມູນບິນຍັງບໍ່ຄົບ','ข้อมูลบิลยังไม่ครบ','Statement coverage is incomplete.')}}</p>
    <dl v-for="r in codComparison" :key="r.currency" class="report-fees">
      <dt>{{tr('COD ເກັບໄດ້ຕາມບັນຊີ','COD เก็บได้ตามบัญชี','Account collected')}}</dt><dd>{{money(r.accountCollected,r.currency)}}</dd>
      <dt>{{tr('ຍອດລວມບິນ COD','ยอดรวมบิล COD','Statement total')}}</dt><dd>{{money(r.statementTotal,r.currency)}}</dd>
      <dt>{{tr('ສ່ວນຕ່າງອ້າງອີງ','ส่วนต่างอ้างอิง','Reference difference')}}</dt><dd>{{money(r.difference,r.currency)}}</dd>
    </dl>
    <small>{{tr('ຖານວັນທີອາດຕ່າງກັນ. ບໍ່ແມ່ນຍອດ Wallet ຫຼືທະນາຄານ ແລະບໍ່ບວກຊ້ຳໃນຍອດຂາຍ.','ฐานวันที่อาจต่างกัน ไม่ใช่ยอด Wallet หรือธนาคาร และไม่บวกซ้ำในยอดขาย','Date bases may differ. Not wallet or bank cash, and not added to sales.')}}</small></details>
    <AppCODTransferGroups v-if="data.cod.transferMinutes" :evidence="data.cod.transferMinutes"/>
    <small v-if="!data.cod.complete||data.cod.unknown">{{tr('ຍອດຍັງກວດບໍ່ຄົບ','ยอดยังตรวจไม่ครบ','Incomplete evidence')}} · {{data.cod.covered}} / {{data.cod.total}}</small>
    <small>{{tr('ຍອດໂອນຈາກຂົນສົ່ງ ບໍ່ແມ່ນຍອດທະນາຄານ','ยอดโอนจากขนส่ง ไม่ใช่ยอดธนาคาร','Carrier transfer status, not bank receipts.')}}</small>
   </div>
   <small v-else-if="data.codUnavailable">{{tr('ຍອດບິນ COD ຍັງດຶງບໍ່ໄດ້','ยอดบิล COD ยังดึงไม่ได้','COD statement breakdown unavailable.')}}</small>
   <details class="report-stages-details" open><summary>{{tr('ພັດສະດຸສົ່ງສຳເລັດ','พัสดุส่งสำเร็จ','Delivered parcels')}} <strong>{{count(data.report.completed)}}</strong></summary><div class="report-stages"><div v-for="stage in stages" :key="stage.icon"><v-icon :icon="stage.icon" size="18"/><strong>{{count(stage.count)}}</strong><small>{{stage.label}}</small></div></div></details>
   <details v-if="data.returnedParcels" class="report-stages-details return-reference" open><summary>{{tr('ບິນຕີກັບ · ອ້າງອີງ','บิลตีกลับ · อ้างอิง','Returns · bill reference')}} <strong>{{count(data.returnedParcels.count)}}</strong></summary>
    <dl class="report-fees">
     <dt>{{tr('ຄ່າຝາກເດີມໃນບິນ','ค่าฝากเดิมในบิล','Original parcel fee')}}</dt><dd>{{money(data.returnedParcels.knownFeeCount?data.returnedParcels.packageFeeKip:null)}}</dd>
     <dt>{{tr('ຄ່າຕີກັບເພີ່ມ','ค่าตีกลับเพิ่ม','Separate return surcharge')}}</dt><dd>{{tr('ລໍກວດ','รอตรวจ','Unverified')}}</dd>
     <dt>{{tr('ຮ້ານຮັບຜິດຊອບ','ร้านรับผิดชอบ','Shop payer')}}</dt><dd>{{money(data.returnedParcels.knownFeeCount?data.returnedParcels.shopPayerFeeKip:null)}}</dd>
     <dt>{{tr('ຜູ້ຮັບຮັບຜິດຊອບ','ผู้รับรับผิดชอบ','Receiver payer')}}</dt><dd>{{money(data.returnedParcels.knownFeeCount?data.returnedParcels.receiverPayerFeeKip:null)}}</dd>
     <dt v-if="data.returnedParcels.unknownPayerFeeKip">{{tr('ຜູ້ຈ່າຍບໍ່ຊັດ','ผู้จ่ายไม่ชัด','Payer unknown')}}</dt><dd v-if="data.returnedParcels.unknownPayerFeeKip">{{money(data.returnedParcels.unknownPayerFeeKip)}}</dd>
    </dl>
    <small>{{tr('ອ້າງອີງບິນທີ່ Sync ແລ້ວ ຕາມວັນສາຂາຕົ້ນທາງຮັບ · ບໍ່ແມ່ນຄ່າຕີກັບເພີ່ມ','อ้างอิงบิลที่ซิงค์แล้วตามวันที่สาขาต้นทางรับ · ไม่ใช่ค่าตีกลับเพิ่ม','Synced bills by origin receipt date · not a separate return surcharge')}}.</small>
    <small v-if="data.returnedParcels.partial||data.returnedParcels.unknownFeeCount">{{tr('ຂໍ້ມູນຍັງບໍ່ຄົບ','ข้อมูลยังไม่ครบ','Incomplete evidence')}} · {{data.returnedParcels.knownFeeCount}} / {{data.returnedParcels.count}}</small>
    <small v-if="data.returnedParcels.fetchedAt">{{formatBusinessDateTime(data.returnedParcels.fetchedAt)}}</small>
   </details>
   <small>{{tr('ຜູ້ຈ່າຍ: ກວດຕາມບິນ','ผู้จ่าย: ตรวจตามบิล','Payer: check bill')}} · {{data.from}} – {{data.through}} · {{formatBusinessDateTime(data.checkedAt)}}</small>
   </details>
  </template>
  <NuxtLink :to="{path:'/orders/cod-provider',query:{from,through}}">{{tr('ເບິ່ງບິນໂອນ COD','ดูบิลโอน COD','View COD statements')}} →</NuxtLink>
 </section>
</template>
<style scoped>
.carrier-report{display:grid;gap:12px;padding:14px;border:1px solid rgba(var(--v-border-color),.18);border-radius:12px;margin:14px 0;background:rgba(var(--v-theme-primary),.025)}.report-head{display:flex;gap:8px;justify-content:space-between;align-items:center}.report-head h3{margin:0;font-size:16px}.report-note{margin:0;font-size:13px;line-height:1.5}.report-metrics{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}.report-metrics>div{background:rgb(var(--v-theme-surface));border-radius:10px;padding:12px;display:grid;gap:5px}.report-metrics strong{font-size:19px;overflow-wrap:anywhere}.report-stages{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:6px}.report-stages>div{display:grid;justify-items:start;gap:5px;padding:9px;background:rgb(var(--v-theme-surface));border-radius:8px}.report-stages small{font-size:12px}.report-fees{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:8px;margin:0;font-size:13px}.report-fees dd{margin:0;font-weight:600}.carrier-report a{color:rgb(var(--v-theme-primary));min-height:44px;display:flex;align-items:center}@media(max-width:420px){.report-stages{grid-template-columns:repeat(2,minmax(0,1fr))}.report-metrics strong{font-size:16px}}
.cod-overview{display:grid;gap:7px;border-top:1px solid var(--color-border-subtle);padding-top:10px}.cod-overview-title{display:flex;justify-content:space-between;gap:8px;flex-wrap:wrap}.cod-groups{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:6px}.cod-groups>div{display:grid;gap:4px;border:1px solid var(--color-border-subtle);border-radius:8px;padding:8px;min-width:0;overflow-wrap:anywhere}.cod-groups strong{font-size:14px;font-variant-numeric:tabular-nums}.report-stages-details summary{cursor:pointer;min-height:44px;display:flex;align-items:center;justify-content:space-between;font-size:14px;gap:8px}.report-stages-details[open] summary{margin-bottom:8px}
.return-reference{border-top:1px solid var(--color-border-subtle);padding-top:6px}.return-reference small{display:block;margin-top:8px;line-height:1.5}.report-fee-total{display:grid;gap:4px;background:var(--color-surface,#fff);border:1px solid var(--color-border-subtle);padding:12px;border-radius:10px}.report-fee-total strong{font-size:22px;font-variant-numeric:tabular-nums}.report-fee-total small{font-size:12px}
.report-live{white-space:nowrap;color:var(--color-text-muted);font-size:12px}.carrier-date-range{font-variant-numeric:tabular-nums;font-weight:600}.carrier-detail-group>summary{display:flex;justify-content:space-between;align-items:center;gap:8px;min-height:44px;cursor:pointer}.carrier-detail-group>summary small{font-size:11px;color:var(--color-text-muted)}.carrier-detail-group[open]{display:grid;gap:10px}
</style>
