<script setup lang="ts">
import {forecastFreight} from '~/utils/carrier-forecast'
import {financeChartMax as chartMax,financeBarWidth as barWidth} from '~/utils/finance-chart'
import {businessDateKey,formatBusinessDateTime} from '~/utils/business-time'
const props=defineProps<{overview?:{from:string;through:string;totals:{currency:string;receiptsMinor:number;refundsMinor:number;expenseMinor:number;codNetMinor:number;netFlowMinor:number;advanceRecoveryMinor?:number;bankCodMinor?:number;externalCodMinor?:number}[]};period?:{from:string;through:string};loading:boolean}>()
const {activeAccount,can}=useAuth(),{l}=useLocale(),route=useRoute(),router=useRouter()
const tr=(lo:string,th:string,en:string)=>l({lo,th,en})
const currency=ref(['LAK','THB','USD'].includes(String(route.query.currency))?String(route.query.currency):'LAK')
watch(()=>route.query.currency,value=>{
 const next=['LAK','THB','USD'].includes(String(value))?String(value):'LAK'
 if(route.path==='/orders/finance'&&next!==currency.value)currency.value=next
})
watch(currency,value=>{
 if(router.currentRoute.value.path!=='/orders/finance'||String(route.query.currency||'LAK')===value)return
 void router.replace({path:route.path,query:{...route.query,currency:value}})
})

type ActualProfit={gross:number;refunds:number;directReceipts:number;bankCodGross:number;carrierCollectedAwaitingBank:number;productCost:number;shipping:number;fees:number;returnFreight:number;redispatchFreight?:number;packaging:number;knownOrderContribution:number;completedOrders:number;collectedOrders:number;missing:Record<string,number>;sources?:Record<string,number>;netProfit:number|null}
type Forecast={orders:number;gross:number;productCost:number;shipping:number;anousithShipping?:number;fees:number;returnFreight:number;anousithReturnFreight?:number;redispatchFreight?:number;packaging:number;missing:Record<string,number>}
type CarrierFreight={knownParcels:number;allocatedParcels?:number;originKip:number;destinationKip:number;merchantKip:number;originShopKip?:number;codDeductedKip?:number;receiverSeparateKip:number;pendingAllocationKip:number;unknownOrders:number;redispatchKip?:number;redispatchShopKip?:number;redispatchPending?:number;redispatchKnown?:number;redispatchAllocatedKip?:number}
type Profit={inventoryLoss?:{cost:number;units:number;movements:number;unknown:number};carrierFreight?:CarrierFreight;collected?:ActualProfit;forecast?:Forecast;filter:{from:string;through:string;currency:string};operatingContribution:number|null;savedSpend:number|null;cohort:Record<string,number>;cash:Record<string,number>;missing:Record<string,number>}
type Source={source:string;deliveredGrossMinor:number;shippedEstimateMinor:number;returnedGrossMinor:number;receiptMinor:number;codNetLak:number;refundMinor:number}
type Revenue={sources:Source[];reviewGrossMinor?:number;deliveredGrossMinor:number;shippedEstimateMinor:number;returnedGrossMinor:number;deliveredOrders:number;shippedOrders:number;returnedOrders:number}
type Owner={financeRevenue?:Revenue;filter:{from:string;through:string;currency:string};cod:{remainingLak:number;legacyOrders:number;legacyGrossLak?:number;expectedOpenLak:number;expectedOpenOrders:number};capital:{codOutstandingLak:number;advanceOutstandingLak:number};queues:Record<string,{count:number}>;carrierFollowups?:{days3:number;days5:number;days7:number;returning:number;awaitingBranch?:number;needsReview?:number}}
type CarrierTiming={provider:string;averageDeliveryDays?:number;deliveryTimesKnown:number}
const timing=shallowRef<CarrierTiming>()
const adEstimate=ref<number|null>(null)
const carrierEstimate=ref<number|null>(null)
const profit=shallowRef<Profit>(),owner=shallowRef<Owner>(),busyProfit=ref(false),busyOwner=ref(false),profitError=ref(false),ownerError=ref(false)
let revision=0,refreshTimer:ReturnType<typeof setInterval>|undefined
const salesCheckedAt=ref<string>()
const period=computed(()=>props.period?{...props.period,currency:currency.value}:null)
function validPeriod(result:{filter?:{from:string;through:string;currency:string}},p:{from:string;through:string;currency:string}){return result.filter?.from===p.from&&result.filter?.through===p.through&&result.filter?.currency===p.currency}
async function load(refreshOnly=false){
 if(refreshOnly&&(busyProfit.value||busyOwner.value))return
 const id=activeAccount.value?.id,p=period.value,key=++revision
 if(!refreshOnly){profit.value=undefined;owner.value=undefined;timing.value=undefined;salesCheckedAt.value=undefined;busyProfit.value=false;busyOwner.value=false}profitError.value=false;ownerError.value=false
 if(!id||!p)return
 const headers={'X-Packdee-Workspace':id},fresh=()=>revision===key&&id===activeAccount.value?.id
 busyProfit.value=true
 const profitRequest=$fetch<Profit>('/api/proxy/api/v1/orders/profit-statement',{query:p,headers,retry:0}).then(r=>{if(!fresh())return;if(!validPeriod(r,p)||!(r.operatingContribution===null||Number.isFinite(r.operatingContribution)))throw Error('Unverified report');profit.value=r;salesCheckedAt.value=new Date().toISOString()}).catch(()=>{if(fresh()){profitError.value=true;profit.value=undefined;salesCheckedAt.value=undefined}}).finally(()=>{if(fresh())busyProfit.value=false})
 let ownerRequest:Promise<void>=Promise.resolve()
 if(can('orders:read')){
  busyOwner.value=true
  ownerRequest=$fetch<Owner>('/api/proxy/api/v1/orders/owner-overview',{query:{...p,channel:'',warehouse:''},headers,retry:0}).then(r=>{if(!fresh())return;if(!validPeriod(r,p)||!r.cod||!r.capital)throw Error('Unverified COD');owner.value=r}).catch(()=>{if(fresh())ownerError.value=true}).finally(()=>{if(fresh())busyOwner.value=false})
 }
 const timingRequest=refreshOnly?Promise.resolve():$fetch<{from:string;through:string;observations:CarrierTiming[]}>('/api/proxy/api/v1/orders/carrier-performance',{query:{from:p.from,through:p.through},headers,retry:0}).then(r=>{if(fresh()&&r.from===p.from&&r.through===p.through)timing.value=r.observations?.find(x=>x.provider==='Anousith Express')}).catch(()=>{})
 await Promise.all([profitRequest,ownerRequest,timingRequest])
}
watch([()=>props.period?.from,()=>props.period?.through,()=>activeAccount.value?.id],()=>{carrierEstimate.value=null},{flush:'sync'})
watch([()=>props.period?.from,()=>props.period?.through,()=>activeAccount.value?.id],()=>{adEstimate.value=null})
watch([()=>props.period,currency,()=>activeAccount.value?.id],()=>void load(),{immediate:true})
function refreshSales(){if(document.visibilityState==='visible'&&period.value?.through===businessDateKey())void load(true)}
onMounted(()=>{refreshTimer=setInterval(refreshSales,60000);document.addEventListener('visibilitychange',refreshSales)})
onBeforeUnmount(()=>{revision++;clearInterval(refreshTimer);document.removeEventListener('visibilitychange',refreshSales)})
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
const productCost=computed(()=>profit.value&&valid(profit.value.cohort?.cogs)&&valid(profit.value.cohort?.recoveredCogs)?profit.value.cohort.cogs-profit.value.cohort.recoveredCogs:null)
const missingProductCosts=computed(()=>profit.value?.missing?.cogs_missing||0)
const productCostUnknown=computed(()=>missingProductCosts.value>0&&profit.value?.cohort?.knownProductCostOrders===0)
const costs=computed(()=>[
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
 {label:tr('ລໍສາຂາຮັບ','รอสาขารับ','Awaiting branch'),count:owner.value?.carrierFollowups?.awaitingBranch},
 {label:tr('ກວດສອບ','ตรวจสอบ','Verify data'),count:owner.value?.carrierFollowups?.needsReview},
])

