<script setup lang="ts">
import { reportDateParam, businessDateKey, formatBusinessDate, formatBusinessDateTime } from "~/utils/business-time"
const props=withDefaults(defineProps<{adsView?:boolean}>(),{adsView:false})
const { can, activeAccount } = useAuth()
const authorized=computed(()=>can('analytics:read')&&can('settings:update'))
if(!authorized.value)throw createError({statusCode:403})

interface OrderDetail { id: string; number: string; page: string; channel: string; products: string[] }
interface Row {
  ad: string; adAccount: string; campaign: string; adSet: string
  orders: number; returned: number; salesMinor: number; knownCogsMinor: number
  receiptsMinor: number; refundsMinor: number; codGrossLak: number; codNetLak: number
  spendMinor: number | null; contributionMinor: number | null
  spendCurrency?: string; spendSource?: number; fxToLak?: number; importedAt?: string
  missing: string[]; suggestion?: string; details: OrderDetail[]
}
interface Report {
  filter: { from: string; through: string; currency: string }
  zone: string; rows: Row[]; unattributed: Row
  unperiodizedSpendRows: number; otherCurrencyOrders: number; uncoveredAccounts: string[]; observedAccounts?: {adAccount:string;lastObservedAt:string}[]
}
const today = businessDateKey()
const route=useRoute()
const dateParam=(value:unknown,fallback:string)=>reportDateParam(value,fallback,today)
const through=ref(dateParam(route.query.through,today)),from=ref(dateParam(route.query.from,today.slice(0,8)+'01')),currency=ref(typeof route.query.currency==='string'&&['LAK','THB','USD'].includes(route.query.currency)?route.query.currency:'LAK')
if(from.value>through.value)from.value=through.value
const report = shallowRef<Report>()
const busy = ref(false), error = ref('')
const adAccount = ref(''), campaign = ref(''), adSet = ref('')
const accounts = computed(() => [...new Set([...(report.value?.rows.map(row => row.adAccount) || []), ...(report.value?.observedAccounts?.map(row => row.adAccount) || []), ...(report.value?.uncoveredAccounts || [])])].filter(Boolean).sort())
const coverage = computed(() => accounts.value.map(id => ({id, observed:report.value?.observedAccounts?.find(row=>row.adAccount===id)?.lastObservedAt, missing:report.value?.uncoveredAccounts.includes(id)})))
const campaigns = computed(() => [...new Set(report.value?.rows.filter(row => !adAccount.value || row.adAccount === adAccount.value).map(row => row.campaign))].filter(Boolean).sort())
const adSets = computed(() => [...new Set(report.value?.rows.filter(row => (!adAccount.value || row.adAccount === adAccount.value) && (!campaign.value || row.campaign === campaign.value)).map(row => row.adSet))].filter(Boolean).sort())
const visibleRows = computed(() => report.value?.rows.filter(row => (!adAccount.value || row.adAccount === adAccount.value) && (!campaign.value || row.campaign === campaign.value) && (!adSet.value || row.adSet === adSet.value)) ?? [])
const allAccounts = computed(()=>!adAccount.value&&!campaign.value&&!adSet.value)
const displayedRows = computed(()=>allAccounts.value&&report.value?.unattributed?.orders?[...visibleRows.value,report.value.unattributed]:visibleRows.value)
watch(adAccount, () => { campaign.value = ''; adSet.value = '' })
watch(campaign, () => { adSet.value = '' })
const labels: Record<string, string> = {
  unattributed: 'ຂາດຫຼັກຖານເຊື່ອມໂຄສະນາ',
  cogs_missing: 'ຂາດຕົ້ນທຶນສິນຄ້າ',
  spend_fx_missing: 'ຂາດຄ່າໂຄສະນາ ຫຼື FX ທີ່ໃຊ້ໄດ້',
  exact_spend_missing: 'ຂາດຄ່າໂຄສະນາຕົງຊ່ວງວັນແລະເຂດເວລາ',
  no_verified_orders: 'ຍັງບໍ່ມີອໍເດີທີ່ຢືນຢັນການເຊື່ອມ',
  cohort_coverage_incomplete: 'ອໍເດີຄົນລະສະກຸນເງິນ ຫຼື ຍັງຂາດການເຊື່ອມ',
  return_inspection_missing: 'ຍັງກວດສິນຄ້າຕີກັບບໍ່ຄົບ',
  carrier_completion_review: 'ລໍກວດສະຖານະຂົນສົ່ງ',
  open_or_reversed_order: 'ອໍເດີຍັງຄ້າງ, ຍົກເລີກ, ຕີກັບ ຫຼື ຄືນເງິນ',
  actual_costs_missing: 'ຂາດຄ່າສົ່ງ ຫຼື ຄ່າທຳນຽມຈິງ',
  cod_unreconciled: 'ຍອດ COD ຍັງກວດທຽບບໍ່ຄົບ',
  cod_deduction_overlap: 'ອາດຫັກຄ່າສົ່ງ ຫຼື ຄ່າທຳນຽມ COD ຊ້ຳ',
  receipt_unreconciled: 'ເງິນຮັບທີ່ບັນທຶກຍັງບໍ່ກົງກັບອໍເດີ',
}
function segments(row: Row) {
  const groups = new Map<string, { channel: string; product: string; count: number }>()
  for (const order of row.details ?? []) {
    const channel = order.channel || 'ບໍ່ຮູ້ຊ່ອງທາງ'
    const product = order.products?.length === 1 ? order.products[0]! : order.products?.length ? 'ຫຼາຍສິນຄ້າ' : 'ບໍ່ຮູ້ສິນຄ້າ'
    const key = JSON.stringify([channel, product])
    const group = groups.get(key)
    if (group) group.count++
    else groups.set(key, { channel, product, count: 1 })
  }
  return [...groups.values()]
}

