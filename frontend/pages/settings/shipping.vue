<script setup lang="ts">
definePageMeta({middleware:'auth'})
const {activeAccount}=useAuth()
const {l}=useLocale()
const route=useRoute()
const fromOrders=computed(()=>route.query.from==='orders')
const {data:initial,error:initialError}=await useApi<{state:string}>('/anousith/session',{headers:{'X-Packdee-Workspace':activeAccount.value?.id||''},retry:0})
const session=ref(initial.value)
const error=ref(!!initialError.value)
const pending=ref(false)
let checkSequence=0
async function refresh(){
 const workspace=activeAccount.value?.id
 const version=++checkSequence
 session.value=undefined;error.value=false;pending.value=!!workspace
 if(!workspace)return
 try{
  const data=await $fetch<{state:string}>('/api/anousith/session',{headers:{'X-Packdee-Workspace':workspace},credentials:'same-origin',cache:'no-store',retry:0})
  if(version===checkSequence&&workspace===activeAccount.value?.id)session.value=data
 }catch{
  if(version===checkSequence&&workspace===activeAccount.value?.id)error.value=true
 }finally{if(version===checkSequence)pending.value=false}
}
watch(()=>activeAccount.value?.id,refresh)
const connected=computed(()=>session.value?.state==='connected')
const status=computed(()=>pending.value?l({lo:'ກຳລັງກວດ',th:'กำลังตรวจสอบ',en:'Checking'}):connected.value?l({lo:'ເຊື່ອມຕໍ່ແລ້ວ',th:'เชื่อมต่อแล้ว',en:'Connected'}):error.value?l({lo:'ກວດສະຖານະ',th:'ตรวจสอบสถานะ',en:'Check connection'}):l({lo:'ຍັງບໍ່ເຊື່ອມຕໍ່',th:'ยังไม่เชื่อมต่อ',en:'Not connected'}))
const manualCarriers=['HAL Logistics','Houngaloun','Flash Express','Kerry Express','J&T Express','Lao Post']
</script>
<template>
 <main class="shipping-hub">
  <nav><NuxtLink :to="fromOrders?'/orders':'/settings'"><v-icon icon="mdi-arrow-left" size="22"/> {{fromOrders?l({lo:'ອໍເດີ',th:'ออเดอร์',en:'Orders'}):l({lo:'ຕັ້ງຄ່າ',th:'ตั้งค่า',en:'Settings'})}}</NuxtLink></nav>
  <header><h1>{{l({lo:'ຈັດການຂົນສົ່ງ',th:'จัดการขนส่ง',en:'Shipping'})}}</h1><p>{{l({lo:'ເລືອກຂົນສົ່ງ ແລະ ເຊື່ອມບັນຊີຮ້ານ.',th:'เลือกขนส่งและเชื่อมบัญชีร้าน',en:'Connect the carriers used by your shop.'})}}</p></header>
  <section class="carriers">
   <NuxtLink class="carrier-row" :to="{path:'/settings/anousith',query:fromOrders?{from:'orders'}:{}}"><span class="brand-icon"><v-icon icon="mdi-truck-fast-outline" size="26"/></span><span class="carrier-name"><strong>Anousith Express</strong><small :class="{online:connected}">{{status}}</small></span><v-icon icon="mdi-chevron-right" size="22"/></NuxtLink>
   <button v-if="error" class="retry" @click="refresh()"><v-icon icon="mdi-refresh" size="18"/> {{l({lo:'ກວດສະຖານະໃໝ່',th:'ตรวจสอบใหม่',en:'Check again'})}}</button>
  </section>
  <h2>{{l({lo:'ຂົນສົ່ງອື່ນໆ',th:'ขนส่งอื่น ๆ',en:'Other carriers'})}}</h2>
  <section class="carriers">
   <div v-for="carrier in manualCarriers" :key="carrier" class="carrier-row manual"><span class="brand-icon"><v-icon icon="mdi-truck-outline" size="22"/></span><span class="carrier-name"><strong>{{carrier}}</strong><small>{{l({lo:'ໃສ່ Tracking ເອງ',th:'ใส่เลข Tracking เอง',en:'Manual tracking'})}}</small></span></div>
  </section>
  <p class="hint">{{l({lo:'ຂົນສົ່ງອື່ນຍັງບໍ່ມີ API Sync. ຍັງສາມາດໃຊ້ໃນ Order ໄດ້.',th:'ขนส่งอื่นยังไม่มี API Sync แต่ใช้ในออเดอร์ได้',en:'Other carriers are available in Orders. Automatic sync is not yet configured.'})}}</p>
 </main>
</template>
<style scoped>
.shipping-hub{max-width:600px;margin:auto;display:grid;gap:14px;color:var(--color-text,#1b2e46);font:15px/1.6 "Noto Sans Lao","Noto Sans Thai",system-ui,sans-serif;padding-bottom:12px}
nav{display:flex;align-items:center;justify-content:space-between;gap:12px;min-height:44px}nav a{display:flex;align-items:center;gap:8px;text-decoration:none;color:#285da8;font-weight:650}nav span{max-width:55%;overflow:hidden;white-space:nowrap;text-overflow:ellipsis;color:#5b6b7b;font-size:13px}
h1{font-size:24px;font-weight:750;margin:0}h2{font-size:16px;margin:4px 0 0;font-weight:700}
p{margin:4px 0;color:#526880;font-size:14px}
.carriers{padding:0 14px;background:#fff;border:1px solid #dce4ec;border-radius:14px;min-width:0;overflow:hidden}
.carrier-row{display:flex;align-items:center;gap:12px;min-height:72px;padding:10px 0;text-decoration:none;color:#24456b;border-top:1px solid #e5ecf2}
.carrier-row:first-child{border-top:0}.brand-icon{width:44px;height:44px;display:grid;place-items:center;background:#e9f2ff;color:#2766c0;border-radius:12px;flex:none}
.carrier-name{min-width:0;flex:1;display:grid;gap:2px}.carrier-name strong{font-size:15px;font-weight:700;color:#243953}.carrier-name small{font-size:13px;color:#586e85}.carrier-name .online{color:#16804d;font-weight:650}
.manual{min-height:60px}.manual .brand-icon{width:36px;height:36px;background:#f1f4f7;color:#72849a;border-radius:9px}
.retry{min-height:44px;color:#285da8;display:flex;align-items:center;gap:6px;font-weight:650}
.hint{font-size:13px}.carrier-row:focus-visible,button:focus-visible{outline:2px solid #2465bf;outline-offset:-2px}
</style>
