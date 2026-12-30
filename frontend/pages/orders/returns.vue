<script setup lang="ts">
import type {ItemsResponse,Order} from '~/types/automation'
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale()
if(!can('orders:read'))throw createError({statusCode:403})
type Line={orderItemId:string;sellable:number;damaged:number;lost:number}
type Inspection={id:string;orderId:string;actorId:string;createdAt:string;note:string;items:Line[]}
const orders=shallowRef<Order[]>([]),inspections=shallowRef<Inspection[]>([])
const chosen=ref(''),search=ref(''),note=ref(''),confirm=ref(false),lines=ref<Line[]>([]),error=ref(''),success=ref(''),busy=ref(false),saving=ref(false)
let requestKey='',revision=0
const base='/api/proxy/api/v1/orders'
const candidates=computed(()=>orders.value.filter(o=>o.fulfillmentStatus==='returned'&&(!search.value||[o.orderNumber,o.deliveryTracking,o.customerPhone].some(x=>String(x||'').includes(search.value)))))
const order=computed(()=>orders.value.find(o=>o.id===chosen.value))
const checked=(id:string)=>inspections.value.flatMap(x=>x.items).filter(x=>x.orderItemId===id).reduce((n,x)=>n+x.sellable+x.damaged+x.lost,0)
const remaining=(id:string)=>Math.max(0,Number(order.value?.items?.find(x=>x.id===id)?.quantity||0)-checked(id))
function select(o:Order){
 if(saving.value)return
 chosen.value=o.id;note.value='';confirm.value=false;requestKey='';success.value='';error.value=''
 lines.value=(o.items||[]).filter(i=>!!i.id&&Number(i.quantity)>checked(i.id!)).map(i=>({orderItemId:i.id!,sellable:0,damaged:0,lost:0}))
}
const valid=computed(()=>!!chosen.value&&can('orders:update')&&!!note.value.trim()&&confirm.value&&lines.value.some(x=>+x.sellable+ +x.damaged+ +x.lost>0)&&lines.value.every(x=>[x.sellable,x.damaged,x.lost].every(n=>Number.isInteger(+n)&&+n>=0)&&+x.sellable+ +x.damaged+ +x.lost<=remaining(x.orderItemId)))
watch([lines,note],()=>{confirm.value=false;requestKey=''},{deep:true})
async function load(){
 const workspace=activeAccount.value?.id
 if(!workspace)return
 const key=++revision;busy.value=true;error.value=''
 try{const headers={'X-Packdee-Workspace':workspace};const [o,i]=await Promise.all([$fetch<ItemsResponse<Order>>(base,{query:{status:'returned'},headers,retry:0}),$fetch<{items:Inspection[]}>(base+'/return-inspections',{headers,retry:0})]);if(key===revision&&workspace===activeAccount.value?.id){orders.value=o.items||[];inspections.value=i.items||[]}}catch{if(key===revision)error.value=l({lo:'ໂຫຼດລາຍການບໍ່ສຳເລັດ',th:'โหลดไม่สำเร็จ',en:'Unable to load returns.'})}finally{if(key===revision)busy.value=false}
}
async function save(){
 const workspace=activeAccount.value?.id
 if(!workspace||!valid.value||saving.value)return
 saving.value=true;error.value=''
 if(!requestKey)requestKey=crypto.randomUUID()
 try{await $fetch(base+'/'+chosen.value+'/return-inspections',{method:'POST',headers:{'X-Packdee-Workspace':workspace},retry:0,body:{requestKey,confirmed:true,note:note.value.trim(),items:lines.value.filter(x=>+x.sellable+ +x.damaged+ +x.lost>0).map(x=>({...x,sellable:+x.sellable,damaged:+x.damaged,lost:+x.lost}))}});if(workspace!==activeAccount.value?.id)return;chosen.value='';lines.value=[];success.value=l({lo:'ກວດຮັບແລ້ວ. Stock ເພີ່ມສະເພາະຈຳນວນທີ່ຂາຍໄດ້.',th:'ตรวจรับแล้ว เพิ่มสต็อกเฉพาะสินค้าที่ขายได้',en:'Inspection recorded; only sellable units returned to available stock.'});await load()}catch{error.value=l({lo:'ບັນທຶກບໍ່ໄດ້. ກວດຈຳນວນ ແລະປະຫວັດ Stock.',th:'บันทึกไม่ได้ ตรวจจำนวนและประวัติสต็อก',en:'Not recorded. Verify quantities and stock history.'})}finally{saving.value=false}
}
watch(()=>activeAccount.value?.id,()=>{revision++;orders.value=[];inspections.value=[];chosen.value='';lines.value=[];note.value='';confirm.value=false;success.value='';requestKey='';void load()})
onMounted(()=>void load())
</script>
<template>
 <section class="returns">
  <AppPageHeader :title="l({lo:'ຮັບສິນຄ້າຕີກັບ',th:'รับสินค้าตีกลับ',en:'Return receiving'})"><v-btn variant="text" prepend-icon="mdi-arrow-left" to="/orders">{{l({lo:'ອໍເດີ',th:'ออเดอร์',en:'Orders'})}}</v-btn></AppPageHeader>
  <div class="sheet"><h2>{{l({lo:'Order ທີ່ຕີກັບ',th:'ออเดอร์ตีกลับ',en:'Returned orders'})}}</h2><p class="muted">{{l({lo:'ຮອດສາຂາຕົ້ນທາງບໍ່ແມ່ນຮັບເຂົ້າສາງ. ຕ້ອງກວດຂອງແທ້ກ່ອນປັບ Stock.',th:'ถึงสาขาต้นทางไม่เท่ากับรับเข้าคลัง ตรวจสินค้าจริงก่อนปรับสต็อก',en:'Carrier arrival is not warehouse receipt. Inspect actual goods before restoring available stock.'})}}</p>
   <label>{{l({lo:'ຄົ້ນຫາ Order / Tracking',th:'ค้นหาออเดอร์ / Tracking',en:'Search order / tracking'})}}<input v-model="search" type="search"></label>
   <button v-for="o in candidates" :key="o.id" class="pick" :class="{active:chosen===o.id}" :disabled="saving" @click="select(o)"><span><strong>{{o.orderNumber}}</strong><small>{{o.customerName}} · {{o.deliveryTracking||'—'}}</small></span><v-icon icon="mdi-chevron-right"/></button>
   <p v-if="!busy&&!candidates.length" class="muted">{{l({lo:'ບໍ່ມີລາຍການຕີກັບ',th:'ไม่มีรายการตีกลับ',en:'No returned orders.'})}}</p>
  </div>
  <div v-if="order" class="sheet"><h2>{{order.orderNumber}}</h2>
   <form @submit.prevent="save">
    <div v-for="line in lines" :key="line.orderItemId" class="line"><strong>{{order.items?.find(i=>i.id===line.orderItemId)?.productName}} · {{order.items?.find(i=>i.id===line.orderItemId)?.color}} / {{order.items?.find(i=>i.id===line.orderItemId)?.size}}</strong><small class="muted">{{l({lo:'ຍັງບໍ່ກວດ',th:'ยังไม่ตรวจ',en:'Remaining'})}} {{remaining(line.orderItemId)}}</small><div class="fields"><label>{{l({lo:'ຂາຍໄດ້',th:'ขายได้',en:'Sellable'})}}<input v-model.number="line.sellable" type="number" min="0" step="1"></label><label>{{l({lo:'ເສຍຫາຍ',th:'เสียหาย',en:'Damaged'})}}<input v-model.number="line.damaged" type="number" min="0" step="1"></label><label>{{l({lo:'ຂາດ/ຫາຍ',th:'ขาด/สูญหาย',en:'Lost'})}}<input v-model.number="line.lost" type="number" min="0" step="1"></label></div></div>
    <label>{{l({lo:'ໝາຍເຫດການກວດຮັບ',th:'หมายเหตุตรวจรับ',en:'Inspection note'})}}<textarea v-model="note" maxlength="1000" required></textarea></label>
    <label class="confirm"><input v-model="confirm" type="checkbox">{{l({lo:'ກວດສິນຄ້າຕົວຈິງແລ້ວ, ເພີ່ມ Stock ສະເພາະຂອງຂາຍໄດ້.',th:'ตรวจสินค้าจริงแล้ว เพิ่มสต็อกเฉพาะของที่ขายได้',en:'Physical goods inspected. Restore only sellable units.'})}}</label>
    <v-btn color="primary" type="submit" :loading="saving" :disabled="!valid||saving">{{l({lo:'ບັນທຶກການກວດຮັບ',th:'บันทึกตรวจรับ',en:'Record inspection'})}}</v-btn>
   </form>
  </div>
  <div v-if="error||success" class="sheet" role="status">{{error||success}}</div>
  <div class="sheet"><h2>{{l({lo:'ປະຫວັດຮັບຄືນ',th:'ประวัติรับคืน',en:'Inspection history'})}}</h2><div v-for="i in inspections" :key="i.id" class="line"><strong>{{orders.find(o=>o.id===i.orderId)?.orderNumber||i.orderId}}</strong><p class="muted">{{new Date(i.createdAt).toLocaleString()}} · {{i.note}}</p><span>{{l({lo:'ຂາຍໄດ້ / ເສຍ / ຫາຍ',th:'ขายได้ / เสีย / หาย',en:'Sellable / damaged / lost'})}}: {{i.items.reduce((n,x)=>n+x.sellable,0)}} / {{i.items.reduce((n,x)=>n+x.damaged,0)}} / {{i.items.reduce((n,x)=>n+x.lost,0)}}</span></div></div>
 </section>
