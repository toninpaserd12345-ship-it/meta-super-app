<script setup lang="ts">
import {carrierStatusLabels} from '~/utils/carrier-status'
import {nextHistoryStep} from '~/utils/carrier-history'
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth()
if(!can('orders:read')||!can('settings:update'))throw createError({statusCode:403})
const {l}=useLocale()
const tr=(lo:string,th:string,en:string)=>l({lo,th,en})
type Match='linked'|'candidate'|'unlinked'|'unverified'
type Row={id:string;tracking:string;status:string;match:Match;orderNumber?:string}
type Result={scanId:string;state:string;offset:number;total:number;linked:number;candidate:number;unlinked:number;unverified:number;rows:Row[];filtered:number;localMissing:number;localAwaiting:number}
const result=shallowRef<Result>(),loading=ref(false),running=ref(false),stop=ref(false),problem=ref('')
const query=ref(''),search=ref(''),filter=ref('all'),page=ref(1)
const labels:Record<Match,string>={
 linked:tr('ເຊື່ອມແລ້ວ','เชื่อมแล้ว','Linked'),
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
   result.value={...r,rows:[],filtered:0,linked:0,candidate:0,unlinked:0,unverified:0}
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
watch(()=>activeAccount.value?.id,()=>{generation++;running.value=false;stop.value=true;result.value=undefined;problem.value='';page.value=1;void load()})
onMounted(load)
onBeforeUnmount(()=>{generation++;stop.value=true})
const progress=computed(()=>result.value&&result.value.total>=0?result.value.offset+' / '+result.value.total:String(result.value?.offset||0))
</script>
<template>
 <main class="carrier-history">
  <header class="history-header"><NuxtLink to="/orders/carrier-inbox" class="back-link"><v-icon icon="mdi-chevron-left" size="22"/> {{tr('ກັບຄືນ','ย้อนกลับ','Back')}}</NuxtLink><h1>{{tr('ປະຫວັດບິນອານຸສິດ','ประวัติบิลอานุสิทธิ์','Anousith bill history')}}</h1></header>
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
     <div v-for="k in (['linked','candidate','unlinked','unverified'] as Match[])" :key="k"><strong>{{result[k]}}</strong><span>{{labels[k]}}</span></div>
   </section>
   <p v-if="result.state==='complete'" class="scan-summary">{{tr('Order ອານຸສິດຂອງ Packdee ຍັງບໍ່ມີ Tracking ຖືກຕ້ອງ','ออเดอร์ Packdee ยังไม่มีเลขพัสดุที่ถูกต้อง','Packdee orders without valid tracking')}}: {{result.localAwaiting}} · {{tr('ເລກບໍ່ພົບໃນອານຸສິດ','เลขไม่พบในอานุสิทธิ์','Tracking not found at carrier')}}: {{result.localMissing}}</p>
   <form class="history-search" @submit.prevent="applySearch"><input v-model="query" placeholder="Tracking / Order ID" aria-label="Tracking / Order ID"><button type="submit" :disabled="loading">{{tr('ຄົ້ນຫາ','ค้นหา','Search')}}</button></form>
   <select class="history-filter" :value="filter" @change="changeFilter(($event.target as HTMLSelectElement).value)" aria-label="Match status"><option v-for="f in filters" :key="f.value" :value="f.value">{{f.label}}</option></select>
   <p v-if="loading" role="status">{{tr('ກຳລັງໂຫຼດ…','กำลังโหลด…','Loading…')}}</p>
   <section v-else class="history-list">
    <article v-for="row in result.rows" :key="row.id"><div><strong>{{row.tracking||'—'}}</strong><small>{{carrierStatusLabels[row.status]?l(carrierStatusLabels[row.status]!):row.status}}</small><small v-if="row.orderNumber">{{row.orderNumber}}</small></div><span :data-match="row.match">{{labels[row.match]}}</span></article>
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
.history-list{padding:0 14px}.history-list article{display:flex;align-items:center;justify-content:space-between;gap:10px;padding:14px 0;border-bottom:1px solid #e5e9f0;overflow-wrap:anywhere}.history-list article:last-child{border:0}
.history-list article div{display:grid;min-width:0;gap:3px}.history-list small{color:#53647b;font-size:12px}.history-list article>span{font-size:12px;color:#53647b;text-align:right}.history-list article>span[data-match=linked]{color:#15724e}.history-list article>span[data-match=candidate]{color:#92520c}
@media(min-width:640px){.result-totals{grid-template-columns:repeat(4,minmax(0,1fr))}}
</style>
