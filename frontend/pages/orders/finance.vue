<script setup lang="ts">
import { reportDateParam, businessDateKey, formatBusinessDate, completedMonthPeriod, previousBusinessMonth, cashPeriodContains } from "~/utils/business-time"
import type {ItemsResponse,Order} from '~/types/automation'
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale()
if(!can('analytics:read')||!can('settings:update'))throw createError({statusCode:403})
type Total={currency:string;receiptsMinor:number;refundsMinor:number;expenseMinor:number;codNetMinor:number;advancePaidMinor?:number;advanceRecoveryMinor?:number;advanceDeductionsMinor?:number;externalCodMinor?:number;bankCodMinor?:number;netFlowMinor:number;totalMoneyInMinor?:number;bankInclusiveFlowMinor?:number;codAllocationDifferenceMinor?:number}
type Event={id:string;kind:string;reference:string;category:string;method:string;currency:string;amountMinor:number;occurredAt:string;note:string}
type ExpenseGroup={currency:string;category:string;amountMinor:number}
type CODBreakdown={grossLak:number;freightLak:number;feeLak:number;netLak:number}
type Overview={totals:Total[];events:Event[];from:string;through:string;expenseBreakdown?:ExpenseGroup[];codSettled?:CODBreakdown}
const today=businessDateKey()
const route=useRoute()
const dateParam=(value:unknown,fallback:string)=>reportDateParam(value,fallback,today)
const from=ref(dateParam(route.query.from,today.slice(0,8)+'01')),through=ref(dateParam(route.query.through,today)),overview=shallowRef<Overview>(),orders=shallowRef<Order[]>([])
if(from.value>through.value)from.value=through.value
const appliedPeriod=shallowRef<{from:string;through:string}>()
const requestedReceipt=typeof route.query.recordOrder==='string'?route.query.recordOrder:''
const view=ref<'overview'|'record'|'close'>(requestedReceipt?'record':'overview')
const sections=computed(()=>[{value:'overview' as const,label:l({lo:'ພາບລວມ',th:'ภาพรวม',en:'Overview'})},{value:'record' as const,label:l({lo:'ບັນທຶກ',th:'บันทึก',en:'Record'})},{value:'close' as const,label:l({lo:'ປິດຍອດ',th:'ปิดยอด',en:'Close month'})}])