const actual=computed(()=>profit.value?.collected)
const forecast=computed(()=>profit.value?.forecast)
const actualTotal=computed(()=>actual.value?actual.value.gross-actual.value.refunds:null)
const actualMissing=computed(()=>Object.values(actual.value?.missing||{}).reduce((sum,n)=>sum+n,0))
const forecastMissing=computed(()=>Object.entries(forecast.value?.missing||{}).reduce((sum,[code,n])=>sum+(currency.value==='LAK'&&carrierEstimate.value!==null&&['carrier_freight_allocation','redispatch_fee_allocation'].includes(code)?0:n),0))
const estimatedFreight=computed(()=>forecastFreight(currency.value,forecast.value,carrierEstimate.value))
// In the LAK forecast the provider's account-wide total replaces the linked
// Anousith package/return/redispatch charges; advance deductions stay in the
// actual reconciliation rather than risk double charging that estimate.
const forecastBeforeAds=computed(()=>forecast.value&&profit.value&&estimatedFreight.value&&!forecast.value.missing?.['carrier_completion_review']&&valid(profit.value.cash.overhead)?forecast.value.gross-forecast.value.productCost-estimatedFreight.value.total-forecast.value.fees-forecast.value.packaging-profit.value.cash.overhead-(currency.value==='LAK'?0:profit.value.cash.advanceCostAllocated||0)-(profit.value.inventoryLoss?.cost||0):null)
const forecastNet=computed(()=>forecastBeforeAds.value!==null&&currency.value==='LAK'&&adEstimate.value!==null?forecastBeforeAds.value-adEstimate.value:null)
const actualNetReference=computed(()=>{
 const a=actual.value
 if(!a||!profit.value||!valid(profit.value.cash.overhead)||currency.value!=='LAK'||adEstimate.value===null||a.completedOrders!==a.collectedOrders)return null
 const adsOnly=['saved_spend_coverage','ads_vat_fx_review','ads_cost_unverified']
 if(Object.keys(a.missing||{}).some(k=>!adsOnly.includes(k)))return null
 return a.knownOrderContribution-profit.value.cash.overhead-adEstimate.value-(profit.value.inventoryLoss?.cost||0)
})
const actualShownProfit=computed(()=>actual.value?.netProfit??actualNetReference.value)
const profitTone=computed(()=>actualShownProfit.value==null?'unknown':actualShownProfit.value<0?'loss':actualShownProfit.value===0?'break-even':'gain')
const profitTitle=computed(()=>actualShownProfit.value==null?tr('ກຳໄລ / ຂາດທຶນ','กำไร / ขาดทุน','Profit / loss'):actualShownProfit.value<0?tr('ຂາດທຶນສຸດທິ','ขาดทุนสุทธิ','Net loss'):actualShownProfit.value===0?tr('ຄຸ້ມທຶນ','คุ้มทุน','Break-even'):tr('ກຳໄລສຸດທິ','กำไรสุทธิ','Net profit'))
const actualUsesLiveAds=computed(()=>actual.value?.netProfit==null&&actualNetReference.value!==null)
const actualCosts=computed(()=>[
 {name:tr('ຕົ້ນທຶນສິນຄ້າ','ต้นทุนสินค้า','Product cost'),value:actual.value?.productCost},
 {name:tr('ຄ່າສົ່ງ','ค่าขนส่ง','Shipping')+(actual.value?.missing?.carrier_freight_allocation?' · '+tr('ລໍກວດ','รอตรวจ','Review'):''),value:actual.value?.shipping},
 {name:tr('ຄ່າທຳນຽມ','ค่าธรรมเนียม','Fees'),value:actual.value?.fees},
 {name:tr('ຄ່າຕີກັບ','ค่าตีกลับ','Return freight')+((actual.value?.missing?.return_freight_unconfirmed||0)>0?' · '+tr('ລໍກວດ','รอตรวจ','Review')+' '+actual.value?.missing?.return_freight_unconfirmed:''),value:actual.value?.returnFreight===0&&actual.value?.missing?.return_freight_unconfirmed?null:actual.value?.returnFreight},
 ...(actual.value?.redispatchFreight?[{name:tr('ຄ່າຝາກຕໍ່','ค่าฝากส่งต่อ','Redispatch freight'),value:actual.value.redispatchFreight}]:[]),
 ...(profit.value?.cash?.advanceCostAllocated?[{name:tr('ຄ່າຫັກ COD ເງິນຮ້ານ','ค่าหัก COD เงินร้าน','Merchant advance deductions'),value:profit.value.cash.advanceCostAllocated}]:[]),
 {name:tr('ຄ່າຫຸ້ມຫໍ່','ค่าบรรจุภัณฑ์','Packaging'),value:actual.value?.packaging},
 ...(profit.value?.inventoryLoss?.movements?[{name:tr('ສິນຄ້າເສຍ','สินค้าเสีย','Damaged inventory'),value:profit.value.inventoryLoss.unknown&&profit.value.inventoryLoss.cost===0?null:profit.value.inventoryLoss.cost}]:[]),
 {name:tr('ຄ່າ Ads + VAT','ค่า Ads + VAT','Ads + VAT'),value:currency.value==='LAK'?adEstimate.value:null},
 {name:tr('ຄ່າດຳເນີນງານ','ค่าดำเนินงาน','Operating costs'),value:profit.value?.cash?.overhead},
])
const forecastCosts=computed(()=>[
 {name:tr('ຕົ້ນທຶນສິນຄ້າ','ต้นทุนสินค้า','Product cost'),value:forecast.value?.productCost},
 ...(currency.value==='LAK'?[{name:tr('ຄ່າຝາກ Anousith ລວມ','ค่าฝาก Anousith รวม','Anousith total freight'),value:carrierEstimate.value}]:[]),
 {name:currency.value==='LAK'?tr('ຄ່າສົ່ງອື່ນ','ค่าขนส่งอื่น','Other carrier freight'):tr('ຄ່າສົ່ງ','ค่าขนส่ง','Shipping'),value:estimatedFreight.value?.other},
 {name:tr('ຄ່າທຳນຽມ','ค่าธรรมเนียม','Fees'),value:forecast.value?.fees},
 {name:tr('ຄ່າຕີກັບ','ค่าตีกลับ','Return freight')+((forecast.value?.missing?.return_freight||0)>0?' · '+tr('ລໍກວດ','รอตรวจ','Review')+' '+forecast.value?.missing?.return_freight:''),value:estimatedFreight.value?.returnFreight},
 ...(estimatedFreight.value?.redispatch?[{name:tr('ຄ່າຝາກຕໍ່','ค่าฝากส่งต่อ','Redispatch freight'),value:estimatedFreight.value.redispatch}]:[]),
 ...(currency.value!=='LAK'&&profit.value?.cash?.advanceCostAllocated?[{name:tr('ຄ່າຫັກ COD ເງິນຮ້ານ','ค่าหัก COD เงินร้าน','Merchant advance deductions'),value:profit.value.cash.advanceCostAllocated}]:[]),
 {name:tr('ຄ່າຫຸ້ມຫໍ່','ค่าบรรจุภัณฑ์','Packaging'),value:forecast.value?.packaging},
 ...(profit.value?.inventoryLoss?.movements?[{name:tr('ສິນຄ້າເສຍ','สินค้าเสีย','Damaged inventory'),value:profit.value.inventoryLoss.unknown&&profit.value.inventoryLoss.cost===0?null:profit.value.inventoryLoss.cost}]:[]),
 {name:tr('ຄ່າ Ads + VAT','ค่า Ads + VAT','Ads + VAT'),value:currency.value==='LAK'?adEstimate.value:null},
 {name:tr('ຄ່າດຳເນີນງານ','ค่าดำเนินงาน','Operating costs'),value:profit.value?.cash?.overhead},
])
// Charts are period totals, never fabricated daily trends. Unknown values
// have no bar; zero is explicitly displayed. All bars share a monetary scale.
const salesBars=computed(()=>[
 {label:tr('ຂາຍແທ້','ขายจริง','Actual sales'),value:actualTotal.value,kind:'actual'},
 {label:tr('ຄາດຄະເນ','คาดการณ์','Forecast sales'),value:forecast.value?.gross,kind:'forecast'},
])
const chartCosts=computed(()=>[
 {label:tr('ຕົ້ນທຶນສິນຄ້າ','ต้นทุนสินค้า','Product cost'),value:forecast.value?.productCost},
 ...(currency.value==='LAK'?[{label:'Anousith',value:carrierEstimate.value}]:[{label:tr('ຄ່າສົ່ງ','ค่าขนส่ง','Shipping'),value:estimatedFreight.value?.other}]),
 {label:tr('Ads + VAT','Ads + VAT','Ads + VAT'),value:currency.value==='LAK'?adEstimate.value:null},
 {label:tr('ຄ່າຕີກັບ','ค่าตีกลับ','Return freight'),value:estimatedFreight.value?.returnFreight},
 {label:tr('ຄ່າຫຸ້ມຫໍ່','ค่าบรรจุภัณฑ์','Packaging'),value:forecast.value?.packaging},
 {label:tr('ຄ່າດຳເນີນງານ','ค่าดำเนินงาน','Operating costs'),value:profit.value?.cash?.overhead},
])
const salesMax=computed(()=>chartMax(salesBars.value))
const costMax=computed(()=>chartMax(chartCosts.value))
const costChartIncomplete=computed(()=>chartCosts.value.some(r=>!valid(r.value))||forecastMissing.value>0)
const link=(path:string)=>({path,query:period.value||{}})
</script>
<template>
 <section class="finance-dash" aria-label="Finance dashboard">
  <div class="dash-top"><h2>{{tr('ພາບລວມເງິນ','ภาพรวมเงิน','Finance overview')}}</h2><select v-model="currency" :aria-label="tr('ສະກຸນເງິນ','สกุลเงิน','Currency')"><option v-for="c in ['LAK','THB','USD']" :key="c">{{c}}</option></select></div>
  <v-skeleton-loader v-if="loading&&!overview" type="article"/>
  <div v-else class="finance-summary" aria-label="Finance key figures">
   <div class="finance-kpi profit-kpi" :class="profitTone"><span><v-icon :icon="profitTone==='loss'?'mdi-trending-down':profitTone==='gain'?'mdi-trending-up':'mdi-information-outline'" size="20"/>{{profitTitle}}</span><strong>{{busyProfit?'…':actualShownProfit==null?tr('ລໍກວດ','รอตรวจ','Unverified'):money(actualShownProfit)}}</strong><small v-if="actualUsesLiveAds&&adEstimate!==0">{{tr('ຄາດຄ່າ Ads','ประมาณค่า Ads','Estimated Ads')}}</small><small v-else-if="actualShownProfit==null&&actual?.knownOrderContribution!=null">{{tr('ກ່ອນຄ່າຮ່ວມ','ก่อนค่าใช้จ่ายร่วม','Before shared costs')}} {{money(actual.knownOrderContribution)}}</small></div>
   <div class="finance-kpi"><span>{{tr('ເງິນຮັບແທ້','ยอดเงินได้รับจริง','Actual money received')}}</span><strong>{{money(profit?.cash?.totalMoneyIn)}}</strong><small>{{tr('ຕາມວັນຮັບເງິນ','ตามวันรับเงิน','Payment date')}}</small></div>
  </div>
  <div class="finance-charts" v-if="!loading||overview">
   <section class="finance-chart sales-chart" aria-label="Sales comparison">
    <div class="chart-heading"><h3>{{tr('ຍອດຂາຍ','ยอดขาย','Sales')}}</h3><small>{{currency}}</small></div>
    <div v-for="row in salesBars" :key="row.kind" class="chart-row">
     <div class="chart-label"><span>{{row.label}}</span><strong>{{money(row.value)}}</strong></div>
     <div class="chart-track" aria-hidden="true"><div v-if="valid(row.value)" class="chart-fill" :data-kind="row.kind" :style="{width:barWidth(row.value,salesMax)}"/></div>
    </div>
    <div class="chart-result" :data-tone="forecastNet===null?'unknown':forecastNet<0?'loss':'gain'"><span>{{forecastNet!==null&&forecastNet<0?tr('ຂາດທຶນຄາດຄະເນ','ขาดทุนคาดการณ์','Forecast loss'):tr('ກຳໄລຄາດຄະເນ','กำไรคาดการณ์','Forecast profit')}}</span><strong>{{money(forecastNet)}}</strong></div>
    <small v-if="salesCheckedAt" class="chart-note">{{tr('ອັບເດດ','อัปเดต','Updated')}} {{formatBusinessDateTime(salesCheckedAt)}} ICT</small>
   </section>
   <section class="finance-chart cost-chart" aria-label="Forecast expense comparison">
    <div class="chart-heading"><h3>{{tr('ຄ່າໃຊ້ຈ່າຍຫຼັກ (ຄາດ)','ค่าใช้จ่ายหลัก (คาดการณ์)','Main forecast costs')}}</h3><small>{{currency}}</small></div>
    <div v-for="row in chartCosts" :key="row.label" class="chart-row expense-row">
     <div class="chart-label"><span>{{row.label}}</span><strong>{{money(row.value)}}</strong></div>
     <div class="chart-track" aria-hidden="true"><div v-if="valid(row.value)" class="chart-fill" data-kind="expense" :style="{width:barWidth(row.value,costMax)}"/></div>
    </div>
    <small v-if="costChartIncomplete" class="chart-note chart-warning"><v-icon icon="mdi-information-outline" size="16"/>{{tr('ບາງລາຍຈ່າຍຍັງລໍກວດ','บางค่าใช้จ่ายรอตรวจสอบ','Some costs remain unverified')}}</small>
    <small v-if="currency==='LAK'" class="chart-note">{{tr('Anousith: ລວມທັງບັນຊີ','Anousith: รวมทั้งบัญชี','Anousith: entire carrier account')}}</small>
   </section>
  </div>
  <div class="report-disclosures" v-if="period">
   <details class="report-disclosure">
    <summary><span><v-icon icon="mdi-truck-outline" size="20"/> Anousith</span><strong>{{money(carrierEstimate,'LAK')}}</strong><v-icon class="disclosure-chevron" icon="mdi-chevron-down" size="20"/></summary>
    <AppCarrierFinanceReport :from="period.from" :through="period.through" :refresh-key="props.period" auto-load @forecast-fee="carrierEstimate=$event"/>
   </details>
   <details class="report-disclosure">
    <summary><span><v-icon icon="mdi-bullhorn-outline" size="20"/> Ads + VAT</span><strong>{{money(adEstimate,'LAK')}}</strong><v-icon class="disclosure-chevron" icon="mdi-chevron-down" size="20"/></summary>
    <section class="dash-breakdown"><div class="dash-row-title"><h3>{{tr('ຄ່າ Ads + VAT','ค่า Ads + VAT','Ads + VAT')}}</h3><NuxtLink :to="link('/orders/ad-profit')">{{tr('ລາຍລະອຽດ','รายละเอียด','Details')}} <v-icon icon="mdi-chevron-right" size="15"/></NuxtLink></div><AppFinanceAdSpend :from="period.from" :through="period.through" :currency="currency" :saved-spend="profit?.savedSpend" :refresh-key="props.period" @estimate="adEstimate=$event" @saved="load"/></section>
   </details>
  </div>
  <div v-if="!loading||overview" class="finance-two">
   <details class="report-disclosure statement-disclosure actual-statement"><summary><span><v-icon icon="mdi-check-circle-outline" size="20"/> {{tr('ລາຍລະອຽດຍອດຮັບແທ້','รายละเอียดรับจริง','Actual sales details')}}</span><v-icon class="disclosure-chevron" icon="mdi-chevron-down" size="20"/></summary><div class="finance-statement">
    <div class="statement-header"><v-icon icon="mdi-check-circle-outline" color="success" size="22"/><h3>{{tr('ຮັບໄດ້ຈິງ','ได้รับเงินจริง','Actually collected')}}</h3></div>
    <div class="statement-hero"><small>{{tr('ຍອດຂາຍຮັບແທ້','ยอดขายรับเงินจริง','Actual sales collected')}}</small><strong>{{busyProfit?'…':money(actualTotal)}}</strong><small>{{tr('ລວມເງິນທີ່ຂົນສົ່ງເກັບແລ້ວ · ຕາມອໍເດີຊ່ວງນີ້','รวมเงินที่ขนส่งเก็บแล้ว · ตามออเดอร์ช่วงนี้','Includes verified carrier collections · order-date period')}}</small></div>
    <dl class="statement-lines">
     <dt>{{tr('ຮັບຈາກການຂາຍ','รับจากการขาย','Direct receipts')}}</dt><dd>{{money(actual?.directReceipts)}}</dd>
     <dt>{{tr('COD ໂອນແລ້ວ (ກ່ອນຫັກ)','COD โอนแล้ว (ก่อนหัก)','COD received (gross)')}}</dt><dd>{{money(actual?.bankCodGross)}}</dd>
     <dt>{{tr('ຂົນສົ່ງເກັບແລ້ວ ລໍໂອນ','ขนส่งเก็บแล้ว รอโอน','Carrier collected, awaiting bank')}}</dt><dd>{{money(actual?.carrierCollectedAwaitingBank)}}</dd>
     <dt>{{tr('ຄືນເງິນ','คืนเงิน','Refunds')}}</dt><dd>− {{money(actual?.refunds)}}</dd>
    </dl>
    <h4>{{tr('ຫັກຕົ້ນທຶນແລະຄ່າໃຊ້ຈ່າຍ','หักต้นทุนและค่าใช้จ่าย','Less costs and expenses')}}</h4>
    <dl class="statement-lines"><template v-for="row in actualCosts" :key="row.name"><dt>{{row.name}}</dt><dd>− {{money(row.value)}}</dd></template></dl>
    <div v-if="currency==='LAK'&&profit?.carrierFreight&&(profit.carrierFreight.knownParcels||profit.carrierFreight.unknownOrders||profit.carrierFreight.redispatchPending||profit.carrierFreight.redispatchKnown)" class="statement-mini freight-evidence">
      <span>{{tr('ຄ່າຮ້ານຈ່າຍຈາກ Anousith','ค่าส่งร้านจ่ายจาก Anousith','Verified Anousith shop freight')}}</span><b>{{profit.carrierFreight.allocatedParcels?money(profit.carrierFreight.merchantKip,'LAK'):'—'}}</b>
      <span>{{tr('ຄ່າຕົ້ນທາງຮ້ານຈ່າຍ','ร้านจ่ายต้นทาง','Origin shop-paid')}}</span><b>{{profit.carrierFreight.allocatedParcels?money(profit.carrierFreight.originShopKip,'LAK'):'—'}}</b>
      <span>{{tr('ຄ່າສົ່ງຫັກໃນ COD','ค่าส่งหัก COD','COD-deducted freight')}}</span><b>{{profit.carrierFreight.allocatedParcels?money(profit.carrierFreight.codDeductedKip,'LAK'):'—'}}</b>
      <span>{{tr('ຄ່າລູກຄ້າຈ່າຍປາຍທາງ','ค่าส่งลูกค้าจ่ายปลายทาง','Receiver-paid freight')}}</span><b>{{profit.carrierFreight.allocatedParcels?money(profit.carrierFreight.receiverSeparateKip,'LAK'):'—'}}</b>
      <template v-if="profit.carrierFreight.unknownOrders"><span>{{tr('ຄ່າຝາກລໍກວດຜູ້ຈ່າຍ','ค่าส่งรอตรวจผู้จ่าย','Freight awaiting payer evidence')}}</span><b>{{profit.carrierFreight.pendingAllocationKip>0?money(profit.carrierFreight.pendingAllocationKip,'LAK'):tr('ລໍກວດ','รอตรวจ','Unverified')}} · {{profit.carrierFreight.unknownOrders}}</b></template>
      <template v-if="profit.carrierFreight.redispatchPending||profit.carrierFreight.redispatchKnown"><span>{{tr('ຄ່າຝາກຕໍ່ຈາກບິນໃໝ່','ค่าส่งต่อจากบิลใหม่','Redispatch actual fees')}}</span><b>{{money(profit.carrierFreight.redispatchKnown?profit.carrierFreight.redispatchKip:null)}}</b><span>{{tr('ຮ້ານຈ່າຍຄ່າຝາກຕໍ່','ร้านจ่ายค่าส่งต่อ','Shop-paid redispatch')}}</span><b>{{money(profit.carrierFreight.redispatchKnown?profit.carrierFreight.redispatchShopKip:null)}}</b><span>{{tr('ຫັກເປັນຕົ້ນທຶນແລ້ວ','หักเป็นต้นทุนแล้ว','Allocated to cost')}}</span><b>{{money(profit.carrierFreight.redispatchAllocatedKip)}}</b><template v-if="profit.carrierFreight.redispatchPending"><span>{{tr('ລໍກວດການຫັກຊ້ຳ','รอตรวจหักซ้ำ','Awaiting allocation')}}</span><b>{{profit.carrierFreight.redispatchPending}}</b></template></template>
      <small class="freight-note">{{tr('ຍອດອ້າງອີງຕາມບິນ · ບໍ່ຫັກຊ້ຳ','อ้างอิงจากบิล · ไม่หักซ้ำ','Parcel evidence · not deducted again')}}</small>
    </div>
    <div class="statement-net"><small>{{actualUsesLiveAds&&adEstimate!==0?tr('ກຳໄລຈາກຍອດຮັບ (ຄາດ Ads)','กำไรจากยอดรับ (ประมาณ Ads)','Collected profit (estimated Ads)'):tr('ກຳໄລສຸດທິຈິງ','กำไรสุทธิจริง','Actual net profit')}}</small><strong>{{busyProfit?'…':actualShownProfit==null?tr('ລໍກວດ','รอตรวจ','Unverified'):money(actualShownProfit)}}</strong><small v-if="actualUsesLiveAds">{{adEstimate===0?tr('Ads ດຶງສົດ: 0','Ads สด: 0','Live Ads: 0'):tr('Ads + VAT ຕາມເລດທີ່ກຳນົດ (ຄາດ)','Ads + VAT ตามเรตที่ตั้ง (ประมาณ)','Ads + VAT at configured reference rates')}}</small><small v-else-if="actual?.netProfit==null&&(actual?.completedOrders||actual?.knownOrderContribution)">{{tr('ກຳໄລບິນກວດແລ້ວ ກ່ອນຄ່າຮ່ວມ','กำไรบิลที่ตรวจแล้ว ก่อนค่าใช้จ่ายร่วม','Verified order profit before shared costs')}}: {{money(actual.knownOrderContribution)}}</small><small v-if="actualMissing&&!actualUsesLiveAds">{{actualMissing}} {{tr('ຈຸດລໍກວດ','จุดรอตรวจ','checks pending')}}</small></div>
    <h4>{{tr('ເງິນເຂົ້າລວມ · ຕາມວັນຮັບ','เงินเข้ารวม · ตามวันรับ','Total money in · payment date')}}</h4>
    <div class="statement-mini cash-reconciliation">
      <span class="cash-total-label">{{tr('ຍອດເງິນຮັບຈິງ','ยอดเงินได้รับจริง','Actual money received')}}</span><b class="cash-total-value">{{money(profit?.cash?.totalMoneyIn)}}</b>
      <span>{{tr('ເງິນຂາຍເຂົ້າບັນຊີ / ເງິນສົດ','เงินจากการขายเข้าบัญชี / เงินสด','Sales cash and bank receipts')}}</span><b>{{money(collected)}}</b>
      <template v-if="currency==='LAK'">
        <span>{{tr('COD ເງິນຮ້ານໄດ້ຄືນ (ບໍ່ນັບຍອດຂາຍ)','COD เงินร้านได้รับคืน (ไม่ใช่ยอดขาย)','Merchant COD recovery (not sales)')}}</span><b>{{money(profit?.cash?.advanceRecovery)}}</b>
        <span>{{tr('ເງິນນອກລະບົບ · ອ້າງອີງ','เงินนอกระบบ · อ้างอิง','External money · reference')}}</span><b>{{money(profit?.cash?.externalCod)}}</b>
        <span>{{tr('COD ຮ້ານສຳຮອງຈ່າຍ','COD ร้านสำรองจ่าย','Merchant COD paid out')}}</span><b>− {{money(profit?.cash?.advancePaid)}}</b>
        <span>{{tr('ຄ່າຫັກຈາກ COD ເງິນສຳຮອງ','ค่าหักจาก COD เงินสำรอง','Deductions from advance recovery')}}</span><b>− {{money(profit?.cash?.advanceDeductions)}}</b>
        <small v-if="profit?.cash?.advanceDeductions" class="freight-note">{{tr('ຫັກແລ້ວໃນຍອດຄືນສຸດທິ · ກວດຄ່າຊ້ຳກ່ອນຄິດກຳໄລ','หักแล้วในยอดคืนสุทธิ · ตรวจต้นทุนซ้ำก่อนคิดกำไร','Already deducted from net recovery · check cost overlap before profit')}}</small>
      </template>
      <template v-if="profit?.cash?.returnShippingPayments">
       <span>{{tr('ຈ່າຍຄ່າຕີກັບຈິງ · ຕາມວັນຈ່າຍ','จ่ายค่าตีกลับจริง · ตามวันจ่าย','Return freight cash paid · payment date')}}</span><b>− {{money(profit.cash.returnShippingPayments)}}</b>
       <small class="freight-note">{{tr('ລວມໃນເງິນຈ່າຍແລ້ວ · ລໍກວດການຫັກຊ້ຳ','รวมในเงินจ่ายแล้ว · รอตรวจการหักซ้ำ','Included in cash outflow · review overlap')}}</small>
      </template>
      <span>{{tr('ເງິນໝູນວຽນ Packdee ສຸດທິ','กระแสเงินสด Packdee สุทธิ','Packdee net cash movement')}}</span><b>{{money(profit?.cash?.net)}}</b>
      <template v-if="profit?.cash?.externalCod||profit?.cash?.codAllocationDifference">
        <span>{{tr('ເງິນໝູນວຽນລວມບິນນອກລະບົບ','กระแสเงินสดรวมบิลนอกระบบ','Net movement including external COD')}}</span><b>{{money(profit.cash.bankInclusiveNet)}}</b>
        <small class="freight-note">{{tr('ບໍ່ແມ່ນກຳໄລ ຫຼືຍອດຄົງເຫຼືອທະນາຄານ','ไม่ใช่กำไรหรือยอดคงเหลือธนาคาร','Not profit or a bank balance')}}</small>
        <template v-if="profit.cash.codAllocationDifference"><span>{{tr('ສ່ວນຕ່າງ COD ລໍກວດ','ส่วนต่าง COD รอตรวจ','COD allocation difference')}}</span><b>{{money(profit.cash.codAllocationDifference)}}</b></template>
      </template>
    </div>
   </div></details>
   <details class="report-disclosure statement-disclosure forecast-statement"><summary><span><v-icon icon="mdi-chart-bar" size="20"/> {{tr('ລາຍລະອຽດຄາດຄະເນ','รายละเอียดคาดการณ์','Forecast details')}}</span><v-icon class="disclosure-chevron" icon="mdi-chevron-down" size="20"/></summary><div class="finance-statement">
    <div class="statement-header"><v-icon icon="mdi-chart-line" color="primary" size="22"/><h3>{{tr('ຄາດຄະເນຍອດຂາຍ','ประมาณยอดขาย','Sales forecast')}}</h3></div>
    <div class="statement-hero"><small>{{tr('ຍອດຂາຍລວມ','ยอดขายรวม','Total forecast sales')}}</small><strong>{{busyProfit?'…':money(forecast?.gross)}}</strong><small v-if="salesCheckedAt">{{formatBusinessDateTime(salesCheckedAt)}} ICT</small><small>{{forecast?.orders??'—'}} {{tr('ອໍເດີ · ລວມທີ່ຍັງຄ້າງ','ออเดอร์ · รวมที่ยังค้าง','orders · includes open orders')}}</small></div>
    <dl class="statement-lines">
     <dt>{{tr('ມອບສິນຄ້າແລ້ວ','ส่งมอบสินค้าแล้ว','Fulfilled order value')}}</dt><dd>{{money(revenue?.deliveredGrossMinor)}}</dd>
     <dt>{{tr('ສົ່ງແລ້ວ ລໍຮັບ','ส่งแล้วรอรับ','Sent, not delivered')}}</dt><dd>{{money(revenue?.shippedEstimateMinor)}}</dd>
     <template v-if="(revenue?.reviewGrossMinor??0)>0"><dt>{{tr('ມູນຄ່າລໍກວດ','มูลค่ารอตรวจสอบ','Value under review')}}</dt><dd>{{money(revenue?.reviewGrossMinor)}}</dd></template>
     <dt>{{tr('ມູນຄ່າເຄື່ອງຕີກັບ','มูลค่าตีกลับ','Returned sale value')}}</dt><dd>{{money(revenue?.returnedGrossMinor)}}</dd>
    </dl>
    <h4>{{tr('ຫັກຕົ້ນທຶນຄາດຄະເນ','หักต้นทุนประมาณการ','Estimated costs')}}</h4>
    <dl class="statement-lines"><template v-for="row in forecastCosts" :key="row.name"><dt>{{row.name}}</dt><dd>− {{money(row.value)}}</dd></template></dl>
    <small v-if="currency==='LAK'" class="freight-note">{{tr('ຫັກຄ່າຝາກຕົ້ນທາງ + ປາຍທາງທັງບັນຊີ Anousith ຕາມຊ່ວງວັນທີ (ລວມບິນນອກ Packdee). ຄ່າຮ້ານຈ່າຍແທ້ແຍກຢູ່ໜ້າຮັບແທ້.','หักค่าฝากต้นทาง + ปลายทางทั้งบัญชี Anousith ตามช่วงวันที่ (รวมบิลนอก Packdee) ร้านจ่ายจริงแยกในยอดรับจริง','Deducts the entire Anousith account’s origin + destination freight for these dates, including external bills. Actual shop-paid costs are separate.')}}</small>
    <div class="statement-net"><small>{{tr('ກຳໄລຄາດຄະເນ','กำไรประมาณการ','Estimated net profit')}}</small><strong>{{forecastNet===null?'—':money(forecastNet)}}</strong><small v-if="forecastNet===null&&forecastBeforeAds!==null">{{tr('ກ່ອນຫັກ Ads','ก่อนหัก Ads','Before Ads')}}: {{money(forecastBeforeAds)}}</small><small v-if="forecastMissing">{{forecastMissing}} {{tr('ຈຸດຕົ້ນທຶນຍັງບໍ່ຄົບ · ຄາດຄະເນ','จุดต้นทุนยังไม่ครบ · ประมาณการ','cost checks pending · estimate')}}</small></div>
   </div></details>
  </div>
  <details v-if="sourceRows.length" class="report-disclosure source-disclosure"><summary><span><v-icon icon="mdi-storefront-outline" size="20"/> {{tr('ຍອດທຸກຊ່ອງທາງ','ยอดทุกช่องทาง','All sales channels')}}</span><v-icon class="disclosure-chevron" icon="mdi-chevron-down" size="20"/></summary><section class="dash-sources"><div class="dash-row-title"><h3>{{tr('ຍອດທຸກຊ່ອງທາງ','ยอดทุกช่องทาง','Every sales channel')}}</h3></div><div class="source-header"><span>{{tr('ຊ່ອງທາງ','ช่องทาง','Source')}}</span><span>{{tr('ຮັບໄດ້ຈິງ','รับจริง','Collected')}}</span><span>{{tr('ເງິນເຂົ້າ','เงินเข้า','Cash/bank')}}</span><span>{{tr('ມອບສິນຄ້າແລ້ວ','ส่งมอบแล้ว','Fulfilled value')}}</span></div><div v-for="row in sourceRows" :key="row.source" class="source-row"><strong>{{sourceLabel(row.source)}}</strong><span>{{actual?money(actual.sources?.[row.source]??0):'—'}}</span><span>{{money(sourceCash(row))}}</span><span>{{money(row.deliveredGrossMinor)}}</span></div></section></details>
  <div v-if="profitError||ownerError" class="dash-error" role="status"><v-icon icon="mdi-alert-circle-outline" size="17"/><span>{{tr('ບາງຍອດຍັງໂຫຼດບໍ່ໄດ້','บางยอดยังโหลดไม่ได้','Some reports unavailable')}}</span><v-btn variant="text" size="small" @click="load">{{tr('ລອງໃໝ່','ลองใหม่','Retry')}}</v-btn></div>
 </section>