const fmt = (value: number | null, c = report.value?.filter.currency ?? 'LAK') =>
  value === null ? '—' : (value / (c === 'LAK' ? 1 : 100)).toLocaleString('en-US', { maximumFractionDigits: 2 }) + ' ' + c

let sequence = 0
async function load() {
  const workspace = activeAccount.value?.id
  if (!authorized.value || !workspace || !from.value || !through.value || from.value > through.value) return
  const filter={from:from.value,through:through.value,currency:currency.value}
  const request = ++sequence
  busy.value = true
  error.value = ''
  report.value = undefined
  adAccount.value = ''; campaign.value = ''; adSet.value = ''
  try {
    const result = await $fetch<Report>('/api/proxy/api/v1/orders/ad-profit', {
      query: filter,
      headers: { 'X-Packdee-Workspace': workspace }, retry: 0,
    })
    if (request === sequence && workspace === activeAccount.value?.id && authorized.value && result.filter.from===filter.from && result.filter.through===filter.through && result.filter.currency===filter.currency) report.value = result
  } catch (e) {
    if (request === sequence) error.value = (e as { statusCode?: number }).statusCode === 422
      ? 'ກະລຸນາເລືອກຊ່ວງວັນທີສັ້ນລົງ' : 'ໂຫຼດລາຍງານບໍ່ສຳເລັດ'
  } finally {
    if (request === sequence) busy.value = false
  }
}
watch(() => activeAccount.value?.id, () => { sequence++; report.value = undefined; busy.value = false; error.value = ''; void load() }, { flush: 'sync' })
watch([from,through,currency],()=>{sequence++;report.value=undefined;busy.value=false;error.value=''}, {flush:'sync'})
onMounted(load)
</script>

