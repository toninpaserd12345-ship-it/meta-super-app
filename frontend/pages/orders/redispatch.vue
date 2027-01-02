<script setup lang="ts">
import type {Order} from '~/types/automation'
import {carrierStatusLabels,carrierStatusKey} from '~/utils/carrier-status'
import {carrierParcelStatusKey} from '~/utils/unified-bills'
import {selectedCarrierTracking} from '~/utils/carrier-history'
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale(),route=useRoute()
if(!can('orders:read'))throw createError({statusCode:403})
const canAssociate=computed(()=>can('orders:update')&&can('settings:update'))
type CarrierDetail={isBackward?:number|null;itemName:string;isCod:string|number;itemValueKIP?:number|null;itemValueTHB?:number|null;itemValueUSD?:number|null;packagePrice?:number|null;originBranchId?:{branch_name:string}}
type Child={associationKind?:string;details?:CarrierDetail;allocatable?:Record<string,number>;id:string;tracking:string;parentTracking:string;receiverName:string;receiverPhone:string;destinationBranch:string;destinationAddress?:string;currentBranch?:string;currentBranchAddress?:string;routeObservedAt?:string;status:string;currentStatus?:string;currentFulfillment?:string;lastCheckedAt?:string;observedAt:string;items?:{orderItemId:string;quantity:number}[]}
type RouteEvidence={tracking:string;previousBranch:string;previousAddress:string;destinationBranch:string;destinationAddress:string;observedAt:string;changed:boolean;addressReported:boolean;receiverName:string;receiverPhone:string;status:string}
const routeEvidence=shallowRef<RouteEvidence>(),routeConfirm=ref(false),routeBusy=ref(false)
const pickedTracking=computed(()=>typeof route.query.tracking==='string'?route.query.tracking:'')
const routeMode=computed(()=>route.query.mode==='route')
const mode=ref<'split'|'route'>(routeMode.value?'route':'split')
const modeItems=computed(()=>[{value:'split' as const,label:l({lo:'ແຍກ/ສົ່ງຕໍ່',th:'แยก/ส่งต่อ',en:'Split / forward'})},{value:'route' as const,label:l({lo:'ປ່ຽນສາຂາ',th:'เปลี่ยนสาขา',en:'Change branch'})}])
const routeTarget=ref('')
const router=useRouter()
const order=shallowRef<Order>(),children=shallowRef<Child[]>([]),preview=shallowRef<Child>()
const tracking=ref(''),quantities=ref<Record<string,number>>({}),confirmed=ref(false)
const busy=ref(false),saving=ref(false),loading=ref(false),problem=ref(''),done=ref('')
const id=computed(()=>typeof route.query.order==='string'?route.query.order:'')
const base=computed(()=>'/api/proxy/api/v1/orders/'+encodeURIComponent(id.value))
const historyLink=computed(()=>({path:'/orders/carrier-history',query:{order:id.value,original:order.value?.deliveryTracking||''}}))
const headers=()=>({'X-Packdee-Workspace':activeAccount.value?.id||''})
let revision=0
async function load(){
 const n=++revision,workspace=activeAccount.value?.id
 order.value=undefined;children.value=[];preview.value=undefined;routeEvidence.value=undefined;routeConfirm.value=false;tracking.value='';quantities.value={};confirmed.value=false;problem.value='';loading.value=false
 if(!id.value||!workspace)return
 loading.value=true
 try{const [o,c]=await Promise.all([$fetch<Order>(base.value,{headers:headers(),retry:0}),$fetch<Child[]>(base.value+'/anousith/redispatch',{headers:headers(),retry:0})])
 if(n!==revision||workspace!==activeAccount.value?.id)return
 order.value=o;children.value=c;routeTarget.value=o.deliveryTracking||''
 if(pickedTracking.value&&canAssociate.value){if(routeMode.value){mode.value='route';routeTarget.value=pickedTracking.value;void checkRoute(pickedTracking.value,false)}else{tracking.value=pickedTracking.value;await nextTick();void checkTracking(false)}}
 }catch{if(n===revision)problem.value=l({lo:'ໂຫຼດບິນເດີມບໍ່ສຳເລັດ',th:'โหลดบิลเดิมไม่สำเร็จ',en:'Could not load original order'})}finally{if(n===revision)loading.value=false}
}
watch([id,()=>activeAccount.value?.id],()=>void load(),{immediate:true})
watch(tracking,()=>{preview.value=undefined;confirmed.value=false;quantities.value={};done.value=''})
watch(quantities,()=>{confirmed.value=false},{deep:true})
const used=(item:string)=>children.value.reduce((n,c)=>n+(c.items||[]).filter(x=>x.orderItemId===item).reduce((a,x)=>a+x.quantity,0),0)
const remaining=(item:{id:string;quantity:number})=>Math.max(0,item.quantity-used(item.id))
const available=(item:{id:string;quantity:number})=>Math.max(0,Math.min(remaining(item),preview.value?.allocatable?.[item.id]??remaining(item)))
const originalUnits=computed(()=> (order.value?.items||[]).reduce((n,i)=>n+i.quantity,0))
const allocatedUnits=computed(()=> (order.value?.items||[]).reduce((n,i)=>n+used(i.id),0))
const unlinkedUnits=computed(()=>Math.max(0,originalUnits.value-allocatedUnits.value))
const allocationPercent=computed(()=>originalUnits.value>0?Math.min(100,allocatedUnits.value/originalUnits.value*100):0)
const selectedUnits=computed(()=>chosen.value.reduce((n,i)=>n+i.quantity,0))
const money=(n:number|null|undefined,c='LAK')=>n==null?'—':n.toLocaleString('en-US')+' '+c
function changeQuantity(item:{id:string;quantity:number},delta:number){quantities.value[item.id]=Math.max(0,Math.min(available(item),Number(quantities.value[item.id]||0)+delta))}
const exactTracking=computed(()=>selectedCarrierTracking(tracking.value))
const chosen=computed(()=> (order.value?.items||[]).map(item=>({orderItemId:item.id,quantity:Number(quantities.value[item.id]||0),max:available(item)})).filter(x=>x.quantity>0))
const ready=computed(()=>!!preview.value&&preview.value.tracking===exactTracking.value&&chosen.value.length>0&&chosen.value.every(x=>Number.isInteger(x.quantity)&&x.quantity<=x.max)&&confirmed.value&&!busy.value&&!saving.value)
const statusText=(status:string,direction?:number|null,fulfillment?:string)=>{const key=status==='COMPLETED'&&fulfillment==='returned'?'RETURN_COMPLETED':status==='COMPLETED'&&fulfillment==='delivered'?'COMPLETED':carrierParcelStatusKey({itemStatus:status,isBackward:direction});return carrierStatusLabels[key]?l(carrierStatusLabels[key]!):key}
async function checkTracking(refresh=true){
 const candidate=exactTracking.value,n=revision,workspace=activeAccount.value?.id
 if(!canAssociate.value||busy.value||saving.value||!/^\d{8,30}$/.test(candidate))return
 problem.value='';preview.value=undefined;confirmed.value=false;busy.value=true
 try{if(refresh)await $fetch(base.value+'/anousith/selected-tracking',{method:'POST',body:{tracking:candidate},headers:headers(),retry:0});const p=await $fetch<Child>(base.value+'/anousith/redispatch-preview',{query:{tracking:candidate},headers:headers(),retry:0})
 if(n===revision&&workspace===activeAccount.value?.id&&candidate===exactTracking.value){preview.value=p;const possible=(order.value?.items||[]).filter(i=>available(i)>0);if(possible.length===1&&possible[0]&&available(possible[0])===1)quantities.value={[possible[0].id]:1}}
 }catch{if(n===revision)problem.value=l({lo:'ບໍ່ພົບ Tracking ໃໝ່ທີ່ໃຊ້ໄດ້. ດຶງປະຫວັດ Anousith ໃໝ່ ຫຼື ກວດບິນເດີມ.',th:'ไม่พบ Tracking ใหม่ที่ใช้ได้ ดึงประวัติ Anousith ล่าสุดหรือตรวจบิลเดิม',en:'New tracking is not eligible. Refresh carrier history or check the original handoff.'})}
 finally{busy.value=false}
}
async function checkRoute(candidate:string,refresh=true){
 const n=revision,workspace=activeAccount.value?.id
 if(!canAssociate.value||routeBusy.value||!candidate)return
 mode.value='route';routeTarget.value=candidate;routeBusy.value=true;routeEvidence.value=undefined;routeConfirm.value=false;problem.value=''
 try{if(refresh)await $fetch(base.value+'/anousith/selected-tracking',{method:'POST',body:{tracking:candidate},headers:headers(),retry:0})
 const p=await $fetch<RouteEvidence>(base.value+'/anousith/route-sync',{query:{tracking:candidate},headers:headers(),retry:0})
 if(n===revision&&workspace===activeAccount.value?.id)routeEvidence.value=p
 }catch{if(n===revision)problem.value=l({lo:'ດຶງສາຂາບໍ່ໄດ້. ກວດປະຫວັດບິນຈິງ.',th:'ดึงสาขาไม่ได้ ตรวจประวัติบิลจริง',en:'Route not verified. Refresh carrier history.'})}
 finally{routeBusy.value=false}
}
async function saveRoute(){
 const p=routeEvidence.value,workspace=activeAccount.value?.id,n=revision
 if(!p?.changed||!routeConfirm.value||routeBusy.value||!canAssociate.value)return
 routeBusy.value=true;problem.value=''
 try{await $fetch(base.value+'/anousith/route-sync',{method:'POST',body:{tracking:p.tracking,observedAt:p.observedAt,confirmed:true},headers:headers(),retry:0})
 if(n!==revision||workspace!==activeAccount.value?.id)return
 routeEvidence.value=undefined;routeConfirm.value=false;done.value=l({lo:'Sync ສາຂາຈາກໃບຝາກຈິງແລ້ວ',th:'Sync สาขาจากใบฝากจริงแล้ว',en:'Carrier route synced'});await router.replace({query:{order:id.value,mode:'route'}});await load()
 }catch{if(n===revision)problem.value=l({lo:'Sync ບໍ່ສຳເລັດ · ດຶງຂໍ້ມູນໃໝ່',th:'Sync ไม่สำเร็จ ดึงข้อมูลใหม่',en:'Sync failed. Refresh evidence.'})}
 finally{routeBusy.value=false}
}
async function save(){
 if(!ready.value||!canAssociate.value)return
 const n=revision,workspace=activeAccount.value?.id,request={tracking:exactTracking.value,confirmed:true,observedAt:preview.value!.observedAt,items:chosen.value.map(({orderItemId,quantity})=>({orderItemId,quantity}))}
 saving.value=true;problem.value=''
 try{const result=await $fetch<Child>(base.value+'/anousith/redispatch',{method:'POST',headers:headers(),body:request,retry:0})
 if(n!==revision||workspace!==activeAccount.value?.id)return
 children.value=[...children.value.filter(c=>c.id!==result.id),result];tracking.value='';preview.value=undefined;quantities.value={};confirmed.value=false;void router.replace({query:{order:id.value}});done.value=l({lo:'ບັນທຶກ Tracking ສົ່ງໃໝ່ແລ້ວ',th:'บันทึก Tracking ส่งใหม่แล้ว',en:'Replacement tracking recorded'})
 }catch{if(n===revision)problem.value=l({lo:'ບັນທຶກບໍ່ໄດ້. ກວດ Tracking, ຈຳນວນ ແລະ ຂອງທີ່ຮັບຄືນແລ້ວ.',th:'บันทึกไม่ได้ ตรวจ Tracking จำนวน และสินค้าที่รับคืนแล้ว',en:'Could not record. Check tracking, quantities, and previously inspected returns.'})}
 finally{saving.value=false}
}
</script>
<template>
 <main class="redispatch-page">
  <AppPageHeader :title="l({lo:'Sync ໃບຝາກຂົນສົ່ງ',th:'Sync ใบฝากขนส่ง',en:'Sync carrier bills'})"><AppBackButton/></AppPageHeader>
  <v-skeleton-loader v-if="loading" type="article"/>
  <p v-if="problem" class="problem" role="alert">{{problem}} <NuxtLink :to="historyLink">{{l({lo:'ເບິ່ງໃບຝາກຈິງ',th:'ดูใบฝากจริง',en:'View carrier bills'})}}</NuxtLink></p>
  <p v-if="done" class="done" role="status"><v-icon icon="mdi-check-circle-outline" size="20"/> {{done}}</p>
  <template v-if="order">
   <section class="surface original">
    <div class="section-heading"><div><small>{{l({lo:'ບິນເດີມ',th:'บิลต้นทาง',en:'Original parcel'})}} · Anousith</small><h2 class="tracking">{{order.deliveryTracking}}</h2></div><span class="state-label">{{statusText(carrierStatusKey(order)||'COMPLETION_REVIEW',undefined,order.fulfillmentStatus)}}</span></div>
    <p class="muted">{{order.orderNumber}} · {{order.customerName}}</p>
    <div class="original-route"><v-icon icon="mdi-map-marker-outline" size="20"/><div><strong>{{order.carrierCurrentBranch||order.branchName||'—'}}</strong><small v-if="order.carrierCurrentBranch">{{l({lo:'ເດີມ',th:'เดิม',en:'Original'})}}: {{order.branchName}}</small></div></div>
    <div class="allocation-heading"><strong>{{l({lo:'ສິນຄ້າໃນບິນເດີມ',th:'สินค้าในบิลเดิม',en:'Original items'})}}</strong><span>{{allocatedUnits}} / {{originalUnits}} {{l({lo:'ແບ່ງແລ້ວ',th:'แบ่งแล้ว',en:'allocated'})}}</span></div>
    <v-progress-linear :model-value="allocationPercent" color="primary" rounded height="6" aria-label="Allocated original items"/>
    <div v-for="item in order.items" :key="item.id" class="allocation-summary"><div><strong>{{item.productName}}</strong><small>{{[item.color,item.size].filter(Boolean).join(' · ')}}</small></div><span>{{used(item.id)}} / {{item.quantity}}</span></div>
    <div class="allocation-footer"><span>{{children.length}} {{l({lo:'ບິນລູກ',th:'บิลลูก',en:'child bills'})}}</span><strong>{{unlinkedUnits}} {{l({lo:'ອັນຍັງບໍ່ເຊື່ອມ',th:'ชิ้นยังไม่ผูก',en:'units unlinked'})}}</strong></div>
    <div v-if="order.isCod" class="funding-row"><v-icon icon="mdi-cash-check" size="20"/><div><strong>{{order.codMerchantAdvanceLak?l({lo:'ຮ້ານຈ່າຍ COD ເອງ',th:'ร้านจ่าย COD เอง',en:'Merchant-funded COD'}):l({lo:'COD ບິນເດີມ',th:'COD บิลเดิม',en:'Original COD'})}}</strong><small>{{money(order.codMerchantAdvanceLak||order.codAmount)}}</small></div><NuxtLink v-if="canAssociate&&!order.codRecordedGrossLak&&['ORIGIN_BRANCH_RECEIVED_FORWARD','TRANSIT_TO_DEST_BRANCH','DEST_BRANCH_RECEIVED_FORWARD','DEST_BRANCH_RECEIVED_BACKWARD','TRANSIT_TO_ORIGIN_BRANCH','ORIGIN_BRANCH_RECEIVED_BACKWARD','COMPLETED'].includes(order.carrierTrackingStatus||'')" :to="{path:'/orders/cod-remittances',query:{view:'advance',order:order.id}}">{{order.codMerchantAdvanceLak?l({lo:'ເບິ່ງ',th:'ดู',en:'View'}):l({lo:'ຮ້ານຈ່າຍເອງ?',th:'ร้านจ่ายเอง?',en:'Shop paid?'})}} <v-icon icon="mdi-chevron-right" size="18"/></NuxtLink></div>
   </section>
   <AppWorkflowTabs v-if="canAssociate" v-model="mode" :items="modeItems" :label="l({lo:'ເລືອກວຽກ',th:'เลือกงาน',en:'Choose action'})" :disabled="saving||busy||routeBusy"/>
   <section v-if="canAssociate&&mode==='split'" class="surface">
    <div class="section-heading"><div><small>{{l({lo:'ຂັ້ນຕອນ 1',th:'ขั้นตอน 1',en:'Step 1'})}}</small><h2>{{l({lo:'ເລືອກບິນລູກ',th:'เลือกบิลลูก',en:'Select rekeyed or replacement bill'})}}</h2></div></div>
    <p v-if="unlinkedUnits===0" class="done">{{l({lo:'ເຊື່ອມຈຳນວນຄົບແລ້ວ',th:'ผูกจำนวนครบแล้ว',en:'All original units allocated'})}}</p>
    <template v-else>
     <NuxtLink :to="historyLink" class="picker-link primary-picker"><span><v-icon icon="mdi-magnify" size="20"/> {{l({lo:'ເລືອກຈາກໃບຝາກ Anousith',th:'เลือกจากใบฝาก Anousith',en:'Choose carrier bill'})}}</span><v-icon icon="mdi-chevron-right" size="20"/></NuxtLink>
     <details class="paste-details" :open="!!tracking"><summary>{{l({lo:'ຫຼື ວາງ Tracking / Link',th:'หรือวาง Tracking / Link',en:'Or paste tracking / link'})}}</summary><form class="track-form" @submit.prevent="checkTracking(true)"><label>{{l({lo:'ເລກບິນໃໝ່',th:'เลขบิลใหม่',en:'New bill number'})}}<input v-model.trim="tracking" inputmode="text" autocomplete="off" maxlength="500" :disabled="saving" placeholder="826… / https://app.anousith.express/…"></label><v-btn type="submit" color="primary" :loading="busy" :disabled="saving||!exactTracking">{{l({lo:'ກວດບິນ',th:'ตรวจบิล',en:'Check bill'})}}</v-btn></form></details>
    </template>
    <template v-if="preview&&unlinkedUnits>0">
     <div class="preview"><div class="section-heading"><div><small>{{l({lo:'ໃບຝາກລູກທີ່ເລືອກ',th:'ใบฝากลูกที่เลือก',en:'Selected child bill'})}}</small><strong class="tracking">{{preview.tracking}}</strong></div><span class="state-label">{{statusText(preview.status,preview.details?.isBackward)}}</span></div><strong v-if="preview.details?.itemName">{{preview.details.itemName}}</strong><div>{{preview.receiverName}} · {{preview.receiverPhone}}</div><div>{{preview.destinationBranch}}</div><small v-if="preview.destinationAddress">{{preview.destinationAddress}}</small><div v-if="preview.details" class="preview-money"><div><small>COD</small><strong>{{String(preview.details.isCod)==='1'?money(preview.details.itemValueKIP):'—'}}</strong></div><div><small>{{l({lo:'ຄ່າຝາກ',th:'ค่าฝาก',en:'Parcel fee'})}}</small><strong>{{money(preview.details.packagePrice)}}</strong></div></div></div>
     <div class="section-heading allocation-step"><div><small>{{l({lo:'ຂັ້ນຕອນ 2',th:'ขั้นตอน 2',en:'Step 2'})}}</small><h3>{{l({lo:'ແບ່ງສິນຄ້າໃສ່ບິນນີ້',th:'แบ่งสินค้าใส่บิลนี้',en:'Allocate items to this bill'})}}</h3></div><strong>{{selectedUnits}}</strong></div>
     <div v-for="item in order.items" :key="item.id" class="item-row"><div><strong>{{item.productName}}</strong><small>{{[item.color,item.size].filter(Boolean).join(' · ')}} · {{l({lo:'ແບ່ງໄດ້',th:'แบ่งได้',en:'Available'})}} {{available(item)}}</small></div><div class="qty-stepper"><button type="button" :aria-label="'Remove '+item.productName" :disabled="saving||!quantities[item.id]" @click="changeQuantity(item,-1)">−</button><NumericInput v-model.number="quantities[item.id]" min="0" :max="available(item)" step="1" placeholder="0" :disabled="saving||available(item)===0" :aria-label="item.productName"/><button type="button" :aria-label="'Add '+item.productName" :disabled="saving||Number(quantities[item.id]||0)>=available(item)" @click="changeQuantity(item,1)">+</button></div></div>
     <label class="confirm"><input v-model="confirmed" type="checkbox" :disabled="saving">{{l({lo:'ຢືນຢັນວ່າຂົນສົ່ງແບ່ງຈຳນວນນີ້ຈາກບິນເດີມມາໃສ່ບິນລູກແທ້',th:'ยืนยันว่าขนส่งแยกจำนวนนี้จากบิลเดิมมาใส่บิลลูกจริง',en:'I verified these units were moved from the original parcel into this child bill.'})}}</label>
     <v-btn color="primary" block :disabled="!ready" :loading="saving" @click="save">{{l({lo:'ເຊື່ອມບິນລູກ',th:'เชื่อมบิลลูก',en:'Link child bill'})}} · {{selectedUnits}}</v-btn>
    </template>
   </section>
   <section v-if="canAssociate&&mode==='route'" class="surface">
    <h2>{{l({lo:'ປ່ຽນສາຂາ · Tracking ເດີມ',th:'เปลี่ยนสาขา · Tracking เดิม',en:'Change branch · same tracking'})}}</h2>
    <label class="route-label">{{l({lo:'ເລືອກບິນ',th:'เลือกบิล',en:'Select bill'})}}<select v-model="routeTarget" @change="routeEvidence=undefined;routeConfirm=false"><option :value="order.deliveryTracking">{{order.deliveryTracking}} · {{l({lo:'ບິນເດີມ',th:'บิลเดิม',en:'Original'})}}</option><option v-for="c in children" :key="c.id" :value="c.tracking">{{c.tracking}} · {{c.receiverName}}</option></select></label>
    <v-btn color="primary" block :disabled="!routeTarget" :loading="routeBusy" @click="checkRoute(routeTarget)">{{l({lo:'ດຶງສາຂາລ່າສຸດຈາກຂົນສົ່ງ',th:'ดึงสาขาล่าสุดจากขนส่ง',en:'Fetch current carrier branch'})}}</v-btn>
    <div v-if="routeEvidence" class="preview"><strong class="tracking">{{routeEvidence.tracking}}</strong><p class="muted">{{routeEvidence.receiverName}} · {{routeEvidence.receiverPhone}}</p>
     <div class="route-compare"><div><small>{{l({lo:'ເດີມ',th:'เดิม',en:'Before'})}}</small><strong>{{routeEvidence.previousBranch||'—'}}</strong><small>{{routeEvidence.previousAddress}}</small></div><v-icon icon="mdi-arrow-right" size="20"/><div><small>{{l({lo:'ຈາກຂົນສົ່ງຈິງ',th:'จากขนส่งจริง',en:'Actual carrier'})}}</small><strong>{{routeEvidence.destinationBranch}}</strong><small>{{routeEvidence.addressReported?routeEvidence.destinationAddress:l({lo:'ຂົນສົ່ງບໍ່ໄດ້ສົ່ງທີ່ຢູ່',th:'ขนส่งไม่ได้ส่งที่อยู่มา',en:'Carrier address not provided'})}}</small></div></div>
     <p v-if="!routeEvidence.changed" class="done">{{l({lo:'ສາຂາກົງກັນແລ້ວ',th:'สาขาตรงกันแล้ว',en:'Route already matches'})}}</p><template v-else><label class="confirm"><input v-model="routeConfirm" type="checkbox">{{l({lo:'ຢືນຢັນ Sync ສາຂາຈາກບິນຈິງ',th:'ยืนยัน Sync สาขาจากใบฝากจริง',en:'Confirm actual carrier branch'})}}</label><v-btn color="primary" block :disabled="!routeConfirm||routeBusy" :loading="routeBusy" @click="saveRoute">Sync</v-btn></template>
    </div>
   </section>
   <section class="surface lineage"><div class="section-heading"><div><small>{{l({lo:'ຄວາມສຳພັນໃບຝາກ',th:'ความสัมพันธ์ใบฝาก',en:'Bill relationships'})}}</small><h2>{{l({lo:'ບິນລູກ',th:'บิลลูก',en:'Child bills'})}} ({{children.length}})</h2></div></div>
    <div class="lineage-root"><v-icon icon="mdi-package-variant-closed" size="20"/><strong>{{order.deliveryTracking}}</strong><small>{{l({lo:'ບິນເດີມ',th:'บิลเดิม',en:'Original'})}}</small></div>
    <p v-if="!children.length" class="muted empty-lineage">{{l({lo:'ຍັງບໍ່ມີບິນລູກ. ເລືອກໃບຝາກໃໝ່ຈາກຂົນສົ່ງເພື່ອເຊື່ອມ.',th:'ยังไม่มีบิลลูก เลือกใบฝากใหม่จากขนส่งเพื่อเชื่อม',en:'No child bills yet. Choose an actual carrier-issued bill to link.'}) }}</p>
    <article v-for="c in children" :key="c.id" class="history-row"><div class="child-connector"><v-icon icon="mdi-subdirectory-arrow-right" size="20"/></div><div class="child-body"><div class="section-heading"><strong class="tracking">{{c.tracking}}</strong><span class="state-label">{{statusText(c.currentStatus||c.status,c.currentStatus?undefined:c.details?.isBackward,c.currentFulfillment)}}</span></div><strong>{{c.receiverName}} · {{c.receiverPhone}}</strong><small>{{c.currentBranch||c.destinationBranch}}</small><small v-if="c.currentBranch">{{l({lo:'ສາຂາເດີມ',th:'สาขาเดิม',en:'Original branch'})}}: {{c.destinationBranch}}</small><ul class="child-items"><li v-for="i in c.items||[]" :key="i.orderItemId">{{order.items?.find(x=>x.id===i.orderItemId)?.productName||i.orderItemId}} <strong>× {{i.quantity}}</strong></li></ul><small>{{l({lo:'ກວດຂໍ້ມູນ',th:'ตรวจข้อมูล',en:'Checked'})}} · {{new Date(c.lastCheckedAt||c.observedAt).toLocaleString()}}</small><div class="child-actions"><a :href="'https://app.anousith.express/landing/search_tracking/bill_share?tacking_number='+encodeURIComponent(c.tracking)" target="_blank" rel="noopener">{{l({lo:'ໃບຝາກຈິງ',th:'ใบฝากจริง',en:'Official bill'})}}</a><button v-if="canAssociate" type="button" :disabled="routeBusy" @click="checkRoute(c.tracking)">{{l({lo:'ກວດສາຂາ',th:'ตรวจสาขา',en:'Check branch'})}}</button></div></div></article>
   </section>
   <AppCarrierLegCosts v-if="can('analytics:read')&&can('settings:update')" :order-id="order.id" :child-count="children.length"/>
  </template>
 </main>