</template>
<style scoped>
.finance-dash{display:grid;gap:12px;min-width:0}.dash-top{display:flex;justify-content:space-between;align-items:center;gap:12px}.dash-top h2{font-size:19px;margin:0}.dash-top select{font:inherit;padding:8px 12px;min-height:44px;border:1px solid var(--color-border-subtle,#dce2ea);border-radius:8px;background:var(--color-surface,#fff);color:inherit}.dash-metrics{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:8px}.dash-metrics article,.dash-card{padding:14px;min-width:0;border:1px solid var(--color-border-subtle,#dce2ea);background:var(--color-surface,#fff);border-radius:12px;display:grid;gap:8px;align-content:start;text-decoration:none;color:inherit}.dash-metrics article>div,.dash-card>div{display:flex;gap:7px;align-items:center;font-size:13px;font-weight:550;min-width:0}.dash-metrics article>div span,.dash-card>div span{min-width:0}.dash-metrics strong{font-size:clamp(15px,2vw,22px);font-variant-numeric:tabular-nums;overflow-wrap:anywhere;line-height:1.4;letter-spacing:-.015em}.dash-metrics small{font-size:12px;line-height:1.4;color:inherit}.dash-metrics .dash-main{grid-column:1/-1;background:#eaf2fd;color:#173a67;border-color:#d4e4fa}.dash-metrics .dash-main strong{font-size:clamp(26px,4vw,38px)}.dash-chevron{margin-inline-start:auto;flex-shrink:0}.dash-unverified{font-size:16px!important;color:#7b4f05}.dash-sources{padding:14px;background:var(--color-surface,#fff);border:1px solid var(--color-border-subtle,#dce2ea);border-radius:12px;min-width:0}.source-header,.source-row{display:grid;grid-template-columns:minmax(80px,1.25fr) repeat(3,minmax(0,1fr));gap:6px;align-items:center;line-height:1.4;padding:8px 0}.source-header{font-size:12px;color:inherit;border-bottom:1px solid var(--color-border-subtle,#dce2ea)}.source-row{font-size:13px;border-bottom:1px solid var(--color-border-subtle,#dce2ea);font-variant-numeric:tabular-nums}.source-row span,.source-header span:not(:first-child){text-align:right;overflow-wrap:anywhere}.dash-sources>small{display:block;margin-top:8px;font-size:12px}.dash-aging{background:var(--color-surface,#fff);border:1px solid var(--color-border-subtle,#dce2ea);border-radius:12px;padding:14px}.dash-time{display:flex;align-items:center;gap:7px;flex-wrap:wrap;border-bottom:1px solid var(--color-border-subtle,#dce2ea);padding:8px 0;font-size:13px}.dash-time strong{margin-inline-start:auto;font-size:17px}.dash-aging-grid{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:6px}.dash-aging-grid>div{display:grid;gap:4px;text-align:center;padding:8px;min-width:0}.dash-aging-grid strong{font-variant-numeric:tabular-nums;font-size:22px}.dash-aging-grid small{font-size:12px}.dash-product-cost .product-cost-detail{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:4px;border-top:1px solid var(--color-border-subtle,#dce2ea);padding-top:6px}.product-cost-detail b{font-size:12px;text-align:right;font-variant-numeric:tabular-nums;white-space:normal}.dash-forecast{background:#f3f7fc}.dash-breakdown{padding:16px;border:1px solid var(--color-border-subtle,#dce2ea);border-radius:12px;background:var(--color-surface,#fff)}.dash-row-title{display:flex;justify-content:space-between;align-items:center;margin-bottom:8px}.dash-row-title h3{margin:0;font-size:16px}.dash-row-title a{font-size:13px;color:rgb(var(--v-theme-primary));min-height:44px;display:flex;align-items:center}.dash-breakdown dl{margin:0;display:grid;grid-template-columns:minmax(0,1fr) auto;gap:10px;font-size:14px}.dash-breakdown dt a{color:rgb(var(--v-theme-primary));text-decoration:none}.dash-breakdown dd{margin:0;font-weight:650;text-align:right;font-variant-numeric:tabular-nums}.dash-error{display:flex;gap:6px;align-items:center;flex-wrap:wrap;font-size:13px}.dash-error button{margin-inline-start:auto}@media(max-width:760px){.dash-metrics{grid-template-columns:repeat(2,minmax(0,1fr))}.dash-metrics article,.dash-card{padding:12px}.dash-metrics strong{font-size:clamp(15px,4.75vw,20px)}}
.finance-two{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}.finance-statement{display:grid;align-content:start;gap:10px;background:var(--color-surface,#fff);border:1px solid var(--color-border-subtle,#dce2ea);border-radius:14px;padding:14px;min-width:0}.statement-header{display:flex;align-items:center;gap:7px}.statement-header h3,.finance-statement h4{margin:0;font-size:16px}.statement-hero{display:grid;gap:5px;border-radius:12px;padding:14px;background:#f1f7f2}.forecast-statement .statement-hero{background:#f0f5fc}.statement-hero strong,.statement-net strong{font-size:clamp(21px,5vw,29px);font-variant-numeric:tabular-nums;overflow-wrap:anywhere}.statement-hero small,.statement-net small{font-size:12px;line-height:1.5}.statement-lines,.statement-mini{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:8px;font-size:13px;margin:0;align-items:center}.statement-lines dd{margin:0;font-weight:650;text-align:right;font-variant-numeric:tabular-nums}.statement-lines dt{overflow-wrap:anywhere}.statement-net{display:grid;gap:5px;padding:12px;border-radius:10px;background:#edf6ee}.forecast-statement .statement-net{background:#edf3fa}.statement-mini{padding-top:8px;border-top:1px solid var(--color-border-subtle);font-size:12px}.statement-mini b{text-align:right;max-width:130px;overflow-wrap:anywhere}@media(max-width:700px){.finance-two{grid-template-columns:1fr}.finance-statement{padding:12px}.source-row strong,.source-row span{font-size:12px}}
.cash-total-label,.cash-total-value{font-weight:700;font-size:15px}.cash-reconciliation .cash-total-value{max-width:none}.freight-evidence{background:#f5f7fa;padding:8px;border-radius:8px}.freight-note{grid-column:1/-1;font-size:12px;color:var(--color-text-muted)}
.finance-summary{display:grid;grid-template-columns:1.2fr repeat(3,minmax(0,1fr));gap:8px}.finance-kpi{display:grid;align-content:start;gap:5px;min-width:0;padding:13px;border:1px solid var(--color-border-subtle,#dce2ea);border-radius:12px;background:var(--color-surface,#fff);color:var(--color-text)}.finance-kpi>span{display:flex;align-items:center;gap:6px;font-size:13px;font-weight:600}.finance-kpi>strong{font-size:clamp(17px,2vw,23px);font-variant-numeric:tabular-nums;overflow-wrap:anywhere}.finance-kpi>small{font-size:12px;color:var(--color-text-muted);line-height:1.5}.profit-kpi.gain{background:#ecf8ef;color:#155b33}.profit-kpi.loss{background:#fff1ef;color:#9c2620}.profit-kpi.unknown{background:#fff7e7;color:#754b09}.profit-kpi>small{color:inherit}.profit-kpi>strong{font-size:clamp(20px,2.3vw,27px)}@media(max-width:900px){.finance-summary{grid-template-columns:repeat(2,minmax(0,1fr))}}@media(max-width:540px){.profit-kpi{grid-column:1/-1}.finance-summary>.finance-kpi:last-child{grid-column:1/-1}.finance-kpi{padding:11px}}

.finance-summary{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:0;border:1px solid var(--color-border-subtle);border-radius:12px;overflow:hidden;background:var(--color-surface)}
.finance-summary .finance-kpi{border:0;border-radius:0;grid-column:auto!important;padding:14px;gap:5px}
.finance-summary .finance-kpi+ .finance-kpi{border-inline-start:1px solid var(--color-border-subtle)}
.finance-summary .finance-kpi strong{font-size:clamp(17px,2.5vw,25px)}
.finance-summary .profit-kpi.gain,.finance-summary .profit-kpi.loss,.finance-summary .profit-kpi.unknown{background:var(--color-surface)}
.profit-kpi.gain{color:var(--color-success)}.profit-kpi.loss{color:var(--color-error)}.profit-kpi.unknown{color:var(--color-text-secondary)}
.finance-charts{display:grid;grid-template-columns:1fr 1.15fr;gap:12px}
.finance-chart{background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:12px;padding:14px;min-width:0;display:grid;gap:12px;align-content:start}
.chart-heading,.chart-label,.chart-result{display:flex;align-items:baseline;justify-content:space-between;gap:10px;min-width:0}
.chart-heading h3{font-size:16px;margin:0;font-weight:700}.chart-heading small,.chart-note{font-size:12px;color:var(--color-text-muted)}
.chart-row{display:grid;gap:5px;min-width:0}.chart-label{font-size:13px}.chart-label strong,.chart-result strong{font-variant-numeric:tabular-nums;text-align:end;overflow-wrap:anywhere}
.chart-track{height:11px;border-radius:3px;background:var(--color-surface-hover);overflow:hidden}.chart-fill{height:100%;border-radius:3px;background:var(--color-primary)}
.chart-fill[data-kind="actual"]{background:var(--color-success)}.chart-fill[data-kind="expense"]{background:var(--color-text-secondary)}.expense-row .chart-track{height:6px}
.chart-result{border-top:1px solid var(--color-border-subtle);padding-top:11px;font-weight:650;font-size:14px}.chart-result[data-tone="loss"]{color:var(--color-error)}.chart-result[data-tone="gain"]{color:var(--color-success)}.chart-result[data-tone="unknown"]{color:var(--color-text-secondary)}
.chart-note{display:flex;gap:5px;align-items:center;line-height:1.5}.chart-warning{color:var(--color-text-secondary)}
.report-disclosures{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;align-items:start}
.report-disclosure{min-width:0;background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:12px;overflow:hidden}
.report-disclosure>summary{display:flex;align-items:center;justify-content:space-between;gap:8px;min-height:52px;padding:10px 12px;cursor:pointer;list-style:none;font-size:14px;font-weight:650}
.report-disclosure>summary::-webkit-details-marker{display:none}.report-disclosure>summary span{display:flex;align-items:center;gap:8px;min-width:0}.report-disclosure>summary strong{font-variant-numeric:tabular-nums;text-align:end;margin-inline-start:auto}.disclosure-chevron{color:var(--color-text-muted);flex-shrink:0;margin-inline-start:auto}
.report-disclosure[open]>summary{border-bottom:1px solid var(--color-border-subtle)}.report-disclosure[open]>summary .disclosure-chevron{transform:rotate(180deg)}
.report-disclosure>summary:focus-visible{outline:2px solid var(--color-primary);outline-offset:-3px}
.report-disclosure :deep(.carrier-report),.report-disclosure .dash-breakdown,.report-disclosure .finance-statement,.report-disclosure .dash-sources{margin:0;border:0;border-radius:0}
.finance-two{gap:8px;align-items:start}
@media(max-width:700px){.finance-charts,.report-disclosures,.finance-two{grid-template-columns:1fr}.finance-summary .finance-kpi{padding:12px 10px}.finance-chart{padding:12px;gap:10px}.chart-label{font-size:13px}}
@media(prefers-reduced-motion:reduce){.disclosure-chevron{transition:none}}
</style>
