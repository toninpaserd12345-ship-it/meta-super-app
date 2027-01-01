<script setup lang="ts">
import {businessDateKey,formatBusinessDateTime} from '~/utils/business-time'
const props=defineProps<{from:string;through:string;autoLoad?:boolean}>()
const {activeAccount}=useAuth(),{l}=useLocale()
const tr=(lo:string,th:string,en:string)=>l({lo,th,en})
type Report={origin:number|null;transit:number|null;destination:number|null;completed:number|null;originFeeKip:number|null;destinationFeeKip:number|null;outstandingKip:number|null;outstandingThb:number|null;outstandingUsd:number|null;collectedKip:number|null;collectedThb:number|null;collectedUsd:number|null}
type Evidence={report:Report;from:string;through:string;checkedAt:string}
const data=shallowRef<Evidence>(),busy=ref(false),error=ref('')
let epoch=0
type Cached={at:number;value:Evidence}
const cache=useState<Record<string,Cached>>('packdee-carrier-finance-cache',()=>({}))
watch(()=>activeAccount.value?.id,(id,old)=>{if(id!==old)cache.value={}})
const cacheKey=()=>[activeAccount.value?.id,props.from,props.through].join(':')
const rangeValid=computed(()=>!!props.from&&!!props.through&&props.from<=props.through&&props.through<=businessDateKey()&&Date.parse(props.through)-Date.parse(props.from)<=30*86400000)
watch([()=>props.from,()=>props.through,()=>activeAccount.value?.id,()=>props.autoLoad],()=>{epoch++;data.value=undefined;busy.value=false;error.value='';if(props.autoLoad)void load(false)})
onMounted(()=>{if(props.autoLoad)void load(false)})
async function load(force=true){
 const workspace=activeAccount.value?.id;if(!workspace||busy.value||!rangeValid.value)return
 const ck=cacheKey(),prior=cache.value[ck]
 if(!force&&prior&&Date.now()-prior.at<180000){data.value=prior.value;return}
 const key=++epoch;busy.value=true;error.value='';data.value=undefined
 try{
  const result=await $fetch<Evidence>('/api/anousith/finance-report',{query:{from:props.from,through:props.through},headers:{'X-Packdee-Workspace':workspace},retry:0})
  if(key!==epoch||activeAccount.value?.id!==workspace)return
  if(result.from!==props.from||result.through!==props.through||!result.report)throw Error('Report date mismatch')
  data.value=result
  cache.value={...Object.fromEntries(Object.entries(cache.value).filter(([,v])=>Date.now()-v.at<180000)),[ck]:{at:Date.now(),value:result}}
 }catch(e){if(key===epoch){const err=e as {data?:{code?:string;data?:{code?:string}};statusCode?:number};error.value=String(err.data?.code||err.data?.data?.code||err.statusCode||'unavailable')}}finally{if(key===epoch)busy.value=false}
}
const money=(n:number|null,c='LAK')=>n==null?'—':n.toLocaleString('en-US',{maximumFractionDigits:c==='LAK'?0:2})+' '+c
const count=(n:number|null)=>n==null?'—':n.toLocaleString('en-US')
const stages=computed(()=>data.value?[{label:tr('ຕົ້ນທາງ','ต้นทาง','Origin'),count:data.value.report.origin,icon:'mdi-warehouse'},{label:tr('ກຳລັງຂົນສົ່ງ','กำลังขนส่ง','In transit'),count:data.value.report.transit,icon:'mdi-truck-outline'},{label:tr('ຮອດປາຍທາງ','ถึงปลายทาง','Destination'),count:data.value.report.destination,icon:'mdi-map-marker-outline'},{label:tr('ສົ່ງສຳເລັດ','ส่งสำเร็จ','Delivered'),count:data.value.report.completed,icon:'mdi-check-circle-outline'}]:[])
</script>
<template>
 <section class="carrier-report" aria-label="Anousith">
  <div class="report-head"><div><h3>{{tr('ບັນຊີຂົນສົ່ງ Anousith','บัญชีขนส่ง Anousith','Anousith account report')}}</h3><small>{{tr('ທຸກບິນຂອງບັນຊີຂົນສົ່ງ','ทุกบิลของบัญชีขนส่ง','All carrier-account bills')}}</small></div><v-btn color="primary" variant="tonal" prepend-icon="mdi-sync" :disabled="!rangeValid" :loading="busy" @click="load(true)">{{tr('ດຶງຍອດ','ดึงยอด','Load report')}}</v-btn></div>
  <p class="report-note">{{tr('ລວມບິນນອກ Packdee · ບໍ່ແມ່ນຍອດທະນາຄານ','รวมบิลนอก Packdee · ไม่ใช่ยอดธนาคาร','Includes external bills · Not bank receipts')}}</p>
  <small v-if="!rangeValid">{{tr('ເລືອກຊ່ວງບໍ່ເກີນ 31 ມື້','เลือกช่วงไม่เกิน 31 วัน','Select a period of up to 31 days.')}}</small>
  <v-alert v-if="error" type="warning" density="compact">{{tr('ດຶງລາຍງານບໍ່ໄດ້. ກວດການເຊື່ອມ Anousith.','ดึงรายงานไม่ได้ ตรวจการเชื่อม Anousith','Carrier report unavailable. Check the Anousith connection.')}} ({{error}})</v-alert>
  <template v-if="data">
   <div class="report-metrics">
    <div><small>{{tr('COD ເກັບໄດ້ຈິງ','COD เก็บได้จริง','Carrier collected COD')}}</small><strong>{{money(data.report.collectedKip)}}</strong><small v-if="data.report.collectedThb">{{money(data.report.collectedThb,'THB')}}</small><small v-if="data.report.collectedUsd">{{money(data.report.collectedUsd,'USD')}}</small></div>
    <div><small>{{tr('COD ຍັງບໍ່ສຳເລັດ','COD ยังไม่ส่งสำเร็จ','Undelivered COD')}}</small><strong>{{money(data.report.outstandingKip)}}</strong><small v-if="data.report.outstandingThb">{{money(data.report.outstandingThb,'THB')}}</small><small v-if="data.report.outstandingUsd">{{money(data.report.outstandingUsd,'USD')}}</small></div>
   </div>
   <details class="report-stages-details"><summary>{{tr('ພັດສະດຸສົ່ງສຳເລັດ','พัสดุส่งสำเร็จ','Delivered parcels')}} <strong>{{count(data.report.completed)}}</strong></summary><div class="report-stages"><div v-for="stage in stages" :key="stage.icon"><v-icon :icon="stage.icon" size="18"/><strong>{{count(stage.count)}}</strong><small>{{stage.label}}</small></div></div></details>
   <dl class="report-fees"><dt>{{tr('ຄ່າບໍລິການຕົ້ນທາງ','ค่าบริการต้นทาง','Origin service fee')}}</dt><dd>{{money(data.report.originFeeKip)}}</dd><dt>{{tr('ຄ່າບໍລິການປາຍທາງ','ค่าบริการปลายทาง','Destination service fee')}}</dt><dd>{{money(data.report.destinationFeeKip)}}</dd></dl>
   <small>{{tr('ຜູ້ຈ່າຍ: ກວດຕາມບິນ','ผู้จ่าย: ตรวจตามบิล','Payer: check bill')}} · {{data.from}} – {{data.through}} · {{formatBusinessDateTime(data.checkedAt)}}</small>
  </template>
  <NuxtLink :to="{path:'/orders/cod-provider',query:{from,through}}">{{tr('ເບິ່ງບິນໂອນ COD','ดูบิลโอน COD','View COD statements')}} →</NuxtLink>
 </section>
