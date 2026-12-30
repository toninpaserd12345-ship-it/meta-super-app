<script setup lang="ts">
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth()
const {l}=useLocale()
if(!can('orders:read')||!can('settings:update')) throw createError({statusCode:403})
type Parcel={
 trackingId:string;itemName:string;receiverName:string;receiverPhone:string;itemStatus:string;isCod:number|string
 itemValueKIP:number|null;itemValueTHB:number|null;itemValueUSD:number|null;packagePrice:number|null
 isSummary:number|null;isBackward:number|null;charge_on_shop:number|null;linkedOrderId?:string
 originReceiveDate?:string;sendCompleteDate?:string;originBranchId?:{branch_name:string};destBranchId?:{branch_name:string}
}
type Inbox={rows:Parcel[];fetchedAt?:string;from:string;through:string}
const today=new Date(Date.now()+7*3600000).toISOString().slice(0,10)
const from=ref(today.slice(0,8)+'01'),through=ref(today)
const inbox=shallowRef<Inbox>(),busy=ref(false),problem=ref(''),search=ref(''),scope=ref('all')
const page=ref(1),pageSize=25
let revision=0
const status=(p:Parcel) => ({
 REQUESTED:l({lo:'ລໍຖ້າສາຂາຮັບ',th:'รอสาขารับ',en:'Awaiting acceptance'}),
 ORIGIN_BRANCH_RECEIVED_FORWARD:l({lo:'ສາຂາຮັບແລ້ວ',th:'สาขารับแล้ว',en:'Accepted'}),
 TRANSIT_TO_DEST_BRANCH:l({lo:'ກຳລັງຂົນສົ່ງ',th:'กำลังขนส่ง',en:'In transit'}),
 DEST_BRANCH_RECEIVED_FORWARD:l({lo:'ຮອດປາຍທາງ',th:'ถึงปลายทาง',en:'At destination'}),
 COMPLETED:l({lo:'ສົ່ງສຳເລັດ',th:'ส่งสำเร็จ',en:'Delivered'}),
 TRANSIT_TO_ORIGIN_BRANCH:l({lo:'ກຳລັງຕີກັບ',th:'กำลังตีกลับ',en:'Returning'}),
 DEST_BRANCH_RECEIVED_BACKWARD:l({lo:'ລໍຖ້າຕີກັບ',th:'รอตีกลับ',en:'Return pending'}),
 ORIGIN_BRANCH_RECEIVED_BACKWARD:l({lo:'ຕີກັບຮອດຕົ້ນທາງ',th:'ตีกลับถึงต้นทาง',en:'Returned to branch'})
}[p.itemStatus]||p.itemStatus)
const isReturn=(p:Parcel)=>p.isBackward===1||p.itemStatus.includes('BACKWARD')||p.itemStatus==='TRANSIT_TO_ORIGIN_BRANCH'
const rows=computed(()=>inbox.value?.rows||[])
const missing=computed(()=>rows.value.filter(p=>!p.linkedOrderId).length)
const phone=(s:string)=>s.replace(/[^0-9]/g,'').replace(/^(00856|856)/,'').replace(/^0?(20|30)(?=\d{7,8}$)/,'')
const filtered=computed(()=>rows.value.filter(p=>{
 if(scope.value==='unlinked'&&p.linkedOrderId||scope.value==='linked'&&!p.linkedOrderId||scope.value==='returned'&&!isReturn(p))return false
 const q=search.value.trim().toLowerCase()
 return !q||[p.trackingId,p.itemName,p.receiverName,p.receiverPhone].some(x=>String(x||'').toLowerCase().includes(q))||(/^\+?[\d\s()-]+$/.test(q)&&phone(p.receiverPhone||'').includes(phone(q)))
}))
const visible=computed(()=>filtered.value.slice((page.value-1)*pageSize,page.value*pageSize))
const valid=computed(()=>!!from.value&&!!through.value&&through.value<=today&&Date.parse(through.value)>=Date.parse(from.value)&&(Date.parse(through.value)-Date.parse(from.value))/86400000<=30)
const money=(value:number|null|undefined,cur='LAK')=>value==null?'—':Number(value).toLocaleString('en-US')+' '+cur
function cod(p:Parcel){
 if(String(p.isCod)==='0')return l({lo:'ບໍ່ເກັບ COD',th:'ไม่เก็บ COD',en:'Non-COD'})
 if(String(p.isCod)!=='1')return '—'
 return [p.itemValueKIP==null?null:money(p.itemValueKIP),p.itemValueTHB?money(p.itemValueTHB,'THB'):null,p.itemValueUSD?money(p.itemValueUSD,'USD'):null].filter(Boolean).join(' · ')||'—'
}
async function load(refresh=false){
 const workspace=activeAccount.value?.id
 if(!workspace||!valid.value||busy.value)return
 const token=++revision
 problem.value='';busy.value=true
 try{
  const result=await $fetch<Inbox>('/api/anousith/inbox',{query:{from:from.value,through:through.value,refresh:refresh?'1':'0'},headers:{'X-Packdee-Workspace':workspace},retry:0})
  if(token===revision&&workspace===activeAccount.value?.id)inbox.value=result
 }catch{if(token===revision)problem.value=l({lo:'ດຶງບິນບໍ່ສຳເລັດ. ກວດການເຊື່ອມຕໍ່ ຫຼືລອງພາຍຫຼັງ.',th:'ดึงบิลไม่สำเร็จ ตรวจสอบการเชื่อมต่อหรือลองใหม่ภายหลัง',en:'Could not retrieve bills. Check the connection or try later.'})}
 finally{if(token===revision)busy.value=false}
}
watch([from,through,()=>activeAccount.value?.id],()=>{revision++;inbox.value=undefined;busy.value=false;problem.value='';page.value=1;search.value='';if(valid.value)void load()})
watch([search,scope],()=>{page.value=1})
onMounted(()=>void load())
</script>
<template>
 <section class="carrier-inbox">
  <AppPageHeader :title="l({lo:'ບິນຂົນສົ່ງ',th:'บิลขนส่ง',en:'Carrier bills'})">
   <v-btn variant="text" prepend-icon="mdi-arrow-left" to="/orders">{{l({lo:'ອໍເດີ',th:'ออเดอร์',en:'Orders'})}}</v-btn>
  </AppPageHeader>
  <div class="sheet">
   <header class="intro">
    <div><h2>Anousith Express</h2><p>{{l({lo:'ກວດບິນຈາກຂົນສົ່ງໂດຍກົງ ທັງບິນເຊື່ອມກັບ Order ແລະບິນທີ່ຂຶ້ນນອກລະບົບ.',th:'ตรวจสอบบิลจากขนส่งโดยตรง ทั้งบิลที่เชื่อมออเดอร์และบิลที่สร้างนอกรระบบ',en:'Review carrier bills created in Packdee or directly with the carrier.'})}}</p></div>
    <v-btn color="primary" prepend-icon="mdi-sync" :loading="busy" :disabled="!valid||busy" @click="load(true)">Sync</v-btn>
   </header>
   <div class="range">
    <label>{{l({lo:'ຈາກວັນທີ',th:'จากวันที่',en:'From'})}}<input v-model="from" type="date" :max="today"></label>
    <label>{{l({lo:'ເຖິງວັນທີ',th:'ถึงวันที่',en:'Through'})}}<input v-model="through" type="date" :max="today"></label>
   </div>
   <p v-if="!valid" role="alert">{{l({lo:'ເລືອກຊ່ວງວັນທີບໍ່ເກີນ 31 ມື້.',th:'เลือกช่วงวันที่ไม่เกิน 31 วัน',en:'Select up to 31 days.'})}}</p>
   <p v-if="inbox?.fetchedAt" class="muted">{{l({lo:'Sync ຫຼ້າສຸດ',th:'ซิงค์ล่าสุด',en:'Last synced'})}}: {{new Date(inbox.fetchedAt).toLocaleString()}}</p>
   <div v-if="inbox?.fetchedAt" class="counts">
    <div><span>{{l({lo:'ບິນທັງໝົດ',th:'บิลทั้งหมด',en:'All bills'})}}</span><strong>{{rows.length}}</strong></div>
    <div><span>{{l({lo:'ຍັງບໍ່ເຊື່ອມ Order',th:'ยังไม่เชื่อมออเดอร์',en:'Unlinked'})}}</span><strong>{{missing}}</strong></div>
    <div><span>{{l({lo:'ຕີກັບ',th:'ตีกลับ',en:'Returns'})}}</span><strong>{{rows.filter(isReturn).length}}</strong></div>
   </div>
   <p class="muted">{{l({lo:'ບິນຂົນສົ່ງບໍ່ແມ່ນລາຍຮັບ. ສະຫຼຸບ COD ບໍ່ແມ່ນການໂອນເງິນ. ບິນນອກລະບົບຍັງບໍ່ຕັດ Stock.',th:'บิลขนส่งไม่ใช่รายได้ สรุป COD ไม่ใช่การโอนเงิน บิลภายนอกยังไม่ตัดสต็อก',en:'A carrier bill is not revenue. COD summary is not a transfer. Unlinked bills do not deduct stock.'})}}</p>
  </div>
  <div v-if="problem" class="sheet" role="alert">{{problem}} <NuxtLink to="/settings/shipping">{{l({lo:'ຕັ້ງຄ່າຂົນສົ່ງ',th:'ตั้งค่าขนส่ง',en:'Shipping settings'})}}</NuxtLink></div>
  <div v-if="inbox?.fetchedAt" class="sheet">
   <div class="filters">
    <label>{{l({lo:'ຄົ້ນຫາ Tracking / ເບີໂທ',th:'ค้นหา Tracking / เบอร์โทร',en:'Search tracking / phone'})}}<input v-model="search" type="search" autocomplete="off"></label>
    <label>{{l({lo:'ປະເພດບິນ',th:'ประเภทบิล',en:'Bill type'})}}
     <select v-model="scope"><option value="all">{{l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'})}}</option><option value="unlinked">{{l({lo:'ຍັງບໍ່ເຊື່ອມ',th:'ยังไม่เชื่อม',en:'Unlinked'})}}</option><option value="linked">{{l({lo:'ເຊື່ອມແລ້ວ',th:'เชื่อมแล้ว',en:'Linked'})}}</option><option value="returned">{{l({lo:'ຕີກັບ',th:'ตีกลับ',en:'Returns'})}}</option></select>
    </label>
   </div>
   <p class="muted">{{filtered.length}} {{l({lo:'ລາຍການ',th:'รายการ',en:'results'})}}</p>
   <div v-for="parcel in visible" :key="parcel.trackingId" class="bill">
    <div class="bill-main"><strong>{{parcel.itemName||'—'}}</strong><small>{{parcel.trackingId}}</small><span>{{parcel.receiverName}} · {{parcel.receiverPhone}}</span><small>{{parcel.originBranchId?.branch_name||'—'}} → {{parcel.destBranchId?.branch_name||'—'}}</small></div>
    <div class="bill-state"><strong>{{status(parcel)}}</strong><span>{{parcel.linkedOrderId?l({lo:'ເຊື່ອມ Order ແລ້ວ',th:'เชื่อมออเดอร์แล้ว',en:'Linked to order'}):l({lo:'ຍັງບໍ່ເຊື່ອມ Order',th:'ยังไม่เชื่อมออเดอร์',en:'Unlinked'})}}</span><small v-if="String(parcel.isCod)==='1'">{{parcel.isSummary===1?l({lo:'ສະຫຼຸບ COD ແລ້ວ (ການໂອນຍັງບໍ່ກວດ)',th:'สรุป COD แล้ว (ยังไม่ตรวจสอบการโอน)',en:'COD summarized; transfer unverified'}):l({lo:'COD ຍັງບໍ່ຢືນຢັນຮັບເງິນ',th:'COD ยังไม่ยืนยันเงินเข้า',en:'COD remittance unverified'})}}</small></div>
    <div class="bill-cost"><span>COD <strong>{{cod(parcel)}}</strong></span><small>{{l({lo:'ຄ່າຝາກຕາມບິນ',th:'ค่าขนส่งตามบิล',en:'Carrier fee'})}} {{money(parcel.packagePrice)}}</small></div>
   </div>
   <p v-if="!filtered.length" class="muted">{{l({lo:'ບໍ່ພົບບິນຕາມການຄົ້ນຫາ.',th:'ไม่พบบิลตามการค้นหา',en:'No matching bills.'})}}</p>
   <div v-if="filtered.length>pageSize" class="pagination"><v-btn variant="text" :disabled="page===1" @click="page--">{{l({lo:'ກ່ອນໜ້າ',th:'ก่อนหน้า',en:'Previous'})}}</v-btn>{{page}} / {{Math.ceil(filtered.length/pageSize)}}<v-btn variant="text" :disabled="page*pageSize>=filtered.length" @click="page++">{{l({lo:'ຕໍ່ໄປ',th:'ถัดไป',en:'Next'})}}</v-btn></div>
  </div>
  <p v-else-if="!busy&&!problem" class="sheet muted">{{l({lo:'ເລືອກວັນທີ ແລ້ວກົດ Sync ເພື່ອດຶງບິນ.',th:'เลือกวันที่แล้วกด Sync เพื่อดึงบิล',en:'Choose a date range and select Sync to retrieve bills.'})}}</p>
 </section>
</template>
<style scoped>
.carrier-inbox{display:grid;gap:16px;max-width:1200px;margin:auto;padding-bottom:24px}
.sheet{background:#fff;border:1px solid #dce2ea;border-radius:12px;padding:16px;min-width:0}
.intro{display:flex;align-items:flex-start;justify-content:space-between;gap:12px}.intro h2{font-size:18px;margin:0 0 4px}.intro p,.muted{color:#5c6878;font-size:13px;line-height:1.6}.range,.filters{display:grid;grid-template-columns:1fr 1fr;gap:12px;margin:12px 0}
label{display:grid;gap:5px;font-size:13px;min-width:0}input,select{width:100%;min-width:0;min-height:44px;border:1px solid #cbd5e1;border-radius:8px;padding:8px;background:#fff;font:inherit;color:inherit}input:focus,select:focus{outline:2px solid #0064e0;outline-offset:1px}
.counts{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));border-top:1px solid #e1e6ed;border-bottom:1px solid #e1e6ed;margin:12px 0}.counts div{display:grid;gap:6px;padding:12px 8px}.counts div+div{border-left:1px solid #e1e6ed}.counts span{font-size:12px;color:#5c6878}.counts strong{font-size:22px;font-variant-numeric:tabular-nums}
.bill{display:grid;grid-template-columns:minmax(0,1.4fr) minmax(0,1fr) minmax(0,0.9fr);gap:16px;padding:14px 0;border-bottom:1px solid #e4e8ed;overflow-wrap:anywhere}.bill:last-of-type{border-bottom:0}.bill>div{display:grid;align-content:start;gap:4px;font-size:13px}.bill small{font-size:12px;color:#5c6878}.bill-cost{font-variant-numeric:tabular-nums}.pagination{display:flex;align-items:center;justify-content:center;gap:8px;margin-top:12px}
@media(max-width:639px){.intro{flex-wrap:wrap}.sheet{padding:12px}.filters{grid-template-columns:1fr}.bill{grid-template-columns:1fr 1fr;gap:10px}.bill-main{grid-column:1/-1}.counts div{padding:8px 5px}.counts strong{font-size:20px}}
</style>
