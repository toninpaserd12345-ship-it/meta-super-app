<script setup lang="ts">
import { businessDateKey, reportDateRange, dashboardPreset } from "~/utils/business-time"
definePageMeta({ middleware: 'auth' })
const { activeAccount, can } = useAuth()
const { l, t, locale } = useLocale()
if (!can('orders:read') || !can('analytics:read') || !can('settings:update')) throw createError({ statusCode: 403 })

const tr = (lo: string, th: string, en: string) => l({ lo, th, en })
const today = businessDateKey(),route=useRoute(),router=useRouter()
function readFilters(){
 return {...reportDateRange(route.query,today),currency:['LAK','THB','USD'].includes(String(route.query.currency))?String(route.query.currency):'LAK',channel:['facebook','whatsapp','instagram','unknown'].includes(String(route.query.channel))?String(route.query.channel):'',warehouse:typeof route.query.warehouse==='string'&&/^[a-f0-9-]{36}$/i.test(route.query.warehouse)?route.query.warehouse:''}
}
const filters = reactive(readFilters())
const snapshot = shallowRef<Overview>()
type OwnerProfit={operatingContribution:number|null;missing:Record<string,number>;collected?:{gross:number;refunds:number;netProfit:number|null};cash?:{totalMoneyIn:number}}
const profit = shallowRef<OwnerProfit>()
const actualNet=computed(()=>profit.value?.collected?.netProfit??null)
const profitPending=ref(false)
const profitError=ref(false)
let profitVersion=0
watch(snapshot, async (data)=>{
  const version=++profitVersion, workspace=activeAccount.value?.id
  profit.value=undefined;profitPending.value=false;profitError.value=false
  if(!data||!workspace||data.filter.channel||data.filter.warehouse)return
  profitPending.value=true
  const query={from:data.filter.from,through:data.filter.through,currency:data.filter.currency}
  try{
    const result=await $fetch<OwnerProfit&{filter:typeof query}>('/api/proxy/api/v1/orders/profit-statement',{headers:{'X-Packdee-Workspace':workspace},query,retry:0})
    if(version!==profitVersion||workspace!==activeAccount.value?.id)return
    if(!result.filter||Object.entries(query).some(([k,v])=>result.filter[k as keyof typeof query]!==v)||!(result.operatingContribution===null||Number.isFinite(result.operatingContribution))){profitError.value=true;return}
    profit.value=result
  }catch{if(version===profitVersion)profitError.value=true}
  finally{if(version===profitVersion)profitPending.value=false}
})
const orderScopeLink=computed(()=>({path:'/orders',query:snapshot.value?{report:'1',from:snapshot.value.filter.from,through:snapshot.value.filter.through,currency:snapshot.value.filter.currency,channel:snapshot.value.filter.channel||undefined,warehouse:snapshot.value.filter.warehouse||undefined}:{}}))
const cashLink=computed(()=>({path:'/orders/finance',query:snapshot.value?{from:snapshot.value.filter.from,through:snapshot.value.filter.through,currency:snapshot.value.filter.currency}:{}}))
const profitLink=computed(()=>({path:'/orders/profit-statement',query:snapshot.value?{from:snapshot.value.filter.from,through:snapshot.value.filter.through,currency:snapshot.value.filter.currency}:{}}))

const loading = ref(false)
const advancedFilters = ref(false)
const preset = ref(dashboardPreset(route.query,today))
function choosePeriod(value:'today'|'week'|'month') {
  if(loading.value)return
  const end=new Date(today+'T00:00:00Z')
  if(value==='week')end.setUTCDate(end.getUTCDate()-6)
  filters.from=value==='month'?today.slice(0,8)+'01':end.toISOString().slice(0,10)
  filters.through=today
  preset.value=value
  void loadOverview()
}
const problem = ref('')
let requestVersion = 0

type Link = { id: string; number: string }
type Overview = {
 carrierFollowups?:{days3:number;days5:number;days7:number;returning:number;awaitingBranch?:number;needsReview?:number;transitOverdue?:number;pickupOverdue?:number}
 dailyDispatch?:{date:string;newOrders:number;packedToday:number;sentToday:number;pickupToday:number;awaitPacking:number;packedAwaitingHandoff:number;carrierAwaiting:number;carrierBranchReceived?:number;carrierOrigin:number;carrierTransit:number;carrierDestination:number;carrierDelivered:number;carrierReturning:number;carrierReview?:number}
  capital: {stockMinor:number;knownStockUnits:number;unknownStockUnits:number;supplierOutstandingMinor:number;supplierOverdueMinor:number;nextDueDate?:string;codOutstandingLak:number;codReviewLak?:number;advanceOutstandingLak?:number;unreadLeadAlerts:number;openOlderThan3Days:number;openOlderCutoff:string}
  funnel?: {rows:{channel:string;conversations:number;convertedConversations:number;orders:number;delivered:number;settled:number}[];unanswered30Days?:number}
  filter: typeof filters
  generatedAt: string
  cohort: { orders: number; delivered: number; completedPOS?:number; completedPickup?:number; completedCarrier?:number; completedOther?:number; returned: number; cancelled: number; netSalesMinor: number; costKnownOrders: number; costEligibleOrders: number; knownProductCostMinor: number; verifiedAdsOrders: number }
  cash?: { receiptsMinor: number; refundsMinor: number; expenseMinor: number; codNetMinor: number; netFlowMinor: number }
  cod: { verifiedGrossLak: number; verifiedNetLak: number; remainingLak: number; legacyOrders: number; legacyGrossLak: number }
  queues: Record<string, { count: number; orders: Link[] | null }>
  spend: { adAccount: string; timezone: string; currency: string; importedAt: string; spend: number; unmatchedSpend?: number }[]
  lowStockTotal?:number
  lowStock: { warehouseId: string; warehouse: string; productId: string; product: string; quantity: number; onHand?:number; draftHeld?:number; threshold: number; stockDays?: number }[]
  warehouses: { id: string; name: string }[]
}

const queueLabels = computed(() => ({
  packing: tr('ກຽມຫຸ້ມຫໍ່', 'เตรียมแพ็ก', 'Prepare packing'),
  carrier: tr('ກວດການ Sync ຂົນສົ່ງ', 'ตรวจการซิงก์ขนส่ง', 'Check carrier sync'),
  returns: tr('ກວດສິນຄ້າຕີກັບ', 'ตรวจสินค้าตีกลับ', 'Inspect returns'),
  cod: tr('ກວດຍອດ COD', 'ตรวจยอด COD', 'Reconcile COD'),
}))

const channels = computed(() => [
  { value: '', label: tr('ທຸກຊ່ອງທາງ', 'ทุกช่องทาง', 'All channels') },
  { value: 'facebook', label: 'Facebook' },
  { value: 'whatsapp', label: 'WhatsApp' },
  { value: 'instagram', label: 'Instagram' },
  { value: 'unknown', label: tr('ອື່ນໆ / ບໍ່ລະບຸ', 'อื่น ๆ / ไม่ระบุ', 'Other / unrecorded') },
])

