<script setup lang="ts">
import type {Order} from '~/types/automation'
import {carrierStatusLabels} from '~/utils/carrier-status'
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale(),route=useRoute()
if(!can('orders:read'))throw createError({statusCode:403})
const canAssociate=computed(()=>can('orders:update')&&can('settings:update'))
type Child={id:string;tracking:string;parentTracking:string;receiverName:string;receiverPhone:string;destinationBranch:string;destinationAddress?:string;status:string;currentStatus?:string;currentFulfillment?:string;lastCheckedAt?:string;observedAt:string;items?:{orderItemId:string;quantity:number}[]}
const order=shallowRef<Order>(),children=shallowRef<Child[]>([]),preview=shallowRef<Child>()
const tracking=ref(''),quantities=ref<Record<string,number>>({}),confirmed=ref(false)
const busy=ref(false),saving=ref(false),loading=ref(false),problem=ref(''),done=ref('')
const id=computed(()=>typeof route.query.order==='string'?route.query.order:'')
const base=computed(()=>'/api/proxy/api/v1/orders/'+encodeURIComponent(id.value))
const headers=()=>({'X-Packdee-Workspace':activeAccount.value?.id||''})
let revision=0
async function load(){
 const n=++revision,workspace=activeAccount.value?.id
 order.value=undefined;children.value=[];preview.value=undefined;tracking.value='';quantities.value={};confirmed.value=false;problem.value='';loading.value=false
 if(!id.value||!workspace)return
 loading.value=true
 try{const [o,c]=await Promise.all([$fetch<Order>(base.value,{headers:headers(),retry:0}),$fetch<Child[]>(base.value+'/anousith/redispatch',{headers:headers(),retry:0})])
 if(n!==revision||workspace!==activeAccount.value?.id)return
 order.value=o;children.value=c
 }catch{if(n===revision)problem.value=l({lo:'ໂຫຼດບິນເດີມບໍ່ສຳເລັດ',th:'โหลดบิลเดิมไม่สำเร็จ',en:'Could not load original order'})}finally{if(n===revision)loading.value=false}
}
watch([id,()=>activeAccount.value?.id],()=>void load(),{immediate:true})
watch(tracking,()=>{preview.value=undefined;confirmed.value=false;quantities.value={};done.value=''})
watch(quantities,()=>{confirmed.value=false},{deep:true})
const used=(item:string)=>children.value.reduce((n,c)=>n+(c.items||[]).filter(x=>x.orderItemId===item).reduce((a,x)=>a+x.quantity,0),0)
const remaining=(item:{id:string;quantity:number})=>Math.max(0,item.quantity-used(item.id))
const chosen=computed(()=> (order.value?.items||[]).map(item=>({orderItemId:item.id,quantity:Number(quantities.value[item.id]||0),max:remaining(item)})).filter(x=>x.quantity>0))
const ready=computed(()=>!!preview.value&&preview.value.tracking===tracking.value.trim()&&chosen.value.length>0&&chosen.value.every(x=>Number.isInteger(x.quantity)&&x.quantity<=x.max)&&confirmed.value&&!busy.value&&!saving.value)
const statusText=(status:string)=>carrierStatusLabels[status]?l(carrierStatusLabels[status]!):status
async function checkTracking(){
 const candidate=tracking.value.trim(),n=revision,workspace=activeAccount.value?.id
 if(!canAssociate.value||busy.value||saving.value||!/^\d{8,30}$/.test(candidate))return
 problem.value='';preview.value=undefined;confirmed.value=false;busy.value=true
 try{const p=await $fetch<Child>(base.value+'/anousith/redispatch-preview',{query:{tracking:candidate},headers:headers(),retry:0})
 if(n===revision&&workspace===activeAccount.value?.id&&candidate===tracking.value.trim())preview.value=p
 }catch{if(n===revision)problem.value=l({lo:'ບໍ່ພົບ Tracking ໃໝ່ທີ່ໃຊ້ໄດ້. ດຶງປະຫວັດ Anousith ໃໝ່ ຫຼື ກວດບິນເດີມ.',th:'ไม่พบ Tracking ใหม่ที่ใช้ได้ ดึงประวัติ Anousith ล่าสุดหรือตรวจบิลเดิม',en:'New tracking is not eligible. Refresh carrier history or check the original return.'})}
 finally{busy.value=false}
}
async function save(){
 if(!ready.value||!canAssociate.value)return
 const n=revision,workspace=activeAccount.value?.id,request={tracking:tracking.value.trim(),confirmed:true,observedAt:preview.value!.observedAt,items:chosen.value.map(({orderItemId,quantity})=>({orderItemId,quantity}))}
 saving.value=true;problem.value=''
 try{const result=await $fetch<Child>(base.value+'/anousith/redispatch',{method:'POST',headers:headers(),body:request,retry:0})
 if(n!==revision||workspace!==activeAccount.value?.id)return
 children.value=[...children.value.filter(c=>c.id!==result.id),result];tracking.value='';preview.value=undefined;quantities.value={};confirmed.value=false;done.value=l({lo:'ບັນທຶກ Tracking ສົ່ງໃໝ່ແລ້ວ',th:'บันทึก Tracking ส่งใหม่แล้ว',en:'Replacement tracking recorded'})
 }catch{if(n===revision)problem.value=l({lo:'ບັນທຶກບໍ່ໄດ້. ກວດ Tracking, ຈຳນວນ ແລະ ຂອງທີ່ຮັບຄືນແລ້ວ.',th:'บันทึกไม่ได้ ตรวจ Tracking จำนวน และสินค้าที่รับคืนแล้ว',en:'Could not record. Check tracking, quantities, and previously inspected returns.'})}
 finally{saving.value=false}
}
</script>
<template>
 <main class="redispatch-page">
  <AppPageHeader :title="l({lo:'Tracking ສົ່ງໃໝ່',th:'Tracking ส่งใหม่',en:'Replacement shipments'})"><AppBackButton/></AppPageHeader>
  <v-skeleton-loader v-if="loading" type="article"/>
  <p v-if="problem" class="problem" role="alert">{{problem}} <NuxtLink to="/orders/carrier-history">{{l({lo:'ປະຫວັດ Anousith',th:'ประวัติ Anousith',en:'Carrier history'})}}</NuxtLink></p>
  <p v-if="done" class="done" role="status">{{done}}</p>
  <section v-if="order" class="surface">
   <h2>{{l({lo:'ບິນເດີມ',th:'บิลเดิม',en:'Original shipment'})}}</h2>
   <strong class="tracking">{{order.deliveryTracking}}</strong>
   <p class="muted">{{order.orderNumber}} · {{order.customerName}} · {{statusText(order.carrierTrackingStatus||'')}}</p>
   <p class="muted">{{l({lo:'ເກັບເລກເດີມໄວ້; ບໍ່ຕັດ Stock ຫຼື ສ້າງລາຍຮັບຊ້ຳ.',th:'เก็บเลขเดิมไว้ ไม่ตัดสต็อกหรือสร้างรายรับซ้ำ',en:'Keep original tracking; no duplicate stock or revenue changes.'})}}</p>
  </section>
  <section v-if="order&&canAssociate" class="surface">
   <h2>{{l({lo:'ເພີ່ມບິນທີ່ຂົນສົ່ງອອກໃໝ່',th:'เพิ่มบิลที่ขนส่งออกใหม่',en:'Add carrier-issued replacement'})}}</h2>
   <form class="track-form" @submit.prevent="checkTracking"><label>{{l({lo:'ເລກ Tracking ໃໝ່',th:'เลข Tracking ใหม่',en:'New tracking number'})}}<input v-model.trim="tracking" inputmode="numeric" autocomplete="off" maxlength="30" :disabled="saving" placeholder="826…"></label><v-btn type="submit" color="primary" :loading="busy" :disabled="saving||!/^\d{8,30}$/.test(tracking)">{{l({lo:'ກວດບິນ',th:'ตรวจบิล',en:'Check bill'})}}</v-btn></form>
   <template v-if="preview">
    <div class="preview">
     <strong class="tracking">{{preview.tracking}}</strong><span>{{statusText(preview.status)}}</span>
     <div>{{preview.receiverName}} · {{preview.receiverPhone}}</div><div>{{preview.destinationBranch}}</div><small v-if="preview.destinationAddress">{{preview.destinationAddress}}</small>
    </div>
    <h3>{{l({lo:'ເລືອກຈຳນວນຈາກອໍເດີເດີມ',th:'เลือกจำนวนจากออเดอร์เดิม',en:'Allocate original order items'})}}</h3>
    <div v-for="item in order.items" :key="item.id" class="item-row"><div><strong>{{item.productName}}</strong><small>{{item.color}} {{item.size}} · {{l({lo:'ຍັງບໍ່ຈັດສັນ',th:'ยังไม่จัดสรร',en:'Unallocated'})}} {{remaining(item)}}</small></div><input v-model.number="quantities[item.id]" type="number" inputmode="numeric" :min="0" :max="remaining(item)" step="1" placeholder="0" :disabled="saving||remaining(item)===0" :aria-label="item.productName"></div>
    <p class="muted">{{l({lo:'ສິນຄ້າກວດຮັບຄືນແລ້ວຈັດສັນບໍ່ໄດ້.',th:'สินค้าที่ตรวจรับคืนแล้วนำมาจัดสรรไม่ได้',en:'Previously inspected returned units cannot be allocated.'})}}</p>
    <label class="confirm"><input v-model="confirmed" type="checkbox" :disabled="saving">{{l({lo:'ຢືນຢັນວ່າຂົນສົ່ງນຳສິນຄ້າເດີມໄປສົ່ງໃນບິນນີ້ແທ້.',th:'ยืนยันว่าขนส่งนำสินค้าเดิมไปส่งในบิลนี้จริง',en:'I verified these original units are in this replacement parcel.'})}}</label>
    <v-btn color="primary" block :disabled="!ready" :loading="saving" @click="save">{{l({lo:'ບັນທຶກການເຊື່ອມ',th:'บันทึกการเชื่อมโยง',en:'Record association'})}}</v-btn>
   </template>
  </section>
  <section v-if="order" class="surface">
   <h2>{{l({lo:'ບິນສົ່ງໃໝ່',th:'บิลส่งใหม่',en:'Replacement history'})}} · {{children.length}}</h2>
   <p v-if="!children.length" class="muted">{{l({lo:'ຍັງບໍ່ມີ Tracking ສົ່ງໃໝ່',th:'ยังไม่มี Tracking ส่งใหม่',en:'No replacement tracking yet'})}}</p>
   <article v-for="c in children" :key="c.id" class="history-row">
    <strong class="tracking">{{c.tracking}}</strong><span>{{statusText(c.currentStatus||c.status)}}</span><div>{{c.receiverName}} · {{c.receiverPhone}}</div><div>{{c.destinationBranch}}</div><small v-if="c.destinationAddress">{{c.destinationAddress}}</small>
    <small v-for="i in c.items||[]" :key="i.orderItemId">{{order?.items?.find(x=>x.id===i.orderItemId)?.productName||i.orderItemId}} × {{i.quantity}}</small>
    <small v-if="c.lastCheckedAt">{{l({lo:'ກວດກັບຂົນສົ່ງລ່າສຸດ',th:'ตรวจจากขนส่งล่าสุด',en:'Last carrier check'})}} · {{new Date(c.lastCheckedAt).toLocaleString()}}</small>
    <small>{{l({lo:'ສະຖານະເມື່ອບັນທຶກ',th:'สถานะตอนบันทึก',en:'Status at association'})}} · {{statusText(c.status)}} · {{new Date(c.observedAt).toLocaleDateString()}}</small>
   </article>
  </section>
 </main>