</template>
<style scoped>
.returns{max-width:1050px;margin:auto;display:grid;gap:16px;padding-bottom:24px}.sheet{background:#fff;padding:16px;border:1px solid #dce2ea;border-radius:12px;min-width:0}.sheet h2{font-size:17px;margin:0 0 12px}.muted{font-size:13px;color:#5c6878;line-height:1.6}label{display:grid;gap:5px;font-size:14px;min-width:0;margin:10px 0}input:not([type=checkbox]),textarea{width:100%;min-width:0;min-height:44px;border:1px solid #cbd5e1;border-radius:8px;padding:8px;font:inherit;background:#fff}input:focus,textarea:focus{outline:2px solid #0064e0}.pick{display:flex;width:100%;align-items:center;justify-content:space-between;gap:12px;padding:12px 0;border-bottom:1px solid #e4e8ed;text-align:left;min-height:52px;font:inherit;color:inherit}.pick span{display:grid;gap:4px}.pick small{font-size:12px;color:#5c6878}.pick.active{color:#0064e0}.line{padding:12px 0;border-bottom:1px solid #e4e8ed;display:grid;gap:6px}.fields{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px}.confirm{display:flex;gap:10px;align-items:center;min-height:44px}.confirm input{width:20px;height:20px;flex-shrink:0}@media(max-width:639px){.sheet{padding:12px}.fields{gap:6px}}
</style>