const money = (value: number, currency: string, minor = true) =>
  new Intl.NumberFormat(locale.value, { style: 'currency', currency, maximumFractionDigits: currency === 'LAK' ? 0 : 2 })
    .format(value / (minor && currency !== 'LAK' ? 100 : 1))

async function loadOverview(persist=true,force=false) {
  const account = activeAccount.value?.id
  if (!account || loading.value&&!force) return
  const version = ++requestVersion
  const requested={...filters},requestedPreset=preset.value
  loading.value = true
  problem.value = ''
  try {
    const data = await $fetch<Overview>('/api/proxy/api/v1/orders/owner-overview', { query: requested,headers:{'X-Packdee-Workspace':account},retry:0 })
    if (version === requestVersion && account === activeAccount.value?.id){
      if(!data.filter||Object.entries(requested).some(([k,v])=>(data.filter[k as keyof typeof requested]||'')!==v))throw new Error('Report scope mismatch')
      snapshot.value = data
      if(persist&&router.currentRoute.value.path==='/orders/owner-overview'){
        const query={from:requested.from,through:requested.through,currency:requested.currency,channel:requested.channel||undefined,warehouse:requested.warehouse||undefined,preset:requestedPreset}
        void router.replace({path:route.path,query})
      }
    }
  } catch (error) {
    if (version !== requestVersion || account !== activeAccount.value?.id) return
    const status = (error as { statusCode?: number })?.statusCode
    problem.value = status === 422
      ? tr('ຂໍ້ມູນຫຼາຍເກີນໄປ ກະລຸນາເລືອກຊ່ວງວັນສັ້ນລົງ', 'ข้อมูลมากเกินไป กรุณาเลือกช่วงสั้นลง', 'Too many orders. Choose a shorter date range.')
      : tr('ໂຫຼດພາບລວມບໍ່ສຳເລັດ ກວດຕົວກອງແລ້ວລອງໃໝ່', 'โหลดภาพรวมไม่สำเร็จ ตรวจตัวกรองแล้วลองใหม่', 'Could not load overview. Check filters and retry.')
  } finally {
    if (version === requestVersion) loading.value = false
  }
}
onMounted(()=>void loadOverview(false))
watch(()=>route.fullPath,()=>{
 if(route.path!=='/orders/owner-overview')return
 const next=readFilters(),nextPreset=dashboardPreset(route.query,today)
 if(Object.entries(next).every(([k,v])=>filters[k as keyof typeof next]===v)&&preset.value===nextPreset)return
 Object.assign(filters,next);preset.value=nextPreset;void loadOverview(false,true)
})
onUnmounted(() => { requestVersion++; profitVersion++ })
</script>