</template>
<style scoped>
.redispatch-page{max-width:740px;margin:auto;display:grid;gap:16px;padding-bottom:24px;min-width:0}.surface{background:var(--color-surface,#fff);border:1px solid var(--color-border-subtle,#dce2ea);border-radius:12px;padding:16px;min-width:0}.section-heading{display:flex;justify-content:space-between;align-items:flex-start;gap:12px}.section-heading>div{min-width:0}.section-heading small,.muted,.original-route small,.allocation-summary small,.funding-row small,.preview small,.route-compare small,.child-body small{display:block;color:#53647b;font-size:13px;line-height:1.5}.surface h2{font-size:17px;margin:3px 0 10px;line-height:1.4}.surface h3{font-size:15px;margin:3px 0 8px}.tracking{font-variant-numeric:tabular-nums;overflow-wrap:anywhere;font-size:17px;font-weight:700}.state-label{font-size:12px;line-height:1.5;color:#1858a6;background:#edf5ff;padding:4px 8px;border-radius:6px;max-width:45%;text-align:right}.muted{margin:4px 0 12px;overflow-wrap:anywhere}.original-route{display:flex;align-items:center;gap:10px;padding:8px 0 16px;font-size:14px}.allocation-heading,.allocation-footer,.allocation-summary{display:flex;justify-content:space-between;align-items:center;gap:8px;font-size:13px}.allocation-heading{margin-bottom:8px}.allocation-summary{padding:9px 0;border-bottom:1px solid #e7edf3}.allocation-summary>div{min-width:0;overflow-wrap:anywhere}.allocation-summary>span{white-space:nowrap;font-variant-numeric:tabular-nums}.allocation-footer{padding:12px 0;color:#53647b}.funding-row{display:flex;align-items:center;gap:8px;padding:12px 0 0;border-top:1px solid #e7edf3;font-size:13px}.funding-row>div{flex:1;min-width:0}.funding-row a,.child-actions a,.child-actions button{color:#1858a6;text-decoration:none;min-height:44px;display:flex;align-items:center;gap:4px;font-weight:600;font-size:13px}.picker-link{display:flex;justify-content:space-between;align-items:center;min-height:48px;border-radius:8px;padding:8px 12px;color:#1858a6;text-decoration:none;font-size:14px;background:#edf5ff;font-weight:600}.picker-link span{display:flex;align-items:center;gap:8px}.paste-details{margin-top:8px}.paste-details summary{color:#1858a6;font-size:14px;min-height:44px;display:flex;align-items:center;cursor:pointer}.paste-details summary::before{content:'+';margin-right:8px;font-weight:700}.paste-details[open] summary::before{content:'−'}.track-form{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:end;gap:8px}.track-form label,.route-label{display:grid;gap:6px;font-size:13px;margin-bottom:8px}input:not([type=checkbox]),select{min-height:44px;border:1px solid #cbd5e1;border-radius:8px;padding:8px;min-width:0;width:100%;font:inherit;background:var(--color-surface,#fff)}input:focus-visible,select:focus-visible,button:focus-visible,a:focus-visible,summary:focus-visible{outline:2px solid #1858a6;outline-offset:2px}.preview{margin-top:16px;padding:12px;border:1px solid #dce2ea;border-radius:8px;display:grid;gap:6px;font-size:14px;overflow-wrap:anywhere}.preview-money{display:grid;grid-template-columns:1fr 1fr;gap:8px;border-top:1px solid #e7edf3;padding-top:10px}.preview-money strong{display:block}.allocation-step{margin-top:20px}.allocation-step>strong{color:#1858a6;font-size:20px}.item-row{display:grid;grid-template-columns:minmax(0,1fr) 124px;align-items:center;gap:12px;padding:10px 0;border-bottom:1px solid #e4e8ed;font-size:14px}.item-row>div{min-width:0;overflow-wrap:anywhere}.item-row small{display:block;color:#53647b;font-size:12px}.qty-stepper{display:grid;grid-template-columns:40px minmax(0,1fr) 40px;align-items:center}.qty-stepper button{min-height:44px;color:#1858a6;background:#f2f6fb;border:1px solid #dce2ea;border-radius:6px;font-size:20px}.qty-stepper button:disabled{opacity:.45}.qty-stepper input{text-align:center;padding:2px;appearance:textfield}.qty-stepper input::-webkit-inner-spin-button{appearance:none}.confirm{display:flex;align-items:center;gap:10px;padding:12px 0;font-size:14px;line-height:1.5}.confirm input{flex:none;width:20px;height:20px}.route-compare{display:grid;grid-template-columns:minmax(0,1fr) 20px minmax(0,1fr);align-items:center;gap:8px}.route-compare>div{display:grid;gap:4px;overflow-wrap:anywhere}.route-compare>div:last-child{color:#1858a6}.lineage-root{display:flex;align-items:center;gap:8px;background:#f2f6fb;border-radius:8px;padding:12px;font-size:13px}.lineage-root small{margin-left:auto;color:#53647b}.history-row{display:grid;grid-template-columns:24px minmax(0,1fr);gap:8px;margin-top:5px}.child-connector{color:#6b84a3;padding-top:16px}.child-body{border-bottom:1px solid #e7edf3;padding:12px 0;min-width:0;display:grid;gap:5px;font-size:14px;overflow-wrap:anywhere}.child-items{margin:4px 0;padding:0;list-style:none}.child-items li{display:flex;justify-content:space-between;gap:8px;font-size:13px}.child-actions{display:flex;gap:16px;flex-wrap:wrap}.problem,.done{font-size:14px;padding:12px 14px;border-radius:8px;margin:0;line-height:1.5;overflow-wrap:anywhere}.problem{background:#fff0ed;color:#8c251a}.done{background:#edf8ee;color:#27613c}.empty-lineage{padding:12px 0 0;margin-bottom:0}@media(max-width:390px){.surface{padding:12px}.track-form{grid-template-columns:1fr}}
</style>
