<script setup lang="ts">
import {formatBusinessDateTime} from '~/utils/business-time'
const props=defineProps<{orderId:string;childCount:number}>()
const {activeAccount}=useAuth(),{l}=useLocale()
const tr=(lo:string,th:string,en:string)=>l({lo,th,en})
type Leg={tracking:string;kind:string;parentTracking?:string;serviceFeeKip:number|null;chargeOnShop:number|null;carrierStatus?:string;observedAt?:string}
type Evidence={orderId:string;orderNumber:string;orderCurrency:string;legs:Leg[];knownServiceFeeKip:number;unknownFeeCount:number;recordedFreight:number|null;recordedReturnFee:number;codFreightDeductedKip:number}
const result=shallowRef<Evidence>(),busy=ref(false),error=ref(false)
let epoch=0
watch([()=>props.orderId,()=>props.childCount,()=>activeAccount.value?.id],()=>{epoch++;result.value=undefined;busy.value=false;error.value=false})
async function read(){
 const workspace=activeAccount.value?.id;if(!workspace||busy.value)return
 const key=++epoch;busy.value=true;error.value=false;result.value=undefined
 try{
  const value=await $fetch<Evidence>('/api/proxy/api/v1/orders/'+encodeURIComponent(props.orderId)+'/anousith/leg-costs',{headers:{'X-Packdee-Workspace':workspace},retry:0})
  if(key===epoch&&workspace===activeAccount.value?.id&&value.orderId===props.orderId)result.value=value
 }catch{if(key===epoch)error.value=true}finally{if(key===epoch)busy.value=false}
}
const money=(n:number|null,c='LAK')=>n==null?'—':n.toLocaleString('en-US',{maximumFractionDigits:2})+' '+c
const kind=(k:string)=>k==='original'?tr('ບິນເດີມ','บิลเดิม','Original'):k==='rekey'?tr('ບິນໃໝ່ຈາກສາຂາ','บิลใหม่จากสาขา','Carrier re-key'):tr('ຝາກຕໍ່','ฝากต่อ','Forwarded')
</script>
<template>
 <section class="leg-costs">
  <div class="heading"><div><h2>{{tr('ຄ່າບໍລິການແຕ່ລະບິນ','ค่าบริการแต่ละบิล','Service fees by parcel')}}</h2><small>{{tr('ບິນເດີມ + ບິນຝາກຕໍ່','บิลเดิม + บิลฝากต่อ','Original + forwarded parcels')}}</small></div><v-btn color="primary" variant="tonal" :loading="busy" @click="read">{{tr('ກວດຄ່າຝາກ','ตรวจค่าฝาก','Check fees')}}</v-btn></div>
  <p v-if="error" role="alert">{{tr('ກວດບິນບໍ່ໄດ້. ດຶງປະຫວັດ Anousith ໃໝ່.','ตรวจบิลไม่ได้ โหลดประวัติ Anousith ใหม่','Parcel evidence unavailable. Refresh carrier history.')}}</p>
  <template v-if="result">
   <div class="leg-total"><small>{{tr('ຍອດທີ່ຂົນສົ່ງລາຍງານແລ້ວ','ยอดที่ขนส่งรายงานแล้ว','Known carrier-reported service fees')}}</small><strong>{{money(result.knownServiceFeeKip)}}</strong><small v-if="result.unknownFeeCount">{{result.unknownFeeCount}} {{tr('ບິນຍັງລໍກວດຄ່າຝາກ','บิลรอตรวจค่าฝาก','parcels awaiting fee evidence')}}</small></div>
   <div v-for="leg in result.legs" :key="leg.tracking" class="leg-row"><div><small>{{kind(leg.kind)}}</small><strong>{{leg.tracking}}</strong><small v-if="leg.observedAt">{{formatBusinessDateTime(leg.observedAt)}}</small></div><div class="leg-amount"><strong>{{money(leg.serviceFeeKip)}}</strong><small>{{leg.chargeOnShop===1?tr('ຕົ້ນທາງ','ต้นทาง','Origin'):leg.chargeOnShop===0?tr('ປາຍທາງ','ปลายทาง','Destination'):tr('ລໍກວດ','รอตรวจ','Unverified')}}</small><small v-if="leg.kind==='forward'">{{tr('ຝາກຕໍ່: ຮ້ານຮັບຜິດຊອບ','ฝากต่อ: ร้านรับผิดชอบ','Forwarding: merchant responsibility')}}</small></div></div>
   <dl class="leg-ledger"><dt>{{tr('ຄ່າຝາກທີ່ຮ້ານບັນທຶກ','ค่าฝากที่ร้านบันทึก','Recorded order freight')}}</dt><dd>{{money(result.recordedFreight,result.orderCurrency)}}</dd><dt>{{tr('ຄ່າຕີກັບທີ່ບັນທຶກ','ค่าตีกลับที่บันทึก','Recorded return fee')}}</dt><dd>{{result.recordedReturnFee>0?money(result.recordedReturnFee,result.orderCurrency):'—'}}</dd><dt>{{tr('ຫັກຄ່າຝາກໃນ COD ທີ່ກວດແລ້ວ','หักค่าฝากใน COD ที่ตรวจแล้ว','Reconciled COD freight deduction')}}</dt><dd>{{money(result.codFreightDeductedKip)}}</dd></dl>
   <small>{{tr('ຄ່າຈາກຂົນສົ່ງ, ຄ່າທີ່ບັນທຶກ ແລະ COD ອາດເປັນຄ່າດຽວກັນ. ຫ້າມບວກຊ້ຳ.','ค่าขนส่งที่รายงาน ค่าที่บันทึก และ COD อาจเป็นค่าเดียวกัน ห้ามบวกซ้ำ','Reported fees, recorded fees and COD deductions can overlap. Do not add them twice.')}}</small>
  </template>
 </section>
</template>
<style scoped>
.leg-costs{padding:16px;background:var(--color-surface,#fff);border:1px solid var(--color-border-subtle,#dce2ea);border-radius:12px;display:grid;gap:12px}.heading{display:flex;justify-content:space-between;align-items:center;gap:8px}.heading h2{margin:0;font-size:17px}.leg-total{display:grid;gap:5px;background:#eff5ff;border-radius:10px;padding:12px;color:#172d50}.leg-total strong{font-size:22px}.leg-row{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:10px;padding:10px 0;border-bottom:1px solid var(--color-border-subtle,#dce2ea)}.leg-row>div{display:grid;gap:4px;min-width:0}.leg-row strong{overflow-wrap:anywhere}.leg-amount{text-align:right}.leg-ledger{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:9px;margin:0;font-size:13px}.leg-ledger dd{margin:0;font-weight:700}
</style>