<template>
  <section class="owner-overview">
    <AppPageHeader :title="tr('ພາບລວມຮ້ານ', 'ภาพรวมร้าน', 'Shop overview')">
      <v-btn to="/orders/operations" variant="outlined" prepend-icon="mdi-view-list-outline">{{tr('ວຽກທັງໝົດ','งานทั้งหมด','Operations')}}</v-btn>
    </AppPageHeader>

    <div class="owner-toolbar">
      <div class="period-tabs" role="group" :aria-label="tr('ຊ່ວງລາຍງານ','ช่วงรายงาน','Report period')">
        <button v-for="option in ([{value:'today',label:tr('ມື້ນີ້','วันนี้','Today')},{value:'week',label:tr('7 ມື້','7 วัน','7 days')},{value:'month',label:tr('ເດືອນນີ້','เดือนนี้','This month')}] as const)" :key="option.value" type="button" :disabled="loading" :aria-pressed="preset===option.value" @click="choosePeriod(option.value)">{{option.label}}</button>
      </div>
      <button type="button" class="report-filter-toggle" :aria-expanded="advancedFilters" aria-controls="overview-filters" @click="advancedFilters=!advancedFilters"><v-icon icon="mdi-calendar-filter-outline" size="22"/>{{tr('ກຳນົດເອງ','กำหนดเอง','Custom')}}<span v-if="preset==='custom'||filters.currency!=='LAK'||filters.channel||filters.warehouse" class="filter-active-dot" aria-hidden="true"/></button>
    </div>
    <form id="overview-filters" v-show="advancedFilters" class="owner-filters" @submit.prevent="preset='custom';loadOverview()">
      <label>{{ tr('ແຕ່ວັນທີ','ตั้งแต่','From') }}<input v-model="filters.from" type="date" required :max="filters.through" :disabled="loading"/></label>
      <label>{{ tr('ຮອດວັນທີ','ถึง','Through') }}<input v-model="filters.through" type="date" required :min="filters.from" :max="today" :disabled="loading"/></label>
      <label>{{tr('ສະກຸນເງິນ','สกุลเงิน','Currency')}}<select v-model="filters.currency" :disabled="loading"><option>LAK</option><option>THB</option><option>USD</option></select></label>
      <label>{{tr('ຊ່ອງທາງ','ช่องทาง','Channel')}}<select v-model="filters.channel" :disabled="loading"><option v-for="channel in channels" :key="channel.value" :value="channel.value">{{channel.label}}</option></select></label>
      <label>{{tr('ສາງ','คลัง','Warehouse')}}<select v-model="filters.warehouse" :disabled="loading"><option value="">{{tr('ທຸກສາງ','ทุกคลัง','All warehouses')}}</option><option v-for="warehouse in snapshot?.warehouses" :key="warehouse.id" :value="warehouse.id">{{warehouse.name}}</option></select></label>
      <v-btn color="primary" type="submit" :loading="loading">{{tr('ເບິ່ງລາຍງານ','ดูรายงาน','Apply')}}</v-btn>
    </form>

    <v-alert v-if="problem" type="error" variant="tonal" role="alert">{{ problem }}</v-alert>
    <v-skeleton-loader v-if="loading && !snapshot" type="article"/>
    <div v-if="snapshot" class="owner-results" :aria-busy="loading">
      <p class="owner-note owner-period">{{ snapshot.filter.from }} – {{ snapshot.filter.through }} · ICT · {{ snapshot.filter.currency }}
        <template v-if="snapshot.filter.channel"> · {{ channels.find(item => item.value === snapshot?.filter.channel)?.label }}</template>
        <template v-if="snapshot.filter.warehouse"> · {{ snapshot.warehouses.find(item => item.id === snapshot?.filter.warehouse)?.name }}</template>
      </p>
      <NuxtLink :to="cashLink" class="owner-profit-row" :class="actualNet===null?'profit-unknown':actualNet<0?'profit-loss':'profit-gain'">
        <span class="owner-profit-icon"><v-icon icon="mdi-chart-line" size="24"/></span>
        <div><strong>{{actualNet!==null&&actualNet<0?tr('ຂາດທຶນສຸດທິ','ขาดทุนสุทธิ','Net loss'):tr('ກຳໄລສຸດທິ','กำไรสุทธิ','Net profit')}}</strong><small>{{snapshot.filter.channel||snapshot.filter.warehouse?tr('ລາຍງານກຳໄລຄິດລວມທັງຮ້ານ','รายงานกำไรทั้งร้าน','Profit report is workspace-wide'):profitPending?tr('ກຳລັງກວດຫຼັກຖານ','กำลังตรวจหลักฐาน','Checking evidence'):profitError?tr('ໂຫຼດບໍ່ສຳເລັດ','โหลดไม่สำเร็จ','Could not load'):actualNet==null?tr('ຫຼັກຖານຍັງບໍ່ຄົບ','หลักฐานยังไม่ครบ','Evidence incomplete'):tr('ຈາກຍອດຮັບຈິງ','จากยอดรับจริง','From actual collections')}}</small></div>
        <strong class="profit-value">{{actualNet!=null?money(actualNet,snapshot.filter.currency):tr('ລໍກວດ','รอตรวจ','Unverified')}}</strong><v-icon icon="mdi-chevron-right" size="20"/>
      </NuxtLink>
      <section class="owner-at-a-glance" :aria-label="tr('ຍອດສຳຄັນ','ยอดสำคัญ','Key figures')">
        <NuxtLink :to="orderScopeLink" class="owner-kpi"><span>{{tr('ອໍເດີ Packdee ໃນຊ່ວງນີ້','ออเดอร์ Packdee ช่วงนี้','Packdee orders in period')}}</span><strong>{{snapshot.cohort.orders}}</strong><small>{{tr('ມອບສິນຄ້າສຳເລັດ','ส่งมอบสินค้าสำเร็จ','Fulfilled')}} {{snapshot.cohort.delivered}}</small></NuxtLink>
        <NuxtLink :to="profitLink" class="owner-kpi"><span>{{tr('ຍອດຂາຍແທ້','ยอดขายจริง','Actual sales')}}</span><strong>{{profit?.collected?money(profit.collected.gross-profit.collected.refunds,snapshot.filter.currency):'—'}}</strong><small>{{tr('ຄາດຄະເນ','ประมาณการ','Forecast')}} {{money(snapshot.cohort.netSalesMinor,snapshot.filter.currency)}}</small></NuxtLink>
        <NuxtLink  :to="cashLink" class="owner-kpi"><span>{{tr('ເງິນຮັບແທ້','เงินได้รับจริง','Actual money received')}}</span><strong>{{profit?.cash?.totalMoneyIn!=null?money(profit.cash.totalMoneyIn,snapshot.filter.currency):'—'}}</strong><small>{{snapshot.cash?tr('ຈາກບັນຊີເງິນຮັບ–ຈ່າຍ','จากบัญชีรับ–จ่าย','From cash ledger'):tr('ຍັງບໍ່ມີຫຼັກຖານ','ยังไม่มีหลักฐาน','No recorded evidence')}}</small></NuxtLink>
        <NuxtLink to="/orders/cod-remittances" class="owner-kpi"><span>{{tr('COD ຄ້າງຮັບປັດຈຸບັນ','COD ค้างรับปัจจุบัน','COD outstanding now')}}</span><strong>{{snapshot.capital?money(snapshot.capital.codOutstandingLak,'LAK'):'—'}}</strong><small>{{(snapshot.capital?.codReviewLak??0)>0?tr('ລໍກວດ','รอตรวจสอบ','Review')+' '+money(snapshot.capital.codReviewLak!,'LAK'):tr('ຍອດປັດຈຸບັນທັງຮ້ານ','ยอดปัจจุบันทั้งร้าน','Current workspace balance')}}</small></NuxtLink>
      </section>
      <section v-if="snapshot.dailyDispatch" class="owner-panel" data-testid="daily-dispatch">
        <header class="owner-section-head"><h2>{{tr('ວຽກມື້ນີ້','งานวันนี้','Today’s shop activity')}}</h2><small>{{snapshot.dailyDispatch.date}} · ICT</small></header>
        <p class="owner-note">{{tr('ທັງຮ້ານ · ນັບຕາມເວລາທີ່ເຮັດຈິງ','ทั้งร้าน · นับตามเวลาที่ทำจริง','Whole shop · recorded event times')}}</p>
        <div class="daily-dispatch-metrics">
          <div><strong>{{snapshot.dailyDispatch.newOrders}}</strong><span>{{tr('ອໍເດີໃໝ່','ออเดอร์ใหม่','New orders')}}</span></div>
          <div><strong>{{snapshot.dailyDispatch.packedToday}}</strong><span>{{tr('ແພັກມື້ນີ້','แพ็กวันนี้','Packed today')}}</span></div>
          <div><strong>{{snapshot.dailyDispatch.sentToday}}</strong><span>{{tr('ສົ່ງມອບມື້ນີ້','ส่งมอบวันนี้','Sent from shop today')}}</span></div>
          <div><strong>{{snapshot.dailyDispatch.pickupToday}}</strong><span>{{tr('ຮັບເອງມື້ນີ້','รับเองวันนี้','Store pickup today')}}</span></div>
        </div>
        <div class="daily-backlog"><NuxtLink :to="{path:'/orders',query:{work:'packing'}}">{{tr('ລໍແພັກຕອນນີ້','รอแพ็กตอนนี้','To pack now')}} <b>{{snapshot.dailyDispatch.awaitPacking}}</b></NuxtLink><NuxtLink :to="{path:'/orders',query:{work:'packed'}}">{{tr('ແພັກແລ້ວ ລໍສົ່ງ','แพ็กแล้ว รอส่ง','Packed, awaiting handover')}} <b>{{snapshot.dailyDispatch.packedAwaitingHandoff}}</b></NuxtLink></div>
        <NuxtLink to="/orders">{{tr('ຈັດການອໍເດີ','จัดการออเดอร์','Manage orders')}} <v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
      </section>
      <section v-if="snapshot.dailyDispatch" class="owner-panel" data-testid="carrier-current">
        <header class="owner-section-head"><h2>Anousith · {{tr('ສະຖານະຈິງ','สถานะจริง','Actual carrier status')}}</h2></header>
        <p class="owner-note">{{tr('ສະຖານະຫຼ້າສຸດທີ່ກວດສອບແລ້ວຂອງ Order · ບໍ່ແມ່ນຍອດມື້ນີ້','สถานะล่าสุดที่ตรวจสอบแล้วของออเดอร์ · ไม่ใช่ยอดวันนี้','Last verified linked-order status · not daily event counts')}}</p>
        <div class="daily-dispatch-metrics">
          <NuxtLink :to="{path:'/orders',query:{registry:'awaiting'}}"><strong>{{snapshot.dailyDispatch.carrierAwaiting}}</strong><span>{{tr('ລໍສາຂາຮັບ','รอสาขารับ','Awaiting branch receipt')}}</span></NuxtLink>
          <NuxtLink :to="{path:'/orders',query:{registry:'origin'}}"><strong>{{snapshot.dailyDispatch.carrierOrigin}}</strong><span>{{tr('ຕົ້ນທາງຮັບແລ້ວ','ต้นทางรับแล้ว','Origin accepted')}}</span></NuxtLink>
          <NuxtLink :to="{path:'/orders',query:{registry:'transit'}}"><strong>{{snapshot.dailyDispatch.carrierTransit}}</strong><span>{{tr('ກຳລັງຂົນສົ່ງ','กำลังขนส่ง','In transit')}}</span></NuxtLink>
          <NuxtLink :to="{path:'/orders',query:{registry:'destination'}}"><strong>{{snapshot.dailyDispatch.carrierDestination}}</strong><span>{{tr('ຮອດປາຍທາງ','ถึงปลายทาง','At destination')}}</span></NuxtLink>
          <NuxtLink :to="{path:'/orders',query:{registry:'delivered'}}"><strong>{{snapshot.dailyDispatch.carrierDelivered}}</strong><span>{{tr('ສົ່ງສຳເລັດ','ส่งสำเร็จ','Delivered')}}</span></NuxtLink>
          <NuxtLink :to="{path:'/orders',query:{registry:'returning'}}"><strong>{{snapshot.dailyDispatch.carrierReturning}}</strong><span>{{tr('ຕີກັບ','ตีกลับ','Returns')}}</span></NuxtLink>
          <NuxtLink :to="{path:'/orders',query:{registry:'review'}}" v-if="snapshot.dailyDispatch.carrierReview"><strong>{{snapshot.dailyDispatch.carrierReview}}</strong><span>{{tr('ກວດສອບ Sync','ตรวจสอบซิงก์','Verify sync')}}</span></NuxtLink>
        </div>

        <NuxtLink to="/orders/carrier-history">{{tr('ບິນເກົ່າ ແລະ Tracking ທັງໝົດ','บิลเก่าและ Tracking ทั้งหมด','All carrier history')}} <v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
      </section>
      <section v-if="snapshot.carrierFollowups" class="owner-panel" data-testid="carrier-followups">
        <header class="owner-section-head"><h2>{{tr('ຕິດຕາມ COD ຄ້າງສົ່ງ','ติดตาม COD ค้างส่ง','COD follow-up')}}</h2><NuxtLink to="/orders?followup=1">{{tr('ເບິ່ງລາຍການ','ดูรายการ','View queue')}} <v-icon icon="mdi-chevron-right" size="18"/></NuxtLink></header>
        <p class="owner-note">{{tr('3/5/7 ມື້: ຂົນສົ່ງນັບຈາກຕົ້ນທາງຮັບ; ລໍຮັບນັບຈາກຮອດປາຍທາງ','3/5/7 วัน: ขนส่งนับจากต้นทางรับ รอรับนับจากถึงปลายทาง','3/5/7 days: transit from origin acceptance, pickup from destination arrival')}}</p>
        <p v-if="snapshot.carrierFollowups.transitOverdue!=null&&snapshot.carrierFollowups.pickupOverdue!=null" class="owner-note">{{tr('ຂົນສົ່ງຄ້າງ','ขนส่งค้าง','Transit pending')}} <strong>{{snapshot.carrierFollowups.transitOverdue}}</strong> · {{tr('ລໍລູກຄ້າຮັບ','รอลูกค้ารับ','Pickup pending')}} <strong>{{snapshot.carrierFollowups.pickupOverdue}}</strong></p>
        <div class="daily-dispatch-metrics"><div><strong>{{snapshot.carrierFollowups.days3}}</strong><span>3–4 {{tr('ມື້','วัน','days')}}</span></div><div><strong>{{snapshot.carrierFollowups.days5}}</strong><span>5–6 {{tr('ມື້','วัน','days')}}</span></div><div><strong>{{snapshot.carrierFollowups.days7}}</strong><span>7+ {{tr('ມື້','วัน','days')}}</span></div><div><strong>{{snapshot.carrierFollowups.returning}}</strong><span>{{tr('ກຳລັງຕີກັບ','กำลังตีกลับ','Returning')}}</span></div><div><strong>{{snapshot.carrierFollowups.awaitingBranch??0}}</strong><span>{{tr('ລໍສາຂາຮັບ','รอสาขารับ','Awaiting branch')}}</span></div><div><strong>{{snapshot.carrierFollowups.needsReview??0}}</strong><span>{{tr('ກວດສອບ','ตรวจสอบ','Verify data')}}</span></div></div>
      </section>
      <section class="owner-panel owner-queue">
        <header class="owner-section-head"><h2>{{tr('ວຽກຕ້ອງເຮັດ','งานที่ต้องทำ','Needs attention')}}</h2><NuxtLink to="/orders/operations">{{tr('ທັງໝົດ','ทั้งหมด','All tasks')}}<v-icon icon="mdi-chevron-right" size="18"/></NuxtLink></header>
        <div class="owner-task-list">
          <NuxtLink v-if="snapshot.capital" to="/leads?filter=unread" class="owner-task"><v-icon icon="mdi-forum-outline" size="22"/><span>{{tr('Lead ໃໝ່ທີ່ຍັງບໍ່ກວດ','Lead ใหม่ที่ยังไม่ตรวจ','Unreviewed lead alerts')}}</span><strong :class="{attention:snapshot.capital.unreadLeadAlerts>0}">{{snapshot.capital.unreadLeadAlerts}}</strong><v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
          <NuxtLink v-if="snapshot.capital" :to="{path:'/orders',query:{work:'overdue',before:snapshot.capital.openOlderCutoff,warehouse:snapshot.filter.warehouse||undefined}}" class="owner-task"><v-icon icon="mdi-clock-outline" size="22"/><span>{{tr('ອໍເດີເປີດເກີນ 3 ມື້','ออเดอร์ค้างเกิน 3 วัน','Open orders over 3 days')}}</span><strong :class="{attention:snapshot.capital.openOlderThan3Days>0}">{{snapshot.capital.openOlderThan3Days}}</strong><v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
          <NuxtLink to="/orders/stock-insights" class="owner-task"><v-icon icon="mdi-package-variant-closed" size="22"/><span>{{tr('Stock ຕ່ຳ','สต็อกต่ำ','Low stock')}}<small v-if="(snapshot.lowStockTotal??snapshot.lowStock.length)>20" class="owner-note">{{tr('ສະແດງ 20 ລາຍການທຳອິດ','แสดง 20 รายการแรก','First 20 rows')}}</small></span><strong :class="{attention:snapshot.lowStock.length>0}">{{snapshot.lowStockTotal??snapshot.lowStock.length}}</strong><v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
          <details v-for="(queue,key) in snapshot.queues" :key="key" class="owner-work-row">
            <summary><v-icon :icon="({packing:'mdi-package-variant-closed',carrier:'mdi-truck-outline',returns:'mdi-backup-restore',cod:'mdi-cash-check'} as Record<string,string>)[key]||'mdi-clipboard-outline'" size="22"/><span>{{queueLabels[key as keyof typeof queueLabels]||key}}</span><strong :class="{attention:queue.count>0}">{{queue.count}}</strong><v-icon icon="mdi-chevron-down" size="18" aria-hidden="true"/></summary>
            <div class="owner-links" v-if="queue.orders?.length"><NuxtLink v-for="order in queue.orders" :key="order.id" :to="{path:'/orders',query:{order:order.id}}">#{{order.number}}</NuxtLink><span v-if="queue.count>queue.orders.length" class="owner-note">{{tr('ສະແດງ 5 ອໍເດີທຳອິດ','แสดง 5 ออเดอร์แรก','First five orders')}}</span></div>
            <p v-else class="owner-note queue-note">{{queue.count===0?tr('ບໍ່ມີວຽກຄ້າງ','ไม่มีงานค้าง','No pending work'):tr('ເບິ່ງຕໍ່ໃນສູນຈັດການ','ดูต่อในศูนย์จัดการ','Open work center for details')}}</p>
          </details>
        </div>
      </section>
      <section class="owner-panel owner-quick-links">
        <h2>{{tr('ຈັດການຮ້ານ','จัดการร้าน','Manage your shop')}}</h2>
        <nav :aria-label="tr('ຈັດການຮ້ານ','จัดการร้าน','Manage shop')">
          <NuxtLink to="/orders"><v-icon icon="mdi-receipt-text-outline" size="22"/><span>{{tr('ອໍເດີ','ออเดอร์','Orders')}}</span><v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
          <NuxtLink v-if="can('orders:create')" to="/pos"><v-icon icon="mdi-cash-register" size="22"/><span>POS</span><v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
          <NuxtLink v-if="can('pages:read')" to="/products"><v-icon icon="mdi-package-variant-closed" size="22"/><span>{{tr('ສິນຄ້າ','สินค้า','Products')}}</span><v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
          <NuxtLink :to="profitLink"><v-icon icon="mdi-chart-line" size="22"/><span>{{tr('ກຳໄລ','กำไร','Profit')}}</span><v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
          <NuxtLink to="/orders/carrier-inbox"><v-icon icon="mdi-truck-outline" size="22"/><span>{{tr('ບິນຂົນສົ່ງ','บิลขนส่ง','Carrier bills')}}</span><v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
          <NuxtLink to="/?view=setup"><v-icon icon="mdi-cog-outline" size="22"/><span>{{tr('ຕັ້ງຄ່າຮ້ານ','ตั้งค่าร้าน','Shop setup')}}</span><v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
        </nav>
      </section>
      <details class="owner-detail-report"><summary>{{tr('ລາຍງານລະອຽດ','รายงานละเอียด','Detailed reports')}}<v-icon icon="mdi-chevron-down" size="20"/></summary>
      <div class="owner-two-columns">
