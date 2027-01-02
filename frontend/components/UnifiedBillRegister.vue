<script setup lang="ts">
import {businessDateKey,formatBusinessDateTime} from '~/utils/business-time'
import {carrierStatusLabels} from '~/utils/carrier-status'
import {billSearch,unifiedBills,billStage,billStageMatches,isCurrentCarrierBill,carrierParcelStatusKey,unifiedVisibleBill,salesHistoryOrders,linkedCarrierOrder,carrierHandoffRows,carrierReceiptState,type BillStage,type CarrierBill,type CODBill,type BillRow} from '~/utils/unified-bills'
import {openParcelLabels,closeParcelLabels,uniqueLabels,eligibleCarrierLabel,validCarrierTracking,carrierLabelPackingItems,type ParcelLabel} from '~/utils/parcel-label'
import type {Order} from '~/types/automation'
const BillLink=resolveComponent('NuxtLink')
const props=defineProps<{posOnly?:boolean;orders:Order[];orderPending:boolean;orderError:boolean;orderStatus:(o:Order)=>string|undefined;paymentStatus:(o:Order)=>string|undefined;canPrintOrder:(o:Order)=>boolean;orderLabel:(o:Order)=>ParcelLabel}>()
const emit=defineEmits<{openOrder:[order:Order];refreshOrders:[]}>()
const {can,activeAccount}=useAuth(),{l}=useLocale()
const t=(lo:string,th:string,en:string)=>l({lo,th,en})
const allowedCarrier=computed(()=>!props.posOnly&&can('settings:update')&&can('orders:read'))
const allowedCOD=computed(()=>!props.posOnly&&can('analytics:read')&&can('settings:update'))
const today=businessDateKey(),from=ref(new Date(Date.parse(today)-30*86400000).toISOString().slice(0,10)),through=ref(today)
const appliedFrom=ref(from.value),appliedThrough=ref(through.value)
const parcels=shallowRef<CarrierBill[]>([]),batches=shallowRef<CODBill[]>([]),carrierIssue=ref(false),codIssue=ref(false),partial=ref(false),busy=ref(false),loaded=ref(false),fetchedAt=ref('')
const scope=ref<'activity'|'history'>('activity'),draftScope=ref<'activity'|'history'>('activity'),receivedDay=ref(''),handoffDay=ref(today),handoffBasis=ref<'issued'|'handoff'>('issued'),handoffOpen=ref(false),filtersOpen=ref(false),handoffFilter=ref('all')
const search=ref(''),kind=ref(props.posOnly?'order':'all'),carrier=ref('all'),stage=ref<BillStage>('all'),limit=ref(50),detail=ref<CarrierBill|null>(null)
// Preserve the user's list context, not selected parcels or payment actions.
useListViewMemory(props.posOnly?'pos-receipts':'unified-bills-actual-carrier',()=>({search:search.value,kind:kind.value,carrier:carrier.value,stage:stage.value,from:appliedFrom.value,through:appliedThrough.value,today}),state=>{
 search.value=state.search;kind.value=state.kind;carrier.value=state.carrier;stage.value=state.stage
 from.value=state.from;through.value=state.through===state.today?today:state.through
 if(!dateValid.value){from.value=new Date(Date.parse(today)-30*86400000).toISOString().slice(0,10);through.value=today}
},['view'])
const stageOptions=computed(()=>[{value:'all',label:t('ທັງໝົດ','ทั้งหมด','All')},{value:'waiting',label:t('ລໍສາຂາຮັບ','รอสาขารับ','Awaiting branch')},{value:'accepted',label:t('ສາຂາຮັບແລ້ວ','สาขารับแล้ว','Accepted')},{value:'completed',label:t('ສົ່ງສຳເລັດ','ส่งสำเร็จ','Delivered')},{value:'returned',label:t('ຕີກັບ','ตีกลับ','Returns')},{value:'review',label:t('ລໍກວດ','รอตรวจ','Review')},{value:'other',label:t('ໃບຂາຍ / ອື່ນໆ','ใบขาย / อื่นๆ','Sales / other')} ] as {value:BillStage;label:string}[])
let revision=0
const dateValid=computed(()=>!!from.value&&!!through.value&&through.value<=today&&Date.parse(through.value)>=Date.parse(from.value)&&(Date.parse(through.value)-Date.parse(from.value))/86400000<=30)
async function load(refresh=false){
 const workspace=activeAccount.value?.id;if(!workspace||!dateValid.value||busy.value)return
 const key=++revision;busy.value=true;loaded.value=false;carrierIssue.value=false;codIssue.value=false;partial.value=false;fetchedAt.value='';parcels.value=[];batches.value=[]
 const start=from.value,end=through.value,carrierScope=scope.value;appliedFrom.value=start;appliedThrough.value=end;limit.value=50
 const headers={'X-Packdee-Workspace':workspace}
 const results=await Promise.allSettled([
  allowedCarrier.value?$fetch<{rows:CarrierBill[];partial?:boolean;fetchedAt?:string;from?:string;through?:string}>(carrierScope==='history'?'/api/anousith/history':'/api/anousith/inbox',{query:carrierScope==='history'?{register:'1'}:{from:start,through:end,refresh:'1'},headers,retry:0}):Promise.resolve(null),
  allowedCOD.value?$fetch<{items:CODBill[]}>('/api/proxy/api/v1/orders/cod-remittances',{headers,retry:0}):Promise.resolve(null)
 ])
 if(key!==revision||workspace!==activeAccount.value?.id)return
 const p=results[0]!,c=results[1]!
 if(p.status==='fulfilled'&&p.value){parcels.value=p.value.rows||[];partial.value=!!p.value.partial||!p.value.fetchedAt;fetchedAt.value=p.value.fetchedAt||''}else if(p.status==='rejected')carrierIssue.value=true
 if(c.status==='fulfilled'&&c.value)batches.value=c.value.items||[];else if(c.status==='rejected')codIssue.value=true
 loaded.value=true;busy.value=false
}
onMounted(()=>void load())
watch(()=>activeAccount.value?.id,()=>{revision++;busy.value=false;loaded.value=false;parcels.value=[];batches.value=[];void load()})
onBeforeUnmount(()=>{revision++})
watch([kind,search,carrier,stage],()=>{limit.value=50})
watch(kind,()=>{stage.value='all'})
watch(scope,()=>{draftScope.value=scope.value;receivedDay.value='';stage.value='all';revision++;busy.value=false;void load()})
watch(handoffOpen,open=>{if(open&&scope.value==='history')scope.value='activity';if(open){filtersOpen.value=false;clearSelection()}})
const inRange=(d:string)=>{const day=businessDateKey(d);return !!day&&day>=appliedFrom.value&&day<=appliedThrough.value}
const scopedOrders=computed(()=>salesHistoryOrders(props.orders,activeAccount.value?.id,!!props.posOnly))
const rows=computed(()=>unifiedBills(props.orderError?[]:scopedOrders.value.filter(o=>inRange(o.createdAt)),allowedCarrier.value?(scope.value==='history'?parcels.value:parcels.value.filter(isCurrentCarrierBill)):[],allowedCOD.value?batches.value.filter(b=>inRange(b.transferredAt)):[]))
const rowCarrier=(r:BillRow)=>r.kind==='order'?r.order.deliveryCourier||'':r.kind==='parcel'?'Anousith Express':r.batch.provider
const carriers=computed(()=>[...new Set(rows.value.map(rowCarrier).filter(Boolean))].sort())
const localOrder=(p:CarrierBill)=>linkedCarrierOrder(p,scopedOrders.value)
const localProducts=(p:CarrierBill)=>localOrder(p)?.items||[]
const handoffRows=computed(()=>carrierHandoffRows(scopedOrders.value,scope.value==='activity'?parcels.value:[],handoffDay.value,businessDateKey,handoffBasis.value))
const handoffCounts=computed(()=>Object.fromEntries(['all','confirmed','waiting','unverified'].map(k=>[k,handoffRows.value.filter(r=>k==='all'||r.state===k).length])))
const handoffVisible=computed(()=>handoffRows.value.filter(r=>handoffFilter.value==='all'||r.state===handoffFilter.value))
const baseRows=computed(()=>rows.value.filter(r=>unifiedVisibleBill(r,kind.value,rows.value)&&(carrier.value==='all'||rowCarrier(r)===carrier.value)&&(!receivedDay.value||r.kind==='parcel'&&carrierReceiptState(r.parcel)==='confirmed'&&!!r.parcel.originReceiveDate&&businessDateKey(r.parcel.originReceiveDate)===receivedDay.value)&&(billSearch(r,search.value)||r.kind==='parcel'&&localProducts(r.parcel).some(i=>[i.productName,i.productCode,i.color,i.size].some(v=>String(v||'').toLowerCase().includes(search.value.trim().toLowerCase()))))))
const stageCounts=computed(()=>Object.fromEntries(stageOptions.value.map(o=>[o.value,baseRows.value.filter(r=>billStageMatches(r,o.value)).length])))
const extraFilters=computed(()=>Number(scope.value==='history')+Number(kind.value!=='all'&&!props.posOnly)+Number(carrier.value!=='all')+Number(!!receivedDay.value)+Number(appliedFrom.value!==new Date(Date.parse(today)-30*86400000).toISOString().slice(0,10)||appliedThrough.value!==today))
const filtered=computed(()=>baseRows.value.filter(r=>billStageMatches(r,stage.value)))
const visible=computed(()=>filtered.value.slice(0,limit.value))
const money=(v:number|null|undefined,currency='LAK')=>typeof v==='number'&&Number.isFinite(v)?v.toLocaleString('en-US')+' '+currency:'—'
const typeLabel=(type:string)=>type==='order'?t('ໃບຂາຍ','ใบขาย','Sales order'):type==='parcel'?t('ໃບຝາກ','ใบฝาก','Carrier bill'):t('ໃບຮັບເງິນ COD','ใบรับเงิน COD','COD receipt')
const parcelSource=(p:CarrierBill)=>p.billSource==='packdee_booked'?t('ສ້າງຈາກ Packdee','สร้างจาก Packdee','Packdee booked'):p.billSource==='carrier_replacement'?t('ບິນແຍກ/ສົ່ງຕໍ່','บิลแยก/ส่งต่อ','Replacement'):p.billSource==='carrier_imported'?t('ນຳເຂົ້າແລ້ວ','นำเข้าแล้ว','Imported'):p.linkedOrderId?t('ເຊື່ອມແລ້ວ','เชื่อมแล้ว','Linked'):t('ບິນນອກ Packdee','บิลนอก Packdee','External bill')
const parcelStatus=(p:CarrierBill)=>{if(p.itemStatus==='LOCKED')return 'LOCKED';const key=carrierParcelStatusKey(p);return carrierStatusLabels[key]?l(carrierStatusLabels[key]):key||t('ບໍ່ຮູ້','ไม่ทราบ','Unknown')}
const parcelCOD=(p:CarrierBill)=>p.statusOnly||p.requestedOnly?'—':String(p.isCod)==='0'?t('ບໍ່ເກັບ COD','ไม่เก็บ COD','Non-COD'):String(p.isCod)==='1'?[p.itemValueKIP==null?'':money(p.itemValueKIP),p.itemValueTHB?money(p.itemValueTHB,'THB'):'',p.itemValueUSD?money(p.itemValueUSD,'USD'):''].filter(Boolean).join(' · ')||'—':'—'
const linkedPayment=(p:CarrierBill)=>{
 const order=scopedOrders.value.find(o=>o.id===p.linkedOrderId&&o.deliveryCourier==='Anousith Express'&&o.deliveryTracking===p.trackingId&&o.carrierSyncState==='synced')
 return order&&!props.orderError&&['settled','transferred'].includes(order.codTransferStatus||'')?t('ບັນທຶກ COD ໂອນແລ້ວ','บันทึก COD โอนแล้ว','COD transfer recorded'):t('COD ຍັງບໍ່ຢືນຢັນ','COD ยังไม่ยืนยัน','COD unverified')
}
// Select from the unified register; linked carrier + sale rows represent one parcel.
const choosing=ref(false),selection=ref<string[]>([]),printError=ref(false)
const eligible=(r:BillRow)=>r.kind==='order'?props.canPrintOrder(r.order):r.kind==='parcel'&&eligibleCarrierLabel(r.parcel)
const selectKey=(r:BillRow)=>r.kind==='order'&&r.order.carrierSyncState==='synced'&&r.order.deliveryCourier==='Anousith Express'&&r.order.deliveryTracking?'parcel:anousith:'+r.order.deliveryTracking:r.key
const available=computed(()=>visible.value.filter(eligible))
const selected=computed(()=>available.value.filter(r=>selection.value.includes(selectKey(r))))
const selectedCount=computed(()=>new Set(selected.value.map(selectKey)).size)
watch(available,rows=>{const keys=new Set(rows.map(selectKey));selection.value=selection.value.filter(k=>keys.has(k))})
function clearSelection(){selection.value=[];choosing.value=false;printError.value=false}
function applyFilters(){
 if(!dateValid.value||busy.value)return
 if(receivedDay.value&&(receivedDay.value<from.value||receivedDay.value>through.value))receivedDay.value=''
 emit('refreshOrders')
 if(scope.value!==draftScope.value)scope.value=draftScope.value
 else void load(true)
 filtersOpen.value=false
}
function resetFilters(){
 kind.value=props.posOnly?'order':'all';carrier.value='all';stage.value='all';receivedDay.value=''
 from.value=new Date(Date.parse(today)-30*86400000).toISOString().slice(0,10);through.value=today;draftScope.value='activity'
 applyFilters()
}
watch([kind,carrier,search,stage,receivedDay,scope,appliedFrom,appliedThrough,()=>activeAccount.value?.id],()=>{clearSelection();detail.value=null;closeParcelLabels()})
onBeforeUnmount(closeParcelLabels)
function toggle(r:BillRow){
 const key=selectKey(r)
 if(selection.value.includes(key))selection.value=selection.value.filter(k=>k!==key)
 else if(selection.value.length<100)selection.value=[...selection.value,key]
}
function printSelection(rows=selected.value){
 printError.value=false
 if(!rows.length||rows.some(r=>!eligible(r))){printError.value=true;return}
 // The authenticated carrier record owns its COD and recipient fields.
 const labels=rows.filter(r=>r.kind==='parcel').map(r=>{
  const p=(r as Extract<BillRow,{kind:'parcel'}>).parcel
  return {code:p.trackingId,codeKind:'carrier' as const,carrier:'Anousith Express',recipient:p.receiverName||'',phone:p.receiverPhone||'',destination:p.destBranchId?.branch_name||'',sender:activeAccount.value?.name||'',origin:p.originBranchId?.branch_name||'',contents:p.itemName||'',packingItems:carrierLabelPackingItems(p,props.orderError?[]:scopedOrders.value),cod:parcelCOD(p),serviceFee:p.packagePrice==null?undefined:money(p.packagePrice),reference:p.linkedOrderNumber}
 })
 const orders=rows.filter((r):r is Extract<BillRow,{kind:'order'}>=>r.kind==='order')
 try{openParcelLabels(uniqueLabels([...orders.map(r=>props.orderLabel(r.order)),...labels]))}catch{printError.value=true}
}
const parcelURL=(p:CarrierBill)=>validCarrierTracking(p.trackingId)&&!p.statusOnly?'https://app.anousith.express/landing/search_tracking/bill_share?tacking_number='+encodeURIComponent(p.trackingId):''
const localItemTitle=(p:CarrierBill)=>localProducts(p).map(i=>[i.productName,i.color,i.size].filter(Boolean).join(' / ')+' ×'+i.quantity).join(', ')
const rowTitle=(r:BillRow)=>r.kind==='parcel'?localItemTitle(r.parcel)||r.parcel.itemName||r.parcel.receiverName||r.parcel.trackingId||'—':r.kind==='order'?r.order.items?.[0]?.productName||r.order.customerName||r.order.orderNumber:r.batch.reference
const rowStatus=(r:BillRow)=>r.kind==='parcel'?parcelStatus(r.parcel):r.kind==='order'?(r.order.deliveryCourier==='Anousith Express'?t('ໃບຂາຍ','ใบขาย','Sales receipt'):props.orderStatus(r.order)):t('ບັນທຶກແລ້ວ','บันทึกแล้ว','Recorded')
function printDetail(){if(detail.value){const p=detail.value;printSelection([{kind:'parcel',key:'parcel:anousith:'+p.trackingId,date:p.createdDate||'',parcel:p}])}}
const sourceLink=(p:CarrierBill)=>({path:'/orders/carrier-inbox',query:{from:appliedFrom.value,through:appliedThrough.value,tracking:p.trackingId}})
</script>
<template>
 <section class="bill-register" data-testid="unified-bill-register">
  <template v-if="!handoffOpen">
   <div class="bill-searchbar">
    <input v-model="search" type="search" :aria-label="t('ຄົ້ນຫາບິນ','ค้นหาบิล','Search bills')" :placeholder="t('ຄົ້ນຫາເລກບິນ, ເບີໂທ','ค้นหาเลขบิล เบอร์โทร','Search bill or phone')"/>
    <button type="button" class="icon-refresh" :aria-label="t('ໂຫຼດໃໝ່','รีเฟรช','Refresh')" :disabled="busy||!dateValid" @click="emit('refreshOrders');load(true)"><v-icon icon="mdi-refresh" size="20"/></button>
   </div>
   <div class="bill-toolbar">
    <label v-if="!posOnly" class="bill-status-select"><span class="sr-only">{{t('ສະຖານະບິນ','สถานะบิล','Bill status')}}</span><select v-model="stage" :aria-label="t('ສະຖານະບິນ','สถานะบิล','Bill status')"><option v-for="option in stageOptions" :key="option.value" :value="option.value">{{option.label}} ({{busy||!loaded||allowedCarrier&&(carrierIssue||partial)?'—':stageCounts[option.value]||0}})</option></select></label>
    <button type="button" class="bill-filter-toggle" :aria-expanded="filtersOpen" aria-controls="bill-extra-filters" @click="filtersOpen=!filtersOpen"><v-icon icon="mdi-tune-variant" size="19"/>{{t('ຕົວກອງ','ตัวกรอง','Filters')}}<span v-if="extraFilters" class="filter-count">{{extraFilters}}</span><v-icon :icon="filtersOpen?'mdi-chevron-up':'mdi-chevron-down'" size="16"/></button>
   </div>
   <section v-if="filtersOpen" id="bill-extra-filters" class="bill-filter-panel">
    <label v-if="!posOnly&&allowedCarrier">{{t('ຊ່ວງຂໍ້ມູນ','ช่วงข้อมูล','Data scope')}}<select v-model="draftScope"><option value="activity">{{t('ຕາມຊ່ວງວັນ','ตามช่วงวันที่','Date range')}}</option><option value="history">{{t('ປະຫວັດທັງໝົດ','ประวัติทั้งหมด','All carrier history')}}</option></select></label>
    <div class="bill-date-controls">
     <label>{{t('ຈາກວັນທີ','ตั้งแต่','From')}}<input v-model="from" type="date" :max="today"/></label>
     <label>{{t('ເຖິງວັນທີ','ถึง','Through')}}<input v-model="through" type="date" :min="from" :max="today"/></label>
    </div>
    <label v-if="!posOnly">{{t('ປະເພດບິນ','ประเภทบิล','Bill type')}}<select v-model="kind" :aria-label="t('ປະເພດບິນ','ประเภทบิล','Bill type')"><option value="all">{{t('ທຸກບິນ','ทุกบิล','All types')}}</option><option value="order">{{typeLabel('order')}}</option><option v-if="allowedCarrier" value="parcel">{{typeLabel('parcel')}}</option><option v-if="allowedCOD" value="cod">{{typeLabel('cod')}}</option></select></label>
    <label v-if="!posOnly">{{t('ຂົນສົ່ງ','ขนส่ง','Carrier')}}<select v-model="carrier" :aria-label="t('ຂົນສົ່ງ','ขนส่ง','Carrier')"><option value="all">{{t('ທຸກຂົນສົ່ງ','ทุกขนส่ง','All carriers')}}</option><option v-for="c in carriers" :key="c" :value="c">{{c}}</option></select></label>
    <label v-if="!posOnly&&allowedCarrier&&draftScope==='activity'">{{t('ວັນທີສາຂາຮັບ (ບໍ່ບັງຄັບ)','วันที่สาขารับ (ไม่บังคับ)','Branch receipt date (optional)')}}<input v-model="receivedDay" type="date" :min="from" :max="through"/></label>
    <p v-if="!dateValid" class="bill-warning" role="alert">{{t('ເລືອກຊ່ວງບໍ່ເກີນ 31 ວັນ','เลือกช่วงไม่เกิน 31 วัน','Choose up to 31 days.')}}</p>
    <div class="bill-filter-actions"><button type="button"  :disabled="busy" @click="resetFilters">{{t('ລ້າງ','ล้าง','Reset')}}</button><button type="button" class="bill-apply" :disabled="busy||!dateValid" @click="applyFilters">{{t('ສະແດງບິນ','แสดงบิล','Show bills')}}</button></div>
   </section>
   <div class="bill-summary"><span :title="fetchedAt?formatBusinessDateTime(fetchedAt):undefined">{{scope==='history'?t('ປະຫວັດຂົນສົ່ງ','ประวัติขนส่ง','Carrier history'):appliedFrom+' – '+appliedThrough}}</span><NuxtLink v-if="scope==='history'" to="/orders/carrier-history">{{t('ອັບເດດປະຫວັດ','อัปเดตประวัติ','Refresh history')}}</NuxtLink><button v-else-if="!posOnly&&allowedCarrier" type="button" class="bill-reconcile" @click="handoffOpen=true"><v-icon icon="mdi-package-check" size="18"/> {{t('ທຽບບິນສາຂາຮັບ','เทียบบิลที่สาขารับ','Compare branch receipts')}}</button></div>
  </template>
  <template v-if="!posOnly&&allowedCarrier&&handoffOpen">
    <button type="button" class="bill-action" @click="handoffOpen=false"><v-icon icon="mdi-arrow-left" size="18"/> {{t('ກັບຄືນບິນທັງໝົດ','กลับไปบิลทั้งหมด','Back to all bills')}}</button>
    <section class="handoff-panel"><h3>{{t('ທຽບບິນຮ້ານກັບສາຂາ','เทียบบิลร้านกับสาขา','Compare shop and branch bills')}}</h3>
     <div class="bill-mode"><button type="button" :aria-pressed="handoffBasis==='issued'" @click="handoffBasis='issued';handoffFilter='all'">{{t('ບິນທີ່ອອກ','บิลที่ออก','Bills issued')}}</button><button type="button" :aria-pressed="handoffBasis==='handoff'" @click="handoffBasis='handoff';handoffFilter='all'">{{t('ສົ່ງມອບຈິງ','ส่งมอบจริง','Actually handed over')}}</button></div>
     <label class="bill-receive-date">{{handoffBasis==='issued'?t('ວັນອອກບິນ','วันที่ออกบิล','Bill issue date'):t('ວັນສົ່ງມອບຈາກຮ້ານ','วันที่ร้านส่งมอบ','Shop handoff date')}}<input v-model="handoffDay" type="date" :max="today"/></label>
     <small v-if="handoffDay<appliedFrom||handoffDay>appliedThrough" class="bill-warning">{{t('ວັນນີ້ນອກຊ່ວງທີ່ໂຫຼດ','วันที่นี้อยู่นอกช่วงข้อมูล Anousith ที่โหลด','Date is outside the loaded carrier range')}}</small><small>{{handoffBasis==='issued'?t('ທຽບບິນທີ່ອອກກັບສາຂາຮັບ','เทียบบิลที่ออกกับบิลที่สาขารับจริง','Compare issued bills with verified branch receipts'):t('ທຽບບິນທີ່ຮ້ານສົ່ງມອບຈິງ ກັບຫຼັກຖານສາຂາ. ບິນໃໝ່ທີ່ຂົນສົ່ງຂຶ້ນເອງຕ້ອງກວດເລກກ່ອນ.','เทียบเฉพาะบิลที่ร้านส่งมอบจริงกับหลักฐานรับของของสาขา บิลที่ขนส่งคีย์ใหม่ต้องตรวจเลขก่อนเชื่อม','Compare actual shop handoff to branch acknowledgment. Verify carrier-rekeyed bills before linking.')}}</small>
     <div class="bill-mode"><button v-for="opt in [{key:'all',label:handoffBasis==='issued'?t('ອອກບິນ','ออกบิล','Issued'):t('ສົ່ງມອບ','ส่งมอบ','Handed over')},{key:'confirmed',label:t('ສາຂາຮັບແລ້ວ','สาขารับแล้ว','Branch received')},{key:'waiting',label:t('ລໍສາຂາຮັບ','รอสาขารับ','Awaiting branch')},{key:'unverified',label:t('ບິນທີ່ຕ້ອງທຽບເລກ','บิลที่ต้องเทียบเลข','Tracking to match')}]" :key="opt.key" type="button" :aria-pressed="handoffFilter===opt.key" @click="handoffFilter=opt.key">{{opt.label}} · {{busy||!loaded||partial||carrierIssue||orderPending||orderError?'—':handoffCounts[opt.key]}}</button></div>
     <article v-for="row in handoffVisible" :key="row.order.id" class="handoff-row"><div><strong>{{row.order.deliveryTracking}}</strong><small>{{row.order.orderNumber}} · {{row.order.items.map(i=>[i.productName,i.color,i.size].filter(Boolean).join(' / ')+' ×'+i.quantity).join(', ')}}</small><small v-if="row.parcel?.originReceiveDate">{{formatBusinessDateTime(row.parcel.originReceiveDate)}}</small><small v-for="p in row.replacements" :key="p.trackingId">{{t('ບິນໃໝ່','บิลใหม่','New bill')}}: {{p.trackingId}} · {{parcelStatus(p)}}</small><NuxtLink v-if="row.state!=='confirmed'&&row.order.dispatchHandoffAt&&can('orders:update')" :to="{path:'/orders/redispatch',query:{order:row.order.id}}">{{t('ເຊື່ອມບິນໃໝ່','เชื่อมบิลใหม่','Match rekeyed bill')}}</NuxtLink></div><button type="button" class="bill-action" @click="emit('openOrder',row.order)">{{t('ເບິ່ງ','ดู','View')}}</button></article>
     <p v-if="!handoffVisible.length&&!busy&&!orderPending&&!orderError">{{t('ບໍ່ມີບິນຕາມທີ່ເລືອກ','ไม่มีบิลตามที่เลือก','No bills for this selection')}}</p><NuxtLink to="/orders/carrier-history" class="bill-action">{{t('ກວດບິນທີ່ຂົນສົ່ງຂຶ້ນເອງ','ตรวจบิลที่ขนส่งคีย์เอง','Review external carrier bills')}}</NuxtLink>
    </section>
  </template>
  <p v-if="carrierIssue||partial" role="alert" class="bill-warning">{{t('ຂໍ້ມູນ Anousith ຍັງບໍ່ຄົບ. ກວດການເຊື່ອມຕໍ່ ຫຼືໂຫຼດໃໝ່.','ข้อมูล Anousith ยังไม่ครบ ตรวจการเชื่อมต่อหรือโหลดใหม่','Anousith data is incomplete. Check the connection or reload.')}}</p>
  <p v-if="codIssue||orderError" role="alert" class="bill-warning">{{t('ຂໍ້ມູນ Packdee ບາງສ່ວນໂຫຼດບໍ່ໄດ້','ข้อมูล Packdee บางส่วนโหลดไม่ได้','Some Packdee records could not be loaded.')}}</p>
  <p v-if="!posOnly&&(!allowedCarrier||!allowedCOD)" class="bill-message">{{t('ສະແດງສະເພາະບິນຕາມສິດຂອງເຈົ້າ','แสดงเฉพาะบิลที่คุณมีสิทธิ์ดู','Showing bill types you have access to.')}}</p>
  <template v-if="!handoffOpen">
  <div class="bill-printbar"><p class="bill-message" aria-live="polite">{{busy||!loaded?'—':filtered.length}} {{t('ລາຍການ','รายการ','records')}}<template v-if="busy||orderPending"> · {{t('ກຳລັງໂຫຼດ…','กำลังโหลด…','Loading…')}}</template></p><template v-if="available.length">
   <button v-if="!choosing" type="button" @click="choosing=true"><v-icon icon="mdi-printer-outline" size="18"/> {{t('ພິມສະຕິກເກີ','พิมพ์สติกเกอร์','Print labels')}}</button>
   <template v-else>
    <button type="button" @click="selection=[...new Set(available.map(selectKey))].slice(0,100)">{{t('ເລືອກທັງໝົດ','เลือกทั้งหมด','Select all')}}</button>
    <button type="button" @click="clearSelection">{{t('ຍົກເລີກ','ยกเลิก','Cancel')}}</button>
    <button type="button" class="bill-print-primary" :disabled="!selectedCount" @click="printSelection()">PDF ({{selectedCount}})</button>
   </template>
  </template></div>
  <p v-if="printError" class="bill-warning" role="alert">{{t('ກວດຂໍ້ມູນບິນແລ້ວລອງໃໝ່','ตรวจข้อมูลบิลแล้วลองใหม่','Check the selected bills and retry.')}}</p>
  <div class="bill-list">
   <article v-for="r in visible" :key="r.key" class="bill-row" :data-kind="r.kind">
    <label v-if="choosing&&eligible(r)" class="bill-checkbox"><input type="checkbox" :aria-label="rowTitle(r)" :checked="selection.includes(selectKey(r))" :disabled="selection.length>=100&&!selection.includes(selectKey(r))" @change="toggle(r)"/></label>
    <div v-else class="bill-icon"><v-icon :icon="r.kind==='parcel'?'mdi-package-variant-closed':r.kind==='cod'?'mdi-cash-check':'mdi-receipt-text-outline'" size="24"/></div>
    <component :is="r.kind==='cod'?BillLink:'button'" :to="r.kind==='cod'?{path:'/orders/cod-remittances',query:{view:'recorded',batch:r.batch.id}}:undefined" :type="r.kind==='cod'?undefined:'button'" class="bill-content" @click="r.kind==='order'?emit('openOrder',r.order):r.kind==='parcel'?detail=r.parcel:null">
     <div class="bill-headline"><strong>{{rowTitle(r)}}</strong><span class="bill-stage" :data-stage="billStage(r)">{{posOnly&&r.kind==='order'?paymentStatus(r.order):rowStatus(r)}}</span></div>
     <small>{{typeLabel(r.kind)}} · {{r.kind==='order'?r.order.orderNumber:r.kind==='parcel'?r.parcel.trackingId||r.parcel._id:r.batch.provider}}<template v-if="r.kind==='parcel'"> · {{parcelSource(r.parcel)}}</template></small>
     <template v-if="r.kind==='parcel'">
      <small v-if="r.parcel.receiverName||r.parcel.receiverPhone">{{[r.parcel.receiverName,r.parcel.receiverPhone].filter(Boolean).join(' · ')}}</small>
      <small v-if="r.parcel.originBranchId||r.parcel.destBranchId">{{r.parcel.originBranchId?.branch_name||'—'}} → {{r.parcel.destBranchId?.branch_name||'—'}}</small>
      <div class="bill-amounts"><span>{{t("COD ຕາມບິນ","COD ตามบิล","Original bill COD")}} <b>{{parcelCOD(r.parcel)}}</b></span><span v-if="r.parcel.packagePrice!=null&&!r.parcel.statusOnly&&!r.parcel.requestedOnly">{{t('ຄ່າບໍລິການ','ค่าบริการ','Fee')}} <b>{{money(r.parcel.packagePrice)}}</b></span></div>
     </template>
     <template v-else-if="r.kind==='order'"><small v-if="posOnly">{{formatBusinessDateTime(r.order.createdAt)}}<template v-if="r.order.customerName"> · {{r.order.customerName}}</template></small><small v-else>{{[r.order.customerName,r.order.customerPhone].filter(Boolean).join(' · ')}}</small><small v-if="r.order.deliveryCourier">{{r.order.deliveryCourier}}<template v-if="r.order.branchName"> · {{r.order.branchName}}</template></small><div class="bill-amounts"><span>{{t('ຍອດຂາຍ','ยอดขาย','Sale total')}} <b>{{money(r.order.totalAmount,r.order.currency)}}</b></span><span v-if="!posOnly">{{paymentStatus(r.order)}}</span></div></template>
     <template v-else><div class="bill-amounts"><span>{{t('ເງິນຮັບສຸດທິ','เงินรับสุทธิ','Recorded net receipt')}} <b>{{money(r.batch.netLak)}}</b></span><span>{{r.batch.lines?.length||0}} Order</span></div></template>
    </component>
    <v-icon icon="mdi-chevron-right" size="18" class="bill-chevron"/>
   </article>
  </div>
  </template>
  <AppEditorDialog :model-value="!!detail" @update:model-value="v=>{if(!v)detail=null}" max-width="560">
   <v-card v-if="detail" class="parcel-detail">
    <header><v-btn variant="text" icon="mdi-arrow-left" :aria-label="t('ກັບຄືນ','กลับ','Back')" @click="detail=null"/><strong>{{t('ບິນຝາກພັດສະດຸ','ใบฝากพัสดุ','Parcel bill')}}</strong></header>
    <v-card-text>
     <div class="detail-brand">Anousith Express</div>
     <div class="detail-section"><strong>{{detail.itemName||'—'}}</strong><small>Tracking: {{detail.trackingId||'—'}}</small><small>{{formatBusinessDateTime(detail.createdDate||detail.originReceiveDate||'')}}</small></div>
     <div class="detail-route"><div><small>{{t('ຕົ້ນທາງ','ต้นทาง','Origin')}}</small><strong>{{detail.originBranchId?.branch_name||'—'}}</strong></div><v-icon icon="mdi-arrow-right" size="20"/><div><small>{{t('ປາຍທາງ','ปลายทาง','Destination')}}</small><strong>{{detail.destBranchId?.branch_name||'—'}}</strong></div></div>
     <div class="detail-section"><small>{{t('ຜູ້ຮັບ','ผู้รับ','Recipient')}}</small><strong>{{detail.receiverName||'—'}}</strong><span>{{detail.receiverPhone||'—'}}</span></div>
     <div class="detail-section detail-money"><div><span>{{t('ຄ່າບໍລິການ','ค่าบริการ','Carrier fee')}}</span><b>{{detail.statusOnly||detail.requestedOnly?'—':money(detail.packagePrice)}}</b></div><div><span>{{t("COD ຕາມບິນ","COD ตามบิล","Original bill COD")}}</span><strong>{{parcelCOD(detail)}}</strong></div></div>
     <div class="detail-section"><small>{{t('ສະຖານະ','สถานะ','Status')}}</small><strong>{{parcelStatus(detail)}}</strong><span v-if="String(detail.isCod)==='1'">{{linkedPayment(detail)}}</span></div>
     <div v-if="localOrder(detail)" class="detail-section"><small>{{t('ສິນຄ້າ Packdee','สินค้า Packdee','Packdee items')}}</small><span v-for="i in localProducts(detail)" :key="i.id">{{[i.productName,i.productCode,i.color,i.size].filter(Boolean).join(' / ')}} ×{{i.quantity}}</span><button type="button" class="bill-action" @click="emit('openOrder',localOrder(detail)!);detail=null">{{t('ເບິ່ງອໍເດີ','ดูออเดอร์','Open order')}}</button></div>
     <div v-if="detail.itemStatus==='LOCKED'" class="detail-section"><small>{{t('ສະຖານະດິບຈາກ Anousith: LOCKED','สถานะดิบจาก Anousith: LOCKED','Raw Anousith status: LOCKED')}}</small></div>
     <div v-if="detail.originReceiveDate||detail.parentTracking||detail.observedAt" class="detail-section"><small v-if="detail.originReceiveDate">{{carrierReceiptState(detail)==='confirmed'?t('ສາຂາຮັບ','สาขารับ','Branch received'):t('ວັນທີລາຍງານ','วันที่รายงาน','Reported date')}} · {{formatBusinessDateTime(detail.originReceiveDate)}}</small><small v-if="detail.parentTracking">{{t('ບິນເດີມ','บิลเดิม','Original bill')}} · {{detail.parentTracking}}</small><small v-if="detail.observedAt">{{t('ຂໍ້ມູນລ່າສຸດ','ข้อมูลล่าสุด','Last verified')}} · {{formatBusinessDateTime(detail.observedAt)}}</small></div>
     <div class="detail-section"><small>{{parcelSource(detail)}}</small><span v-if="detail.linkedOrderNumber">{{detail.linkedOrderNumber}}</span></div>
     <p v-if="detail.statusOnly||detail.requestedOnly" class="bill-warning">{{t('ຂໍ້ມູນຍັງບໍ່ຄົບ','ข้อมูลยังไม่ครบ','Carrier data is incomplete')}}</p>
     <a v-if="parcelURL(detail)" class="official-bill" :href="parcelURL(detail)" target="_blank" rel="noopener noreferrer">{{t('ເປີດບິນທາງການ Anousith','เปิดบิลทางการ Anousith','Open official Anousith bill')}} <v-icon icon="mdi-open-in-new" size="16"/></a>
    </v-card-text>
    <v-card-actions class="detail-actions"><NuxtLink class="bill-action" :to="sourceLink(detail)">{{t('ຈັດການບິນ','จัดการบิล','Manage bill')}}</NuxtLink><v-spacer/><v-btn v-if="eligibleCarrierLabel(detail)" color="primary" variant="flat" prepend-icon="mdi-printer-outline" @click="printDetail">{{t('ພິມສະຕິກເກີ','พิมพ์สติกเกอร์','Print label')}}</v-btn></v-card-actions>
   </v-card>
  </AppEditorDialog>
  <p v-if="!handoffOpen&&loaded&&!busy&&!orderPending&&!orderError&&!visible.length" class="bill-message">{{t('ບໍ່ພົບບິນໃນຕົວກອງນີ້','ไม่พบบิลในตัวกรองนี้','No matching bills.')}}</p>
  <button v-if="!handoffOpen&&visible.length<filtered.length" type="button" class="bill-action" @click="limit+=50">{{t('ເບິ່ງເພີ່ມ','ดูเพิ่มเติม','Show more')}} ({{visible.length}} / {{filtered.length}})</button>
 </section>
