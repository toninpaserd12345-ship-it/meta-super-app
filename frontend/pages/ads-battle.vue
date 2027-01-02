<script setup lang="ts">
import type {MetaAdAccount,MetaInsightsReport,MetaDemographicsReport,MetaInsightItem,Product,AutomationFlow,ItemsResponse,Order} from '~/types/automation'
import {metric,purchaseCount,total,dailyEvidence,eligibleBuyer,csvCell} from '~/utils/ad-battle-evidence'
import {businessDateKey,formatBusinessDate} from '~/utils/business-time'
definePageMeta({middleware:'auth'})
const {l}=useLocale(),{can,activeAccount,user}=useAuth()
if(!can('pages:read')||!can('analytics:read'))throw createError({statusCode:403})
const canBuyers=computed(()=>can('orders:read')&&can('customers:read'))
const tabs=computed(()=>[
 {id:'ads',label:l({lo:'ໂຄສະນາ',th:'โฆษณา',en:'Ads'})},
 {id:'audience',label:l({lo:'ກຸ່ມຜູ້ຊົມ',th:'กลุ่มผู้ชม',en:'Audience'})},
 ...(canBuyers.value?[{id:'buyers',label:l({lo:'ລູກຄ້າທີ່ຮັບເຄື່ອງ',th:'ลูกค้าที่รับสินค้าแล้ว',en:'Delivered buyers'})}]:[]),
])
const accounts=ref<MetaAdAccount[]>([]),products=ref<Product[]>([]),flows=ref<AutomationFlow[]>([])
const account=ref(''),level=ref<'ad'|'adset'|'campaign'>('ad'),product=ref('all'),search=ref(''),status=ref('all')
const today=businessDateKey(),week=new Date(today+'T00:00:00Z');week.setUTCDate(week.getUTCDate()-6)
const from=ref(week.toISOString().slice(0,10)),through=ref(today)
const report=shallowRef<MetaInsightsReport>(),demo=shallowRef<MetaDemographicsReport>(),orders=shallowRef<Order[]>([])
const loading=ref(false),accountsLoading=ref(false),buyersLoading=ref(false),buyersLoaded=ref(false),buyerError=ref(false),notice=ref(''),buyerSearch=ref('')
const tab=ref('ads'),layout=ref<'cards'|'table'>('cards'),selectedId=ref('')
let accountSeq=0,reportSeq=0,buyerSeq=0
const scope=()=>activeAccount.value?.id||''
const actor=()=>String(user.value?.id||'')
const headers=(workspace:string)=>({'X-Packdee-Workspace':workspace})
const linkedProduct=(row:MetaInsightItem)=>{
 const keys=new Map([['ad',row.adId|| (row.entityType==='ad'?row.entityId:undefined)],['adset',row.adSetId||(row.entityType==='adset'?row.entityId:undefined)],['campaign',row.campaignId||(row.entityType==='campaign'?row.entityId:undefined)]])
 const ids=new Set(flows.value.filter(f=>f.targets?.some(t=>!!keys.get(t.type)&&keys.get(t.type)===t.value)).map(f=>f.productId))
 // Ambiguous or name-only matches are not evidence.
 return ids.size===1?[...ids][0]:undefined
}
const rows=computed(()=> (report.value?.items||[]).filter(row=>{
 const linked=linkedProduct(row)
 const text=search.value.trim().toLowerCase()
 const state=(row.effectiveStatus||row.status||'').toUpperCase()
 return (!text||[row.entityId,row.entityName,row.adSetName,row.campaignName].some(s=>s?.toLowerCase().includes(text)))
 &&(product.value==='all'||(product.value==='unlinked'?!linked:linked===product.value))
 &&(status.value==='all'||state===status.value)
}))
const statuses=computed(()=>[...new Set((report.value?.items||[]).map(row=>(row.effectiveStatus||row.status||'').toUpperCase()).filter(Boolean))])
const selected=computed(()=>rows.value.find(row=>row.entityId===selectedId.value))
const curr=computed(()=>report.value?.currency||'')
const num=(v:unknown)=>metric(v)?.toLocaleString('en-US',{maximumFractionDigits:2})??'—'
const pct=(v:unknown)=>metric(v)===null?'—':num(v)+'%'
function money(v:unknown,currency=curr.value){
 const n=metric(v);return n===null||!currency?'—':n.toLocaleString('en-US',{maximumFractionDigits:2})+' '+currency
}
const spend=computed(()=>total(rows.value.map(r=>metric(r.spend))))
const purchases=computed(()=>total(rows.value.map(purchaseCount)))
const messages=computed(()=>total(rows.value.map(r=>metric(r.messagesCount))))
const cpa=computed(()=>spend.value!==null&&purchases.value!==null&&purchases.value>0?spend.value/purchases.value:null)
const chart=computed(()=>dailyEvidence(rows.value,from.value,through.value))
const chartMax=computed(()=>Math.max(1,...chart.value.map(p=>p.spend??0)))
const audienceGroups=computed(()=>demo.value?[
 {label:'Age',rows:demo.value.age||[]},{label:'Gender',rows:demo.value.gender||[]},{label:'Devices',rows:demo.value.devices||[]},{label:'Regions',rows:demo.value.regions||[]},
]:[])
const buyers=computed(()=> {
 if(!canBuyers.value||!buyersLoaded.value||!report.value)return []
 const ids=new Set(rows.value.map(r=>r.entityId))
 return orders.value.filter(o=>eligibleBuyer(o,account.value,product.value,ids,level.value)
 &&businessDateKey(o.createdAt)>=from.value&&businessDateKey(o.createdAt)<=through.value
 &&(!buyerSearch.value.trim()||[o.customerName,o.customerPhone,o.orderNumber].some(v=>v?.toLowerCase().includes(buyerSearch.value.trim().toLowerCase()))))
})
function exportBuyers(){
 if(!canBuyers.value||!buyers.value.length||buyersLoading.value)return
 const csv=[['Order','Phone','Name','Currency','Order amount'],...buyers.value.map(o=>[o.orderNumber,o.customerPhone,o.customerName,o.currency,o.totalAmount])].map(row=>row.map(csvCell).join(',')).join('\r\n')
 const url=URL.createObjectURL(new Blob([csv],{type:'text/csv;charset=utf-8'}))
 const a=document.createElement('a');a.href=url;a.download='packdee-matched-delivered-orders.csv';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000)
}
async function loadAccounts(){
 const w=scope(),u=actor(),seq=++accountSeq
 if(!w||!u)return
 accountsLoading.value=true;notice.value='';accounts.value=[];products.value=[];flows.value=[];account.value=''
 try{
  const [a,p,f]=await Promise.all([
    $fetch<ItemsResponse<MetaAdAccount>>('/api/proxy/api/v1/meta/ad-accounts',{headers:headers(w),retry:0}),
    $fetch<ItemsResponse<Product>>('/api/proxy/api/v1/products',{headers:headers(w),retry:0}).catch(()=>({items:[]})),
    $fetch<ItemsResponse<AutomationFlow>>('/api/proxy/api/v1/automations',{headers:headers(w),retry:0}).catch(()=>({items:[]})),
  ])
  if(seq!==accountSeq||w!==scope()||u!==actor())return
  accounts.value=a.items||[];products.value=p.items||[];flows.value=f.items||[];account.value=accounts.value[0]?.id||''
 }catch(e:any){if(seq===accountSeq)notice.value=e?.data?.message||'Unable to load Meta ad accounts.'}
 finally{if(seq===accountSeq)accountsLoading.value=false}
 if(seq===accountSeq&&w===scope()&&u===actor()&&account.value)await load()
}
async function load(){
 const w=scope(),u=actor(),a=account.value,start=from.value,end=through.value,lv=level.value,seq=++reportSeq
 report.value=undefined;demo.value=undefined;selectedId.value='';notice.value='';orders.value=[];buyersLoaded.value=false;buyerSeq++;buyersLoading.value=false
 if(!w||!u||!a||!accounts.value.some(x=>x.id===a)||!start||!end||start>end){loading.value=false;return}
 loading.value=true
 const matches=()=>seq===reportSeq&&w===scope()&&u===actor()&&a===account.value&&start===from.value&&end===through.value&&lv===level.value
 try{
  const root='/api/proxy/api/v1/meta/ad-accounts/'+encodeURIComponent(a)
  const [r,d]=await Promise.all([
   $fetch<MetaInsightsReport>(root+'/insights',{query:{level:lv,since:start,until:end},headers:headers(w),retry:0}),
   $fetch<MetaDemographicsReport>(root+'/demographics',{query:{since:start,until:end},headers:headers(w),retry:0}).catch(()=>undefined),
  ])
  if(!matches())return
  if(r.dateStart!==start||r.dateStop!==end||r.level!==lv){notice.value='Meta report range does not match the requested filter.';return}
  report.value=r;demo.value=d?.since===start&&d?.until===end&&d.currency===r.currency?d:undefined
 }catch(e:any){if(matches())notice.value=e?.data?.message||'Unable to load Meta insights.'}
 finally{if(matches())loading.value=false}
 if(matches()&&tab.value==='buyers')await loadBuyers()
}
async function loadBuyers(){
 const w=scope(),u=actor(),a=account.value,seq=++buyerSeq
 orders.value=[];buyersLoaded.value=false;buyerError.value=false
 if(!w||!u||!report.value||!canBuyers.value)return
 buyersLoading.value=true
 const matches=()=>seq===buyerSeq&&w===scope()&&u===actor()&&a===account.value&&canBuyers.value
 try{const r=await $fetch<ItemsResponse<Order>>('/api/proxy/api/v1/orders',{headers:headers(w),retry:0});if(matches()){orders.value=r.items||[];buyersLoaded.value=true}}
 catch{if(matches())buyerError.value=true}
 finally{if(matches())buyersLoading.value=false}
}
watch([account,level,from,through],()=>{reportSeq++;buyerSeq++;report.value=undefined;demo.value=undefined;orders.value=[];buyersLoaded.value=false;selectedId.value='';loading.value=false;buyersLoading.value=false},{flush:'sync'})
watch(tab,v=>{if(v==='buyers'&&!buyersLoaded.value)void loadBuyers()})
watch([()=>scope(),()=>actor()],()=>{reportSeq++;buyerSeq++;report.value=undefined;demo.value=undefined;orders.value=[];buyersLoaded.value=false;tab.value='ads';product.value='all';search.value='';status.value='all';void loadAccounts()})
onMounted(()=>void loadAccounts())
</script>