<section class="owner-panel">
          <h2>{{ tr('ອໍເດີຕາມວັນສ້າງ', 'ออเดอร์ตามวันที่สร้าง', 'Orders by creation date') }}</h2>
          <AppRecordFacts :items="[
            {label:tr('ອໍເດີ', 'ออเดอร์', 'Orders'), value:snapshot.cohort.orders},
            {label:tr('ມອບສິນຄ້າສຳເລັດ', 'ส่งมอบสินค้าสำเร็จ', 'Fulfilled'), value:snapshot.cohort.delivered},
            {label:'POS',value:snapshot.cohort.completedPOS??'—'},
            {label:tr('ຮັບເອງ','รับเอง','Store pickup'),value:snapshot.cohort.completedPickup??'—'},
            {label:'Anousith',value:snapshot.cohort.completedCarrier??'—'},
            {label:tr('ອື່ນໆ / ລໍກວດ','อื่น ๆ / รอตรวจ','Other / review'),value:snapshot.cohort.completedOther??'—'},
            {label:tr('ຍອດຂາຍຄາດຄະເນ', 'ยอดขายประมาณการ', 'Estimated sales'), value:money(snapshot.cohort.netSalesMinor,snapshot.filter.currency)},
          ]"/>
          <p class="owner-note">{{ tr('ຕີກັບ / ຍົກເລີກ', 'ตีกลับ / ยกเลิก', 'Returned / cancelled') }} {{ snapshot.cohort.returned }} / {{ snapshot.cohort.cancelled }}</p>
          <p class="owner-note">
            {{ tr('ອໍເດີມີຕົ້ນທຶນສິນຄ້າ', 'ออเดอร์ที่มีต้นทุนสินค้า', 'Orders with known product cost') }}
            {{ snapshot.cohort.costKnownOrders }}/{{ snapshot.cohort.costEligibleOrders }}
            <template v-if="snapshot.cohort.costKnownOrders"> · {{ money(snapshot.cohort.knownProductCostMinor,snapshot.filter.currency) }}</template>
          </p>
        </section>