</template>
<style scoped>
.carrier-report{display:grid;gap:12px;padding:14px;border:1px solid rgba(var(--v-border-color),.18);border-radius:12px;margin:14px 0;background:rgba(var(--v-theme-primary),.025)}.report-head{display:flex;gap:8px;justify-content:space-between;align-items:center}.report-head h3{margin:0;font-size:16px}.report-note{margin:0;font-size:13px;line-height:1.5}.report-metrics{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}.report-metrics>div{background:rgb(var(--v-theme-surface));border-radius:10px;padding:12px;display:grid;gap:5px}.report-metrics strong{font-size:19px;overflow-wrap:anywhere}.report-stages{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:6px}.report-stages>div{display:grid;justify-items:start;gap:5px;padding:9px;background:rgb(var(--v-theme-surface));border-radius:8px}.report-stages small{font-size:12px}.report-fees{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:8px;margin:0;font-size:13px}.report-fees dd{margin:0;font-weight:600}.carrier-report a{color:rgb(var(--v-theme-primary));min-height:44px;display:flex;align-items:center}@media(max-width:420px){.report-stages{grid-template-columns:repeat(2,minmax(0,1fr))}.report-metrics strong{font-size:16px}}
.report-stages-details summary{cursor:pointer;min-height:44px;display:flex;align-items:center;justify-content:space-between;font-size:14px;gap:8px}.report-stages-details[open] summary{margin-bottom:8px}
</style>
