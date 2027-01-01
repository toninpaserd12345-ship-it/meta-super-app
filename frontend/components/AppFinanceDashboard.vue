<script setup lang="ts">
const props=defineProps<{overview?:{from:string;through:string;totals:{currency:string;receiptsMinor:number;refundsMinor:number;expenseMinor:number;codNetMinor:number;netFlowMinor:number;advanceRecoveryMinor?:number;bankCodMinor?:number;externalCodMinor?:number}[]};loading:boolean}>()
const {activeAccount,can}=useAuth(),{l}=useLocale(),route=useRoute()
const tr=(lo:string,th:string,en:string)=>l({lo,th,en})
const currency=ref(['LAK','THB','USD'].includes(String(route.query.currency))?String(route.query.currency):'LAK')
type Profit={filter:{from:string;through:string;currency:string};operatingContribution:number|null;savedSpend:number|null;cohort:Record<string,number>;cash:Record<string,number>;missing:Record<string,number>}
type Source={source:string;deliveredGrossMinor:number;shippedEstimateMinor:number;returnedGrossMinor:number;receiptMinor:number;codNetLak:number;refundMinor:number}
type Revenue={sources:Source[];deliveredGrossMinor:number;shippedEstimateMinor:number;returnedGrossMinor:number;deliveredOrders:number;shippedOrders:number;returnedOrders:number}
type Owner={financeRevenue?:Revenue;filter:{from:string;through:string;currency:string};cod:{remainingLak:number;legacyOrders:number;legacyGrossLak?:number;expectedOpenLak:number;expectedOpenOrders:number};capital:{codOutstandingLak:number;advanceOutstandingLak:number};queues:Record<string,{count:number}>;carrierFollowups?:{days3:number;days5:number;days7:number;returning:number}}
type CarrierTiming={provider:string;averageDeliveryDays?:number;deliveryTimesKnown:number}
const timing=shallowRef<CarrierTiming>()
const profit=shallowRef<Profit>(),owner=shallowRef<Owner>(),busyProfit=ref(false),busyOwner=ref(false),profitError=ref(false),ownerError=ref(false)
let revision=0
const period=computed(()=>props.overview?{from:props.overview.from,through:props.overview.through,currency:currency.value}:null)
function validPeriod(result:{filter?:{from:string;through:string;currency:string}},p:{from:string;through:string;currency:string}){return result.filter?.from===p.from&&result.filter?.through===p.through&&result.filter?.currency===p.currency}
async function load(){
 const id=activeAccount.value?.id,p=period.value,key=++revision
 profit.value=undefined;owner.value=undefined;timing.value=undefined;busyProfit.value=false;busyOwner.value=false;profitError.value=false;ownerError.value=false
 if(!id||!p)return
 const headers={'X-Packdee-Workspace':id},fresh=()=>revision===key&&id===activeAccount.value?.id
 busyProfit.value=true
 const profitRequest=$fetch<Profit>('/api/proxy/api/v1/orders/profit-statement',{query:p,headers,retry:0}).then(r=>{if(!fresh())return;if(!validPeriod(r,p)||!(r.operatingContribution===null||Number.isFinite(r.operatingContribution)))throw Error('Unverified report');profit.value=r}).catch(()=>{if(fresh())profitError.value=true}).finally(()=>{if(fresh())busyProfit.value=false})
 let ownerRequest:Promise<void>=Promise.resolve()
 if(can('orders:read')){
  busyOwner.value=true
  ownerRequest=$fetch<Owner>('/api/proxy/api/v1/orders/owner-overview',{query:{...p,channel:'',warehouse:''},headers,retry:0}).then(r=>{if(!fresh())return;if(!validPeriod(r,p)||!r.cod||!r.capital)throw Error('Unverified COD');owner.value=r}).catch(()=>{if(fresh())ownerError.value=true}).finally(()=>{if(fresh())busyOwner.value=false})
 }
 const timingRequest=$fetch<{from:string;through:string;observations:CarrierTiming[]}>('/api/proxy/api/v1/orders/carrier-performance',{query:{from:p.from,through:p.through},headers,retry:0}).then(r=>{if(fresh()&&r.from===p.from&&r.through===p.through)timing.value=r.observations?.find(x=>x.provider==='Anousith Express')}).catch(()=>{})
 await Promise.all([profitRequest,ownerRequest,timingRequest])
}
watch([()=>props.overview,currency,()=>activeAccount.value?.id],()=>void load(),{immediate:true})
const cash=computed(()=>props.overview?props.overview.totals.find(x=>x.currency===currency.value)||{receiptsMinor:0,codNetMinor:0,expenseMinor:0,refundsMinor:0,netFlowMinor:0,advanceRecoveryMinor:0,bankCodMinor:0,externalCodMinor:0}:null)
const valid=(n:unknown):n is number=>typeof n==='number'&&Number.isFinite(n)
const money=(n:unknown,c=currency.value)=>valid(n)?(n/(c==='LAK'?1:100)).toLocaleString('en-US',{maximumFractionDigits:c==='LAK'?0:2})+' '+c:'—'
const revenue=computed(()=>owner.value?.financeRevenue)
const projected=computed(()=>revenue.value&&valid(revenue.value.deliveredGrossMinor)&&valid(revenue.value.shippedEstimateMinor)?revenue.value.deliveredGrossMinor+revenue.value.shippedEstimateMinor:null)
const sourceLabel=(key:string)=>({anousith:'Anousith',other_carrier:tr('ຂົນສົ່ງອື່ນ','ขนส่งอื่น','Other carrier'),pos:tr('ໜ້າຮ້ານ / POS','หน้าร้าน / POS','In-store POS'),pickup:tr('ຮັບເອງ','รับเอง','Pickup'),other:tr('ອື່ນໆ / ລໍກວດ','อื่นๆ / รอตรวจ','Other / unclassified')}[key]||key)
const sourceRows=computed(()=>revenue.value?.sources||[])
const sourceCash=(r:Source)=>valid(r.receiptMinor)&&valid(r.codNetLak)?r.receiptMinor+r.codNetLak:null
const collected=computed(()=>cash.value?cash.value.receiptsMinor+cash.value.codNetMinor:null)
const missingCount=computed(()=>Object.values(profit.value?.missing||{}).reduce((a,b)=>a+(valid(b)?b:0),0))
const costs=computed(()=>[
 {name:tr('ຕົ້ນທຶນສິນຄ້າ','ต้นทุนสินค้า','Product cost'),value:profit.value&&valid(profit.value.cohort?.cogs)&&valid(profit.value.cohort?.recoveredCogs)?profit.value.cohort.cogs-profit.value.cohort.recoveredCogs:null},
 {name:tr('ຄ່າ Ads','ค่า Ads','Ad spend'),value:profit.value?.savedSpend,ad:true},
 {name:tr('ຄ່າບໍລິການ','ค่าบริการ','Shipping service'),value:profit.value?.cohort?.shipping},
 {name:tr('ຄ່າທຳນຽມ','ค่าธรรมเนียม','Fees'),value:profit.value?.cohort?.fees},
 {name:tr('ຄ່າຕີກັບ','ค่าตีกลับ','Return freight'),value:profit.value?.cohort?.returnFreight},
 {name:tr('ຄ່າຫຸ້ມຫໍ່','ค่าบรรจุภัณฑ์','Packaging'),value:profit.value?.cohort?.packaging},
 {name:tr('ຄ່າດຳເນີນງານ','ค่าดำเนินงาน','Operating costs'),value:profit.value?.cash?.overhead},
])
const ageRows=computed(()=>[
 {label:'3–4 '+tr('ມື້','วัน','days'),count:owner.value?.carrierFollowups?.days3},
 {label:'5–6 '+tr('ມື້','วัน','days'),count:owner.value?.carrierFollowups?.days5},
 {label:'7+ '+tr('ມື້','วัน','days'),count:owner.value?.carrierFollowups?.days7},
 {label:tr('ຕີກັບ','ตีกลับ','Returning'),count:owner.value?.carrierFollowups?.returning},
])
const link=(path:string)=>({path,query:period.value||{}})
</script>
<template>
 <section class="finance-dash" aria-label="Finance dashboard">
  <div class="dash-top"><h2>{{tr('ພາບລວມເງິນ','ภาพรวมเงิน','Money overview')}}</h2><select v-model="currency" :aria-label="tr('ສະກຸນເງິນ','สกุลเงิน','Currency')"><option v-for="c in ['LAK','THB','USD']" :key="c">{{c}}</option></select></div>
  <div v-if="loading&&!overview" class="dash-loading" aria-busy="true"><v-skeleton-loader type="article"/></div>
  <div v-else class="dash-metrics">
   <article class="dash-main"><div><v-icon icon="mdi-wallet-outline" size="21"/><span>{{tr('ເງິນໝູນວຽນສຸດທິ','กระแสเงินสดสุทธิ','Net cash flow')}}</span></div><strong>{{money(cash?.netFlowMinor)}}</strong><small>{{tr('ເງິນເຂົ້າ - ອອກຈິງ','เงินจริงเข้า - ออก','Recorded cash in minus out')}}</small></article>
   <article><div><v-icon icon="mdi-arrow-down-circle-outline" size="20" color="success"/><span>{{tr('ຮັບແທ້','รับเงินจริง','Sales cash received')}}</span></div><strong>{{money(collected)}}</strong></article>
   <article><div><v-icon icon="mdi-arrow-up-circle-outline" size="20" color="warning"/><span>{{tr('ລາຍຈ່າຍ','รายจ่าย','Recorded expenses')}}</span></div><strong>{{money(cash?.expenseMinor)}}</strong></article>
   <NuxtLink class="dash-card" :to="link('/orders/cod-remittances')"><div><v-icon icon="mdi-clock-outline" size="20" color="warning"/><span>{{tr('COD ລໍໂອນ','COD รอโอน','COD awaiting remittance')}}</span><v-icon class="dash-chevron" icon="mdi-chevron-right" size="18"/></div><strong>{{busyOwner?'…':currency==='LAK'?money(owner?.cod?.remainingLak,'LAK'):'—'}}</strong><small>{{tr('ສົ່ງສຳເລັດ · ກ່ອນຫັກ','ส่งสำเร็จ · ก่อนหัก','Delivered · before fees')}}</small><small v-if="currency==='LAK'&&owner?.cod?.legacyGrossLak">{{tr('ລໍກວດຍອດໂອນ','รอตรวจยอดโอน','Unverified transfer')}}: {{money(owner.cod.legacyGrossLak,'LAK')}}</small></NuxtLink>
   <article><div><v-icon icon="mdi-check-circle-outline" color="success" size="20"/><span>{{tr('ຂາຍສຳເລັດ','ขายสำเร็จ','Delivered sale value')}}</span></div><strong>{{busyOwner?'…':money(revenue?.deliveredGrossMinor)}}</strong><small>{{tr('ລວມ COD ລໍໂອນ','รวม COD รอโอน','Includes COD receivables')}}</small></article>
   <article class="dash-forecast"><div><v-icon icon="mdi-truck-outline" size="20" color="primary"/><span>{{tr('ຄາດຮັບຈາກບິນສົ່ງ','คาดรับจากที่ส่งแล้ว','Sent orders: estimate')}}</span></div><strong>{{busyOwner?'…':money(revenue?.shippedEstimateMinor)}}</strong><small>{{tr('ຍັງບໍ່ສົ່ງສຳເລັດ','ยังไม่ส่งสำเร็จ','Not yet delivered')}}</small></article>
   <article><div><v-icon icon="mdi-package-variant-closed" size="20" color="warning"/><span>{{tr('ມູນຄ່າຕີກັບ','มูลค่าตีกลับ','Returned sale value')}}</span></div><strong>{{busyOwner?'…':money(revenue?.returnedGrossMinor)}}</strong><small>{{revenue?.returnedOrders??'—'}} {{tr('ບິນ','บิล','orders')}}</small><small v-if="cash?.refundsMinor">{{tr('ຄືນເງິນແທ້','คืนเงินจริง','Actual refunds')}}: {{money(cash.refundsMinor)}}</small></article>
   <article class="dash-forecast"><div><v-icon icon="mdi-chart-line" size="20" color="primary"/><span>{{tr('ລວມຍອດຄາດຂາຍ','ยอดขายรวมคาดการณ์','Projected sale value')}}</span></div><strong>{{busyOwner?'…':money(projected)}}</strong><small>{{tr('ຂາຍສຳເລັດ + ສົ່ງຄ້າງ','ขายสำเร็จ + ส่งค้าง','Delivered + sent orders')}}</small></article>
   <NuxtLink class="dash-card" :to="link('/orders/profit-statement')"><div><v-icon icon="mdi-chart-line" size="20" color="primary"/><span>{{tr('ກຳໄລ','กำไร','Operating profit')}}</span><v-icon class="dash-chevron" icon="mdi-chevron-right" size="18"/></div><strong v-if="busyProfit">…</strong><strong v-else-if="profit?.operatingContribution==null" class="dash-unverified">{{tr('ລໍກວດ','รอตรวจ','Unverified')}}</strong><strong v-else>{{money(profit.operatingContribution)}}</strong><small v-if="missingCount">{{missingCount.toLocaleString('en-US')}} {{tr('ຂໍ້ຕ້ອງກວດ','จุดต้องตรวจ','checks pending')}}</small></NuxtLink>
  </div>
  <section v-if="sourceRows.length" class="dash-sources"><div class="dash-row-title"><h3>{{tr('ຍອດຕາມຊ່ອງທາງ','ยอดตามช่องทาง','Sales by source')}}</h3></div><div class="source-header"><span>{{tr('ຊ່ອງທາງ','ช่องทาง','Source')}}</span><span>{{tr('ຮັບແທ້','รับจริง','Received')}}</span><span>{{tr('ຂາຍແລ້ວ','ขายแล้ว','Delivered')}}</span><span>{{tr('ຄາດຮັບ','คาดรับ','Estimated')}}</span></div><div v-for="row in sourceRows" :key="row.source" class="source-row"><strong>{{sourceLabel(row.source)}}</strong><span>{{money(sourceCash(row)).replace(' '+currency,'')}}</span><span>{{money(row.deliveredGrossMinor).replace(' '+currency,'')}}</span><span>{{money(row.shippedEstimateMinor).replace(' '+currency,'')}}</span></div><small>{{currency}} · {{tr('ຮັບແທ້ຕາມວັນເງິນເຂົ້າ','รับจริงตามวันเงินเข้า','Received by cash date')}}</small><small v-if="currency==='LAK'&&cash?.advanceRecoveryMinor">{{tr('ເງິນສຳຮອງຄືນ','เงินสำรองคืน','Advance recovered')}}: {{money(cash.advanceRecoveryMinor)}} · {{tr('ບໍ່ແມ່ນຍອດຂາຍ','ไม่ใช่ยอดขาย','Not a sale')}}</small></section>
  <section v-if="owner?.carrierFollowups||timing" class="dash-aging"><div class="dash-row-title"><h3>{{tr('ພັດສະດຸ COD ຄ້າງ','พัสดุ COD ค้าง','COD delivery aging')}}</h3><NuxtLink to="/orders/carrier-inbox">{{tr('ເບິ່ງບິນ','ดูบิล','Parcels')}} <v-icon icon="mdi-chevron-right" size="15"/></NuxtLink></div><div v-if="timing" class="dash-time"><v-icon icon="mdi-truck-outline" size="20"/><span>{{tr('ເວລາສົ່ງສະເລ່ຍ','เวลาส่งเฉลี่ย','Average transit time')}}</span><strong>{{valid(timing.averageDeliveryDays)&&timing.deliveryTimesKnown>0?timing.averageDeliveryDays.toLocaleString('en-US',{maximumFractionDigits:1})+' '+tr('ມື້','วัน','days'):'—'}}</strong><small v-if="timing.deliveryTimesKnown>0">({{timing.deliveryTimesKnown}} {{tr('ບິນ','บิล','bills')}})</small></div><div v-if="owner?.carrierFollowups" class="dash-aging-grid"><div v-for="item in ageRows" :key="item.label"><strong>{{valid(item.count)?item.count:'—'}}</strong><small>{{item.label}}</small></div></div></section>
  <div class="dash-breakdown">
   <div class="dash-row-title"><h3>{{tr('ຕົ້ນທຶນ','ต้นทุน','Costs')}}</h3><NuxtLink :to="link('/orders/profit-statement')">{{tr('ລະອຽດ','รายละเอียด','Detail')}} <v-icon icon="mdi-chevron-right" size="15"/></NuxtLink></div>
   <dl><template v-for="item in costs" :key="item.name"><dt><NuxtLink v-if="item.ad" :to="link('/orders/ad-profit')">{{item.name}} <v-icon icon="mdi-chevron-right" size="15"/></NuxtLink><span v-else>{{item.name}}</span></dt><dd>{{busyProfit?'…':money(item.value)}}</dd></template></dl>
  </div>
  <div v-if="profitError||ownerError" class="dash-error" role="status"><v-icon icon="mdi-alert-circle-outline" size="17"/><span>{{tr('ບາງຍອດຍັງໂຫຼດບໍ່ໄດ້','บางยอดยังโหลดไม่ได้','Some reports unavailable')}}</span><v-btn variant="text" size="small" @click="load">{{tr('ລອງໃໝ່','ลองใหม่','Retry')}}</v-btn></div>
 </section>