<section class="owner-panel">
          <h2>{{ tr('ເງິນຮັບ–ຈ່າຍທີ່ບັນທຶກ', 'เงินรับ–จ่ายที่บันทึก', 'Recorded cash flow') }}</h2>
          <p class="owner-note">{{ tr('ຕາມວັນຮັບ–ຈ່າຍ ລວມທັງຮ້ານ', 'ตามวันที่รับ–จ่าย รวมทั้งร้าน', 'By cash date, across the workspace') }}</p>
          <AppRecordFacts v-if="snapshot.cash" :items="[
            {label:tr('ຮັບເງິນ', 'รับเงิน', 'Receipts'),value:money(snapshot.cash.receiptsMinor,snapshot.filter.currency)},
            {label:'COD ສຸດທິ',value:money(snapshot.cash.codNetMinor,snapshot.filter.currency)},
            {label:tr('ເງິນສຸດທິ', 'เงินสุทธิ', 'Net flow'),value:money(snapshot.cash.netFlowMinor,snapshot.filter.currency)},
          ]"/>
          <p v-if="snapshot.cash" class="owner-note">{{ tr('ຄືນເງິນ / ລາຍຈ່າຍ', 'คืนเงิน / รายจ่าย', 'Refunds / expenses') }} {{ money(snapshot.cash.refundsMinor,snapshot.filter.currency) }} / {{ money(snapshot.cash.expenseMinor,snapshot.filter.currency) }}</p>
          <p v-else class="owner-note">{{ tr('ບໍ່ມີຫຼັກຖານເງິນຮັບ–ຈ່າຍໃນຊ່ວງນີ້', 'ไม่มีหลักฐานรับ–จ่ายในช่วงนี้', 'No cash evidence recorded for this period.') }}</p>
          <NuxtLink :to="cashLink">{{ tr('ເບິ່ງບັນຊີເງິນສົດ', 'ดูบัญชีเงินสด', 'Open cash ledger') }}</NuxtLink>
        </section>