let pendingReceiptOrder=requestedReceipt
const kind=ref(requestedReceipt?'receipt':'expense'),reference=ref(''),orderID=ref(''),category=ref('rent'),method=ref('transfer'),currency=ref('LAK'),amount=ref<number|string>(''),date=ref(requestedReceipt?'':today),note=ref(''),confirmed=ref(false),busy=ref(false),saving=ref(false),problem=ref(''),done=ref('')
let seq=0,previewSeq=0
const ledgerReady=ref(false),previewBusy=ref(false),previewError=ref(false),closePreview=shallowRef<Overview>()
const validDate=(d:unknown)=>!!reportDateParam(d,'',today)
const validPeriod=computed(()=>validDate(from.value)&&validDate(through.value)&&from.value<=through.value)
type Close={businessDate:string;closedAt:string;note:string;totals:Total[]}
const closes=shallowRef<Close[]>([]),closeDate=ref(previousBusinessMonth(today)),closeNote=ref(''),closeConfirm=ref(false),closeBusy=ref(false),exporting=ref(false)
const exportReady=computed(()=>ledgerReady.value&&!busy.value&&validPeriod.value&&appliedPeriod.value?.from===from.value&&appliedPeriod.value?.through===through.value&&overview.value?.from===from.value&&overview.value?.through===through.value)
const priorClose=computed(()=>closes.value.find(c=>c.businessDate===closeDate.value))
const closePeriod=computed(()=>completedMonthPeriod(closeDate.value,today))
const closeDateValid=computed(()=>!!closePeriod.value)
const closePreviewReady=computed(()=>ledgerReady.value&&!busy.value&&!previewBusy.value&&!previewError.value&&!!closePeriod.value&&closePreview.value?.from===closePeriod.value.from&&closePreview.value?.through===closePeriod.value.through)
const closeAllowed=computed(()=>closeDateValid.value&&!priorClose.value&&closePreviewReady.value&&!saving.value&&!closeBusy.value)
watch([closeDate,closeNote],()=>{closeConfirm.value=false})
watch([closeDate,view,ledgerReady],()=>{void previewClose()})
async function previewClose(){
 const key=++previewSeq;const workspace=activeAccount.value?.id;const month=closeDate.value;const period=closePeriod.value
 closeConfirm.value=false;closePreview.value=undefined;previewError.value=false;previewBusy.value=false
 if(!workspace||view.value!=='close'||!ledgerReady.value||!period||priorClose.value)return
 if(overview.value?.from===period.from&&overview.value?.through===period.through){closePreview.value=overview.value;return}
 previewBusy.value=true
 try{
  const result=await $fetch<Overview>(base+'/cash-overview',{query:period,headers:{'X-Packdee-Workspace':workspace},retry:0})
  if(key===previewSeq&&workspace===activeAccount.value?.id&&month===closeDate.value){
   if(result.from!==period.from||result.through!==period.through||!Array.isArray(result.totals))throw new Error('period mismatch')
   closePreview.value=result
  }
 }catch{if(key===previewSeq)previewError.value=true}finally{if(key===previewSeq)previewBusy.value=false}
}
watch(view,()=>{closeConfirm.value=false;confirmed.value=false})
async function closeDay(){
 const workspace=activeAccount.value?.id;if(!workspace||!closeConfirm.value||!closeAllowed.value)return
 closeBusy.value=true;problem.value='';done.value=''
 try{const result=await $fetch<Close>(base+'/cash-closes',{method:'POST',headers:{'X-Packdee-Workspace':workspace},body:{date:closeDate.value,note:closeNote.value,confirmed:true},retry:0});if(workspace===activeAccount.value?.id){closes.value=[result,...closes.value.filter(c=>c.businessDate!==result.businessDate)];closeConfirm.value=false;done.value=l({lo:'ປິດຍອດເງິນແລ້ວ',th:'ปิดยอดแล้ว',en:'Cash month closed.'});await load()}}
 catch{if(workspace===activeAccount.value?.id){closeConfirm.value=false;await load();problem.value=l({lo:'ຍັງບໍ່ຢືນຢັນຜົນການປິດຍອດ. ກວດລາຍການກ່ອນລອງໃໝ່.',th:'ยังไม่ยืนยันผลปิดยอด ตรวจรายการก่อนลองใหม่',en:'Close result unconfirmed. Check closed months before retrying.'})}}finally{closeBusy.value=false}
}
async function exportCash(){
 const workspace=activeAccount.value?.id;if(!workspace||exporting.value||!exportReady.value)return
 const period={from:from.value,through:through.value},version=seq
 exporting.value=true
 try{
  const text=await $fetch<string>(base+'/cash-export',{query:period,headers:{'X-Packdee-Workspace':workspace},retry:0,responseType:'text'})
  if(workspace!==activeAccount.value?.id||version!==seq||period.from!==from.value||period.through!==through.value||!exportReady.value)return
  if(typeof text!=='string'||!text.replace(/^\uFEFF/,'').startsWith('date_ict,source,type,reference,'))throw new Error('Invalid CSV')
  const file=text.startsWith('\uFEFF')?text:'\uFEFF'+text
  const url=URL.createObjectURL(new Blob([file],{type:'text/csv;charset=utf-8'}));const el=document.createElement('a');el.href=url;el.download='packdee-cash-'+period.from+'-'+period.through+'.csv';document.body.appendChild(el);el.click();el.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)
 }catch{if(workspace===activeAccount.value?.id&&version===seq)problem.value=l({lo:'Export ບໍ່ສຳເລັດ',th:'ส่งออกไม่สำเร็จ',en:'Unable to export.'})}finally{exporting.value=false}
}
const base='/api/proxy/api/v1/orders'
const categories=['rent','salary','utilities','office_supplies','maintenance','general_operating','equipment','purchase_payment','tax','other','ads_payment','shipping_payment','return_shipping_payment','insurance_payment','packaging_purchase']
const catLabel=(x:string)=>({rent:l({lo:'ຄ່າເຊົ່າ',th:'ค่าเช่า',en:'Rent'}),salary:l({lo:'ເງິນເດືອນ',th:'เงินเดือน',en:'Salary'}),utilities:l({lo:'ນ້ຳ/ໄຟ',th:'ค่าน้ำไฟ',en:'Utilities'}),office_supplies:l({lo:'ວັດສະດຸໃຊ້ສອຍ',th:'วัสดุสิ้นเปลืองสำนักงาน',en:'Office supplies'}),maintenance:l({lo:'ຄ່າສ້ອມແປງ',th:'ค่าซ่อมบำรุง',en:'Maintenance'}),general_operating:l({lo:'ລາຍຈ່າຍດຳເນີນງານທົ່ວໄປ',th:'ค่าใช้จ่ายดำเนินงานทั่วไป',en:'General operating expense'}),equipment:l({lo:'ອຸປະກອນ',th:'อุปกรณ์',en:'Equipment'}),purchase_payment:l({lo:'ຈ່າຍຊື້ເຂົ້າ',th:'จ่ายซื้อเข้า',en:'Purchase payment'}),tax:l({lo:'ພາສີ',th:'ภาษี',en:'Tax'}),other:l({lo:'ອື່ນໆ',th:'อื่นๆ',en:'Other'}),ads_payment:l({lo:'ຈ່າຍ Ads',th:'จ่าย Ads',en:'Ads payment'}),shipping_payment:l({lo:'ຈ່າຍຂົນສົ່ງ',th:'จ่ายขนส่ง',en:'Shipping payment'}),return_shipping_payment:l({lo:'ຄ່າຕີກັບ',th:'ค่าตีกลับ',en:'Return freight payment'}),insurance_payment:l({lo:'ຄ່າປະກັນຂົນສົ່ງ',th:'ประกันขนส่ง',en:'Carrier insurance payment'}),packaging_purchase:l({lo:'ຊື້ວັດສະດຸຫຸ້ມຫໍ່',th:'ซื้อบรรจุภัณฑ์',en:'Packaging purchase'})}[x]||x)
const eligible=computed(()=>orders.value.filter(o=>!o.isCod&&o.origin!=='carrier_import'&&!o.externalImportedAt&&!o.codMerchantAdvanceLak&&o.fulfillmentStatus!=='cancelled'))
const scale=(c:string)=>c==='LAK'?1:100
const fmt=(n:number,c:string)=>(n/scale(c)).toLocaleString('en-US',{maximumFractionDigits:c==='LAK'?0:2})+' '+c
const minor=computed(()=>Math.round(Number(amount.value)*scale(currency.value)))
const dateClosed=computed(()=>closes.value.some(x=>cashPeriodContains(x.businessDate,date.value)))
const valid=computed(()=>ledgerReady.value&&!busy.value&&!dateClosed.value&&validDate(date.value)&&confirmed.value&&!!reference.value.trim()&&amount.value!==''&&Number.isSafeInteger(minor.value)&&minor.value>0&&Math.abs(minor.value-Number(amount.value)*scale(currency.value))<0.00001&&(kind.value==='expense'?!!note.value.trim():eligible.value.some(o=>o.id===orderID.value&&o.currency===currency.value)))
watch([kind,reference,orderID,category,method,currency,amount,date,note],()=>{confirmed.value=false})
watch(orderID,()=>{const o=eligible.value.find(o=>o.id===orderID.value);if(o)currency.value=o.currency})
async function load(){
 const workspace=activeAccount.value?.id
 if(!workspace)return
 const key=++seq;ledgerReady.value=false;overview.value=undefined;orders.value=[];closes.value=[];confirmed.value=false;closeConfirm.value=false;problem.value=''
 if(!validPeriod.value){appliedPeriod.value=undefined;busy.value=false;problem.value=l({lo:'ກວດຊ່ວງວັນທີ',th:'ตรวจช่วงวันที่',en:'Check the date range.'});return}
 const selected={from:from.value,through:through.value};appliedPeriod.value=selected;busy.value=true
 try{const headers={'X-Packdee-Workspace':workspace};const [m,o,c]=await Promise.allSettled([$fetch<Overview>(base+'/cash-overview',{query:selected,headers,retry:0}),$fetch<ItemsResponse<Order>>(base,{headers,retry:0}),$fetch<{items:Close[]}>(base+'/cash-closes',{headers,retry:0})]);if(key===seq&&workspace===activeAccount.value?.id){if(m.status==='fulfilled'&&m.value.from===selected.from&&m.value.through===selected.through&&Array.isArray(m.value.totals)&&Array.isArray(m.value.events))overview.value=m.value;if(o.status==='fulfilled')orders.value=o.value.items||[];if(c.status==='fulfilled')closes.value=c.value.items||[];if(!overview.value||o.status!=='fulfilled'||c.status!=='fulfilled')throw new Error('ledger dependency unavailable');ledgerReady.value=true
 if(pendingReceiptOrder){const target=eligible.value.find(o=>o.id===pendingReceiptOrder);pendingReceiptOrder='';if(target){view.value='record';kind.value='receipt';orderID.value=target.id;currency.value=target.currency;date.value='';amount.value='';reference.value='';confirmed.value=false}else problem.value=l({lo:'ບໍ່ພົບບິນສຳລັບກວດເງິນໃນຮ້ານນີ້',th:'ไม่พบบิลที่ตรวจรับเงินได้ในร้านนี้',en:'No eligible receipt order in this workspace'})}
 }}
 catch{if(key===seq){ledgerReady.value=false;problem.value=l({lo:'ໂຫຼດ Ledger ບໍ່ສຳເລັດ',th:'โหลดบัญชีไม่สำเร็จ',en:'Unable to load ledger.'})}}finally{if(key===seq)busy.value=false}
}
async function save(){
 const workspace=activeAccount.value?.id
 if(!workspace||saving.value||!valid.value)return
 saving.value=true;problem.value='';done.value=''
 try{await $fetch(base+'/cash-events',{method:'POST',headers:{'X-Packdee-Workspace':workspace},retry:0,body:{kind:kind.value,reference:reference.value.trim(),orderId:kind.value==='expense'?'':orderID.value,category:kind.value==='expense'?category.value:'',method:method.value,currency:currency.value,amountMinor:minor.value,date:date.value,note:note.value.trim(),confirmed:true}});if(workspace!==activeAccount.value?.id)return;reference.value='';amount.value='';note.value='';confirmed.value=false;done.value=l({lo:'ບັນທຶກເງິນແທ້ແລ້ວ.',th:'บันทึกเงินเรียบร้อย',en:'Cash evidence recorded.'});await load()}
 catch{if(workspace===activeAccount.value?.id){confirmed.value=false;await load();problem.value=l({lo:'ຍັງບໍ່ຢືນຢັນຜົນບັນທຶກ. ກວດຍອດ ແລະເລກອ້າງອີງກ່ອນລອງໃໝ່.',th:'ยังไม่ยืนยันผลบันทึก ตรวจยอดและเลขอ้างอิงก่อนลองใหม่',en:'Record result unconfirmed. Check amount and reference before retrying.'})}}finally{saving.value=false}
}
watch(()=>activeAccount.value?.id,()=>{pendingReceiptOrder='';seq++;previewSeq++;ledgerReady.value=false;overview.value=undefined;orders.value=[];closes.value=[];closePreview.value=undefined;previewBusy.value=false;previewError.value=false;closeDate.value=previousBusinessMonth(today);closeNote.value='';closeConfirm.value=false;reference.value='';orderID.value='';amount.value='';note.value='';confirmed.value=false;done.value='';problem.value='';void load()})
onMounted(()=>void load())
watch(()=>[route.query.from,route.query.through],()=>{
 if(route.path!=='/orders/finance')return
 const end=dateParam(route.query.through,today),start=dateParam(route.query.from,today.slice(0,8)+'01')
 const first=start>end?end:start
 if(first===from.value&&end===through.value)return
 from.value=first;through.value=end;void load()
})
</script>
<template>
 <section class="finance">
  <AppPageHeader :title="l({lo:'ການເງິນ',th:'การเงิน',en:'Finance'})"><AppBackButton/></AppPageHeader>
  <AppWorkflowTabs v-if="view!=='overview'" v-model="view" :items="sections" :label="l({lo:'ການເງິນ',th:'การเงิน',en:'Finance'})" :disabled="saving||closeBusy"/>
  <p v-if="problem||done" class="sheet" role="status">{{problem||done}}</p>
  <div v-if="!ledgerReady&&!busy&&problem" class="sheet ledger-block" role="status"><span>{{l({lo:'ກວດບັນຊີບໍ່ສຳເລັດ. ກະລຸນາໂຫຼດໃໝ່ກ່ອນບັນທຶກ.',th:'ยังตรวจบัญชีไม่สำเร็จ กรุณาโหลดใหม่ก่อนบันทึก',en:'Ledger not verified. Reload before recording or closing.'})}}</span><v-btn variant="tonal" color="primary" @click="load">{{l({lo:'ໂຫຼດໃໝ່',th:'โหลดใหม่',en:'Reload'})}}</v-btn></div>
  <div v-show="view==='overview'" class="overview-body">
   <AppReportPeriod v-model:from="from" v-model:through="through" :today="today" :busy="busy" @apply="load"/>
   <AppFinanceDashboard :overview="overview" :period="appliedPeriod" :loading="busy"/>
   <details class="sheet finance-details"><summary>{{l({lo:"ລາຍລະອຽດເງິນຮັບ-ຈ່າຍ",th:"รายละเอียดรับจ่าย",en:"Cash details"})}}</summary>
   <div class="finance-export"><v-btn variant="text" :loading="exporting" :disabled="!exportReady" prepend-icon="mdi-download" @click="exportCash">{{l({lo:'ດາວໂຫຼດ CSV',th:'ดาวน์โหลด CSV',en:'Download CSV'})}}</v-btn></div>
   <v-skeleton-loader v-if="busy&&!overview" type="article" aria-busy="true"/>
   <p v-if="overview" class="muted">{{overview.from}} – {{overview.through}} · ICT</p>
   <div v-for="r in overview?.totals||[]" :key="r.currency" class="totals"><h3>{{r.currency}}</h3><span>{{l({lo:'ຮັບເງິນຂາຍ',th:'เงินรับขาย',en:'Sales receipts'})}}</span><strong>{{fmt(r.receiptsMinor,r.currency)}}</strong><span>COD net</span><strong>{{fmt(r.codNetMinor,r.currency)}}</strong><template v-if="r.advancePaidMinor||r.advanceRecoveryMinor||r.externalCodMinor"><span>{{l({lo:'ເງິນສຳຮອງຈ່າຍ',th:'เงินสำรองจ่าย',en:'Advance paid'})}}</span><strong>− {{fmt(r.advancePaidMinor||0,r.currency)}}</strong><span>{{l({lo:'ເງິນສຳຮອງຄືນ (ສຸດທິ)',th:'เงินสำรองคืน (สุทธิ)',en:'Advance recovered (net)'})}}</span><strong>{{fmt(r.advanceRecoveryMinor||0,r.currency)}}</strong><span>{{l({lo:'ເງິນນອກລະບົບ (ອ້າງອີງ)',th:'เงินนอกระบบ (อ้างอิง)',en:'External (reference only)'})}}</span><strong>{{fmt(r.externalCodMinor||0,r.currency)}}</strong><span>{{l({lo:'ເງິນ COD ເຂົ້າທະນາຄານທັງໝົດ',th:'COD เข้าธนาคารทั้งหมด',en:'Total COD bank receipts'})}}</span><strong>{{fmt(r.bankCodMinor||0,r.currency)}}</strong></template><span>{{l({lo:'ຄືນເງິນ',th:'คืนเงิน',en:'Refunds'})}}</span><strong>− {{fmt(r.refundsMinor,r.currency)}}</strong><span>{{l({lo:'ລາຍຈ່າຍ',th:'รายจ่าย',en:'Expenses'})}}</span><strong>− {{fmt(r.expenseMinor,r.currency)}}</strong><span>{{l({lo:'ເງິນໝູນວຽນ Packdee ສຸດທິ',th:'กระแสเงินสด Packdee สุทธิ',en:'Packdee net cash movement'})}}</span><strong>{{fmt(r.netFlowMinor,r.currency)}}</strong><template v-if="r.bankInclusiveFlowMinor!=null&&(r.externalCodMinor||r.codAllocationDifferenceMinor)"><span>{{l({lo:'ເງິນໝູນວຽນລວມບິນນອກລະບົບ',th:'กระแสเงินสดรวมบิลนอกระบบ',en:'Net movement including external COD'})}}</span><strong>{{fmt(r.bankInclusiveFlowMinor,r.currency)}}</strong><template v-if="r.codAllocationDifferenceMinor"><span>{{l({lo:'ສ່ວນຕ່າງ COD ລໍກວດ',th:'ส่วนต่าง COD รอตรวจ',en:'COD allocation difference'})}}</span><strong>{{fmt(r.codAllocationDifferenceMinor,r.currency)}}</strong></template></template></div>
   <section v-if="overview?.codSettled && overview.codSettled.grossLak>0" class="cash-detail" data-testid="cod-cash-breakdown">
    <h3>{{l({lo:'COD ກວດຮັບເງິນແລ້ວ',th:'COD ที่ตรวจสอบเงินรับแล้ว',en:'Reconciled COD'})}}</h3>
    <dl class="cash-lines"><dt>{{l({lo:'ຍອດເກັບເງິນລວມ',th:'ยอดเก็บเงินรวม',en:'Gross collected'})}}</dt><dd>{{fmt(overview.codSettled.grossLak,'LAK')}}</dd><dt>{{l({lo:'ຄ່າສົ່ງຫັກໃນ COD',th:'ค่าส่งหักจาก COD',en:'Freight deducted'})}}</dt><dd>− {{fmt(overview.codSettled.freightLak,'LAK')}}</dd><dt>{{l({lo:'ຄ່າທຳນຽມຫັກໃນ COD',th:'ค่าธรรมเนียมหักจาก COD',en:'Fees deducted'})}}</dt><dd>− {{fmt(overview.codSettled.feeLak,'LAK')}}</dd><dt class="cash-emphasis">{{l({lo:'ເງິນຮັບສຸດທິ',th:'เงินรับสุทธิ',en:'Net received'})}}</dt><dd class="cash-emphasis">{{fmt(overview.codSettled.netLak,'LAK')}}</dd></dl>
    <p class="muted">{{l({lo:'ລວມໃນ COD net ແລ້ວ; ບໍ່ຫັກຄ່າສົ່ງຊ້ຳ.',th:'รวมอยู่ใน COD net แล้ว ไม่หักค่าส่งซ้ำ',en:'Already included in COD net; do not deduct again.'})}}</p>
   </section>
   <section v-if="overview?.expenseBreakdown?.length" class="cash-detail" data-testid="expense-cash-breakdown">
    <h3>{{l({lo:'ລາຍຈ່າຍຕາມປະເພດ',th:'รายจ่ายตามประเภท',en:'Expenses by category'})}}</h3>
    <dl class="cash-lines"><template v-for="e in overview.expenseBreakdown" :key="e.currency+':'+e.category"><dt>{{catLabel(e.category)}}</dt><dd>{{fmt(e.amountMinor,e.currency)}}</dd></template></dl>
   </section>
   <p v-if="overview&&!overview.totals.length" class="muted">{{l({lo:'ຍັງບໍ່ມີເງິນຮັບ/ຈ່າຍທີ່ບັນທຶກໃນຊ່ວງນີ້.',th:'ไม่มีรายการบันทึกในช่วงนี้',en:'No recorded cash events in this period.'})}}</p>
   </details>
   <div class="finance-quick-links"><v-btn variant="tonal" color="primary" prepend-icon="mdi-plus" :disabled="saving||closeBusy" @click="view='record'">{{l({lo:'ບັນທຶກເງິນ',th:'บันทึกเงิน',en:'Record cash'})}}</v-btn><v-btn variant="outlined" prepend-icon="mdi-calendar-check-outline" :disabled="saving||closeBusy" @click="view='close'">{{l({lo:'ປິດຍອດ',th:'ปิดยอด',en:'Close month'})}}</v-btn></div>
  </div>
  <section v-show="view==='close'" class="sheet cash-close" data-testid="cash-close-panel">
   <h2>{{l({lo:'ປິດຍອດປະຈຳເດືອນ',th:'ปิดยอดประจำเดือน',en:'Monthly cash close'})}}</h2>
   <p class="muted">{{l({lo:'ກວດຍອດຮັບ-ຈ່າຍທັງເດືອນກ່ອນປິດຍອດ. ບໍ່ແມ່ນກຳໄລທັງໝົດ.',th:'ตรวจยอดรับจ่ายทั้งเดือนก่อนปิดยอด ไม่ใช่กำไรทั้งหมด',en:'Review the full month of recorded cash before closing. Not the full profit statement.'})}}</p>
   <div class="fields"><label>{{l({lo:'ເດືອນ',th:'เดือน',en:'Month'})}}<input v-model="closeDate" data-testid="close-date" type="month" :max="previousBusinessMonth(today)" :disabled="closeBusy"></label><label>{{l({lo:'ໝາຍເຫດ',th:'หมายเหตุ',en:'Note'})}}<input v-model="closeNote" maxlength="500" :disabled="closeBusy||!!priorClose"></label></div>
   <p v-if="!closeDateValid" role="alert" class="close-warning">{{l({lo:'ເລືອກເດືອນທີ່ສິ້ນສຸດແລ້ວ.',th:'เลือกเดือนที่สิ้นสุดแล้ว',en:'Choose a completed calendar month.'})}}</p>
   <p v-else-if="priorClose" role="status" class="close-complete" data-testid="already-closed"><v-icon icon="mdi-check-circle-outline" size="18"/> {{l({lo:'ປິດຍອດເດືອນນີ້ແລ້ວ',th:'ปิดยอดเดือนนี้แล้ว',en:'This month is already closed.'})}} · {{formatBusinessDate(priorClose.closedAt)}}</p>
   <p v-else-if="previewBusy||busy" class="muted" role="status">{{l({lo:'ກຳລັງກວດຍອດ…',th:'กำลังตรวจยอด…',en:'Checking recorded cash…'})}}</p>
   <div v-else-if="previewError" role="alert" class="ledger-block close-warning"><span>{{l({lo:'ກວດຍອດເດືອນນີ້ບໍ່ໄດ້',th:'ตรวจยอดเดือนที่เลือกไม่ได้',en:'Unable to verify this month’s totals.'})}}</span><v-btn variant="tonal" @click="previewClose">{{l({lo:'ລອງໃໝ່',th:'ลองใหม่',en:'Retry'})}}</v-btn></div>
   <div v-if="priorClose||closePreviewReady" class="close-preview" data-testid="close-preview">
    <h3>{{closeDate}} · {{priorClose?l({lo:'ຍອດທີ່ປິດແລ້ວ',th:'ยอดที่ปิดแล้ว',en:'Closed snapshot'}):l({lo:'ຍອດກ່ອນປິດ',th:'ยอดก่อนปิด',en:'Cash preview'})}}</h3>
    <div v-for="r in priorClose?.totals||closePreview?.totals||[]" :key="r.currency" class="totals"><h3>{{r.currency}}</h3><span>{{l({lo:'ຮັບເງິນຂາຍ',th:'เงินรับขาย',en:'Sales receipts'})}}</span><strong>{{fmt(r.receiptsMinor,r.currency)}}</strong><span>COD net</span><strong>{{fmt(r.codNetMinor,r.currency)}}</strong><template v-if="r.advancePaidMinor||r.advanceRecoveryMinor||r.externalCodMinor"><span>{{l({lo:'ເງິນສຳຮອງຈ່າຍ',th:'เงินสำรองจ่าย',en:'Advance paid'})}}</span><strong>− {{fmt(r.advancePaidMinor||0,r.currency)}}</strong><span>{{l({lo:'ເງິນສຳຮອງຄືນ (ສຸດທິ)',th:'เงินสำรองคืน (สุทธิ)',en:'Advance recovered (net)'})}}</span><strong>{{fmt(r.advanceRecoveryMinor||0,r.currency)}}</strong><span>{{l({lo:'ເງິນນອກລະບົບ (ອ້າງອີງ)',th:'เงินนอกระบบ (อ้างอิง)',en:'External (reference only)'})}}</span><strong>{{fmt(r.externalCodMinor||0,r.currency)}}</strong><span>{{l({lo:'ເງິນ COD ເຂົ້າທະນາຄານທັງໝົດ',th:'COD เข้าธนาคารทั้งหมด',en:'Total COD bank receipts'})}}</span><strong>{{fmt(r.bankCodMinor||0,r.currency)}}</strong></template><span>{{l({lo:'ຄືນເງິນ',th:'คืนเงิน',en:'Refunds'})}}</span><strong>− {{fmt(r.refundsMinor,r.currency)}}</strong><span>{{l({lo:'ລາຍຈ່າຍ',th:'รายจ่าย',en:'Expenses'})}}</span><strong>− {{fmt(r.expenseMinor,r.currency)}}</strong><span>{{l({lo:'Packdee ສຸດທິ',th:'Packdee สุทธิ',en:'Packdee net cash'})}}</span><strong>{{fmt(r.netFlowMinor,r.currency)}}</strong><template v-if="r.bankInclusiveFlowMinor!=null&&(r.externalCodMinor||r.codAllocationDifferenceMinor)"><span>{{l({lo:'ເງິນໝູນວຽນລວມບິນນອກລະບົບ',th:'กระแสเงินสดรวมบิลนอกระบบ',en:'Net movement including external COD'})}}</span><strong>{{fmt(r.bankInclusiveFlowMinor,r.currency)}}</strong><template v-if="r.codAllocationDifferenceMinor"><span>{{l({lo:'ສ່ວນຕ່າງ COD ລໍກວດ',th:'ส่วนต่าง COD รอตรวจ',en:'COD allocation difference'})}}</span><strong>{{fmt(r.codAllocationDifferenceMinor,r.currency)}}</strong></template></template></div>
    <p v-if="!(priorClose?.totals||closePreview?.totals||[]).length" class="muted">{{l({lo:'ບໍ່ມີຍອດຮັບ-ຈ່າຍທີ່ບັນທຶກໃນເດືອນນີ້.',th:'ไม่มีรายการรับจ่ายที่บันทึกในเดือนนี้',en:'No recorded cash events for this month.'})}}</p>
   </div>
   <label v-if="!priorClose" class="confirm"><input v-model="closeConfirm" data-testid="close-confirm" type="checkbox" :disabled="!closeAllowed"> {{l({lo:'ຢືນຢັນຍອດທັງເດືອນ ແລະລັອກການບັນທຶກຍ້ອນຫຼັງ',th:'ยืนยันยอดทั้งเดือนและล็อกการบันทึกย้อนหลัง',en:'Confirm monthly cash and lock backdated entries'})}}</label>
   <v-btn v-if="!priorClose" color="primary" data-testid="close-submit" :disabled="!closeConfirm||!closeAllowed" :loading="closeBusy" @click="closeDay">{{l({lo:'ປິດຍອດ',th:'ปิดยอด',en:'Close month'})}}</v-btn>
   <h3 v-if="closes.length" class="close-history-title">{{l({lo:'ປະຫວັດປິດຍອດ',th:'ประวัติปิดยอด',en:'Close history'})}}</h3>
   <button v-for="c in closes.filter(x=>x.businessDate.length===7)" :key="c.businessDate" type="button" class="row closed-day-row" :disabled="closeBusy" @click="closeDate=c.businessDate"><strong>{{c.businessDate}}</strong><small>{{c.totals.map(x=>fmt(x.netFlowMinor,x.currency)).join(' · ')||'—'}}</small><v-icon icon="mdi-chevron-right" size="18"/></button>
   <details v-if="closes.some(x=>x.businessDate.length===10)" class="more-events"><summary>{{l({lo:'ປະຫວັດປິດຍອດລາຍວັນເດີມ',th:'ประวัติปิดยอดรายวันเดิม',en:'Previous daily closes'})}}</summary><div v-for="c in closes.filter(x=>x.businessDate.length===10)" :key="c.businessDate" class="row"><strong>{{c.businessDate}}</strong><small>{{c.totals.map(x=>fmt(x.netFlowMinor,x.currency)).join(' · ')||'—'}}</small></div></details>
  </section>
  <div v-show="view==='record'" class="sheet"><h2>{{l({lo:'ບັນທຶກການເງິນ',th:'บันทึกการเงิน',en:'Record cash evidence'})}}</h2>
   <form @submit.prevent="save"><div class="fields"><label>{{l({lo:'ປະເພດ',th:'ประเภท',en:'Type'})}}<select v-model="kind"><option value="expense">{{l({lo:'ລາຍຈ່າຍ',th:'รายจ่าย',en:'Expense'})}}</option><option value="receipt">{{l({lo:'ຮັບເງິນ',th:'รับเงิน',en:'Receipt'})}}</option><option value="refund">{{l({lo:'ຄືນເງິນ',th:'คืนเงิน',en:'Refund'})}}</option></select></label>
   <p v-if="dateClosed" role="alert">{{l({lo:'ໄລຍະນີ້ປິດຍອດແລ້ວ. ເລືອກວັນທີທີ່ຍັງເປີດ.',th:'งวดนี้ปิดยอดแล้ว เลือกวันที่ยังเปิด',en:'This cash period is closed. Choose an open date.'})}}</p><label v-if="kind==='expense'">{{l({lo:'ປະເພດລາຍຈ່າຍ',th:'ประเภทรายจ่าย',en:'Expense category'})}}<select v-model="category"><option v-for="c in categories" :key="c" :value="c">{{catLabel(c)}}</option></select></label>
   <label v-else>{{l({lo:'ອໍເດີ (ບໍ່ແມ່ນ COD)',th:'ออเดอร์ (ไม่ใช่ COD)',en:'Order (non-COD)'})}}<select v-model="orderID" required><option value="">—</option><option v-for="o in eligible" :key="o.id" :value="o.id">{{o.orderNumber}} · {{o.customerName}}</option></select></label>
   <label>{{l({lo:'ວິທີຈ່າຍ',th:'วิธีจ่าย',en:'Method'})}}<select v-model="method"><option value="cash">{{l({lo:'ເງິນສົດ',th:'เงินสด',en:'Cash'})}}</option><option value="transfer">{{l({lo:'ໂອນ',th:'โอน',en:'Transfer'})}}</option></select></label><label>{{l({lo:'ສະກຸນເງິນ',th:'สกุลเงิน',en:'Currency'})}}<select v-model="currency" :disabled="kind!=='expense'&&!!orderID"><option>LAK</option><option>THB</option><option>USD</option></select></label>
   <label>{{l({lo:'ຈຳນວນເງິນ',th:'จำนวนเงิน',en:'Amount'})}} · {{currency}}<NumericInput v-model="amount"  :step="currency==='LAK'?1:0.01" min="0" required/></label><label>{{l({lo:'ວັນທີຈິງ',th:'วันที่จริง',en:'Actual date'})}}<input v-model="date" type="date" :max="today" required></label><label>{{l({lo:'ເລກອ້າງອີງ',th:'เลขอ้างอิง',en:'Receipt / transfer reference'})}}<input v-model.trim="reference" maxlength="120" required></label></div><label>{{l({lo:'ໝາຍເຫດ',th:'หมายเหตุ',en:'Note'})}}<textarea v-model="note" maxlength="500" :required="kind==='expense'"></textarea></label><label class="confirm"><input v-model="confirmed" type="checkbox">{{l({lo:'ກວດສອບຫຼັກຖານເງິນແທ້ແລ້ວ. ບໍ່ແມ່ນຄຳສັ່ງໂອນ.',th:'ตรวจหลักฐานเงินจริงแล้ว ไม่ใช่คำสั่งโอน',en:'I checked the actual funds. This records evidence, not a transfer.'})}}</label><v-btn color="primary" type="submit" :loading="saving" :disabled="!valid||saving">{{l({lo:'ບັນທຶກ',th:'บันทึก',en:'Record'})}}</v-btn></form>
  </div>
  <details v-show="view==='overview'" class="sheet finance-details"><summary>{{l({lo:'ລາຍການຮັບ-ຈ່າຍຫຼ້າສຸດ',th:'รายการรับจ่ายล่าสุด',en:'Recent cash events'})}}</summary><p v-if="overview&&!overview.events.length" class="muted">{{l({lo:'ຍັງບໍ່ມີລາຍການ',th:'ยังไม่มีรายการ',en:'No recorded events'})}}</p><div v-for="e in (overview?.events||[]).slice(0,5)" :key="e.id" class="row"><div><strong>{{e.kind==='expense'?catLabel(e.category):e.kind}}</strong><small>{{formatBusinessDate(e.occurredAt)}} · {{e.reference}}</small><small>{{e.note}}</small></div><strong>{{e.kind==='receipt'?'+':'−'}} {{fmt(e.amountMinor,e.currency)}}</strong></div><details v-if="(overview?.events.length||0)>5" class="more-events"><summary>{{l({lo:"ເບິ່ງອີກ",th:"ดูเพิ่มเติม",en:"More events"})}}</summary><div v-for="e in (overview?.events||[]).slice(5)" :key="e.id" class="row"><div><strong>{{e.kind==='expense'?catLabel(e.category):e.kind}}</strong><small>{{formatBusinessDate(e.occurredAt)}} · {{e.reference}}</small><small>{{e.note}}</small></div><strong>{{e.kind==='receipt'?'+':'−'}} {{fmt(e.amountMinor,e.currency)}}</strong></div></details></details>
 </section>
