<script setup lang="ts">
import { reportDateParam, businessDateKey } from "~/utils/business-time"
definePageMeta({ middleware: 'auth' })
const { can, activeAccount } = useAuth()
if (!can('analytics:read') || !can('settings:update')) throw createError({ statusCode: 403 })
interface Statement {
  filter: { from: string; through: string; currency: string }
  inventoryLoss?:{cost:number;units:number;unknown:number;movements:number}
  zone: string
  cash: Record<string, number>
  cohort: Record<string, number>
  overheadByCategory: Record<string, number>
  savedSpend: number | null
  operatingContribution: number | null
  missing: Record<string, number>
  uncoveredAdAccounts: string[]
}
const today = businessDateKey()
const route=useRoute()
const dateParam=(value:unknown,fallback:string)=>reportDateParam(value,fallback,today)
const from = ref(dateParam(route.query.from,today.slice(0,8)+'01')), through = ref(dateParam(route.query.through,today)), currency = ref(typeof route.query.currency==='string'&&['LAK','THB','USD'].includes(route.query.currency)?route.query.currency:'LAK')
if(from.value>through.value)from.value=through.value
const statement = shallowRef<Statement>()
const loading = ref(false), error = ref('')
const common = { receipts: 'ເງິນຮັບໂດຍກົງ', refunds: 'ເງິນຄືນທີ່ບັນທຶກ', codGross: 'COD ຍອດເຕັມ', codNet: 'COD ສຸດທິ' }
const cashLabels = { totalMoneyIn: "ຍອດເງິນເຂົ້າລວມ", ...common, advancePaid: "ເງິນສຳຮອງຈ່າຍ", advanceRecovery: "ເງິນສຳຮອງຄືນສຸດທິ", advanceDeductions: "ຄ່າຫັກຈາກເງິນສຳຮອງ", advanceCostAllocated: "ຄ່າຫັກເງິນສຳຮອງທີ່ລົງຕົ້ນທຶນແລ້ວ", externalCod: "COD ນອກລະບົບ (ອ້າງອີງ)", bankCod: "COD ເຂົ້າທະນາຄານທັງໝົດ", overhead: 'ຄ່າດຳເນີນງານ', inventory: 'ຈ່າຍຊື້ສິນຄ້າ', adsPayments: 'ຈ່າຍຄ່າໂຄສະນາ', shippingPayments: 'ຈ່າຍຄ່າຂົນສົ່ງ', capex: 'ຊື້ອຸປະກອນ', unclassified: 'ລາຍຈ່າຍທີ່ຕ້ອງກວດ', net: 'ເງິນໝູນວຽນ Packdee ສຸດທິ', bankInclusiveNet: 'ເງິນໝູນວຽນລວມບິນນອກລະບົບ', codAllocationDifference: 'ສ່ວນຕ່າງ COD ລໍກວດ' }
const cohortLabels = { sales: 'ຍອດຂາຍກ່ອນຄືນເງິນ', ...common, cogs: 'ຕົ້ນທຶນສິນຄ້າທີ່ຮູ້', recoveredCogs: 'ຕົ້ນທຶນສິນຄ້າຕີກັບທີ່ຂາຍຄືນໄດ້', shipping: 'ຄ່າຂົນສົ່ງ', fees: 'ຄ່າທຳນຽມ', returnFreight: 'ຄ່າສົ່ງຕີກັບ', redispatchFreight: 'ຄ່າຝາກສົ່ງຕໍ່', packaging: 'ຄ່າຫຸ້ມຫໍ່ຕາມອໍເດີ' }
const expenseLabels: Record<string, string> = { rent: 'ຄ່າເຊົ່າ', salary: 'ເງິນເດືອນ', utilities: 'ຄ່ານ້ຳ ແລະ ໄຟ', office_supplies: 'ວັດສະດຸໃຊ້ສອຍ', maintenance: 'ຄ່າສ້ອມແປງ', general_operating: 'ລາຍຈ່າຍດຳເນີນງານທົ່ວໄປ' }
const reasons: Record<string, string> = {
  carrier_completion_review: 'ລໍກວດສະຖານະຂົນສົ່ງ',
  stock_damage_cost_missing: 'ຂາດຕົ້ນທຶນຂອງເສຍຕາມວັນທີເກີດຈິງ', delivered_payment_unverified: 'ສົ່ງມອບແລ້ວ ແຕ່ຍັງຂາດຫຼັກຖານຮັບເງິນ', redispatch_fee_allocation: 'ຄ່າຝາກຕໍ່ລໍກວດຜູ້ຈ່າຍ ຫຼືການຫັກຊ້ຳ', merchant_advance_pending_sale: 'ຮ້ານຈ່າຍ COD ເອງ · ລໍກວດການຂາຍໃໝ່', advance_deduction_review: 'ກວດຄ່າຫັກເງິນສຳຮອງກັບຄ່າຂົນສົ່ງ (ບໍ່ນັບຊ້ຳ)', invalid_amount: 'ພົບຈຳນວນເງິນຜິດປົກກະຕິ', cogs_missing: 'ຂາດຕົ້ນທຶນສິນຄ້າ',
  cancelled_with_activity: 'ອໍເດີຍົກເລີກທີ່ມີເງິນ ຫຼື ການຈັດສົ່ງ', fulfillment_open: 'ອໍເດີຍັງຄ້າງ',
  return_inspection_missing: 'ກວດສິນຄ້າຕີກັບບໍ່ຄົບ', return_cost_conflict: 'ຕົ້ນທຶນຕີກັບບໍ່ກົງ', return_freight_unconfirmed: 'ຍັງບໍ່ຢືນຢັນຄ່າຕີກັບ', return_cost_open: 'ມີຄ່າຕີກັບແລ້ວ ແຕ່ພັດສະດຸຍັງຄ້າງ',
  cod_cash_allocation: 'ຍອດ COD ເຂົ້າທະນາຄານບໍ່ກົງກັບການແບ່ງຍອດ',
  carrier_freight_allocation: 'ກວດຜູ້ຈ່າຍຄ່າສົ່ງຈາກ Anousith ກັບຍອດທີ່ບັນທຶກ',
  return_freight_overlap: 'ຕ້ອງກວດຄ່າຕີກັບກັບຄ່າສົ່ງທີ່ຫັກຈາກ COD', actual_shipping_or_fee_missing: 'ຂາດຄ່າສົ່ງ ຫຼື ຄ່າທຳນຽມຈິງ',
  cod_deduction_overlap: 'ຄ່າຫັກ COD ອາດຊ້ຳກັບອໍເດີ', cod_unreconciled: 'ຍອດ COD ຍັງບໍ່ກົງ', receipts_or_refunds_unreconciled: 'ຍອດຮັບ ຫຼື ຄືນເງິນຍັງບໍ່ກົງ',
  shared_spend_currency: 'ຄ່າໂຄສະນາລວມຍັງແຍກຕາມສະກຸນເງິນຂອງອໍເດີບໍ່ໄດ້', ads_vat_fx_review: 'ຄ່າ Ads ຈາກ Meta ຍັງບໍ່ລວມ VAT/FX ຈິງ', ads_payment_review: 'ຍັງບໍ່ກວດທຽບຄ່າ Ads ທີ່ຈ່າຍກັບບິນຕາມຊ່ວງ', saved_spend_coverage: 'ຂາດຫຼັກຖານຄ່າໂຄສະນາຕົງຊ່ວງວັນທີ, ເຂດເວລາ ຫຼື FX', unclassified_expense: 'ລາຍຈ່າຍທີ່ຕ້ອງກວດປະເພດ', open_period: 'ຊ່ວງວັນທີຍັງບໍ່ສິ້ນສຸດ',
}
function format(value: number | null | undefined) {
  if (value == null) return '—'
  const unit = statement.value?.filter.currency ?? currency.value
  return (value / (unit === 'LAK' ? 1 : 100)).toLocaleString('en-US', { maximumFractionDigits: 2 }) + ' ' + unit
}
let revision = 0
async function load() {
  const workspace = activeAccount.value?.id
  if (!workspace || !from.value || !through.value || from.value > through.value) return
  const request = ++revision
  loading.value = true
  error.value = ''
  statement.value = undefined
  try {
    const result = await $fetch<Statement>('/api/proxy/api/v1/orders/profit-statement', {
      headers: { 'X-Packdee-Workspace': workspace }, retry: 0,
      query: { from: from.value, through: through.value, currency: currency.value },
    })
    if (request === revision && workspace === activeAccount.value?.id) statement.value = result
  } catch (cause) {
    if (request === revision) error.value = (cause as { statusCode?: number }).statusCode === 422 ? 'ເລືອກຊ່ວງວັນທີສັ້ນລົງ' : 'ໂຫຼດລາຍງານບໍ່ສຳເລັດ'
  } finally {
    if (request === revision) loading.value = false
  }
}
watch(() => activeAccount.value?.id, () => { revision++; statement.value = undefined; loading.value = false; error.value = ''; void load() }, { flush: 'sync' })
onMounted(load)
</script>

