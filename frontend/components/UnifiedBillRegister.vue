<script setup lang="ts">
import {businessDateKey,formatBusinessDateTime} from '~/utils/business-time'
import {carrierStatusLabels} from '~/utils/carrier-status'
import {billSearch,unifiedBills,type CarrierBill,type CODBill,type BillRow} from '~/utils/unified-bills'
import {customerNotice} from '~/utils/customer-notice'
import type {Order} from '~/types/automation'
const props=defineProps<{orders:Order[];orderPending:boolean;orderError:boolean;orderStatus:(o:Order)=>string|undefined;paymentStatus:(o:Order)=>string|undefined}>()
const emit=defineEmits<{openOrder:[order:Order];refreshOrders:[]}>()
const {can,activeAccount}=useAuth(),{l}=useLocale()
const t=(lo:string,th:string,en:string)=>l({lo,th,en})
const allowedCarrier=computed(()=>can('settings:update')&&can('orders:read'))
const allowedCOD=computed(()=>can('analytics:read')&&can('settings:update'))
const today=businessDateKey(),from=ref(today.slice(0,8)+'01'),through=ref(today)
const appliedFrom=ref(from.value),appliedThrough=ref(through.value)
const parcels=shallowRef<CarrierBill[]>([]),batches=shallowRef<CODBill[]>([]),carrierIssue=ref(false),codIssue=ref(false),partial=ref(false),busy=ref(false),loaded=ref(false),fetchedAt=ref('')
const search=ref(''),kind=ref('all'),carrier=ref('all'),limit=ref(50)
let revision=0
const dateValid=computed(()=>!!from.value&&!!through.value&&through.value<=today&&Date.parse(through.value)>=Date.parse(from.value)&&(Date.parse(through.value)-Date.parse(from.value))/86400000<=30)
async function load(refresh=false){
 const workspace=activeAccount.value?.id;if(!workspace||!dateValid.value||busy.value)return
 const key=++revision;busy.value=true;loaded.value=false;carrierIssue.value=false;codIssue.value=false;partial.value=false;fetchedAt.value='';parcels.value=[];batches.value=[]
 const start=from.value,end=through.value;appliedFrom.value=start;appliedThrough.value=end;limit.value=50
 const headers={'X-Packdee-Workspace':workspace}
 const results=await Promise.allSettled([
  allowedCarrier.value?$fetch<{rows:CarrierBill[];partial?:boolean;fetchedAt?:string}>('/api/anousith/inbox',{query:{from:start,through:end,refresh:refresh?'1':'0'},headers,retry:0}):Promise.resolve(null),
  allowedCOD.value?$fetch<{items:CODBill[]}>('/api/proxy/api/v1/orders/cod-remittances',{headers,retry:0}):Promise.resolve(null)
 ])
 if(key!==revision||workspace!==activeAccount.value?.id)return
 const p=results[0]!,c=results[1]!
 if(p.status==='fulfilled'&&p.value){parcels.value=p.value.rows||[];partial.value=!!p.value.partial;fetchedAt.value=p.value.fetchedAt||''}else if(p.status==='rejected')carrierIssue.value=true
 if(c.status==='fulfilled'&&c.value)batches.value=c.value.items||[];else if(c.status==='rejected')codIssue.value=true
 loaded.value=true;busy.value=false
}
onMounted(()=>void load())
watch(()=>activeAccount.value?.id,()=>{revision++;busy.value=false;loaded.value=false;parcels.value=[];batches.value=[];void load()})
onBeforeUnmount(()=>{revision++})
watch([kind,search,carrier],()=>{limit.value=50})
const inRange=(d:string)=>{const day=businessDateKey(d);return !!day&&day>=appliedFrom.value&&day<=appliedThrough.value}
const scopedOrders=computed(()=>props.orders.filter(o=>o.accountId===activeAccount.value?.id))
const rows=computed(()=>unifiedBills(props.orderError?[]:scopedOrders.value.filter(o=>inRange(o.createdAt)),allowedCarrier.value?parcels.value:[],allowedCOD.value?batches.value.filter(b=>inRange(b.transferredAt)):[]))
const rowCarrier=(r:BillRow)=>r.kind==='order'?r.order.deliveryCourier||'':r.kind==='parcel'?'Anousith Express':r.batch.provider
const carriers=computed(()=>[...new Set(rows.value.map(rowCarrier).filter(Boolean))].sort())
const filtered=computed(()=>rows.value.filter(r=>(kind.value==='all'||kind.value===r.kind)&&(carrier.value==='all'||rowCarrier(r)===carrier.value)&&billSearch(r,search.value)))
const visible=computed(()=>filtered.value.slice(0,limit.value))
const money=(v:number|null|undefined,currency='LAK')=>typeof v==='number'&&Number.isFinite(v)?v.toLocaleString('en-US')+' '+currency:'—'
const typeLabel=(type:string)=>type==='order'?t('ໃບຂາຍ','ใบขาย','Sales order'):type==='parcel'?t('ໃບຝາກ','ใบฝาก','Carrier bill'):t('ໃບຮັບເງິນ COD','ใบรับเงิน COD','COD receipt')
const parcelSource=(p:CarrierBill)=>p.billSource==='packdee_booked'?t('ສ້າງຈາກ Packdee','สร้างจาก Packdee','Packdee booked'):p.billSource==='carrier_imported'?t('ນຳເຂົ້າແລ້ວ','นำเข้าแล้ว','Imported'):p.linkedOrderId?t('ເຊື່ອມແລ້ວ','เชื่อมแล้ว','Linked'):t('ຍັງບໍ່ເຊື່ອມ','ยังไม่เชื่อม','Unlinked')
const parcelStatus=(p:CarrierBill)=>{const key=p.itemStatus==='COMPLETED'&&p.isBackward===1?'RETURN_COMPLETED':p.itemStatus||'';return carrierStatusLabels[key]?l(carrierStatusLabels[key]):key||t('ບໍ່ຮູ້','ไม่ทราบ','Unknown')}
const parcelCOD=(p:CarrierBill)=>p.statusOnly||p.requestedOnly?'—':String(p.isCod)==='0'?t('ບໍ່ເກັບ COD','ไม่เก็บ COD','Non-COD'):String(p.isCod)==='1'?[p.itemValueKIP==null?'':money(p.itemValueKIP),p.itemValueTHB?money(p.itemValueTHB,'THB'):'',p.itemValueUSD?money(p.itemValueUSD,'USD'):''].filter(Boolean).join(' · ')||'—':'—'
const linkedPayment=(p:CarrierBill)=>{
 const order=scopedOrders.value.find(o=>o.id===p.linkedOrderId&&o.deliveryCourier==='Anousith Express'&&o.deliveryTracking===p.trackingId&&o.carrierSyncState==='synced')
 return order&&!props.orderError?props.paymentStatus(order):t('ຍັງບໍ່ຢືນຢັນຮັບເງິນ COD','ยังไม่ยืนยันการรับเงิน COD','COD receipt unverified')
}
const sourceLink=(p:CarrierBill)=>({path:'/orders/carrier-inbox',query:{from:appliedFrom.value,through:appliedThrough.value,tracking:p.trackingId}})
</script>
<template>
 <section class="bill-register" data-testid="unified-bill-register">
  <header><h2>{{t('ບິນທັງໝົດ','บิลทั้งหมด','All bills')}}</h2><p>{{t('ໃບຂາຍ, ໃບຝາກ ແລະຍອດຮັບເງິນ COD ຢູ່ນຳກັນ. ບໍ່ລວມຍອດເງິນຊ້ຳ.','รวมใบขาย ใบฝาก และใบรับเงิน COD โดยไม่นับยอดเงินซ้ำ','Sales orders, carrier bills and recorded COD receipts together; amounts are not added across bill types.')}}</p></header>
  <div class="bill-controls">
   <label class="bill-search">{{t('ຄົ້ນຫາບິນ','ค้นหาบิล','Search bills')}}<input v-model="search" type="search" :placeholder="t('ເລກບິນ, Tracking, ເບີໂທ','เลขบิล Tracking เบอร์โทร','Bill, tracking, phone')"/></label>
   <label>{{t('ປະເພດບິນ','ประเภทบิล','Bill type')}}<select v-model="kind"><option value="all">{{t('ທັງໝົດ','ทั้งหมด','All')}}</option><option value="order">{{typeLabel('order')}}</option><option v-if="allowedCarrier" value="parcel">{{typeLabel('parcel')}}</option><option v-if="allowedCOD" value="cod">{{typeLabel('cod')}}</option></select></label>
   <label>{{t('ຂົນສົ່ງ','ขนส่ง','Carrier')}}<select v-model="carrier"><option value="all">{{t('ທັງໝົດ','ทั้งหมด','All')}}</option><option v-for="c in carriers" :key="c" :value="c">{{c}}</option></select></label>
   <details class="bill-period"><summary><v-icon icon="mdi-calendar-range" size="18"/> {{appliedFrom}} – {{appliedThrough}} <v-icon icon="mdi-chevron-down" size="18"/></summary>
    <div class="bill-date-controls">
   <label>{{t('ຈາກວັນທີ','ตั้งแต่','From')}}<input v-model="from" type="date" :max="today"/></label>
   <label>{{t('ເຖິງວັນທີ','ถึง','Through')}}<input v-model="through" type="date" :min="from" :max="today"/></label>
   <button type="button" :disabled="busy||!dateValid" @click="emit('refreshOrders');load(true)">{{t('ໂຫຼດບິນ','โหลดบิล','Load bills')}}</button>
   <p v-if="!dateValid" class="bill-message" role="alert">{{t('ເລືອກຊ່ວງບໍ່ເກີນ 31 ວັນ','เลือกช่วงไม่เกิน 31 วัน','Choose up to 31 days.')}}</p>
    </div>
   </details>
  </div>
  <p class="bill-message" aria-live="polite">{{filtered.length}} {{t('ລາຍການບິນ','รายการบิล','bill records')}}<template v-if="busy||orderPending"> · {{t('ກຳລັງໂຫຼດ…','กำลังโหลด…','Loading…')}}</template><template v-if="fetchedAt"> · Anousith {{formatBusinessDateTime(fetchedAt)}}</template></p>
  <p v-if="carrierIssue||partial" role="alert" class="bill-warning">{{t('ຂໍ້ມູນ Anousith ຍັງບໍ່ຄົບ. ກວດການເຊື່ອມຕໍ່ ຫຼືໂຫຼດໃໝ່.','ข้อมูล Anousith ยังไม่ครบ ตรวจการเชื่อมต่อหรือโหลดใหม่','Anousith data is incomplete. Check the connection or reload.')}}</p>
  <p v-if="codIssue||orderError" role="alert" class="bill-warning">{{t('ຂໍ້ມູນ Packdee ບາງສ່ວນໂຫຼດບໍ່ໄດ້','ข้อมูล Packdee บางส่วนโหลดไม่ได้','Some Packdee records could not be loaded.')}}</p>
  <p v-if="!allowedCarrier||!allowedCOD" class="bill-message">{{t('ສະແດງສະເພາະບິນຕາມສິດຂອງເຈົ້າ','แสดงเฉพาะบิลที่คุณมีสิทธิ์ดู','Showing bill types you have access to.')}}</p>
  <div class="bill-list">
   <article v-for="r in visible" :key="r.key" class="bill-row" :data-kind="r.kind">
    <div class="bill-main"><span class="bill-type">{{typeLabel(r.kind)}}</span>
     <template v-if="r.kind==='order'"><strong>{{r.order.orderNumber}}</strong><span>{{r.order.customerName||'—'}} · {{r.order.origin==='pos'?'POS':r.order.origin==='carrier_import'?t('ນຳເຂົ້າຈາກຂົນສົ່ງ','นำเข้าจากขนส่ง','Carrier import'):'Packdee'}}</span><small v-if="r.order.deliveryTracking">Tracking: {{r.order.deliveryTracking}}</small></template>
     <template v-else-if="r.kind==='parcel'"><strong>{{r.parcel.trackingId||r.parcel._id}}</strong><span>{{r.parcel.receiverName||'—'}} · Anousith Express</span><small>{{parcelSource(r.parcel)}}<template v-if="r.parcel.linkedOrderNumber"> · {{r.parcel.linkedOrderNumber}}</template></small></template>
     <template v-else><strong>{{r.batch.reference}}</strong><span>{{r.batch.provider}} · {{r.batch.lines?.length||0}} Order</span></template>
     <small>{{formatBusinessDateTime(r.date)}}</small>
    </div>
    <div class="bill-value">
     <template v-if="r.kind==='order'"><small>{{t('ຍອດຂາຍ','ยอดขาย','Sale total')}}</small><strong>{{money(r.order.totalAmount,r.order.currency)}}</strong><span>{{orderStatus(r.order)}} · {{paymentStatus(r.order)}}</span><span v-if="r.order.carrierBillNoticeState">{{t('ຂໍ້ຄວາມໃບຝາກ','ข้อความใบฝาก','Bill message')}}: {{l(customerNotice(r.order.carrierBillNoticeState).label)}}</span></template>
     <template v-else-if="r.kind==='parcel'"><small>{{t('COD ຕາມບິນ','COD ตามบิล','Carrier COD amount')}}</small><strong>{{parcelCOD(r.parcel)}}</strong><span>{{parcelStatus(r.parcel)}}</span><span v-if="String(r.parcel.isCod)==='1'&&!r.parcel.statusOnly&&!r.parcel.requestedOnly">{{linkedPayment(r.parcel)}}</span><small v-if="r.parcel.packagePrice!=null&&!r.parcel.statusOnly&&!r.parcel.requestedOnly">{{t('ຄ່າບໍລິການ','ค่าบริการ','Carrier service fee')}}: {{money(r.parcel.packagePrice)}}</small></template>
     <template v-else><small>{{t('ເງິນຮັບບັນທຶກແລ້ວ','เงินรับที่บันทึกแล้ว','Recorded net receipt')}}</small><strong>{{money(r.batch.netLak)}}</strong><span>{{t('ຍອດລວມ','ยอดรวม','Gross')}} {{money(r.batch.grossLak)}} · {{t('ຫັກ','หัก','Deductions')}} {{money(r.batch.freightLak+r.batch.feeLak)}}</span></template>
    </div>
    <button v-if="r.kind==='order'" type="button" class="bill-action" @click="emit('openOrder',r.order)">{{t('ລາຍລະອຽດ','รายละเอียด','Details')}} <v-icon icon="mdi-chevron-right" size="18"/></button>
    <NuxtLink v-else-if="r.kind==='parcel'" class="bill-action" :to="sourceLink(r.parcel)">{{t('ລາຍລະອຽດ','รายละเอียด','Details')}} <v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
    <NuxtLink v-else class="bill-action" :to="{path:'/orders/cod-remittances',query:{view:'recorded',batch:r.batch.id}}">{{t('ລາຍລະອຽດ','รายละเอียด','Details')}} <v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
   </article>
  </div>
  <p v-if="loaded&&!busy&&!orderPending&&!visible.length" class="bill-message">{{t('ບໍ່ພົບບິນໃນຕົວກອງນີ້','ไม่พบบิลในตัวกรองนี้','No matching bills.')}}</p>
  <button v-if="visible.length<filtered.length" type="button" class="bill-action" @click="limit+=50">{{t('ເບິ່ງເພີ່ມ','ดูเพิ่มเติม','Show more')}} ({{visible.length}} / {{filtered.length}})</button>
 </section>
