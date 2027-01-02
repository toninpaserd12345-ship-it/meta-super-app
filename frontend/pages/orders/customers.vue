<script setup lang="ts">
import { matchesCustomerPhone } from "~/utils/customer-phone-search"
import { reportDateRange, businessDateKey, formatBusinessDate } from "~/utils/business-time"
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale()
if(!can('customers:read')||!can('orders:read'))throw createError({statusCode:403})
type Contact={phone:string;latestName:string;currency:string;orders:number;delivered:number;returned:number;pending:number;review?:number;orderedTotal:number;recordedReceiptsMinor?:number;recordedCodNetLak?:number;lastOrderAt:string;channels:string[]}
const route=useRoute(),today=businessDateKey(),initialPeriod=reportDateRange(route.query,today),from=ref(initialPeriod.from),through=ref(initialPeriod.through),data=shallowRef<{rows:Contact[];complete:boolean}>(),search=ref(''),filter=ref('all'),page=ref(1),busy=ref(false),error=ref('')
let seq=0
const rows=computed(()=>data.value?.rows||[])
const filtered=computed(()=>rows.value.filter(r=>(filter.value==='all'||filter.value==='repeat'&&r.delivered>1||filter.value==='returns'&&r.returned>0||filter.value==='pending'&&(r.pending>0||(r.review??0)>0))&&(!search.value.trim()||String(r.latestName||'').toLowerCase().includes(search.value.trim().toLowerCase())||matchesCustomerPhone(r.phone,search.value))))
const visible=computed(()=>filtered.value.slice((page.value-1)*30,page.value*30))
watch([search,filter],()=>{page.value=1},{flush:'sync'})
const applied=ref(initialPeriod)
const {restoreScroll}=useListViewMemory('customers',()=>({search:search.value,filter:filter.value,page:page.value,...applied.value}),state=>{
 const range=reportDateRange(state,today)
 // A direct link with a different period wins over the remembered list.
 if(route.query.from!=null||route.query.through!=null){
  const explicit=reportDateRange(route.query,today)
  if(explicit.from!==range.from||explicit.through!==range.through)return false
 }
 from.value=range.from;through.value=range.through;applied.value=range
 search.value=typeof state.search==='string'?state.search.slice(0,200):''
 filter.value=['all','repeat','returns','pending'].includes(state.filter)?state.filter:'all'
 page.value=Number.isSafeInteger(state.page)&&state.page>0?Math.min(state.page,334):1
},['from','through','preset'],true)
async function load(resetPage=true){
 const workspace=activeAccount.value?.id;if(!workspace)return
 const token=++seq;busy.value=true;error.value='';data.value=undefined;if(resetPage)page.value=1
 const requested={from:from.value,through:through.value}
 try{const r=await $fetch<{rows:Contact[];complete:boolean;from:string;through:string}>('/api/proxy/api/v1/orders/customer-overview',{query:requested,headers:{'X-Packdee-Workspace':workspace},retry:0});if(token===seq&&workspace===activeAccount.value?.id){if(r.from!==requested.from||r.through!==requested.through)throw new Error('Report period mismatch');data.value=r;applied.value=requested;page.value=Math.min(page.value,Math.max(1,Math.ceil(filtered.value.length/30)));if(!resetPage)await restoreScroll()}}
 catch{if(token===seq)error.value=l({lo:'ໂຫຼດລູກຄ້າບໍ່ສຳເລັດ',th:'โหลดลูกค้าไม่สำเร็จ',en:'Unable to load contacts.'})}finally{if(token===seq)busy.value=false}
}
watch(()=>activeAccount.value?.id,()=>{seq++;data.value=undefined;search.value='';filter.value='all';page.value=1;const range=reportDateRange({},today);from.value=range.from;through.value=range.through;applied.value=range;void load()})
watch(()=>[route.query.from,route.query.through],()=>{if(route.path!=='/orders/customers')return;const range=reportDateRange(route.query,today);from.value=range.from;through.value=range.through;void load()})
onMounted(()=>void load(false))
</script>
<template>
 <section class="crm">
  <AppPageHeader :title="l({lo:'ລູກຄ້າ',th:'ลูกค้า',en:'Customers'})"><AppBackButton/></AppPageHeader>
  <AppCustomerNav/>
  <div class="sheet"><h2>{{l({lo:'ກຸ່ມເບີໂທຕາມປະຫວັດການຊື້',th:'กลุ่มเบอร์ตามประวัติซื้อ',en:'Contact groups by order history'})}}</h2><p class="muted">{{l({lo:'ເບີໂທດຽວກັນອາດໃຊ້ຮ່ວມກັນ. ຕົວເລກຕາມຊ່ວງ Order, ບໍ່ແມ່ນມູນຄ່າຕະຫຼອດອາຍຸລູກຄ້າ.',th:'เบอร์เดียวกันอาจใช้ร่วมกัน ตัวเลขตามช่วงออเดอร์ ไม่ใช่มูลค่าตลอดอายุลูกค้า',en:'Shared phone numbers are not verified identities. Figures are for the selected order cohort, not lifetime value.'})}}</p>
   <AppReportPeriod v-model:from="from" v-model:through="through" :today="today" :busy="busy" @apply="load()"/><p v-if="data&&!data.complete" class="muted" role="alert">{{l({lo:'ຂໍ້ມູນເກີນຂອບເຂດ. ເລືອກວັນທີສັ້ນກວ່ານີ້.',th:'ข้อมูลเกินขอบเขต เลือกช่วงวันที่สั้นลง',en:'Result is capped. Choose a shorter date range.'})}}</p>
   <div class="fields"><label>{{l({lo:'ຄົ້ນລູກຄ້າ / ເບີໂທ',th:'ค้นชื่อลูกค้า / เบอร์',en:'Name / phone'})}}<input v-model="search" type="search"></label><label>{{l({lo:'ຕົວກອງ',th:'ตัวกรอง',en:'Filter'})}}<select v-model="filter"><option value="all">{{l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'})}}</option><option value="repeat">{{l({lo:'ຮັບຂອງຫຼາຍຄັ້ງ',th:'รับสินค้าหลายครั้ง',en:'Multiple deliveries'})}}</option><option value="returns">{{l({lo:'ເຄີຍຕີກັບ',th:'เคยตีกลับ',en:'Returns'})}}</option><option value="pending">{{l({lo:'Order ຄ້າງ',th:'ออเดอร์ค้าง',en:'Pending'})}}</option></select></label></div>
   <p v-if="error" role="alert">{{error}}</p><div v-for="r in visible" :key="r.phone+r.currency" class="row"><div><strong>{{r.latestName||'—'}}</strong><small>{{r.phone}} · {{r.channels.join(' / ')}}</small><small>{{formatBusinessDate(r.lastOrderAt)}}</small></div><div><span>{{r.orders}} Order · {{r.delivered}} Delivered · {{r.returned}} Returns<template v-if="r.review"> · {{r.review}} {{l({lo:'ລໍກວດ',th:'รอตรวจ',en:'Review'})}}</template></span><small>{{r.orderedTotal.toLocaleString('en-US')}} {{r.currency}} (Order)</small><small v-if="can('analytics:read')&&r.recordedReceiptsMinor!=null">{{l({lo:'ເງິນຮັບສຸດທິທີ່ບັນທຶກ',th:'เงินรับสุทธิที่บันทึก',en:'Recorded direct receipts net'})}}: {{(r.recordedReceiptsMinor/(r.currency==='LAK'?1:100)).toLocaleString('en-US')}} {{r.currency}}</small><small v-if="can('analytics:read')&&r.currency==='LAK'&&r.recordedCodNetLak!=null">COD {{l({lo:'ຮັບຈິງສຸດທິ',th:'รับจริงสุทธิ',en:'recorded net'})}}: {{r.recordedCodNetLak.toLocaleString('en-US')}} LAK</small><NuxtLink :to="{path:'/orders/customer-history',query:{phone:r.phone}}">{{l({lo:'ເບິ່ງປະຫວັດ',th:'ดูประวัติ',en:'View history'})}}</NuxtLink></div></div>
   <p class="muted" v-if="data&&!filtered.length">{{l({lo:'ບໍ່ພົບລູກຄ້າ',th:'ไม่พบลูกค้า',en:'No matching contacts'})}}</p><div class="paging" v-if="filtered.length>30"><v-btn variant="text" :disabled="page===1" @click="page--">Back</v-btn>{{page}} / {{Math.ceil(filtered.length/30)}}<v-btn variant="text" :disabled="page*30>=filtered.length" @click="page++">Next</v-btn></div>
  </div>
 </section>
</template>
<style scoped>
.crm{max-width:1100px;margin:auto;display:grid;gap:16px;padding-bottom:24px}.sheet{background:#fff;border:1px solid #dce2ea;border-radius:12px;padding:16px;min-width:0}.sheet h2{font-size:17px}.muted{font-size:13px;color:#5c6878;line-height:1.6;margin:12px 0}.fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,190px),1fr));gap:12px;margin:12px 0;align-items:end}label{display:grid;gap:5px;font-size:13px;min-width:0}input,select{min-height:44px;border:1px solid #cbd5e1;border-radius:8px;padding:8px;font:inherit;width:100%;min-width:0;background:white}.row{display:grid;grid-template-columns:1fr 1fr;gap:12px;padding:14px 0;border-bottom:1px solid #e4e8ed;overflow-wrap:anywhere;font-size:14px}.row>div{display:grid;gap:5px}.row small{font-size:12px;color:#5c6878}.row a{color:#0064e0;min-height:36px;display:flex;align-items:center}.paging{display:flex;align-items:center;justify-content:center;gap:10px}@media(max-width:639px){.sheet{padding:12px}.row{grid-template-columns:1fr}}
</style>
