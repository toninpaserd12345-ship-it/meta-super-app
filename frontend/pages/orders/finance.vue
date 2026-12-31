<script setup lang="ts">
import type {ItemsResponse,Order} from '~/types/automation'
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale()
if(!can('analytics:read')||!can('settings:update'))throw createError({statusCode:403})
type Total={currency:string;receiptsMinor:number;refundsMinor:number;expenseMinor:number;codNetMinor:number;netFlowMinor:number}
type Event={id:string;kind:string;reference:string;category:string;method:string;currency:string;amountMinor:number;occurredAt:string;note:string}
type Overview={totals:Total[];events:Event[];from:string;through:string}
const today=new Date(Date.now()+7*3600000).toISOString().slice(0,10)
const route=useRoute()
const dateParam=(value:unknown,fallback:string)=>typeof value==='string'&&/^\d{4}-\d{2}-\d{2}$/.test(value)&&value<=today?value:fallback
const from=ref(dateParam(route.query.from,today.slice(0,8)+'01')),through=ref(dateParam(route.query.through,today)),overview=shallowRef<Overview>(),orders=shallowRef<Order[]>([])
if(from.value>through.value)from.value=through.value
const view=ref<'overview'|'record'|'close'>('overview')
const sections=computed(()=>[{value:'overview' as const,label:l({lo:'ຮັບ-ຈ່າຍ',th:'รับ-จ่าย',en:'Cash flow'})},{value:'record' as const,label:l({lo:'ບັນທຶກ',th:'บันทึก',en:'Record'})},{value:'close' as const,label:l({lo:'ປິດຍອດ',th:'ปิดยอด',en:'Close day'})}])