</template>
<style scoped>
.redispatch-page{max-width:740px;margin:auto;display:grid;gap:14px;padding-bottom:24px}.surface{background:var(--color-surface,#fff);border:1px solid var(--color-border,#dce2ea);border-radius:12px;padding:16px;min-width:0}.surface h2{font-size:17px;margin:0 0 12px}.surface h3{font-size:15px;margin:16px 0 8px}.tracking{font-variant-numeric:tabular-nums;overflow-wrap:anywhere;font-size:17px}.muted,.history-row small,.item-row small,.preview small{color:#53647b;font-size:13px;line-height:1.6}.muted{margin:8px 0}.track-form{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:end;gap:8px}.track-form label{display:grid;gap:6px;font-size:13px}input:not([type=checkbox]){min-height:44px;border:1px solid #cbd5e1;border-radius:8px;padding:8px;min-width:0;width:100%;font:inherit;background:var(--color-surface,#fff)}.track-form :deep(.v-btn){min-height:44px}.preview{margin-top:14px;padding:12px 0;border-block:1px solid #e4e8ed;display:grid;gap:5px;font-size:14px;overflow-wrap:anywhere}.item-row{display:grid;grid-template-columns:minmax(0,1fr) 84px;align-items:center;gap:12px;padding:11px 0;border-bottom:1px solid #e4e8ed;font-size:14px}.item-row>div,.history-row{display:grid;gap:4px;min-width:0;overflow-wrap:anywhere}.confirm{display:flex;align-items:center;gap:10px;padding:12px 0;font-size:14px;line-height:1.5}.confirm input{flex:none;width:20px;height:20px}.history-row{padding:12px 0;border-bottom:1px solid #e4e8ed;font-size:14px}.history-row:last-child{border:0}.problem,.done{font-size:14px;padding:12px 14px;border-radius:8px;margin:0}.problem{background:#fff0ed;color:#8c251a}.done{background:#edf8ee;color:#27613c}@media(max-width:390px){.surface{padding:12px}.track-form{grid-template-columns:1fr}.track-form :deep(.v-btn){width:100%}}
</style>