<template>
  <section class="statement">
    <AppPageHeader title="ລາຍງານຜົນປະກອບການ">
      <AppBackButton/>
    </AppPageHeader>
  <AppFinanceNav :from="from" :through="through" :currency="currency"/>
    <AppReportPeriod v-model:from="from" v-model:through="through" v-model:currency="currency" :today="today" :busy="loading" @apply="load"/>
    <v-skeleton-loader v-if="loading&&!statement" type="article" aria-busy="true"/>
    <p v-if="error" role="alert">{{ error }}</p>
    <template v-if="statement">
      <section class="panel">
        <p>{{ statement.filter.from }} – {{ statement.filter.through }} · {{ statement.zone }}</p>
        <h2>ສ່ວນຕ່າງຈາກການດຳເນີນງານ</h2>
        <strong>{{ statement.operatingContribution == null ? 'ຍັງສະຫຼຸບບໍ່ໄດ້' : format(statement.operatingContribution) }}</strong>
        <p>ຕາມກຸ່ມອໍເດີທີ່ສ້າງໃນຊ່ວງນີ້ ແລະຄ່າດຳເນີນງານທີ່ຈ່າຍແລ້ວ. ຍັງບໍ່ລວມຄ່າເສື່ອມ, ພາສີ ແລະລາຍຈ່າຍຄ້າງຈ່າຍ.</p>
        <ul v-if="Object.keys(statement.missing).length">
          <li v-for="(count, key) in statement.missing" :key="key">{{ reasons[key] || key }} · {{ count }}</li>
        </ul>
        <p v-if="statement.uncoveredAdAccounts.length">{{ statement.uncoveredAdAccounts.join(' · ') }}</p>
      </section>
      <section class="panel">
        <h2>ກຸ່ມອໍເດີຕາມວັນສ້າງ</h2>
        <p>{{ statement.cohort.orders }} ອໍເດີ · ຫຼັກຖານຄົບ {{ statement.cohort.finalized }}</p>
        <dl>
          <template v-for="(label, key) in cohortLabels" :key="key"><dt>{{ label }}</dt><dd>{{ format(statement.cohort[key]) }}</dd></template>
          <template v-if="statement.inventoryLoss?.movements"><dt>ຕົ້ນທຶນສິນຄ້າເສຍ · {{statement.inventoryLoss.units}} ອັນ</dt><dd>{{statement.inventoryLoss.unknown&&statement.inventoryLoss.cost===0?'—':format(statement.inventoryLoss.cost)}}</dd></template><dt>ຄ່າ Ads ຈາກ Meta (ກ່ອນ VAT)</dt><dd>{{ format(statement.savedSpend) }}</dd>
          <template v-for="(value, key) in statement.overheadByCategory" :key="key"><dt>{{ expenseLabels[key] || key }}</dt><dd>{{ format(value) }}</dd></template>
        </dl>
      </section>
      <section class="panel">
        <h2>ເງິນເຂົ້າ ແລະ ອອກຕາມວັນທີຈິງ</h2>
        <dl><template v-for="(label, key) in cashLabels" :key="key"><dt>{{ label }}</dt><dd>{{ format(statement.cash[key]) }}</dd></template></dl>
      </section>
    </template>
  </section>
</template>

<style scoped>
.statement { max-width: 960px; margin: auto; display: grid; gap: 12px; padding-bottom: 24px; }
.panel { min-width: 0; padding: 12px 16px; background: var(--color-surface, white); border: 1px solid var(--color-border, #dce2ea); border-radius: 12px; overflow-wrap: anywhere; }
.panel h2 { font-size: 17px; margin: 0 0 8px; }
.fields { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 150px), 1fr)); gap: 12px; align-items: end; }
label { display: grid; gap: 4px; min-width: 0; }
input, select { min-height: 44px; width: 100%; min-width: 0; padding: 6px; border: 1px solid #cbd5e1; border-radius: 8px; font: inherit; }
.fields :deep(.v-btn) { min-height: 44px; }
dl { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, auto); gap: 8px 12px; }
dd { margin: 0; text-align: end; }
</style>