</template>
<style scoped>
.bill-register{display:grid;gap:10px;min-width:0}.bill-stages{display:flex;overflow-x:auto;gap:4px;padding:4px;background:var(--color-surface);border-radius:10px;border:1px solid var(--color-border-subtle)}.bill-stages button{flex:1 0 auto;min-height:44px;padding:0 12px;font-size:13px;font-weight:600;color:var(--color-text-secondary);border-radius:7px;white-space:nowrap}.bill-stages button[aria-pressed=true]{background:var(--color-primary);color:white}.bill-register p{margin:0;font-size:13px;color:var(--color-text-secondary)}.bill-controls{display:grid;grid-template-columns:minmax(0,2fr) 44px repeat(2,minmax(0,1fr));gap:8px;align-items:start}.bill-controls :is(input,select,button){min-height:44px;font:inherit;font-size:14px;width:100%;min-width:0;padding:8px;background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:8px;color:var(--color-text)}.bill-controls .icon-refresh{color:var(--color-primary)}.bill-period{grid-column:1/-1;min-width:0}.bill-period summary{list-style:none;display:flex;align-items:center;gap:8px;cursor:pointer;min-height:44px;font-size:13px;color:var(--color-text-secondary)}.bill-date-controls{display:grid;grid-template-columns:1fr 1fr auto;gap:8px}.bill-date-controls label{display:grid;gap:4px;font-size:13px}.bill-warning{color:#914b12!important}.bill-list{display:grid;gap:8px}.bill-row{display:grid;grid-template-columns:42px minmax(0,1fr) 18px;gap:10px;align-items:center;padding:12px;background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:10px}.bill-icon{height:40px;width:40px;border-radius:50%;background:var(--color-primary-soft);color:var(--color-primary);display:grid;place-items:center}.bill-content{display:grid;gap:3px;text-align:left;color:var(--color-text);min-width:0;text-decoration:none;overflow-wrap:anywhere;font:inherit}.bill-headline{display:flex;gap:8px;align-items:baseline;justify-content:space-between}.bill-headline strong{font-size:15px;line-height:1.45;min-width:0}.bill-stage{font-size:12px;font-weight:600;color:var(--color-text-secondary);text-align:right;max-width:46%;flex-shrink:0}.bill-stage[data-stage=waiting]{color:#945b12}.bill-stage[data-stage=accepted]{color:#245ca7}.bill-stage[data-stage=completed]{color:#157044}.bill-stage[data-stage=returned]{color:#a53b33}.bill-content small{font-size:13px;color:var(--color-text-secondary)}.bill-amounts{display:flex;flex-wrap:wrap;gap:6px 16px;margin-top:4px;font-size:13px;color:var(--color-text-secondary)}.bill-amounts b{color:var(--color-text);font-size:14px;font-variant-numeric:tabular-nums}.bill-chevron{color:var(--color-text-secondary)}.bill-action{color:var(--color-primary);display:inline-flex;align-items:center;min-height:44px;font-size:14px;text-decoration:none;font-weight:600}.bill-printbar{display:flex;gap:8px;justify-content:flex-end;align-items:center;flex-wrap:wrap}.bill-printbar button{min-height:44px;padding:8px 12px;color:var(--color-primary);font-weight:600;border-radius:8px;display:inline-flex;align-items:center;gap:6px}.bill-printbar .bill-print-primary{background:var(--color-primary);color:white}.bill-printbar button:disabled{opacity:.5}.bill-checkbox{min-height:44px;min-width:42px;display:grid;place-items:center}.bill-checkbox input{width:22px;height:22px;accent-color:var(--color-primary)}.bill-row :is(button,a):focus-visible,.bill-controls :is(input,select,button):focus-visible,.bill-stages button:focus-visible{outline:2px solid var(--color-primary);outline-offset:2px}.parcel-detail header{display:flex;gap:8px;align-items:center;padding:8px;border-bottom:1px solid var(--color-border-subtle)}.detail-brand{text-align:center;font-size:18px;font-weight:700;padding-bottom:12px}.detail-section{display:grid;gap:4px;border-top:1px dashed var(--color-border);padding:10px 0;overflow-wrap:anywhere}.detail-section small,.detail-route small{color:var(--color-text-secondary);font-size:13px}.detail-route{display:grid;grid-template-columns:1fr 20px 1fr;align-items:center;text-align:center;gap:8px;border-top:1px dashed var(--color-border);padding:12px 0}.detail-route div{display:grid;font-size:14px;overflow-wrap:anywhere}.detail-money>div{display:flex;justify-content:space-between;gap:12px}.detail-money strong{font-size:18px}.official-bill{display:flex;align-items:center;justify-content:center;min-height:44px;color:var(--color-primary);gap:6px;text-decoration:none;border-top:1px dashed var(--color-border)}.detail-actions{padding:8px 16px calc(8px + env(safe-area-inset-bottom));border-top:1px solid var(--color-border-subtle)}
@media(max-width:650px){.bill-controls{grid-template-columns:repeat(2,minmax(0,1fr)) 44px}.bill-controls>input{grid-column:1/3}.bill-controls select:last-child{grid-column:2/4}.bill-row{padding:10px;grid-template-columns:34px minmax(0,1fr) 16px;gap:8px}.bill-icon{width:34px;height:34px}.bill-headline{align-items:flex-start}.bill-stage{max-width:40%}.bill-date-controls{grid-template-columns:1fr 1fr}.bill-date-controls button{grid-column:1/-1}.bill-checkbox{min-width:34px}}
.bill-stages button,.bill-content,.bill-printbar button{appearance:none;-webkit-appearance:none;background:transparent;border:0;box-shadow:none}.bill-content{padding:0;width:100%;cursor:pointer;align-self:stretch;text-align:left}.bill-stages button[aria-pressed=true]{background:var(--color-primary);color:white}.bill-stages button:not([aria-pressed=true]){background:var(--color-surface)}.bill-printbar{justify-content:space-between}.bill-printbar .bill-message{margin-right:auto}.bill-printbar .bill-print-primary{background:var(--color-primary);color:white}.bill-printbar button:not(.bill-print-primary){background:var(--color-primary-soft)}.bill-row{min-height:90px}.bill-row:focus-within{border-color:var(--color-primary)}.bill-content:focus-visible{outline-offset:4px}.bill-controls .icon-refresh{appearance:none;box-shadow:none}
@media(min-width:651px){.bill-controls>input{grid-column:1;grid-row:1}.bill-controls>.icon-refresh{grid-column:2;grid-row:1}.bill-controls>select:first-of-type{grid-column:3;grid-row:1}.bill-controls>select:last-of-type{grid-column:4;grid-row:1}.bill-period{grid-row:2;grid-column:1/-1}}
@media(max-width:650px){.bill-controls{grid-template-columns:repeat(2,minmax(0,1fr)) 44px}.bill-controls>input{grid-column:1/3;grid-row:1}.bill-controls>.icon-refresh{grid-column:3;grid-row:1}.bill-period{grid-column:1/-1;grid-row:2}.bill-controls>select:first-of-type{grid-column:1;grid-row:3}.bill-controls>select:last-of-type{grid-column:2/4;grid-row:3}}
@media(min-width:651px){.bill-controls.pos-receipt-controls{grid-template-columns:minmax(0,1fr) 44px}}
.bill-workflow,.handoff-panel{display:grid;gap:8px;min-width:0}.bill-mode{display:flex;gap:6px;overflow-x:auto}.bill-mode button{min-height:40px;padding:6px 12px;flex:0 0 auto;border:1px solid var(--color-border-subtle);border-radius:8px;font-size:13px;background:var(--color-surface);color:var(--color-text-secondary)}.bill-mode button[aria-pressed=true]{background:var(--color-primary);color:white}.bill-receive-date{display:flex;gap:8px;align-items:center;flex-wrap:wrap;font-size:13px}.bill-receive-date input{min-height:40px;border:1px solid var(--color-border-subtle);border-radius:8px;padding:6px}.bill-receive-date button{color:var(--color-primary);min-height:40px}.handoff-panel{padding:12px;border:1px solid var(--color-border-subtle);border-radius:12px;background:var(--color-surface)}.handoff-row{display:flex;justify-content:space-between;align-items:center;gap:10px;border-top:1px solid var(--color-border-subtle);padding:8px 0}.handoff-row div{display:grid;gap:3px;min-width:0;overflow-wrap:anywhere}.handoff-row small,.handoff-panel small,.bill-workflow small{color:var(--color-text-secondary);font-size:12px}

.bill-searchbar,.bill-toolbar{display:flex;gap:8px;align-items:center;min-width:0}
.bill-searchbar input,.bill-status-select select,.bill-filter-panel :is(input,select){min-height:44px;width:100%;min-width:0;border:1px solid var(--color-border-subtle);border-radius:8px;background:var(--color-surface);color:var(--color-text);font:inherit;font-size:14px;padding:8px 10px}
.bill-searchbar input{flex:1}
.bill-searchbar button,.bill-filter-toggle{min-height:44px;min-width:44px;display:inline-flex;align-items:center;justify-content:center;gap:5px;padding:8px;border:1px solid var(--color-border-subtle);border-radius:8px;background:var(--color-surface);color:var(--color-primary);font-size:13px;font-weight:600}
.bill-status-select{flex:1;min-width:0}
.bill-filter-toggle{flex-shrink:0}
.filter-count{font-variant-numeric:tabular-nums}
.bill-filter-panel{display:grid;gap:10px;padding:12px;border:1px solid var(--color-border-subtle);border-radius:10px;background:var(--color-surface)}
.bill-filter-panel label{display:grid;gap:4px;font-size:13px;min-width:0}
.bill-filter-panel .bill-date-controls{grid-template-columns:repeat(2,minmax(0,1fr))}
.bill-filter-actions{display:flex;justify-content:flex-end;gap:8px}
.bill-filter-actions button{min-height:44px;padding:8px 12px;color:var(--color-primary);font-size:14px;font-weight:600;border-radius:8px}
.bill-filter-actions .bill-apply{background:var(--color-primary);color:white}
.bill-filter-actions button:disabled{opacity:.5}
.bill-summary{display:flex;align-items:center;justify-content:space-between;gap:6px;flex-wrap:wrap;color:var(--color-text-secondary);font-size:12px}
.bill-reconcile{display:inline-flex;align-items:center;gap:5px;color:var(--color-primary);font-size:13px;min-height:44px;text-align:left;font-weight:600}
.bill-stage[data-stage=preparing]{color:var(--color-text-secondary)}
.bill-row{align-items:start;padding:12px 10px;gap:8px}
.bill-icon{align-self:center;background:transparent;color:var(--color-text-secondary);border-radius:8px}
.bill-chevron{align-self:center}
.bill-headline strong{font-size:15px}
.bill-filter-panel :is(button,input,select):focus-visible,.bill-toolbar :is(button,select):focus-visible,.bill-searchbar :is(button,input):focus-visible{outline:2px solid var(--color-primary);outline-offset:2px}
@media(min-width:651px){.bill-filter-panel{grid-template-columns:1fr 1fr;align-items:end}.bill-filter-actions{grid-column:1/-1}.bill-toolbar{max-width:520px}}
</style>