<template>
  <section class="attribution">
    <AppPageHeader :title="props.adsView?'ວິເຄາະຜົນຂາຍຈາກ Ads':'ຜົນອໍເດີຈາກໂຄສະນາ'">
      <AppBackButton/>
    </AppPageHeader>
  <AppAdsNav v-if="props.adsView"/>
    <AppFinanceNav v-else :from="from" :through="through" :currency="currency"/>
    <AppReportPeriod v-model:from="from" v-model:through="through" v-model:currency="currency" :today="today" :busy="busy" @apply="load"/>
    <div class="panel"><strong>Meta Ads · ຄ່າໂຄສະນາຕາມບັນຊີຮ້ານ</strong><AppFinanceAdSpend :from="from" :through="through" :currency="currency" :import-details="true" :missing-accounts="report?.uncoveredAccounts" @saved="load"/></div>
    <v-skeleton-loader v-if="busy&&!report" type="article" aria-busy="true"/>
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-if="report">
      <div class="panel">
        <strong>{{ report.filter.from }} – {{ report.filter.through }} · {{ report.zone }}</strong>
        <p>ເລືອກອໍເດີຕາມວັນສ້າງ. ລວມຫຼັກຖານຮັບເງິນທີ່ບັນທຶກຮອດປັດຈຸບັນ. ສ່ວນຕ່າງຫຼັງຕົ້ນທຶນແລະໂຄສະນາຍັງບໍ່ລວມ VAT Ads ແລະລາຍຈ່າຍປະຈຳ. ບໍ່ແມ່ນກຳໄລສຸດທິ. ຄ່າຫຸ້ມຫໍ່ໃຊ້ຍອດທີ່ບັນທຶກໃນອໍເດີ.</p>
        <div class="coverage"><strong>ຫຼັກຖານໂຄສະນາຕໍ່ອໍເດີ</strong><span>{{coverage.length}} ບັນຊີ · {{report.uncoveredAccounts.length}} ຂາດລາຍງານລາຍໂຄສະນາ</span></div>
        <p>ຍອດ Meta ຂ້າງເທິງແມ່ນລວມຕາມບັນຊີທີ່ຮ້ານເລືອກ. ລາຍງານນີ້ຕ້ອງມີຂໍ້ມູນລາຍໂຄສະນາແຍກຕາມວັນແລະເຂດເວລາ. ບໍ່ນັບບິນນອກລະບົບ ຫຼື COD ທີ່ຮ້ານຈ່າຍເອງ.</p>
        <details v-if="coverage.length" class="account-coverage"><summary>ເບິ່ງລາຍລະອຽດບັນຊີ</summary>
          <div v-for="account in coverage" :key="account.id" class="coverage-row"><strong>{{account.id}}</strong><small>{{account.observed?formatBusinessDate(account.observed):'—'}} · {{account.missing?'ຂາດລາຍງານຕົງຊ່ວງ':'ມີລາຍງານຕົງຊ່ວງ'}}</small></div>
        </details>
        <p v-if="report.unperiodizedSpendRows">ລາຍການຄ່າໂຄສະນາບໍ່ລະບຸຊ່ວງວັນທີ {{ report.unperiodizedSpendRows }} ລາຍການຖືກແຍກອອກ.</p>
        <p v-if="report.otherCurrencyOrders">ອໍເດີສະກຸນອື່ນ {{ report.otherCurrencyOrders }}</p>
      </div>
      <div class="filters panel">
        <label>ບັນຊີໂຄສະນາ<select v-model="adAccount"><option value="">ທັງໝົດ</option><option v-for="id in accounts" :key="id">{{ id }}</option></select></label>
        <label>ແຄມເປນ<select v-model="campaign"><option value="">ທັງໝົດ</option><option v-for="id in campaigns" :key="id">{{ id }}</option></select></label>
        <label>ຊຸດໂຄສະນາ<select v-model="adSet"><option value="">ທັງໝົດ</option><option v-for="id in adSets" :key="id">{{ id }}</option></select></label>
      </div>
      <p v-if="!displayedRows.length">ບໍ່ພົບໂຄສະນາຕາມເງື່ອນໄຂ.</p>
      <details v-for="row in displayedRows" :key="row.ad || 'unattributed'" class="panel">
        <summary><strong>{{ row.ad ? 'ໂຄສະນາ ' + row.ad : 'ອໍເດີທີ່ຍັງເຊື່ອມໂຄສະນາບໍ່ໄດ້' }}</strong><span>{{ row.orders }} ອໍເດີ · {{ row.contributionMinor === null ? 'ຫຼັກຖານຍັງບໍ່ຄົບ' : fmt(row.contributionMinor) }}</span></summary>
        <p v-if="row.ad">{{ row.adAccount }} / {{ row.campaign || '—' }} / {{ row.adSet || '—' }}</p>
        <dl>
          <dt>ຍອດອໍເດີ</dt><dd>{{ fmt(row.salesMinor) }}</dd>
          <dt>ຕົ້ນທຶນທີ່ຮູ້</dt><dd>{{ fmt(row.knownCogsMinor) }}</dd>
          <dt>ຮັບເງິນໂດຍກົງ</dt><dd>{{ fmt(row.receiptsMinor) }}</dd>
          <dt>ຄືນເງິນທີ່ບັນທຶກ</dt><dd>{{ fmt(row.refundsMinor) }}</dd>
          <dt>COD ຍອດເຕັມ / ສຸດທິ</dt><dd>{{ fmt(row.codGrossLak, 'LAK') }} / {{ fmt(row.codNetLak, 'LAK') }}</dd>
          <dt>ອໍເດີຕີກັບ</dt><dd>{{ row.returned }}</dd>
          <dt>ຄ່າໂຄສະນາ (ກ່ອນ VAT)</dt><dd>{{ fmt(row.spendMinor) }}</dd>
          <dt>ສ່ວນຕ່າງກ່ອນ VAT / ລາຍຈ່າຍປະຈຳ</dt><dd>{{ fmt(row.contributionMinor) }}</dd>
        </dl>
        <p v-if="row.importedAt">{{ row.spendSource }} {{ row.spendCurrency }} · FX → LAK {{ row.fxToLak }} · {{ formatBusinessDateTime(row.importedAt) }}</p>
        <ul v-if="row.missing?.length"><li v-for="reason in row.missing" :key="reason">{{ labels[reason] || reason }}</li></ul>
        <p v-if="row.suggestion">ກວດ VAT, FX, COD ແລະລາຍຈ່າຍຈິງກ່ອນຕັດສິນໃຈເລື່ອງງົບ.</p>
        <dl v-if="row.details?.length">
          <template v-for="group in segments(row)" :key="JSON.stringify([group.channel, group.product])">
            <dt>{{ group.channel }} · {{ group.product }}</dt><dd>{{ group.count }} ອໍເດີ</dd>
          </template>
        </dl>
        <ul v-if="row.details?.length" class="orders">
          <li v-for="order in row.details" :key="order.id"><strong>{{ order.number }}</strong><span>{{ order.channel || 'ບໍ່ຮູ້ຊ່ອງທາງ' }} · {{ order.page || '—' }}</span><small v-for="product in order.products" :key="product">{{ product }}</small></li>
        </ul>
      </details>
    </template>
  </section>
