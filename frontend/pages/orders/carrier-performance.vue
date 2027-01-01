<script setup lang="ts">
import { businessDateKey, formatBusinessDateTime } from "~/utils/business-time"
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale()
if(!can('analytics:read')||!can('settings:update'))throw createError({statusCode:403})
type Row={provider:string;currency:string;orders:number;delivered:number;returned:number;open:number;actualFreight:number;actualFreightKnown:number;estimatedFreight:number;codOutstanding:number;codRecordedNetLak:number;returnRate?:number}
type Observation={provider:string;observations:number;delivered:number;returned:number;unlinked:number;averageDeliveryDays?:number;deliveryTimesKnown:number;lastSync?:string}
const today=businessDateKey(),from=ref(today.slice(0,8)+'01'),through=ref(today),data=shallowRef<{rows:Row[];observations:Observation[]}>(),busy=ref(false),error=ref('')
let key=0
const money=(n:number,c:string)=>n.toLocaleString('en-US',{maximumFractionDigits:2})+' '+c
async function load(){
 const workspace=activeAccount.value?.id;if(!workspace)return
 const seq=++key;busy.value=true;error.value='';data.value=undefined
 try{const r=await $fetch<{rows:Row[];observations:Observation[]}>('/api/proxy/api/v1/orders/carrier-performance',{headers:{'X-Packdee-Workspace':workspace},query:{from:from.value,through:through.value},retry:0});if(seq===key&&workspace===activeAccount.value?.id)data.value=r}catch{if(seq===key)error.value=l({lo:'ໂຫຼດລາຍງານບໍ່ສຳເລັດ.',th:'โหลดรายงานไม่สำเร็จ',en:'Carrier report unavailable.'})}finally{if(seq===key)busy.value=false}
}
watch(()=>activeAccount.value?.id,()=>{key++;data.value=undefined;void load()})
onMounted(()=>void load())
</script>
<template>
 <section class="performance">
  <AppPageHeader :title="l({lo:'ຜົນງານຂົນສົ່ງ',th:'ผลการขนส่ง',en:'Carrier performance'})"><AppBackButton/></AppPageHeader>
  <div class="sheet"><AppReportPeriod v-model:from="from" v-model:through="through" :today="today" :busy="busy" @apply="load"/><v-skeleton-loader v-if="busy&&!data" type="article" aria-busy="true"/><p v-if="error" role="alert">{{error}}</p></div>
  <div class="sheet" v-if="data"><h2>{{l({lo:'ຜົນຂອງ Order ໃນ Packdee',th:'ผลออเดอร์ใน Packdee',en:'Packdee order cohort'})}}</h2><p class="muted">{{l({lo:'ຕາມວັນທີ Order. COD ມີຫຼັກຖານຈາກ Ledger ແລະຄ່າສົ່ງຈິງສະເພາະທີ່ບັນທຶກແລ້ວ.',th:'ตามวันออเดอร์ COD จากหลักฐานบัญชี ค่าส่งจริงเฉพาะที่บันทึกแล้ว',en:'Order-created cohort. COD evidence comes from the receipt ledger; actual freight only where recorded.'})}}</p>
   <article v-for="r in data.rows" :key="r.provider+r.currency" class="row"><h3>{{r.provider}} · {{r.currency}}</h3><div class="strip"><div><small>Orders</small><strong>{{r.orders}}</strong></div><div><small>{{l({lo:'ສົ່ງສຳເລັດ',th:'ส่งสำเร็จ',en:'Delivered'})}}</small><strong>{{r.delivered}}</strong></div><div><small>{{l({lo:'ຕີກັບ',th:'ตีกลับ',en:'Returned'})}}</small><strong>{{r.returned}}</strong></div><div><small>{{l({lo:'ຄ້າງ',th:'ค้าง',en:'Open'})}}</small><strong>{{r.open}}</strong></div></div><div class="details"><span>{{l({lo:'ອັດຕາຕີກັບ (ສົ່ງ/ຕີກັບທີ່ຮູ້ຜົນ)',th:'อัตราตีกลับจากผลที่ทราบ',en:'Return rate among resolved'})}}</span><b>{{r.returnRate==null?'—':(r.returnRate*100).toFixed(1)+'%'}}</b><span>{{l({lo:'ຄ່າສົ່ງຈິງທີ່ບັນທຶກ',th:'ค่าส่งจริงที่บันทึก',en:'Recorded actual freight'})}} ({{r.actualFreightKnown}}/{{r.orders}})</span><b>{{r.actualFreightKnown?money(r.actualFreight,r.currency):'—'}}</b><span>{{l({lo:'ຄ່າສົ່ງຄາດຄະເນສ່ວນທີ່ຄ້າງ',th:'ค่าส่งประมาณในรายการที่รอ',en:'Estimated remaining freight'})}}</span><b>{{money(r.estimatedFreight,r.currency)}}</b><span>COD {{l({lo:'ຄ້າງກວດຮັບ',th:'รอตรวจรับเงิน',en:'Outstanding evidence'})}}</span><b>{{money(r.codOutstanding,'LAK')}}</b><span>COD {{l({lo:'ຮັບສຸດທິທີ່ບັນທຶກ',th:'รับสุทธิที่บันทึก',en:'Recorded net'})}}</span><b>{{money(r.codRecordedNetLak,'LAK')}}</b></div></article>
   <p class="muted" v-if="!data.rows.length">{{l({lo:'ບໍ່ມີ Order ຂົນສົ່ງໃນຊ່ວງນີ້',th:'ไม่มีออเดอร์ขนส่งในช่วงนี้',en:'No carrier orders in this period.'})}}</p></div>
  <div v-if="data" class="sheet"><h2>{{l({lo:'ຂໍ້ມູນຈາກຂົນສົ່ງໂດຍກົງ',th:'ข้อมูลจากขนส่งโดยตรง',en:'Provider observations'})}}</h2><p class="muted">{{l({lo:'ສະເພາະບິນທີ່ Sync ແລ້ວ ແລະມີວັນທີສາຂາຕົ້ນທາງຮັບ. ບໍ່ນັບເປັນຍອດຂາຍຕື່ມ.',th:'เฉพาะบิลที่ซิงค์และมีวันที่ต้นทางรับ ไม่นับยอดขายเพิ่ม',en:'Only synced bills with origin acceptance dates. These are not additional sales.'})}}</p><article class="row" v-for="r in data.observations" :key="r.provider"><h3>{{r.provider}}</h3><div class="details"><span>Synced</span><b>{{r.observations}}</b><span>Unlinked</span><b>{{r.unlinked}}</b><span>Delivered / Returned</span><b>{{r.delivered}} / {{r.returned}}</b><span>{{l({lo:'ສະເລ່ຍມື້ສົ່ງ',th:'วันส่งเฉลี่ย',en:'Mean delivery days'})}} ({{r.deliveryTimesKnown}})</span><b>{{r.averageDeliveryDays==null?'—':r.averageDeliveryDays.toFixed(1)}}</b></div><p v-if="r.lastSync" class="muted">Sync {{formatBusinessDateTime(r.lastSync)}}</p></article></div>
 </section>
</template>
<style scoped>
.performance{max-width:1100px;margin:auto;display:grid;gap:16px;padding-bottom:24px}.sheet{background:white;border:1px solid #dce2ea;border-radius:12px;padding:16px;min-width:0}.sheet h2{font-size:17px;margin:0 0 10px}.row{padding:16px 0;border-top:1px solid #e4e8ed}.row h3{font-size:16px;margin:0 0 12px}.fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,190px),1fr));gap:12px;align-items:end}label{display:grid;gap:5px;font-size:13px;min-width:0}input{min-height:44px;border:1px solid #cbd5e1;border-radius:8px;padding:8px;width:100%;min-width:0;font:inherit}.muted,small{font-size:13px;color:#5c6878;line-height:1.5}.strip{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));border-block:1px solid #e4e8ed;margin:12px 0}.strip div{display:grid;gap:6px;padding:12px 6px}.strip div+div{border-left:1px solid #e4e8ed}.strip strong{font-size:20px;font-variant-numeric:tabular-nums}.details{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:8px;font-size:13px}.details b{font-variant-numeric:tabular-nums;text-align:right}@media(max-width:639px){.sheet{padding:12px}.strip strong{font-size:18px}}
</style>