<section v-if="snapshot.capital" class="owner-panel">
        <h2>{{tr('ທຶນໝູນວຽນ ປັດຈຸບັນ','เงินทุนหมุนเวียนปัจจุบัน','Working capital now')}}</h2>
        <AppRecordFacts :items="[
          {label:tr('ທຶນສາງທີ່ຢືນຢັນ','ทุนสต็อกที่ยืนยัน','Verified stock value'),value:money(snapshot.capital.stockMinor,snapshot.filter.currency)},
          {label:tr('ຍອດຄ້າງ Supplier','ยอดค้าง Supplier','Supplier payable'),value:money(snapshot.capital.supplierOutstandingMinor,snapshot.filter.currency)},
          {label:tr('COD ຄ້າງຮັບ','COD ค้างรับ','COD outstanding'),value:money(snapshot.capital.codOutstandingLak,'LAK')},
          {label:tr('ເງິນສຳຮອງຄ້າງຄືນ','เงินสำรองรอคืน','Unrecovered advance'),value:money(snapshot.capital.advanceOutstandingLak||0,'LAK')},
          {label:tr('ໜີ້ເກີນກຳນົດ','หนี้เกินกำหนด','Overdue payable'),value:money(snapshot.capital.supplierOverdueMinor,snapshot.filter.currency)}
        ]"/>
        <p class="owner-note">{{tr('ສິນຄ້າບໍ່ຮູ້ທຶນ','สินค้าไม่ทราบต้นทุน','Units with unknown cost')}}: {{snapshot.capital.unknownStockUnits}} · {{tr('ກຳນົດຈ່າຍ','กำหนดจ่าย','Next due')}}: {{snapshot.capital.nextDueDate||'—'}}</p>
        <p class="owner-note">{{tr('ຍອດປັດຈຸບັນ, ບໍ່ຂຶ້ນກັບໄລຍະວັນທີ; ບໍ່ແມ່ນຍອດເງິນທະນາຄານ','ยอดปัจจุบัน ไม่ขึ้นกับช่วงวันที่ ไม่ใช่ยอดธนาคาร','Current balances, not a bank balance or date-period total.')}}</p>
        <div><NuxtLink to="/orders/stock-insights">{{tr('Stock','Stock','Stock')}}</NuxtLink> · <NuxtLink to="/orders/procurement">Supplier</NuxtLink> · <NuxtLink to="/orders/cod-remittances">COD</NuxtLink></div>
      </section>