</template>

<style scoped>
.attribution { max-width: 1100px; margin: auto; display: grid; gap: 12px; padding-bottom: 24px; }
.panel { min-width: 0; padding: 12px 16px; background: var(--color-surface, white); border: 1px solid var(--color-border, #dce2ea); border-radius: 12px; overflow-wrap: anywhere; }
.filters { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 150px), 1fr)); gap: 12px; align-items: end; }
.coverage { display:grid; gap:4px; margin-top:12px; padding:10px 0; border-top:1px solid var(--color-border,#dce2ea); }
.coverage span,.coverage-row small { color:var(--color-text-secondary,#64748b); font-size:13px; }
.coverage-row { display:grid; gap:2px; padding:8px 0; border-top:1px solid var(--color-border,#dce2ea); }
label { display: grid; gap: 4px; min-width: 0; }
input, select { min-height: 44px; width: 100%; min-width: 0; padding: 6px; border: 1px solid #cbd5e1; border-radius: 8px; font: inherit; }
.filters :deep(.v-btn), summary { min-height: 44px; }
summary { cursor: pointer; padding-block: 6px; }
summary span { display: block; font-size: 13px; }
dl { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, auto); gap: 6px 12px; }
dd { margin: 0; text-align: end; }
.orders { padding: 0; list-style: none; }
.orders li { display: grid; padding-block: 8px; border-top: 1px solid var(--color-border, #dce2ea); }
</style>