</template>
<style scoped>
.finance-dash{display:grid;gap:12px;min-width:0}.dash-top{display:flex;justify-content:space-between;align-items:center;gap:12px}.dash-top h2{font-size:19px;margin:0}.dash-top select{font:inherit;padding:8px 12px;min-height:44px;border:1px solid var(--color-border-subtle,#dce2ea);border-radius:8px;background:var(--color-surface,#fff);color:inherit}.dash-metrics{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:8px}.dash-metrics article,.dash-card{padding:14px;min-width:0;border:1px solid var(--color-border-subtle,#dce2ea);background:var(--color-surface,#fff);border-radius:12px;display:grid;gap:8px;align-content:start;text-decoration:none;color:inherit}.dash-metrics article>div,.dash-card>div{display:flex;gap:7px;align-items:center;font-size:13px;font-weight:550;min-width:0}.dash-metrics article>div span,.dash-card>div span{min-width:0}.dash-metrics strong{font-size:clamp(15px,2vw,22px);font-variant-numeric:tabular-nums;overflow-wrap:anywhere;line-height:1.4;letter-spacing:-.015em}.dash-metrics small{font-size:12px;line-height:1.4;color:inherit}.dash-metrics .dash-main{grid-column:1/-1;background:#eaf2fd;color:#173a67;border-color:#d4e4fa}.dash-metrics .dash-main strong{font-size:clamp(26px,4vw,38px)}.dash-chevron{margin-inline-start:auto;flex-shrink:0}.dash-unverified{font-size:16px!important;color:#7b4f05}.dash-sources{padding:14px;background:var(--color-surface,#fff);border:1px solid var(--color-border-subtle,#dce2ea);border-radius:12px;min-width:0}.source-header,.source-row{display:grid;grid-template-columns:minmax(80px,1.25fr) repeat(3,minmax(0,1fr));gap:6px;align-items:center;line-height:1.4;padding:8px 0}.source-header{font-size:12px;color:inherit;border-bottom:1px solid var(--color-border-subtle,#dce2ea)}.source-row{font-size:13px;border-bottom:1px solid var(--color-border-subtle,#dce2ea);font-variant-numeric:tabular-nums}.source-row span,.source-header span:not(:first-child){text-align:right;overflow-wrap:anywhere}.dash-sources>small{display:block;margin-top:8px;font-size:12px}.dash-aging{background:var(--color-surface,#fff);border:1px solid var(--color-border-subtle,#dce2ea);border-radius:12px;padding:14px}.dash-time{display:flex;align-items:center;gap:7px;flex-wrap:wrap;border-bottom:1px solid var(--color-border-subtle,#dce2ea);padding:8px 0;font-size:13px}.dash-time strong{margin-inline-start:auto;font-size:17px}.dash-aging-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:6px}.dash-aging-grid>div{display:grid;gap:4px;text-align:center;padding:8px;min-width:0}.dash-aging-grid strong{font-variant-numeric:tabular-nums;font-size:22px}.dash-aging-grid small{font-size:12px}.dash-forecast{background:#f3f7fc}.dash-breakdown{padding:16px;border:1px solid var(--color-border-subtle,#dce2ea);border-radius:12px;background:var(--color-surface,#fff)}.dash-row-title{display:flex;justify-content:space-between;align-items:center;margin-bottom:8px}.dash-row-title h3{margin:0;font-size:16px}.dash-row-title a{font-size:13px;color:rgb(var(--v-theme-primary));min-height:44px;display:flex;align-items:center}.dash-breakdown dl{margin:0;display:grid;grid-template-columns:minmax(0,1fr) auto;gap:10px;font-size:14px}.dash-breakdown dt a{color:rgb(var(--v-theme-primary));text-decoration:none}.dash-breakdown dd{margin:0;font-weight:650;text-align:right;font-variant-numeric:tabular-nums}.dash-error{display:flex;gap:6px;align-items:center;flex-wrap:wrap;font-size:13px}.dash-error button{margin-inline-start:auto}@media(max-width:760px){.dash-metrics{grid-template-columns:repeat(2,minmax(0,1fr))}.dash-metrics article,.dash-card{padding:12px}.dash-metrics strong{font-size:clamp(15px,4.75vw,20px)}}
</style>