</template>
<style scoped>
.bill-register{display:grid;gap:12px;min-width:0}.bill-register h2{font-size:20px;font-weight:650;margin:0}.bill-register p{margin:0;line-height:1.6;font-size:13px;color:var(--color-text-secondary)}.bill-controls{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:10px;padding:14px;background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:12px}.bill-controls label{display:grid;gap:4px;font-size:13px;min-width:0}.bill-controls :is(input,select){font:inherit;color:inherit;min-height:44px;min-width:0;width:100%;border:1px solid var(--color-border);border-radius:8px;padding:8px;background:var(--color-surface)}.bill-controls button{align-self:end;min-height:44px;background:var(--color-primary-soft);color:var(--color-primary);font-weight:600;border-radius:8px}.bill-controls button:disabled{opacity:.5}.bill-controls .bill-message{grid-column:1/-1}.bill-period{grid-column:1/-1;min-width:0}.bill-period summary{display:flex;align-items:center;justify-content:space-between;list-style:none;cursor:pointer;min-height:44px;padding:0 8px;color:var(--color-text-secondary);font-size:13px;border:1px solid var(--color-border-subtle);border-radius:8px}.bill-period summary::-webkit-details-marker{display:none}.bill-period summary:focus-visible{outline:2px solid var(--color-primary)}.bill-date-controls{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px;padding-top:8px}.bill-date-controls button{padding:8px}.bill-warning{color:#914b12!important}.bill-list{background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:12px;overflow:hidden}.bill-row{display:grid;grid-template-columns:minmax(0,1.3fr) minmax(0,1fr) auto;gap:12px;padding:14px;align-items:center;border-bottom:1px solid var(--color-border-subtle)}.bill-row:last-child{border:0}.bill-main,.bill-value{display:grid;gap:4px;min-width:0;overflow-wrap:anywhere;font-size:14px}.bill-type{font-size:13px;color:var(--color-primary);font-weight:600}.bill-main small,.bill-value small,.bill-value span{font-size:13px;color:var(--color-text-secondary)}.bill-value strong{font-variant-numeric:tabular-nums}.bill-action{color:var(--color-primary);display:inline-flex;align-items:center;justify-content:center;min-height:44px;font-size:13px;font-weight:600;gap:4px;text-decoration:none}.bill-action:focus-visible,.bill-controls :is(button,input,select):focus-visible{outline:2px solid var(--color-primary);outline-offset:2px}@media(max-width:650px){.bill-controls{grid-template-columns:repeat(2,minmax(0,1fr));padding:12px}.bill-search{grid-column:1/-1}.bill-date-controls{grid-template-columns:repeat(2,minmax(0,1fr))}.bill-date-controls>button{grid-column:1/-1}.bill-row{grid-template-columns:minmax(0,1fr) minmax(0,1fr);padding:12px;align-items:start;gap:8px}.bill-row .bill-action{grid-column:1/-1;justify-self:end}.bill-value{text-align:right}}
</style>