<section class="owner-panel">
        <h2>Chat → Order → Delivery → Payment</h2>
        <p class="owner-note">{{tr('ຈັບຄູ່ Page, User ແລະ Channel ທີ່ກົງກັນໃນໄລຍະທີ່ເລືອກ. ເງິນຮັບຕາມຫຼັກຖານຈິງປັດຈຸບັນ. Chat ລວມທັງຮ້ານ.', 'จับคู่ Page, User และ Channel ในช่วงที่เลือก เงินรับตามหลักฐานปัจจุบัน แชทรวมทั้งร้าน', 'Exact page, user and channel match in selected date cohort. Settlement based on current evidence. Conversations are workspace-wide.')}}</p>
        <p v-if="!snapshot.funnel" class="owner-note">{{tr('ຍັງບໍ່ມີແຫຼ່ງຂໍ້ມູນ Chat ທີ່ກວດໄດ້','ยังไม่มีข้อมูล Chat ที่ตรวจสอบได้','Chat evidence unavailable')}}</p>
        <p v-if="snapshot.funnel?.unanswered30Days!=null"><NuxtLink to="/live-chat">{{tr('Chat ທີ່ລູກຄ້າຕອບຫຼ້າສຸດ (30 ມື້)','แชทที่ลูกค้าส่งล่าสุด (30 วัน)','Chats with last message from customer (30 days)')}}: {{snapshot.funnel.unanswered30Days}}</NuxtLink></p>
        <div v-for="row in snapshot.funnel?.rows" :key="row.channel" class="owner-data-row"><strong>{{row.channel}}</strong><AppRecordFacts :items="[{label:'Chat',value:String(row.conversations)},{label:tr('ປິດການຂາຍ','ปิดการขาย','Converted chats'),value:String(row.convertedConversations)},{label:'Order',value:String(row.orders)},{label:tr('ມອບສິນຄ້າສຳເລັດ','ส่งมอบสำเร็จ','Fulfilled'),value:String(row.delivered)},{label:tr('ຮັບເງິນຄົບ','รับเงินครบ','Settled'),value:String(row.settled)}]"/></div>
      </section>
      </div>

      <section v-if="snapshot.filter.currency === 'LAK'" class="owner-panel">
        <h2>{{ tr('COD ຂອງອໍເດີໃນຊ່ວງທີ່ເລືອກ', 'COD ของออเดอร์ในช่วงที่เลือก', 'COD for the selected order cohort') }}</h2>
        <AppRecordFacts :items="[
          {label:tr('ຢືນຢັນຍອດລວມ', 'ยอดรวมที่ยืนยัน', 'Verified gross'),value:money(snapshot.cod.verifiedGrossLak,'LAK')},
          {label:tr('ຢືນຢັນຍອດສຸດທິ', 'ยอดสุทธิที่ยืนยัน', 'Verified net'),value:money(snapshot.cod.verifiedNetLak,'LAK')},
          {label:tr('ສົ່ງແລ້ວ · ຍັງຄ້າງ', 'ส่งแล้ว · ค้างรับ', 'Delivered · outstanding'),value:money(snapshot.cod.remainingLak,'LAK')},
        ]"/>
        <p class="owner-note">{{ tr('ໝາຍວ່າໂອນແລ້ວ ແຕ່ຫຼັກຖານຍັງບໍ່ຄົບ', 'ระบุว่าโอนแล้ว แต่หลักฐานยังไม่ครบ', 'Marked transferred with incomplete evidence') }} · {{ snapshot.cod.legacyOrders }} / {{ money(snapshot.cod.legacyGrossLak,'LAK') }}</p>
        <NuxtLink to="/orders/cod-remittances">{{ tr('ກວດຫຼັກຖານ COD', 'ตรวจหลักฐาน COD', 'Open COD ledger') }}</NuxtLink>
      </section>

      <section class="owner-panel">
        <h2>{{ tr('ຄ່າໂຄສະນາທີ່ Import', 'ค่าโฆษณาที่นำเข้า', 'Imported ad spend') }}</h2>
        <p class="owner-note">{{ tr('ສະເພາະບັນຊີທີ່ Import ຕົງຊ່ວງວັນ · ຕາມ timezone ຂອງ Ads · ລວມທັງຮ້ານ', 'เฉพาะบัญชีที่นำเข้าตรงช่วงวัน · ตาม timezone ของ Ads · รวมทั้งร้าน', 'Exact imported range only · ad account timezone · workspace-wide') }}</p>
        <p class="owner-note">{{ tr('ອໍເດີທີ່ຢືນຢັນ Ad ໄດ້', 'ออเดอร์ที่ยืนยัน Ad ได้', 'Orders with verified ad attribution') }} · {{ snapshot.cohort.verifiedAdsOrders }}/{{ snapshot.cohort.orders - snapshot.cohort.cancelled }}</p>
        <p v-if="!snapshot.spend.length" class="owner-note">{{ tr('ຍັງບໍ່ມີລາຍງານທີ່ Import ຕົງຊ່ວງນີ້', 'ยังไม่มีรายงานนำเข้าตรงช่วงนี้', 'No imported report covers this exact range.') }}</p>
        <div v-for="row in snapshot.spend" :key="row.adAccount" class="owner-data-row">
          <div><strong>{{ row.adAccount }}</strong><small>{{ row.timezone }} · {{ row.importedAt.slice(0,10) }}</small></div>
          <div><strong>{{ money(row.spend,row.currency,false) }}</strong><small>{{ tr('ບໍ່ພົບອໍເດີທີ່ຜູກ Ad', 'ไม่พบออเดอร์ที่ผูก Ad', 'No matching verified order') }} · {{ row.unmatchedSpend == null ? '—' : money(row.unmatchedSpend,row.currency,false) }}</small></div>
        </div>
        <NuxtLink to="/ads-intelligence">{{ tr('ລາຍງານ Ads', 'รายงาน Ads', 'Ads reports') }}</NuxtLink>
      </section>

      <section class="owner-panel">
        <h2>{{ tr('ສະຕັອກຕ່ຳ', 'สต็อกต่ำ', 'Low stock') }}</h2>
        <p class="owner-note">{{ tr('ພ້ອມຂາຍຫັກ Draft ຈອງ · ສູງສຸດ 20 ລາຍການ · ຄາດການຈາກ Order ທີ່ສ້າງ 28 ມື້ ແລະສົ່ງສຳເລັດ', 'พร้อมขายหลังหักดราฟต์จอง · สูงสุด 20 รายการ · คาดการณ์จากออเดอร์สร้างใน 28 วันและส่งสำเร็จ', 'Sellable after draft holds · up to 20 rows · forecast based on 28-day created-and-delivered cohort') }}</p>
        <p v-if="!snapshot.lowStock.length" class="owner-note">{{ tr('ບໍ່ພົບສິນຄ້າຕ່ຳກວ່າເກນ', 'ไม่พบสินค้าต่ำกว่าเกณฑ์', 'No stock at or below its threshold.') }}</p>
        <div v-for="row in snapshot.lowStock" :key="row.warehouseId + row.productId" class="owner-data-row">
          <div><strong>{{ row.product }}</strong><small>{{ row.warehouse }}</small></div>
          <div><strong>{{ row.quantity }} / {{ row.threshold }}</strong><small v-if="row.draftHeld">{{tr("ໃນສາງ","ในคลัง","On hand")}} {{row.onHand}} · Draft {{row.draftHeld}}</small><small>{{ row.stockDays == null ? tr('ປະຫວັດຍັງບໍ່ພໍ', 'ประวัติยังไม่พอ', 'Insufficient history') : tr('ຄາດວ່າພໍ', 'คาดว่าพอ', 'Estimated') + ' ' + row.stockDays.toFixed(1) + ' ' + tr('ມື້','วัน','days') }}</small></div>
        </div>
        <NuxtLink to="/warehouses">{{ tr('ເບິ່ງສາງ', 'ดูคลัง', 'Open warehouses') }}</NuxtLink>
      </section>
      </details>
    </div>
  </section>
</template>

<style scoped>
.owner-overview { max-width: 1050px; margin-inline: auto; }
.owner-filters, .owner-results, .owner-two-columns { display: grid; gap: 10px; }
.owner-filters { grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: end; margin-bottom: 12px; }
.owner-filters label { display: grid; gap: 4px; min-width: 0; font-size: 13px; }
.owner-filters :is(input,select) { width: 100%; min-width: 0; min-height: 44px; padding-inline: 8px; }
.owner-panel { min-width: 0; padding: 14px; border: 1px solid var(--color-border-subtle); border-radius: 12px; background: var(--color-surface); }
.daily-dispatch-metrics{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:0 16px}.daily-dispatch-metrics>div,.daily-dispatch-metrics>a{padding:14px 0;border-bottom:1px solid var(--color-border-subtle);display:grid;gap:4px}.daily-dispatch-metrics>a{text-decoration:none;color:inherit}.daily-dispatch-metrics>a:hover{color:var(--color-primary)}.daily-dispatch-metrics strong{font-size:24px;font-variant-numeric:tabular-nums}.daily-dispatch-metrics span,.daily-backlog{font-size:13px;color:var(--color-text-secondary)}.daily-backlog{display:flex;flex-wrap:wrap;gap:8px 16px;padding:8px 0}.daily-backlog a{min-height:44px;display:inline-flex;align-items:center;gap:6px}.daily-backlog b{color:var(--color-text)}@media(min-width:700px){.daily-dispatch-metrics{grid-template-columns:repeat(4,minmax(0,1fr))}}
.owner-panel h2 { margin: 0 0 8px; font-size: 16px; overflow-wrap: anywhere; }
.owner-note { margin: 4px 0 8px; font-size: 12px; color: var(--color-text-secondary); overflow-wrap: anywhere; }
.owner-data-row { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; padding-block: 8px; border-bottom: 1px solid var(--color-border-subtle); overflow-wrap: anywhere; }
.owner-data-row small { display: block; color: var(--color-text-secondary); }
.owner-work-row + .owner-work-row { border-top: 1px solid var(--color-border-subtle); }
.owner-work-row summary { min-height:52px; padding-block:10px; cursor:pointer; display:grid; grid-template-columns:minmax(0,1fr) auto 20px; gap:12px; align-items:center; list-style:none; }
.owner-work-row summary::-webkit-details-marker {display:none}
.owner-work-row summary strong {font-size:18px;font-variant-numeric:tabular-nums;color:var(--color-text-secondary)}
.owner-work-row summary strong.attention {color:var(--color-primary)}
.owner-work-row[open] summary .v-icon {transform:rotate(180deg)}
.owner-queue {padding:12px 16px}
.owner-period {margin:0;line-height:1.5}
.filter-active-dot {width:8px;height:8px;border-radius:50%;background:var(--color-primary);margin-left:6px}
.owner-links { display: flex; flex-wrap: wrap; gap: 4px 12px; }
.owner-panel a { display: inline-flex; align-items: center; min-height: 44px; color: var(--color-primary); }
@media (min-width: 760px) { .owner-filters { grid-template-columns: repeat(auto-fit, minmax(128px, 1fr)); } .owner-two-columns { grid-template-columns: repeat(2, minmax(0, 1fr)); } }