</template>
<style scoped>
.finance{max-width:1100px;margin:auto;display:grid;gap:16px;padding-bottom:24px}.sheet{background:#fff;border:1px solid #dce2ea;border-radius:12px;padding:16px;min-width:0}.sheet h2{font-size:17px;margin:0 0 10px}.muted{font-size:13px;color:#5c6878;line-height:1.6}.fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,200px),1fr));gap:12px;align-items:end}label{display:grid;gap:5px;font-size:13px;min-width:0}input:not([type=checkbox]),select,textarea{min-height:44px;border:1px solid #cbd5e1;border-radius:8px;padding:8px;background:#fff;font:inherit;width:100%;min-width:0}.totals{display:grid;grid-template-columns:1fr auto;gap:8px;padding:12px 0;border-top:1px solid #e4e8ed}.totals h3{grid-column:1/-1;font-size:14px}.totals strong,.row>strong{font-variant-numeric:tabular-nums}.confirm{display:flex;min-height:44px;gap:10px;align-items:center;margin:12px 0}.confirm input{width:20px;height:20px;flex-shrink:0}.row{display:flex;justify-content:space-between;gap:12px;padding:12px 0;border-bottom:1px solid #e4e8ed;font-size:14px}.row div{display:grid;gap:4px;min-width:0;overflow-wrap:anywhere}.row small{font-size:12px;color:#5c6878}@media(max-width:639px){.sheet{padding:12px}}
.finance :deep(.packdee-page-header){margin-bottom:0}.period-fields{margin:12px 0;grid-template-columns:repeat(4,minmax(0,1fr))}@media(max-width:640px){.period-fields{grid-template-columns:repeat(2,minmax(0,1fr))}.finance :deep(.workflow-tabs){overflow:hidden}}
.cash-detail{border-top:1px solid #e4e8ed;padding-top:14px;margin-top:12px}.cash-detail h3{font-size:15px;margin:0 0 10px}.cash-lines{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:8px 12px;margin:0;font-size:14px}.cash-lines dt{min-width:0;overflow-wrap:anywhere}.cash-lines dd{margin:0;text-align:end;font-variant-numeric:tabular-nums}.cash-emphasis{font-weight:700}.finance-export{display:flex;justify-content:flex-end}
.ledger-block{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:8px}
.close-warning{color:#845a11;font-size:13px;margin:12px 0}.close-complete{display:flex;align-items:center;gap:6px;color:#24633e;font-size:13px;margin:12px 0}
.close-preview{margin:16px 0;padding:12px 0 4px;border-block:1px solid var(--color-border-subtle)}
.close-preview>h3,.close-history-title{font-size:15px;font-weight:700;margin:0 0 8px}.close-history-title{margin-top:24px}
.close-preview .totals{font-size:14px}.closed-day-row{width:100%;align-items:center;text-align:left;min-height:44px;background:transparent}.closed-day-row small{margin-left:auto}
.overview-body{display:grid;gap:12px;min-width:0}.finance-details summary,.more-events summary{cursor:pointer;min-height:44px;display:list-item;line-height:44px;font-weight:650}.finance-details[open] summary{border-bottom:1px solid var(--color-border-subtle,#dce2ea)}.finance-quick-links{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:6px}.finance-quick-links a{display:flex;align-items:center;justify-content:center;gap:6px;min-height:44px;text-decoration:none;color:rgb(var(--v-theme-primary));border:1px solid var(--color-border-subtle,#dce2ea);border-radius:10px;background:var(--color-surface,#fff);font-size:13px}.overview-body :deep(.carrier-report){margin:0}
</style>