const kind=ref('expense'),reference=ref(''),orderID=ref(''),category=ref('rent'),method=ref('transfer'),currency=ref('LAK'),amount=ref<number|string>(''),date=ref(today),note=ref(''),confirmed=ref(false),busy=ref(false),saving=ref(false),problem=ref(''),done=ref('')
let seq=0
type Close={businessDate:string;closedAt:string;note:string;totals:Total[]}
const closes=shallowRef<Close[]>([]),closeDate=ref(today),closeNote=ref(''),closeConfirm=ref(false),closeBusy=ref(false),exporting=ref(false)
watch([closeDate,closeNote],()=>{closeConfirm.value=false})
watch(view,()=>{closeConfirm.value=false;confirmed.value=false})
async function closeDay(){
 const workspace=activeAccount.value?.id;if(!workspace||!closeConfirm.value||closeBusy.value)return
 closeBusy.value=true;problem.value=''
 try{await $fetch(base+'/cash-closes',{method:'POST',headers:{'X-Packdee-Workspace':workspace},body:{date:closeDate.value,note:closeNote.value,confirmed:true},retry:0});if(workspace===activeAccount.value?.id){closeConfirm.value=false;done.value=l({lo:'ປິດຍອດເງິນແລ້ວ',th:'ปิดยอดแล้ว',en:'Cash day closed.'});await load()}}
 catch{problem.value=l({lo:'ປິດຍອດບໍ່ໄດ້',th:'ปิดยอดไม่ได้',en:'Unable to close day.'})}finally{closeBusy.value=false}
}
async function exportCash(){
 const workspace=activeAccount.value?.id;if(!workspace||exporting.value)return
 exporting.value=true
 try{const text=await $fetch<string>(base+'/cash-export',{query:{from:from.value,through:through.value},headers:{'X-Packdee-Workspace':workspace},retry:0});if(workspace!==activeAccount.value?.id)return;const url=URL.createObjectURL(new Blob([text],{type:'text/csv;charset=utf-8'}));const el=document.createElement('a');el.href=url;el.download='packdee-cash-'+from.value+'-'+through.value+'.csv';el.click();URL.revokeObjectURL(url)}
 catch{problem.value=l({lo:'Export ບໍ່ສຳເລັດ',th:'ส่งออกไม่สำเร็จ',en:'Unable to export.'})}finally{exporting.value=false}
}
const base='/api/proxy/api/v1/orders'
const categories=['rent','salary','utilities','equipment','purchase_payment','tax','other','ads_payment','shipping_payment','return_shipping_payment','insurance_payment','packaging_purchase']
const catLabel=(x:string)=>({rent:l({lo:'ຄ່າເຊົ່າ',th:'ค่าเช่า',en:'Rent'}),salary:l({lo:'ເງິນເດືອນ',th:'เงินเดือน',en:'Salary'}),utilities:l({lo:'ນ້ຳ/ໄຟ',th:'ค่าน้ำไฟ',en:'Utilities'}),equipment:l({lo:'ອຸປະກອນ',th:'อุปกรณ์',en:'Equipment'}),purchase_payment:l({lo:'ຈ່າຍຊື້ເຂົ້າ',th:'จ่ายซื้อเข้า',en:'Purchase payment'}),tax:l({lo:'ພາສີ',th:'ภาษี',en:'Tax'}),other:l({lo:'ອື່ນໆ',th:'อื่นๆ',en:'Other'}),ads_payment:l({lo:'ຈ່າຍ Ads',th:'จ่าย Ads',en:'Ads payment'}),shipping_payment:l({lo:'ຈ່າຍຂົນສົ່ງ',th:'จ่ายขนส่ง',en:'Shipping payment'}),return_shipping_payment:l({lo:'ຄ່າຕີກັບ',th:'ค่าตีกลับ',en:'Return freight payment'}),insurance_payment:l({lo:'ຄ່າປະກັນຂົນສົ່ງ',th:'ประกันขนส่ง',en:'Carrier insurance payment'}),packaging_purchase:l({lo:'ຊື້ວັດສະດຸຫຸ້ມຫໍ່',th:'ซื้อบรรจุภัณฑ์',en:'Packaging purchase'})}[x]||x)
const eligible=computed(()=>orders.value.filter(o=>!o.isCod&&o.fulfillmentStatus!=='cancelled'))
const scale=(c:string)=>c==='LAK'?1:100
const fmt=(n:number,c:string)=>(n/scale(c)).toLocaleString('en-US',{maximumFractionDigits:c==='LAK'?0:2})+' '+c
const minor=computed(()=>Math.round(Number(amount.value)*scale(currency.value)))
const dateClosed=computed(()=>closes.value.some(x=>x.businessDate===date.value))
const valid=computed(()=>!dateClosed.value&&confirmed.value&&!!reference.value.trim()&&amount.value!==''&&minor.value>0&&Math.abs(minor.value-Number(amount.value)*scale(currency.value))<0.00001&&!!date.value&&(kind.value==='expense'?!!note.value.trim():!!orderID.value))
watch([kind,reference,orderID,category,method,currency,amount,date,note],()=>{confirmed.value=false})
watch(orderID,()=>{const o=eligible.value.find(o=>o.id===orderID.value);if(o)currency.value=o.currency})
async function load(){
 const workspace=activeAccount.value?.id
 if(!workspace||!from.value||!through.value||from.value>through.value)return
 const key=++seq;busy.value=true;problem.value=''
 try{const headers={'X-Packdee-Workspace':workspace};const [m,o,c]=await Promise.all([$fetch<Overview>(base+'/cash-overview',{query:{from:from.value,through:through.value},headers,retry:0}),$fetch<ItemsResponse<Order>>(base,{headers,retry:0}),$fetch<{items:Close[]}>(base+'/cash-closes',{headers,retry:0})]);if(key===seq&&workspace===activeAccount.value?.id){overview.value=m;orders.value=o.items||[];closes.value=c.items||[]}}
 catch{if(key===seq)problem.value=l({lo:'ໂຫຼດ Ledger ບໍ່ສຳເລັດ',th:'โหลดบัญชีไม่สำเร็จ',en:'Unable to load ledger.'})}finally{if(key===seq)busy.value=false}
}
async function save(){
 const workspace=activeAccount.value?.id
 if(!workspace||saving.value||!valid.value)return
 saving.value=true;problem.value='';done.value=''
 try{await $fetch(base+'/cash-events',{method:'POST',headers:{'X-Packdee-Workspace':workspace},retry:0,body:{kind:kind.value,reference:reference.value.trim(),orderId:kind.value==='expense'?'':orderID.value,category:kind.value==='expense'?category.value:'',method:method.value,currency:currency.value,amountMinor:minor.value,date:date.value,note:note.value.trim(),confirmed:true}});if(workspace!==activeAccount.value?.id)return;reference.value='';amount.value='';note.value='';confirmed.value=false;done.value=l({lo:'ບັນທຶກເງິນແທ້ແລ້ວ.',th:'บันทึกเงินเรียบร้อย',en:'Cash evidence recorded.'});await load()}
 catch{problem.value=l({lo:'ບັນທຶກບໍ່ສຳເລັດ. ກວດຍອດ, ເລກອ້າງອີງ ແລະ Order.',th:'บันทึกไม่สำเร็จ ตรวจยอด เลขอ้างอิง และออเดอร์',en:'Not recorded. Check amount, reference and order.'})}finally{saving.value=false}
}
watch(()=>activeAccount.value?.id,()=>{seq++;overview.value=undefined;orders.value=[];closes.value=[];closeConfirm.value=false;reference.value='';orderID.value='';amount.value='';note.value='';confirmed.value=false;done.value='';problem.value='';void load()})
onMounted(()=>void load())
</script>
<template>
 <section class="finance">
  <AppPageHeader :title="l({lo:'ການເງິນ',th:'การเงิน',en:'Finance'})"><v-btn variant="text" prepend-icon="mdi-arrow-left" to="/orders/owner-overview">{{l({lo:'ພາບລວມ',th:'ภาพรวม',en:'Overview'})}}</v-btn></AppPageHeader>
  <AppWorkflowTabs v-model="view" :items="sections" :label="l({lo:'ການເງິນ',th:'การเงิน',en:'Finance'})" :disabled="saving||closeBusy"/>
  <p v-if="problem||done" class="sheet" role="status">{{problem||done}}</p>
  <div v-show="view==='overview'" class="sheet"><h2>{{l({lo:'ເງິນຮັບ-ຈ່າຍທີ່ກວດບັນທຶກແລ້ວ',th:'เงินรับจ่ายที่ตรวจแล้ว',en:'Recorded cash flow'})}}</h2><p class="muted">{{l({lo:'ຕາມວັນທີເງິນເຂົ້າ/ອອກ ບໍ່ແມ່ນວັນສ້າງ Order. ບໍ່ແມ່ນກຳໄລ; ບໍ່ລວມລາຍການຍັງບໍ່ກວດເງິນ.',th:'ตามวันที่เงินจริงเข้าออก ไม่ใช่วันสร้างออเดอร์ ไม่ใช่กำไร ไม่รวมรายการที่ยังไม่ตรวจเงิน',en:'Actual receipt/payment dates, not order dates. This is cash flow, not profit; unrecorded payments are excluded.'})}}</p>
   <div class="fields period-fields"><label>{{l({lo:'ແຕ່ວັນທີ',th:'ตั้งแต่',en:'From'})}}<input v-model="from" type="date" :max="through"/></label><label>{{l({lo:'ຮອດວັນທີ',th:'ถึง',en:'Through'})}}<input v-model="through" type="date" :min="from" :max="today"/></label><v-btn color="primary" :loading="busy" @click="load">{{l({lo:'ເບິ່ງລາຍງານ',th:'ดูรายงาน',en:'View'})}}</v-btn><v-btn variant="outlined" :loading="exporting" prepend-icon="mdi-download" @click="exportCash">CSV</v-btn></div>
   <v-skeleton-loader v-if="busy&&!overview" type="article" aria-busy="true"/>
   <p v-if="overview" class="muted">{{overview.from}} – {{overview.through}} · ICT</p>
   <div v-for="r in overview?.totals||[]" :key="r.currency" class="totals"><h3>{{r.currency}}</h3><span>{{l({lo:'ຮັບເງິນຂາຍ',th:'เงินรับขาย',en:'Sales receipts'})}}</span><strong>{{fmt(r.receiptsMinor,r.currency)}}</strong><span>COD net</span><strong>{{fmt(r.codNetMinor,r.currency)}}</strong><span>{{l({lo:'ຄືນເງິນ',th:'คืนเงิน',en:'Refunds'})}}</span><strong>− {{fmt(r.refundsMinor,r.currency)}}</strong><span>{{l({lo:'ລາຍຈ່າຍ',th:'รายจ่าย',en:'Expenses'})}}</span><strong>− {{fmt(r.expenseMinor,r.currency)}}</strong><span>{{l({lo:'ເງິນໝູນວຽນສຸດທິ',th:'กระแสเงินสดสุทธิ',en:'Net cash movement'})}}</span><strong>{{fmt(r.netFlowMinor,r.currency)}}</strong></div>
   <p v-if="overview&&!overview.totals.length" class="muted">{{l({lo:'ຍັງບໍ່ມີເງິນຮັບ/ຈ່າຍທີ່ບັນທຶກໃນຊ່ວງນີ້.',th:'ไม่มีรายการบันทึกในช่วงนี้',en:'No recorded cash events in this period.'})}}</p>
  </div>
  <div v-show="view==='close'" class="sheet"><h2>{{l({lo:'ປິດຍອດປະຈຳວັນ',th:'ปิดยอดประจำวัน',en:'Close cash day'})}}</h2><p class="muted">{{l({lo:'ປິດຍອດທີ່ບັນທຶກແລ້ວຕາມຫຼັກຖານ; ບໍ່ແມ່ນການປິດກຳໄລທັງໝົດ.',th:'ปิดยอดที่บันทึกตามหลักฐาน ไม่ใช่การปิดกำไรทั้งหมด',en:'Close the recorded cash day, not the full profit statement.'})}}</p><div class="fields"><label>{{l({lo:'ວັນທີ',th:'วันที่',en:'Date'})}}<input v-model="closeDate" type="date" :max="today"></label><label>{{l({lo:'ໝາຍເຫດ',th:'หมายเหตุ',en:'Note'})}}<input v-model="closeNote" maxlength="500"></label></div><label class="confirm"><input v-model="closeConfirm" type="checkbox">{{l({lo:'ຢືນຢັນການປິດຍອດວັນນີ້',th:'ยืนยันปิดยอดวันนี้',en:'Confirm this day’s cash close'})}}</label><v-btn color="primary" :disabled="!closeConfirm||closeBusy" :loading="closeBusy" @click="closeDay">{{l({lo:'ປິດຍອດ',th:'ปิดยอด',en:'Close day'})}}</v-btn><div v-for="c in closes" :key="c.businessDate" class="row"><strong>{{c.businessDate}}</strong><small>{{c.totals.map(x=>fmt(x.netFlowMinor,x.currency)).join(' · ')||'—'}}</small></div></div>
  <div v-show="view==='record'" class="sheet"><h2>{{l({lo:'ບັນທຶກການເງິນ',th:'บันทึกการเงิน',en:'Record cash evidence'})}}</h2>
   <form @submit.prevent="save"><div class="fields"><label>{{l({lo:'ປະເພດ',th:'ประเภท',en:'Type'})}}<select v-model="kind"><option value="expense">{{l({lo:'ລາຍຈ່າຍ',th:'รายจ่าย',en:'Expense'})}}</option><option value="receipt">{{l({lo:'ຮັບເງິນ',th:'รับเงิน',en:'Receipt'})}}</option><option value="refund">{{l({lo:'ຄືນເງິນ',th:'คืนเงิน',en:'Refund'})}}</option></select></label>
   <p v-if="dateClosed" role="alert">{{l({lo:'ວັນທີນີ້ປິດຍອດແລ້ວ. ເລືອກວັນທີທີ່ຍັງເປີດ.',th:'วันที่นี้ปิดยอดแล้ว เลือกวันที่ยังเปิด',en:'This cash date is closed. Choose an open date.'})}}</p><label v-if="kind==='expense'">{{l({lo:'ປະເພດລາຍຈ່າຍ',th:'ประเภทรายจ่าย',en:'Expense category'})}}<select v-model="category"><option v-for="c in categories" :key="c" :value="c">{{catLabel(c)}}</option></select></label>
   <label v-else>{{l({lo:'ອໍເດີ (ບໍ່ແມ່ນ COD)',th:'ออเดอร์ (ไม่ใช่ COD)',en:'Order (non-COD)'})}}<select v-model="orderID" required><option value="">—</option><option v-for="o in eligible" :key="o.id" :value="o.id">{{o.orderNumber}} · {{o.customerName}}</option></select></label>
   <label>{{l({lo:'ວິທີຈ່າຍ',th:'วิธีจ่าย',en:'Method'})}}<select v-model="method"><option value="cash">{{l({lo:'ເງິນສົດ',th:'เงินสด',en:'Cash'})}}</option><option value="transfer">{{l({lo:'ໂອນ',th:'โอน',en:'Transfer'})}}</option></select></label><label>{{l({lo:'ສະກຸນເງິນ',th:'สกุลเงิน',en:'Currency'})}}<select v-model="currency" :disabled="kind!=='expense'&&!!orderID"><option>LAK</option><option>THB</option><option>USD</option></select></label>
   <label>{{l({lo:'ຈຳນວນເງິນ',th:'จำนวนเงิน',en:'Amount'})}}<input v-model="amount" type="number" :step="currency==='LAK'?1:0.01" min="0" required></label><label>{{l({lo:'ວັນທີຈິງ',th:'วันที่จริง',en:'Actual date'})}}<input v-model="date" type="date" :max="today" required></label><label>{{l({lo:'ເລກອ້າງອີງ',th:'เลขอ้างอิง',en:'Receipt / transfer reference'})}}<input v-model.trim="reference" maxlength="120" required></label></div><label>{{l({lo:'ໝາຍເຫດ',th:'หมายเหตุ',en:'Note'})}}<textarea v-model="note" maxlength="500" :required="kind==='expense'"></textarea></label><label class="confirm"><input v-model="confirmed" type="checkbox">{{l({lo:'ກວດສອບຫຼັກຖານເງິນແທ້ແລ້ວ. ບໍ່ແມ່ນຄຳສັ່ງໂອນ.',th:'ตรวจหลักฐานเงินจริงแล้ว ไม่ใช่คำสั่งโอน',en:'I checked the actual funds. This records evidence, not a transfer.'})}}</label><v-btn color="primary" type="submit" :loading="saving" :disabled="!valid||saving">{{l({lo:'ບັນທຶກ',th:'บันทึก',en:'Record'})}}</v-btn></form>
  </div>
  <div v-show="view==='overview'" class="sheet"><h2>{{l({lo:'ລາຍການຮັບ-ຈ່າຍຫຼ້າສຸດ',th:'รายการรับจ่ายล่าสุด',en:'Recent cash events'})}}</h2><p v-if="overview&&!overview.events.length" class="muted">{{l({lo:'ຍັງບໍ່ມີລາຍການ',th:'ยังไม่มีรายการ',en:'No recorded events'})}}</p><div v-for="e in overview?.events||[]" :key="e.id" class="row"><div><strong>{{e.kind==='expense'?catLabel(e.category):e.kind}}</strong><small>{{new Date(e.occurredAt).toLocaleDateString()}} · {{e.reference}}</small><small>{{e.note}}</small></div><strong>{{e.kind==='receipt'?'+':'−'}} {{fmt(e.amountMinor,e.currency)}}</strong></div></div>
 </section>