.owner-toolbar{display:flex;align-items:center;justify-content:space-between;gap:8px;margin:0 0 12px;flex-wrap:wrap}
.period-tabs{display:flex;padding:3px;gap:3px;border:1px solid var(--color-border-subtle);border-radius:10px;background:var(--color-surface);max-width:100%}
.period-tabs button,.report-filter-toggle{min-height:44px;border:0;border-radius:7px;background:transparent;color:var(--color-text-secondary);font-size:13px;font-weight:600;padding:8px 12px;cursor:pointer}
.period-tabs button[aria-pressed=true]{background:var(--color-primary-soft);color:var(--color-primary)}
.period-tabs button:disabled{opacity:.6}
.report-filter-toggle{display:flex;align-items:center;gap:7px;border:1px solid var(--color-border);background:var(--color-surface)}
.owner-filters{padding:12px;border:1px solid var(--color-border-subtle);border-radius:12px;background:var(--color-surface)}
.owner-at-a-glance{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));padding:8px 0;border:1px solid var(--color-border-subtle);border-radius:12px;background:var(--color-surface)}
.owner-kpi{display:grid;align-content:start;gap:7px;padding:14px 16px;min-width:0;text-decoration:none;border-inline-end:1px solid var(--color-border-subtle);color:var(--color-text)}
.owner-kpi:last-child{border-inline-end:0}
.owner-kpi:hover{background:var(--color-surface-soft)}
.owner-kpi span{color:var(--color-text-secondary);font-size:13px;font-weight:600}
.owner-kpi strong{font-size:clamp(17px,1.7vw,24px);font-weight:700;font-variant-numeric:tabular-nums;overflow-wrap:anywhere;line-height:1.4}
.owner-kpi small{color:var(--color-text-secondary);font-size:12px;overflow-wrap:anywhere}
.owner-section-head{display:flex;justify-content:space-between;align-items:center;gap:8px}
.owner-section-head h2{margin:0;font-size:18px}
.owner-section-head a{font-size:13px;text-decoration:none;gap:4px;white-space:nowrap}
.owner-task-list{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));column-gap:24px}
.owner-task,.owner-work-row summary{min-height:58px;display:grid!important;grid-template-columns:22px minmax(0,1fr) auto 18px;align-items:center;gap:10px;border-top:1px solid var(--color-border-subtle);color:var(--color-text)!important;text-decoration:none}
.owner-task span,.owner-work-row summary span{font-size:14px;font-weight:500;overflow-wrap:anywhere}
.owner-task strong,.owner-work-row summary strong{font-size:18px;font-variant-numeric:tabular-nums}
.owner-task strong.attention,.owner-work-row strong.attention{color:var(--color-primary)}
.owner-work-row+.owner-work-row{border-top:0}
.owner-task .v-icon,.owner-work-row .v-icon{color:var(--color-text-secondary)}
.owner-task:hover,.owner-work-row summary:hover{color:var(--color-primary)!important}
.queue-note,.owner-links{padding-left:32px}
.owner-quick-links nav{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:0 20px}
.owner-quick-links nav a{display:grid;grid-template-columns:22px minmax(0,1fr) 18px;align-items:center;gap:8px;min-height:52px;border-top:1px solid var(--color-border-subtle);text-decoration:none;color:var(--color-text);font-size:14px}
.owner-quick-links nav a:hover{color:var(--color-primary)}
.owner-detail-report{border:1px solid var(--color-border-subtle);border-radius:12px;background:var(--color-surface);padding:12px;display:block}
.owner-detail-report>summary{display:flex;align-items:center;justify-content:space-between;list-style:none;min-height:44px;cursor:pointer;font-size:16px;font-weight:600}
.owner-detail-report>summary::-webkit-details-marker{display:none}
.owner-detail-report[open]>summary .v-icon{transform:rotate(180deg)}
.owner-detail-report>section,.owner-detail-report>.owner-two-columns{margin-top:10px}
@media(max-width:800px){.owner-at-a-glance{grid-template-columns:repeat(2,minmax(0,1fr))}.owner-kpi:nth-child(2){border-inline-end:0}.owner-kpi:nth-child(-n+2){border-bottom:1px solid var(--color-border-subtle)}.owner-task-list{grid-template-columns:1fr}.owner-quick-links nav{grid-template-columns:repeat(2,minmax(0,1fr));gap:0 16px}}
@media(max-width:480px){.owner-toolbar{gap:6px}.period-tabs{flex:1}.period-tabs button{flex:1;padding-inline:8px;white-space:nowrap}.report-filter-toggle{padding-inline:8px}.owner-kpi{padding:12px}.owner-kpi strong{font-size:18px}.owner-queue{padding:10px 12px}.owner-quick-links nav a{gap:6px;font-size:13px}}
.owner-profit-row{display:grid;grid-template-columns:40px minmax(0,1fr) auto 20px;align-items:center;gap:10px;min-height:66px;padding:12px;background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:12px;text-decoration:none;color:var(--color-text)}
.owner-profit-row>div{display:grid;gap:2px;min-width:0}
.owner-profit-row>div strong{font-size:14px;font-weight:600}
.owner-profit-row small{font-size:12px;color:var(--color-text-secondary);overflow-wrap:anywhere}
.owner-profit-icon{width:40px;height:40px;display:grid;place-items:center;background:var(--color-primary-softer);border-radius:8px;color:var(--color-primary)}
.profit-value{font-size:16px;font-variant-numeric:tabular-nums;max-width:120px;overflow-wrap:anywhere;text-align:right}
@media(max-width:480px){.owner-profit-row{grid-template-columns:32px minmax(0,1fr) auto 18px;gap:8px}.owner-profit-icon{width:32px;height:36px}.profit-value{font-size:14px;max-width:90px}}
.owner-profit-row.profit-gain{background:#ecf8ef;color:#155b33}.owner-profit-row.profit-loss{background:#fff1ef;color:#9c2620}.owner-profit-row.profit-unknown{background:#fff7e7;color:#754b09}.owner-profit-row.profit-gain small,.owner-profit-row.profit-loss small,.owner-profit-row.profit-unknown small{color:inherit}.owner-profit-row .profit-value{font-size:clamp(18px,2.3vw,25px);max-width:none;overflow-wrap:anywhere}
</style>
