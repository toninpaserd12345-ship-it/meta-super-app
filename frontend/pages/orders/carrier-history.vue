<script setup lang="ts">
import {carrierStatusLabels} from '~/utils/carrier-status'
import {carrierParcelStatusKey} from '~/utils/unified-bills'
import {nextHistoryStep} from '~/utils/carrier-history'
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth()
if(!can('orders:read')||!can('settings:update'))throw createError({statusCode:403})
const {l}=useLocale()
const tr=(lo:string,th:string,en:string)=>l({lo,th,en})
type Match='linked'|'replacement'|'candidate'|'unlinked'|'unverified'
type Detail={isBackward?:number|null;itemName:string;receiverName:string;receiverPhone:string;isCod:string|number;itemValueKIP?:number|null;itemValueTHB?:number|null;itemValueUSD?:number|null;realItemValueKIP?:number|null;packagePrice?:number|null;charge_on_shop?:number|null;status_pay_by_bank?:string|null;billNumber?:string;originReceiveDate?:string;sendCompleteDate?:string;originBranchId?:{branch_name:string};destBranchId?:{branch_name:string;branch_address?:string}}
type Row={id:string;tracking:string;status:string;match:Match;orderNumber?:string;orderId?:string;parentTracking?:string;details?:Detail;observedAt?:string;billUrl?:string}
type Result={scanId:string;state:string;offset:number;total:number;linked:number;replacement:number;candidate:number;unlinked:number;unverified:number;rows:Row[];filtered:number;localMissing:number;localAwaiting:number}
const result=shallowRef<Result>(),loading=ref(false),running=ref(false),stop=ref(false),problem=ref('')
const route=useRoute()
const pickOrder=computed(()=>typeof route.query.order==='string'?route.query.order:'')
const originalTracking=computed(()=>typeof route.query.original==='string'?route.query.original:'')
const expanded=ref<Record<string,boolean>>({})
const amount=(n:number|null|undefined,currency='LAK')=>n==null?'—':n.toLocaleString('en-US')+' '+currency
const query=ref(typeof route.query.tracking==='string'?route.query.tracking:''),search=ref(query.value),filter=ref(pickOrder.value?'unlinked':'all'),page=ref(1)
const historyStatus=(r:Row)=>{const key=carrierParcelStatusKey({itemStatus:r.status,isBackward:r.details?.isBackward});return carrierStatusLabels[key]?l(carrierStatusLabels[key]):key}
const labels:Record<Match,string>={
 linked:tr('ເຊື່ອມແລ້ວ','เชื่อมแล้ว','Linked'),
 replacement:tr('ບິນແຍກ/ສົ່ງຕໍ່','บิลแยก/ส่งต่อ','Replacement'),
 candidate:tr('ເລກກົງ · ລໍກວດ','เลขตรง · รอตรวจ','Number matches · review'),
 unlinked:tr('ປະຫວັດນອກ Packdee','ประวัตินอก Packdee','External history (view only)'),
 unverified:tr('Tracking ບໍ່ຄົບ','เลขพัสดุไม่ครบ','Unverified tracking')
}
const filters=computed(()=>[{value:'all',label:tr('ທຸກບິນ','ทุกบิล','All bills')},...Object.entries(labels).map(([value,label])=>({value,label}))])
const endpoint='/api/anousith/history'
let generation=0
const options=(workspace:string)=>({headers:{'X-Packdee-Workspace':workspace},retry:0 as const})
function describe(e:any){const status=e?.statusCode||e?.response?.status;const code=e?.data?.code;const diagnostic=typeof code==='string'&&/^(?:inbox_[a-z_]+|carrier_limit|packdee_[a-z_]+|reconnect)$/.test(code)?' ('+code+')':status?' (HTTP '+status+')':'';return (status===429?tr('Anousith ຈຳກັດການດຶງ. ຢຸດໄວ້ກ່ອນ ແລ້ວກົດສືບຕໍ່ເມື່ອໃຊ້ໄດ້.','Anousith จำกัดคำขอ หยุดไว้และกดทำต่อภายหลัง','Carrier rate limit. Progress saved; resume later.'):tr('ດຶງບໍ່ສຳເລັດ. ຈຸດທີ່ດຶງໄດ້ຖືກເກັບໄວ້.','ดึงไม่สำเร็จ เก็บจุดที่ดึงแล้วไว้','Sync stopped. Saved progress is preserved.'))+diagnostic}
async function load(){
 const w=activeAccount.value?.id,seq=++generation;if(!w)return
 loading.value=true
 try{const r=await $fetch<Result>(endpoint,{...options(w),query:{page:page.value,search:search.value,filter:filter.value}});if(seq===generation&&w===activeAccount.value?.id)result.value=r}
 catch(e){if(seq===generation)problem.value=describe(e)}
 finally{if(seq===generation)loading.value=false}
}
async function run(){
 const w=activeAccount.value?.id;if(!w||running.value)return
 const seq=++generation
 running.value=true;stop.value=false;problem.value=''
 let next={scanId:result.value?.scanId||'',offset:result.value?.offset||0,restart:['complete','changed'].includes(result.value?.state||'')}
 try{
  while(!stop.value&&seq===generation&&w===activeAccount.value?.id){
   const r=await $fetch<Result>(endpoint,{...options(w),method:'POST',body:{workspace:w,...next}})
   if(seq!==generation||w!==activeAccount.value?.id)break
   result.value={...r,rows:[],filtered:0,linked:0,replacement:0,candidate:0,unlinked:0,unverified:0}
   if(r.state!=='running')break
   next=nextHistoryStep(next,r)
   // Pace the provider; no retries on throttled or failed requests.
   await new Promise(resolve=>setTimeout(resolve,1000))
  }
 }catch(e){if(seq===generation)problem.value=describe(e)}
 finally{if(seq===generation){running.value=false;page.value=1;await load()}}
}
function applySearch(){search.value=query.value.trim();page.value=1;void load()}
function changeFilter(value:string){filter.value=value;page.value=1;void load()}
function changePage(value:number){page.value=value;void load()}
watch(()=>activeAccount.value?.id,()=>{generation++;running.value=false;stop.value=true;result.value=undefined;expanded.value={};problem.value='';page.value=1;void load()})
onMounted(load)
onBeforeUnmount(()=>{generation++;stop.value=true})
const progress=computed(()=>result.value&&result.value.total>=0?result.value.offset+' / '+result.value.total:String(result.value?.offset||0))
</script>
<template>
 <main class="carrier-history">
  <header class="history-header"><AppBackButton :fallback="pickOrder?'/orders/redispatch?order='+encodeURIComponent(pickOrder):'/orders/carrier-inbox'"/><h1>{{tr('ປະຫວັດບິນອານຸສິດ','ประวัติบิลอานุสิทธิ์','Anousith bill history')}}</h1></header>
  <p v-if="pickOrder" class="selection-banner">{{tr('ເລືອກບິນຈິງເພື່ອເຊື່ອມກັບອໍເດີເດີມ','เลือกบิลจริงเพื่อจับคู่กับออเดอร์เดิม','Select parcel for original order')}} <strong>{{originalTracking}}</strong></p>
 <section class="scan-panel">
   <div class="scan-top"><div><h2>{{tr('ດຶງປະຫວັດບິນ','ดึงประวัติบิล','Fetch bill history')}}</h2><p>{{tr('ດຶງປະຫວັດຈາກອານຸສິດເພື່ອເບິ່ງເທົ່ານັ້ນ. ບໍ່ສ້າງ Order, ບໍ່ຕັດ Stock, ບໍ່ນັບລາຍຮັບ.','ดึงประวัติจากอานุสิทธิ์เพื่อดูเท่านั้น ไม่สร้างออเดอร์ ไม่ตัดสต็อก ไม่นับรายรับ','Fetch carrier history for reference only. No order, stock or revenue changes.')}}</p></div></div>
   <div class="scan-progress" aria-live="polite"><strong>{{progress}}</strong><span>{{result?.state==='complete'?tr('ດຶງຄົບແລ້ວ','ดึงครบแล้ว','Complete'):result?.state==='changed'?tr('ຂໍ້ມູນປ່ຽນ · ດຶງໃໝ່','ข้อมูลเปลี่ยน · ดึงใหม่','Source changed · restart'):tr('ຈຳນວນບິນທີ່ດຶງແລ້ວ','จำนวนบิลที่ดึงแล้ว','Bills retrieved')}}</span></div>
   <v-progress-linear v-if="running" :model-value="result&&result.total>0?100*result.offset/result.total:0" :indeterminate="!result||result.total<0" color="primary"/>
   <v-btn v-if="running" block color="primary" variant="outlined" @click="stop=true" :disabled="stop">{{tr('ຢຸດໄວ້ກ່ອນ','พักไว้ก่อน','Pause')}}</v-btn>
   <v-btn v-else block color="primary" :disabled="loading" @click="run">{{result?.state==='running'?tr('ດຶງຕໍ່','ดึงต่อ','Resume retrieval'):tr('ດຶງປະຫວັດທັງໝົດ','ดึงประวัติทั้งหมด','Fetch entire history')}}</v-btn>
   <p v-if="problem" role="alert" class="scan-error">{{problem}}</p>
  </section>
  <template v-if="result?.scanId&&!running">
   <section class="result-totals">
     <div v-for="k in (['linked','replacement','candidate','unlinked','unverified'] as Match[])" :key="k"><strong>{{result[k]}}</strong><span>{{labels[k]}}</span></div>
   </section>
   <p v-if="result.state==='complete'" class="scan-summary">{{tr('Order ອານຸສິດຂອງ Packdee ຍັງບໍ່ມີ Tracking ຖືກຕ້ອງ','ออเดอร์ Packdee ยังไม่มีเลขพัสดุที่ถูกต้อง','Packdee orders without valid tracking')}}: {{result.localAwaiting}} · {{tr('ເລກບໍ່ພົບໃນອານຸສິດ','เลขไม่พบในอานุสิทธิ์','Tracking not found at carrier')}}: {{result.localMissing}}</p>
   <form class="history-search" @submit.prevent="applySearch"><input v-model="query"  :placeholder="tr('Tracking, ຊື່, ເບີໂທ, ສາຂາ','Tracking, ชื่อ, เบอร์, สาขา','Tracking, recipient, phone, branch')" aria-label="Search carrier bill"><button type="submit" :disabled="loading">{{tr('ຄົ້ນຫາ','ค้นหา','Search')}}</button></form>
   <select class="history-filter" :value="filter" @change="changeFilter(($event.target as HTMLSelectElement).value)" aria-label="Match status"><option v-for="f in filters" :key="f.value" :value="f.value">{{f.label}}</option></select>
   <p v-if="loading" role="status">{{tr('ກຳລັງໂຫຼດ…','กำลังโหลด…','Loading…')}}</p>
   <section v-else class="history-list">
    <article v-for="row in result.rows" :key="row.id" class="history-bill">
 <div class="bill-top"><div><strong>{{row.details?.itemName||row.tracking||'—'}}</strong><small>{{row.tracking||'—'}}</small></div><span :data-match="row.match">{{labels[row.match]}}</span></div>
 <div class="bill-status">{{historyStatus(row)}}<span v-if="row.orderNumber"> · {{row.orderNumber}}</span></div>
 <div v-if="row.parentTracking" class="parent">{{tr('ມາຈາກບິນ','มาจากบิล','From parcel')}} {{row.parentTracking}}</div>
 <template v-if="row.details">
 <div class="bill-party"><strong>{{row.details.receiverName||'—'}}</strong><small>{{row.details.receiverPhone||'—'}}</small></div>
 <div class="bill-route"><small>{{row.details.originBranchId?.branch_name||'—'}}</small><v-icon icon="mdi-arrow-right" size="16"/><strong>{{row.details.destBranchId?.branch_name||'—'}}</strong></div>
 <div class="bill-amounts"><div><small>{{tr("COD ຕາມບິນ","COD ตามบิล","Original bill COD")}}</small><strong>{{String(row.details.isCod)==='1'?amount(row.details.itemValueKIP):tr('ບໍ່ເກັບ','ไม่เก็บ','No COD')}}</strong><small v-if="row.details.itemValueTHB">{{amount(row.details.itemValueTHB,'THB')}}</small><small v-if="row.details.itemValueUSD">{{amount(row.details.itemValueUSD,'USD')}}</small></div><div><small>{{tr('ຄ່າຝາກ','ค่าฝาก','Parcel fee')}}</small><strong>{{amount(row.details.packagePrice)}}</strong></div></div>
 <button class="details-toggle" type="button" @click="expanded[row.id]=!expanded[row.id]" :aria-expanded="!!expanded[row.id]">{{expanded[row.id]?tr('ຫຍໍ້','ย่อ','Less'):tr('ລາຍລະອຽດບິນ','รายละเอียดบิล','Bill details')}} <v-icon :icon="expanded[row.id]?'mdi-chevron-up':'mdi-chevron-down'" size="18"/></button>
 <dl v-if="expanded[row.id]" class="bill-details"><dt>{{tr('ທີ່ຢູ່ສາຂາ','ที่อยู่สาขา','Branch address')}}</dt><dd>{{row.details.destBranchId?.branch_address||'—'}}</dd><dt>{{tr('ຍອດ COD ທີ່ຂົນສົ່ງລາຍງານ','ยอด COD ที่ขนส่งรายงาน','Carrier-reported COD')}}</dt><dd>{{amount(row.details.realItemValueKIP)}}</dd><dt>{{tr('ສະຖານະຮັບເງິນ','สถานะรับเงิน','Settlement status')}}</dt><dd>{{row.details.status_pay_by_bank||'—'}}</dd><dt>{{tr('ເລກບິນສະຫຼຸບ','เลขบิลสรุป','Summary bill')}}</dt><dd>{{row.details.billNumber||'—'}}</dd><dt>{{tr('ຄ່າຝາກເກັບຈາກຮ້ານ','ค่าฝากเก็บจากร้าน','Charge on shop')}}</dt><dd>{{row.details.charge_on_shop==null?'—':row.details.charge_on_shop===1?tr('ແມ່ນ','ใช่','Yes'):tr('ບໍ່','ไม่','No')}}</dd><dt>{{tr('ວັນຮັບຝາກ','วันที่รับฝาก','Accepted')}}</dt><dd>{{row.details.originReceiveDate||'—'}}</dd><dt>{{tr('ວັນສົ່ງສຳເລັດ','วันที่ส่งสำเร็จ','Completed')}}</dt><dd>{{row.details.sendCompleteDate||'—'}}</dd><dt>{{tr('ກວດຂໍ້ມູນ','ตรวจข้อมูล','Observed')}}</dt><dd>{{row.observedAt?new Date(row.observedAt).toLocaleString():'—'}}</dd></dl></template><small v-else>{{tr('ຍັງບໍ່ມີລາຍລະອຽດຈິງ · ກົດດຶງໃໝ່','ยังไม่มีรายละเอียดจริง · ดึงใหม่','No verified details · refresh')}}</small>
 <div class="bill-actions"><a v-if="row.billUrl" :href="row.billUrl" target="_blank" rel="noopener">{{tr('ເປີດໃບຝາກຈິງ','เปิดใบฝากจริง','Official bill')}}</a>
 <NuxtLink v-if="pickOrder&&row.details&&((row.match==='unlinked'&&row.tracking!==originalTracking)||row.tracking===originalTracking||row.orderId===pickOrder&&row.match==='replacement')" :to="{path:'/orders/redispatch',query:{order:pickOrder,tracking:row.tracking,mode:row.tracking===originalTracking||row.match==='replacement'?'route':'split'}}">{{tr('ເລືອກບິນນີ້','เลือกบิลนี้','Select bill')}}</NuxtLink><NuxtLink v-else-if="!pickOrder&&row.orderId" :to="{path:'/orders/redispatch',query:{order:row.orderId}}">{{tr('ເບິ່ງອໍເດີເດີມ','ดูออเดอร์เดิม','Original order')}}</NuxtLink></div></article>
    <p v-if="!result.rows?.length">{{tr('ບໍ່ພົບບິນ','ไม่พบบิล','No bills found')}}</p>
   </section>
   <div class="history-pagination"><button :disabled="page<=1||loading" @click="changePage(page-1)">{{tr('ກ່ອນໜ້າ','ก่อนหน้า','Previous')}}</button><span>{{page}} / {{Math.max(1,Math.ceil(result.filtered/100))}}</span><button :disabled="page*100>=result.filtered||loading" @click="changePage(page+1)">{{tr('ຕໍ່ໄປ','ถัดไป','Next')}}</button></div>
  </template>
 </main>