</template>
<style scoped>
.finance{max-width:1100px;margin:auto;display:grid;gap:16px;padding-bottom:24px}.sheet{background:#fff;border:1px solid #dce2ea;border-radius:12px;padding:16px;min-width:0}.sheet h2{font-size:17px;margin:0 0 10px}.muted{font-size:13px;color:#5c6878;line-height:1.6}.fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,200px),1fr));gap:12px;align-items:end}label{display:grid;gap:5px;font-size:13px;min-width:0}input:not([type=checkbox]),select,textarea{min-height:44px;border:1px solid #cbd5e1;border-radius:8px;padding:8px;background:#fff;font:inherit;width:100%;min-width:0}.totals{display:grid;grid-template-columns:1fr auto;gap:8px;padding:12px 0;border-top:1px solid #e4e8ed}.totals h3{grid-column:1/-1;font-size:14px}.totals strong,.row>strong{font-variant-numeric:tabular-nums}.confirm{display:flex;min-height:44px;gap:10px;align-items:center;margin:12px 0}.confirm input{width:20px;height:20px;flex-shrink:0}.row{display:flex;justify-content:space-between;gap:12px;padding:12px 0;border-bottom:1px solid #e4e8ed;font-size:14px}.row div{display:grid;gap:4px;min-width:0;overflow-wrap:anywhere}.row small{font-size:12px;color:#5c6878}@media(max-width:639px){.sheet{padding:12px}}
.finance :deep(.packdee-page-header){margin-bottom:0}.period-fields{margin:12px 0;grid-template-columns:repeat(4,minmax(0,1fr))}@media(max-width:640px){.period-fields{grid-template-columns:repeat(2,minmax(0,1fr))}.finance :deep(.workflow-tabs){overflow:hidden}}
</style>