<template>
 <section class="battle">
  <AppAdsNav/>
  <AppPageHeader :title="l({lo:'ປຽບທຽບໂຄສະນາ',th:'เปรียบเทียบโฆษณา',en:'Compare ads'})" :subtitle="l({lo:'Data ຈາກ Meta · ກຳໄລຈິງເບິ່ງໃນການເງິນ',th:'ข้อมูล Meta · กำไรจริงดูในการเงิน',en:'Meta data · Actual profit in Finance'})"/>
  <div class="sheet">
   <div class="filters">
    <label>{{l({lo:'ບັນຊີໂຄສະນາ',th:'บัญชีโฆษณา',en:'Ad account'})}}<select v-model="account" :disabled="accountsLoading"><option value="">—</option><option v-for="a in accounts" :key="a.id" :value="a.id">{{a.name}}</option></select></label>
    <label>Level<select v-model="level"><option value="ad">Ad</option><option value="adset">Ad set</option><option value="campaign">Campaign</option></select></label>
    <label>{{l({lo:'ຈາກວັນທີ',th:'จากวันที่',en:'From'})}}<input v-model="from" type="date" :max="through"></label>
    <label>{{l({lo:'ເຖິງວັນທີ',th:'ถึงวันที่',en:'Through'})}}<input v-model="through" type="date" :min="from" :max="today"></label>
    <v-btn color="primary" :loading="loading||accountsLoading" :disabled="!account||!from||!through||from>through" @click="load">{{l({lo:'ນຳໃຊ້',th:'นำไปใช้',en:'Apply'})}}</v-btn>
   </div>
   <p v-if="notice" role="alert" class="muted">{{notice}}</p>
   <p v-if="!accountsLoading&&!accounts.length" class="muted">{{l({lo:'ບໍ່ມີບັນຊີ Meta ທີ່ກວດໄດ້',th:'ไม่พบบัญชี Meta ที่ตรวจสอบได้',en:'No verified Meta ad account available.'})}} <NuxtLink to="/meta-pages">{{l({lo:'ກວດການເຊື່ອມຕໍ່',th:'ตรวจการเชื่อมต่อ',en:'Check connection'})}}</NuxtLink></p>
  </div>
  <div v-if="report" class="sheet">
   <div class="filters">
    <label>{{l({lo:'ສິນຄ້າ',th:'สินค้า',en:'Product'})}}<select v-model="product"><option value="all">{{l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'})}}</option><option value="unlinked">{{l({lo:'ບໍ່ທັນຜູກ',th:'ยังไม่ผูก',en:'Unlinked'})}}</option><option v-for="p in products" :key="p.id" :value="p.id">{{p.name}}</option></select></label>
    <label>{{l({lo:'ຄົ້ນຫາ',th:'ค้นหา',en:'Search'})}}<input v-model="search" type="search"></label>
    <label>{{l({lo:'ສະຖານະ',th:'สถานะ',en:'Status'})}}<select v-model="status"><option value="all">All</option><option v-for="s in statuses" :key="s">{{s}}</option></select></label>
   </div>
   <div class="metrics"><div><small>Spend · Meta</small><strong>{{money(spend)}}</strong></div><div><small>Purchases · Meta</small><strong>{{num(purchases)}}</strong></div><div><small>Messages · Meta</small><strong>{{num(messages)}}</strong></div><div><small>CPA · Meta</small><strong>{{money(cpa)}}</strong></div></div>
   <p class="muted">{{l({lo:'— = ບໍ່ມີ Data ຄົບ · Purchases ຈາກ Meta ບໍ່ແມ່ນຍອດຮັບເງິນຈິງ',th:'— = ข้อมูลไม่ครบ · Purchases จาก Meta ไม่ใช่เงินรับจริง',en:'— = unavailable or incomplete · Meta purchases are not realized receipts.'})}} <NuxtLink to="/orders/finance">{{l({lo:'ການເງິນ',th:'การเงิน',en:'Finance'})}}</NuxtLink></p>
   <h2>{{l({lo:'ຄ່າໂຄສະນາຕາມວັນ',th:'ค่าโฆษณารายวัน',en:'Daily ad spend'})}}</h2>
   <div v-if="chart.length" class="chart"><div v-for="d in chart" :key="d.date" class="bar-column"><span>{{money(d.spend)}}</span><div class="track"><div v-if="d.spend!==null" :style="{height:d.spend/chartMax*100+'%'}"></div></div><small>{{d.date.slice(5)}}</small></div></div>
   <p v-else class="muted">{{l({lo:'ບໍ່ມີ Data ລາຍວັນທີ່ກົງກັບ Filter',th:'ไม่มีข้อมูลรายวันที่ตรงกับตัวกรอง',en:'No matching daily breakdown from Meta.'})}}</p>
   <p v-for="warning in report.warnings" :key="warning" class="muted" role="status">{{warning}}</p>
  </div>
  <div v-if="report" class="sheet">
   <nav class="tabs" aria-label="Report views"><button v-for="t in tabs" :key="t.id" :class="{active:tab===t.id}" @click="tab=t.id">{{t.label}}</button></nav>
   <template v-if="tab==='ads'">
    <div class="toolbar"><strong>{{rows.length}} {{level}}</strong><div><button :aria-pressed="layout==='cards'" @click="layout='cards'">Cards</button> <button :aria-pressed="layout==='table'" @click="layout='table'">Table</button></div><NuxtLink to="/ads">{{l({lo:'ຈັດການໂຄສະນາ',th:'จัดการโฆษณา',en:'Manage ads'})}}</NuxtLink></div>
    <p v-if="!rows.length" class="muted">{{l({lo:'ບໍ່ພົບໂຄສະນາ',th:'ไม่พบโฆษณา',en:'No matching ads.'})}}</p>
    <div v-if="layout==='cards'" class="cards">
     <button v-for="r in rows" :key="r.entityId" class="ad-card" @click="selectedId=r.entityId"><img v-if="r.thumbnailUrl" :src="r.thumbnailUrl" alt="" loading="lazy"><div><strong>{{r.entityName}}</strong><small>{{r.effectiveStatus||r.status||'—'}} · {{products.find(p=>p.id===linkedProduct(r))?.name||'—'}}</small></div><div class="card-metrics"><span>Spend <b>{{money(r.spend)}}</b></span><span>Purchases <b>{{num(purchaseCount(r))}}</b></span><span>CTR <b>{{pct(r.linkCtr)}}</b></span></div></button>
    </div>
    <div v-else class="scroll"><table><thead><tr><th>Ad</th><th>Spend</th><th>Purchases</th><th>Messages</th><th>CTR</th></tr></thead><tbody><tr v-for="r in rows" :key="r.entityId"><td><button class="text-link" @click="selectedId=r.entityId">{{r.entityName}}</button></td><td>{{money(r.spend)}}</td><td>{{num(purchaseCount(r))}}</td><td>{{num(r.messagesCount)}}</td><td>{{pct(r.linkCtr)}}</td></tr></tbody></table></div>
    <div v-if="selected" class="detail"><div class="toolbar"><strong>{{selected.entityName}}</strong><button @click="selectedId=''">Close</button></div><p>{{selected.creativeTitle}} {{selected.creativeBody}}</p><p>Impressions {{num(selected.impressions)}} · Frequency {{num(selected.frequency)}} · CPA {{money(selected.costPerPurchase)}}</p><h2>Placement · Meta</h2><p v-if="!selected.placements?.length" class="muted">No placement breakdown</p><div v-for="(p,i) in selected.placements" :key="i" class="data-row"><span>{{p.publisherPlatform}} / {{p.platformPosition}}</span><span>{{money(p.spend)}} · {{num(p.purchasesCount)}} purchases</span></div></div>
   </template>
   <template v-else-if="tab==='audience'">
    <p class="muted">{{l({lo:'Data ລວມທັງບັນຊີ Meta · ບໍ່ແມ່ນ Filter ສິນຄ້າ',th:'ข้อมูลรวมบัญชี Meta · ไม่ใช่ตัวกรองสินค้า',en:'Whole ad account breakdown · not product-filtered.'})}}</p>
    <p v-if="!demo" class="muted">No matching account breakdown from Meta.</p>
    <div v-for="g in audienceGroups" :key="g.label" class="breakdown"><h2>{{g.label}}</h2><p v-if="!g.rows.length" class="muted">—</p><div v-for="r in g.rows" :key="r.key" class="data-row"><span>{{r.label}}</span><span>{{money(r.spend,demo?.currency)}} · {{num(r.purchasesCount)}} purchases</span></div></div>
    <div v-if="demo?.placements.length" class="breakdown"><h2>Placement</h2><div v-for="(p,i) in demo.placements" :key="i" class="data-row"><span>{{p.publisherPlatform}} / {{p.platformPosition}}</span><span>{{money(p.spend,demo.currency)}} · {{num(p.purchasesCount)}} purchases</span></div></div>
    <div v-if="demo?.hourly?.length" class="breakdown"><h2>Hourly</h2><div v-for="p in demo.hourly" :key="p.hour" class="data-row"><span>{{p.hour}}</span><span>{{money(p.spend,demo.currency)}} · {{num(p.purchasesCount)}} purchases</span></div></div>
   </template>
   <template v-else-if="tab==='buyers'&&canBuyers">
    <p class="muted">{{l({lo:'ສະເພາະ Order ທີ່ຈ່າຍແລະສົ່ງສຳເລັດ ກົງກັບ Ad Account ແລະ Ad/Campaign ID',th:'เฉพาะออเดอร์ชำระแล้วและส่งสำเร็จ ตรงกับบัญชีโฆษณาและ Ad/Campaign ID',en:'Paid, delivered Packdee orders with exact ad-account and ad/campaign IDs.'})}}</p>
    <div class="toolbar"><input v-model="buyerSearch" type="search" aria-label="Search matched buyers"><v-btn size="small" variant="outlined" :disabled="!buyers.length||buyersLoading" @click="exportBuyers">Download CSV</v-btn><NuxtLink to="/orders/customers">Customers</NuxtLink></div>
    <p v-if="level==='adset'" class="muted">Ad set buyer attribution is not available.</p><p v-if="buyerError" role="alert">Unable to load orders. <button @click="loadBuyers">Retry</button></p><p v-else-if="buyersLoading">Loading…</p><p v-else-if="!buyers.length" class="muted">{{l({lo:'ບໍ່ພົບ Order ທີ່ກົງກັນ',th:'ไม่พบออเดอร์ที่ตรงกัน',en:'No matching delivered orders.'})}}</p>
    <div v-for="o in buyers" :key="o.id" class="data-row"><span>{{o.orderNumber}} · {{o.customerName||'—'}}<small>{{o.customerPhone||'—'}} · {{formatBusinessDate(o.createdAt)}}</small></span><strong>{{money(o.totalAmount,o.currency)}}</strong></div>
   </template>
  </div>
 </section>
</template>
<style scoped>
.battle{max-width:1200px;margin:auto;display:grid;gap:16px;padding-bottom:24px}.sheet{background:var(--color-surface,#fff);border:1px solid #dce2ea;border-radius:12px;padding:16px;min-width:0}.filters{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,170px),1fr));gap:12px;align-items:end}.filters label{display:grid;gap:6px;font-size:13px;min-width:0}input,select{font:inherit;border:1px solid #cbd5e1;background:transparent;min-height:44px;border-radius:8px;padding:8px;width:100%;min-width:0}.muted{font-size:13px;color:#637083;line-height:1.6;margin:12px 0}.metrics{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:10px;margin-top:16px}.metrics>div{background:#f5f7fb;padding:12px;border-radius:9px;display:grid;gap:6px;overflow-wrap:anywhere}.metrics strong{font-size:20px;font-variant-numeric:tabular-nums}.metrics small{color:#607086}.chart{display:flex;gap:9px;overflow-x:auto;padding:12px 0}.bar-column{min-width:76px;display:grid;text-align:center;gap:5px;font-size:11px;align-items:end}.track{height:100px;display:flex;align-items:end;justify-content:center;background:#f5f7fb;border-radius:7px}.track>div{width:52%;background:#3979df;border-radius:5px 5px 0 0}.tabs,.toolbar{display:flex;align-items:center;gap:8px;flex-wrap:wrap}.tabs{border-bottom:1px solid #dce2ea;margin-bottom:12px}.tabs button,.toolbar button{padding:10px 12px;min-height:44px;border-radius:8px;font-size:13px}.tabs button.active,.toolbar button[aria-pressed=true]{background:#eaf1ff;color:#1760cb;font-weight:600}.toolbar{justify-content:space-between}.toolbar input{max-width:230px}.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,260px),1fr));gap:12px;margin-top:12px}.ad-card{display:grid;grid-template-columns:44px 1fr;gap:10px;text-align:left;border:1px solid #dce2ea;border-radius:10px;padding:12px;min-width:0}.ad-card img{width:44px;height:44px;object-fit:cover;border-radius:6px}.ad-card>div:first-of-type{grid-column:2;overflow-wrap:anywhere}.ad-card small,.data-row small{display:block;color:#637083;font-size:12px}.card-metrics{grid-column:1/-1;display:grid;grid-template-columns:repeat(3,minmax(0,1fr));font-size:12px;gap:6px}.card-metrics b{display:block;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}.detail,.breakdown{border-top:1px solid #dce2ea;margin-top:16px;padding-top:12px}.data-row{display:flex;justify-content:space-between;gap:12px;padding:10px 0;border-bottom:1px solid #edf0f4;font-size:13px;overflow-wrap:anywhere}.data-row>span:last-child{text-align:right}.scroll{overflow:auto}table{border-collapse:collapse;width:100%;font-size:13px}td,th{padding:10px;text-align:left;border-bottom:1px solid #edf0f4;white-space:nowrap}.text-link,a{color:#1760cb}.sheet h2{font-size:16px;line-height:1.4}@media(max-width:639px){.sheet{padding:12px}.metrics{grid-template-columns:repeat(2,minmax(0,1fr))}.metrics strong{font-size:18px}.filters{grid-template-columns:repeat(2,minmax(0,1fr))}.tabs{gap:2px}.tabs button{padding:10px 8px}.toolbar input{max-width:100%}}
</style>