</template>
<style scoped>
.carrier-history{max-width:850px;margin:0 auto;padding:16px;display:grid;gap:14px;color:#172437}
.history-header{display:grid;gap:8px}.back-link{display:flex;align-items:center;color:#1858a6;min-height:44px;width:fit-content;text-decoration:none}
h1{font-size:22px;line-height:1.5;margin:0;font-weight:700}h2{font-size:18px;margin:0;font-weight:700}
.scan-panel,.result-totals,.history-list{background:white;border:1px solid #e0e6ef;border-radius:12px;padding:16px}
.scan-panel{display:grid;gap:14px}.scan-panel p{font-size:14px;line-height:1.6;color:#53647b;margin:6px 0 0}
.scan-progress{display:flex;align-items:baseline;justify-content:space-between;gap:12px}.scan-progress strong{font-size:24px;font-variant-numeric:tabular-nums}.scan-progress span{font-size:13px;color:#53647b}
.scan-error{color:#9b2424!important}.scan-summary{font-size:14px;line-height:1.6;color:#53647b}
.result-totals{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px}.result-totals div{display:grid;gap:3px}.result-totals strong{font-size:20px}.result-totals span{font-size:13px;color:#53647b}
.history-search,.history-pagination{display:flex;align-items:center;gap:8px}.history-search input,.history-filter{width:100%;min-width:0;background:white;border:1px solid #c8d1dc;border-radius:8px;min-height:44px;padding:8px 12px}
.history-search button,.history-pagination button{min-height:44px;flex-shrink:0;background:white;border:1px solid #c8d1dc;padding:8px 12px;border-radius:8px}.history-pagination{justify-content:space-between}.history-pagination button:disabled{opacity:.45}
.history-list{padding:0 14px}.history-list article{display:grid;gap:10px;padding:14px 0;border-bottom:1px solid #e5e9f0;overflow-wrap:anywhere}.history-list article:last-child{border:0}
.history-list article div{display:grid;min-width:0;gap:3px}.history-list small{color:#53647b;font-size:12px}.history-list article>span{font-size:12px;color:#53647b;text-align:right}.history-list span[data-match=linked],.history-list span[data-match=replacement]{color:#15724e}.history-list span[data-match=candidate]{color:#92520c}
@media(min-width:640px){.result-totals{grid-template-columns:repeat(4,minmax(0,1fr))}}
.selection-banner{background:#edf5ff;color:#1858a6;border-radius:10px;padding:12px;font-size:14px}.bill-top{display:flex!important;justify-content:space-between;align-items:start;gap:8px}.bill-top>span{font-size:12px;color:#52647a;text-align:right}.bill-status,.parent{font-size:13px;color:#53647b}.bill-party{display:flex!important;align-items:center;justify-content:space-between}.bill-route{display:grid!important;grid-template-columns:minmax(0,1fr) 16px minmax(0,1fr);align-items:center;font-size:13px}.bill-amounts{display:grid!important;grid-template-columns:1fr 1fr;padding:10px 0;border-top:1px solid #edf0f4}.bill-amounts strong{font-size:16px;font-variant-numeric:tabular-nums}.details-toggle{min-height:44px;color:#1858a6;text-align:left;display:flex;align-items:center;gap:8px}.bill-details{display:grid;grid-template-columns:1fr 1fr;gap:8px;font-size:13px;overflow-wrap:anywhere;margin:0}.bill-details dt{color:#53647b}.bill-details dd{margin:0;text-align:right}.bill-actions{display:flex!important;gap:8px;flex-wrap:wrap}.bill-actions a{display:flex;min-height:44px;align-items:center;border:1px solid #b8cde5;border-radius:8px;color:#1858a6;padding:0 12px;text-decoration:none;font-size:13px}
</style>
