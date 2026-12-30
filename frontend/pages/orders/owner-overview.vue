<script setup lang="ts">
definePageMeta({ middleware: 'auth' })
const { activeAccount, can } = useAuth()
const { l, t, locale } = useLocale()
if (!can('orders:read') || !can('analytics:read') || !can('settings:update')) throw createError({ statusCode: 403 })

const tr = (lo: string, th: string, en: string) => l({ lo, th, en })
const today = new Date(Date.now() + 7 * 3600000).toISOString().slice(0, 10)
const filters = reactive({ from: today.slice(0, 8) + '01', through: today, currency: 'LAK', channel: '', warehouse: '' })
const snapshot = shallowRef<Overview>()
const loading = ref(false)
const problem = ref('')
let requestVersion = 0

type Link = { id: string; number: string }
type Overview = {
  capital: {stockMinor:number;knownStockUnits:number;unknownStockUnits:number;supplierOutstandingMinor:number;supplierOverdueMinor:number;nextDueDate?:string;codOutstandingLak:number;unreadLeadAlerts:number;openOlderThan3Days:number}
  funnel?: {rows:{channel:string;conversations:number;convertedConversations:number;orders:number;delivered:number;settled:number}[];unanswered30Days?:number}
  filter: typeof filters
  generatedAt: string
  cohort: { orders: number; delivered: number; returned: number; cancelled: number; netSalesMinor: number; costKnownOrders: number; costEligibleOrders: number; knownProductCostMinor: number; verifiedAdsOrders: number }
  cash?: { receiptsMinor: number; refundsMinor: number; expenseMinor: number; codNetMinor: number; netFlowMinor: number }
  cod: { verifiedGrossLak: number; verifiedNetLak: number; remainingLak: number; legacyOrders: number; legacyGrossLak: number }
  queues: Record<string, { count: number; orders: Link[] | null }>
  spend: { adAccount: string; timezone: string; currency: string; importedAt: string; spend: number; unmatchedSpend?: number }[]
  lowStock: { warehouseId: string; warehouse: string; productId: string; product: string; quantity: number; threshold: number; stockDays?: number }[]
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

async function loadOverview() {
  const account = activeAccount.value?.id
  if (!account || loading.value) return
  const version = ++requestVersion
  loading.value = true
  problem.value = ''
  try {
    const data = await $fetch<Overview>('/api/proxy/api/v1/orders/owner-overview', { query: { ...filters } })
    if (version === requestVersion && account === activeAccount.value?.id) snapshot.value = data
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
onMounted(loadOverview)
onUnmounted(() => { requestVersion++ })
</script>

<template>
  <section class="owner-overview">
    <AppPageHeader :title="tr('ພາບລວມເຈົ້າຂອງຮ້ານ', 'ภาพรวมเจ้าของร้าน', 'Owner overview')">
      <v-btn to="/orders/operations" variant="text">{{tr('ວຽກທັງໝົດ','งานทั้งหมด','Operations')}}</v-btn><v-btn to="/?view=setup" variant="text">{{tr('ຕັ້ງຄ່າຮ້ານ','ตั้งค่าร้าน','Shop setup')}}</v-btn>
    </AppPageHeader>

    <form class="owner-filters" @submit.prevent="loadOverview">
      <label>{{ tr('ແຕ່ວັນທີ', 'ตั้งแต่', 'From') }}<input v-model="filters.from" type="date" required :max="filters.through" :disabled="loading"/></label>
      <label>{{ tr('ຮອດວັນທີ', 'ถึง', 'Through') }}<input v-model="filters.through" type="date" required :min="filters.from" :max="today" :disabled="loading"/></label>
      <label>{{ tr('ສະກຸນເງິນ', 'สกุลเงิน', 'Currency') }}
        <select v-model="filters.currency" :disabled="loading"><option>LAK</option><option>THB</option><option>USD</option></select>
      </label>
      <label>{{ tr('ຊ່ອງທາງ', 'ช่องทาง', 'Channel') }}
        <select v-model="filters.channel" :disabled="loading"><option v-for="channel in channels" :key="channel.value" :value="channel.value">{{ channel.label }}</option></select>
      </label>
      <label>{{ tr('ສາງ', 'คลัง', 'Warehouse') }}
        <select v-model="filters.warehouse" :disabled="loading">
          <option value="">{{ tr('ທຸກສາງ', 'ทุกคลัง', 'All warehouses') }}</option>
          <option v-for="warehouse in snapshot?.warehouses" :key="warehouse.id" :value="warehouse.id">{{ warehouse.name }}</option>
        </select>
      </label>
      <v-btn color="primary" type="submit" :loading="loading">{{ tr('ເບິ່ງລາຍງານ', 'ดูรายงาน', 'View report') }}</v-btn>
    </form>

    <v-alert v-if="problem" type="error" variant="tonal" role="alert">{{ problem }}</v-alert>
    <v-skeleton-loader v-if="loading && !snapshot" type="article"/>
    <div v-if="snapshot" class="owner-results" :aria-busy="loading">
      <p class="owner-note">{{ snapshot.filter.from }} – {{ snapshot.filter.through }} · ICT · {{ snapshot.filter.currency }}
        <template v-if="snapshot.filter.channel"> · {{ channels.find(item => item.value === snapshot?.filter.channel)?.label }}</template>
        <template v-if="snapshot.filter.warehouse"> · {{ snapshot.warehouses.find(item => item.id === snapshot?.filter.warehouse)?.name }}</template>
      </p>
      <div class="owner-two-columns">
<section class="owner-panel">
          <h2>{{ tr('ອໍເດີຕາມວັນສ້າງ', 'ออเดอร์ตามวันที่สร้าง', 'Orders by creation date') }}</h2>
          <AppRecordFacts :items="[
            {label:tr('ອໍເດີ', 'ออเดอร์', 'Orders'), value:snapshot.cohort.orders},
            {label:tr('ສົ່ງສຳເລັດ', 'ส่งสำเร็จ', 'Delivered'), value:snapshot.cohort.delivered},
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
          <NuxtLink to="/orders/finance">{{ tr('ເບິ່ງບັນຊີເງິນສົດ', 'ดูบัญชีเงินสด', 'Open cash ledger') }}</NuxtLink>
        </section>
<section v-if="snapshot.capital" class="owner-panel">
        <h2>{{tr('ທຶນໝູນວຽນ ປັດຈຸບັນ','เงินทุนหมุนเวียนปัจจุบัน','Working capital now')}}</h2>
        <AppRecordFacts :items="[
          {label:tr('ທຶນສາງທີ່ຢືນຢັນ','ทุนสต็อกที่ยืนยัน','Verified stock value'),value:money(snapshot.capital.stockMinor,snapshot.filter.currency)},
          {label:tr('ຍອດຄ້າງ Supplier','ยอดค้าง Supplier','Supplier payable'),value:money(snapshot.capital.supplierOutstandingMinor,snapshot.filter.currency)},
          {label:tr('COD ຄ້າງຮັບ','COD ค้างรับ','COD outstanding'),value:money(snapshot.capital.codOutstandingLak,'LAK')},
          {label:tr('ໜີ້ເກີນກຳນົດ','หนี้เกินกำหนด','Overdue payable'),value:money(snapshot.capital.supplierOverdueMinor,snapshot.filter.currency)}
        ]"/>
        <p class="owner-note">{{tr('ສິນຄ້າບໍ່ຮູ້ທຶນ','สินค้าไม่ทราบต้นทุน','Units with unknown cost')}}: {{snapshot.capital.unknownStockUnits}} · {{tr('ກຳນົດຈ່າຍ','กำหนดจ่าย','Next due')}}: {{snapshot.capital.nextDueDate||'—'}}</p>
        <p class="owner-note">{{tr('ຍອດປັດຈຸບັນ, ບໍ່ຂຶ້ນກັບໄລຍະວັນທີ; ບໍ່ແມ່ນຍອດເງິນທະນາຄານ','ยอดปัจจุบัน ไม่ขึ้นกับช่วงวันที่ ไม่ใช่ยอดธนาคาร','Current balances, not a bank balance or date-period total.')}}</p>
        <div><NuxtLink to="/orders/stock-insights">{{tr('Stock','Stock','Stock')}}</NuxtLink> · <NuxtLink to="/orders/procurement">Supplier</NuxtLink> · <NuxtLink to="/orders/cod-remittances">COD</NuxtLink></div>
      </section>
<section v-if="snapshot.capital" class="owner-panel">
        <h2>{{tr('ວຽກທີ່ຄວນເຮັດ','งานที่ควรทำ','Needs attention')}}</h2>
        <p><NuxtLink to="/live-chat">{{tr('Lead ແຈ້ງເຕືອນທີ່ຍັງບໍ່ອ່ານ','แจ้งเตือน Lead ที่ยังไม่อ่าน','Unread lead alerts')}} · {{snapshot.capital.unreadLeadAlerts}}</NuxtLink></p>
        <p><NuxtLink to="/orders">{{tr('ອໍເດີຍັງເປີດເກີນ 3 ມື້','ออเดอร์ยังเปิดเกิน 3 วัน','Open orders older than 3 days')}} · {{snapshot.capital.openOlderThan3Days}}</NuxtLink></p>
      </section>
<section class="owner-panel">
        <h2>Chat → Order → Delivery → Payment</h2>
        <p class="owner-note">{{tr('ຈັບຄູ່ Page, User ແລະ Channel ທີ່ກົງກັນໃນໄລຍະທີ່ເລືອກ. ເງິນຮັບຕາມຫຼັກຖານຈິງປັດຈຸບັນ. Chat ລວມທັງຮ້ານ.', 'จับคู่ Page, User และ Channel ในช่วงที่เลือก เงินรับตามหลักฐานปัจจุบัน แชทรวมทั้งร้าน', 'Exact page, user and channel match in selected date cohort. Settlement based on current evidence. Conversations are workspace-wide.')}}</p>
        <p v-if="!snapshot.funnel" class="owner-note">{{tr('ຍັງບໍ່ມີແຫຼ່ງຂໍ້ມູນ Chat ທີ່ກວດໄດ້','ยังไม่มีข้อมูล Chat ที่ตรวจสอบได้','Chat evidence unavailable')}}</p>
        <p v-if="snapshot.funnel?.unanswered30Days!=null"><NuxtLink to="/live-chat">{{tr('Chat ທີ່ລູກຄ້າຕອບຫຼ້າສຸດ (30 ມື້)','แชทที่ลูกค้าส่งล่าสุด (30 วัน)','Chats with last message from customer (30 days)')}}: {{snapshot.funnel.unanswered30Days}}</NuxtLink></p>
        <div v-for="row in snapshot.funnel?.rows" :key="row.channel" class="owner-data-row"><strong>{{row.channel}}</strong><AppRecordFacts :items="[{label:'Chat',value:String(row.conversations)},{label:tr('ປິດການຂາຍ','ปิดการขาย','Converted chats'),value:String(row.convertedConversations)},{label:'Order',value:String(row.orders)},{label:tr('ສົ່ງແລ້ວ','ส่งแล้ว','Delivered'),value:String(row.delivered)},{label:tr('ຮັບເງິນຄົບ','รับเงินครบ','Settled'),value:String(row.settled)}]"/></div>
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
        <h2>{{ tr('ວຽກທີ່ຕ້ອງຈັດການ', 'งานที่ต้องจัดการ', 'Work queue') }}</h2>
        <details v-for="(queue, key) in snapshot.queues" :key="key" class="owner-work-row">
          <summary>{{ queueLabels[key as keyof typeof queueLabels] }} <strong>{{ queue.count }}</strong></summary>
          <div v-if="queue.orders?.length" class="owner-links">
            <NuxtLink v-for="order in queue.orders" :key="order.id" :to="{path:'/orders',query:{order:order.id}}">#{{ order.number }}</NuxtLink>
            <span v-if="queue.count > queue.orders.length" class="owner-note">{{ tr('ສະແດງ 5 ອໍເດີທຳອິດ', 'แสดง 5 ออเดอร์แรก', 'Showing first five orders') }}</span>
          </div>
        </details>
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
        <p class="owner-note">{{ tr('ສະຕັອກປັດຈຸບັນ · ສູງສຸດ 20 ລາຍການ · ຄາດການຈາກອໍເດີສົ່ງສຳເລັດ 28 ມື້', 'สต็อกปัจจุบัน · สูงสุด 20 รายการ · คาดการณ์จากออเดอร์ส่งสำเร็จ 28 วัน', 'Current balances · up to 20 rows · estimated from 28 days of delivered orders') }}</p>
        <p v-if="!snapshot.lowStock.length" class="owner-note">{{ tr('ບໍ່ພົບສິນຄ້າຕ່ຳກວ່າເກນ', 'ไม่พบสินค้าต่ำกว่าเกณฑ์', 'No stock at or below its threshold.') }}</p>
        <div v-for="row in snapshot.lowStock" :key="row.warehouseId + row.productId" class="owner-data-row">
          <div><strong>{{ row.product }}</strong><small>{{ row.warehouse }}</small></div>
          <div><strong>{{ row.quantity }} / {{ row.threshold }}</strong><small>{{ row.stockDays == null ? tr('ປະຫວັດຍັງບໍ່ພໍ', 'ประวัติยังไม่พอ', 'Insufficient history') : tr('ຄາດວ່າພໍ', 'คาดว่าพอ', 'Estimated') + ' ' + row.stockDays.toFixed(1) + ' ' + tr('ມື້','วัน','days') }}</small></div>
        </div>
        <NuxtLink to="/warehouses">{{ tr('ເບິ່ງສາງ', 'ดูคลัง', 'Open warehouses') }}</NuxtLink>
      </section>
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
.owner-panel h2 { margin: 0 0 8px; font-size: 16px; overflow-wrap: anywhere; }
.owner-note { margin: 4px 0 8px; font-size: 12px; color: var(--color-text-secondary); overflow-wrap: anywhere; }
.owner-data-row { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; padding-block: 8px; border-bottom: 1px solid var(--color-border-subtle); overflow-wrap: anywhere; }
.owner-data-row small { display: block; color: var(--color-text-secondary); }
.owner-work-row + .owner-work-row { border-top: 1px solid var(--color-border-subtle); }
.owner-work-row summary { min-height: 44px; padding-block: 10px; cursor: pointer; }
.owner-work-row summary strong { float: inline-end; }
.owner-links { display: flex; flex-wrap: wrap; gap: 4px 12px; }
.owner-panel a { display: inline-flex; align-items: center; min-height: 44px; color: var(--color-primary); }
@media (min-width: 760px) { .owner-filters { grid-template-columns: repeat(6, minmax(0, 1fr)); } .owner-two-columns { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
