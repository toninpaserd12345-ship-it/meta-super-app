<script setup lang="ts">
import { reportDateRange, businessDateKey, formatBusinessDateTime } from "~/utils/business-time"
definePageMeta({ middleware: 'auth' })
const { can, activeAccount } = useAuth()
const { l, t } = useLocale()
if (!can('orders:read') || !can('analytics:read') || !can('settings:update')) throw createError({ statusCode: 403 })

const tr = (lo: string, th: string, en: string) => l({ lo, th, en })
const today = businessDateKey()
const initialPeriod=reportDateRange(useRoute().query,today)
const from=ref(initialPeriod.from),through=ref(initialPeriod.through)
const pending = ref(false)
const problem = ref('')
const report = shallowRef<Insight>()
let controller: AbortController | undefined
const reportDirty=computed(()=>!!report.value&&(report.value.from!==from.value||report.value.through!==through.value))

type Insight = {
  from: string
  through: string
  generatedAt: string
  segments: { firstObservedOnce: number; firstObservedRepeat: number; returning: number; unidentifiedOrders: number }
  deliveredOrders: number
  basketsEvaluated: number
  basketsSkipped: number
  pairs: { firstId: string; firstName: string; secondId: string; secondName: string; orders: number }[]
  pendingCount: number
  returnsCount: number
  reviewCount?:number
  followUp: { orderId: string; number: string; phone?: string; status: string; priorReturn: boolean; createdAt: string }[]
  alerts: {
    potentialDuplicateTracking: number
    unlinkedCarrierParcels?: number
    carrierSnapshotAt?: string
    carrierFrom?: string
    carrierThrough?: string
    codWithoutRemittance: number
    missingAdAccountSpend: number
    missingDirectReceipts: number
    estimatedNegativeBeforeAds: number
    negativeStockBalances: number
  }
}

async function load() {
  const workspace = activeAccount.value?.id
  if (!workspace || pending.value) return
  const request = new AbortController()
  const applied={from:from.value,through:through.value}
  controller = request
  pending.value = true
  report.value = undefined
  problem.value = ''
  try {
    const result = await $fetch<Insight>('/api/proxy/api/v1/orders/customer-insights', {
      query: applied,
      headers: { 'X-Packdee-Workspace': workspace },
      signal: request.signal,
      retry: 0,
    })
    if (!request.signal.aborted && activeAccount.value?.id === workspace) {if(result.from!==applied.from||result.through!==applied.through)throw new Error("mismatched report");report.value = result}
  } catch (error) {
    if (request.signal.aborted || activeAccount.value?.id !== workspace) return
    problem.value = (error as { statusCode?: number }).statusCode === 422
      ? tr('ເລືອກຊ່ວງວັນທີ່ສັ້ນລົງ', 'เลือกช่วงวันที่สั้นลง', 'Choose a shorter date range.')
      : tr('ໂຫຼດລາຍງານບໍ່ສຳເລັດ', 'โหลดรายงานไม่สำเร็จ', 'Could not load the report.')
  } finally {
    if (controller === request) pending.value = false
  }
}

watch(() => activeAccount.value?.id, () => {
  controller?.abort()
  report.value = undefined
  pending.value = false
  problem.value = ''
  void load()
})
onMounted(load)
onUnmounted(() => controller?.abort())

function orderStatus(status: string) {
 if(status==='review')return tr('ລໍກວດສະຖານະຂົນສົ່ງ','รอตรวจสถานะขนส่ง','Carrier status review')
  return {
    pending: tr('ລໍຖ້າ', 'รอ', 'Pending'),
    confirmed: tr('ຢືນຢັນແລ້ວ', 'ยืนยันแล้ว', 'Confirmed'),
    shipping: tr('ກຳລັງສົ່ງ', 'กำลังส่ง', 'Shipping'),
    returned: tr('ຕີກັບ', 'ตีกลับ', 'Returned'),
  }[status] ?? status
}
</script>

<template>
  <section class="customer-insights">
    <AppPageHeader :title="tr('ວິເຄາະລູກຄ້າ', 'วิเคราะห์ลูกค้า', 'Customer insights')">
      <AppBackButton/>
    </AppPageHeader>
  <AppCustomerNav/>

    <AppReportPeriod v-model:from="from" v-model:through="through" :today="today" :busy="pending" @apply="load"/>
    <v-alert v-if="problem" type="error" variant="tonal" role="alert">{{ problem }} <v-btn size="small" variant="text" :disabled="pending" @click="load">{{tr('ລອງໃໝ່','ลองใหม่','Retry')}}</v-btn></v-alert>
    <v-skeleton-loader v-if="pending && !report" type="article"/>

    <div v-if="report" class="insight-results" :aria-busy="pending">
      <p v-if="reportDirty" role="status" class="insight-note">{{tr("ຂໍ້ມູນຍັງເປັນຊ່ວງເກົ່າ. ກົດນຳໃຊ້ຊ່ວງໃໝ່.", "ข้อมูลยังเป็นช่วงเดิม กดใช้ช่วงใหม่", "Showing the previous applied date range.")}}</p>
      <p class="insight-note">{{ report.from }} – {{ report.through }} · ICT · {{ tr('ຕາມວັນສ້າງອໍເດີ', 'ตามวันที่สร้างออเดอร์', 'By order creation date') }} · {{tr('ສະເພາະ Packdee; ບໍ່ລວມບິນນອກ ຫຼື COD ຮ້ານຈ່າຍເອງ','เฉพาะ Packdee ไม่รวมบิลภายนอกหรือ COD ร้านจ่ายเอง','Packdee only; excludes external history and merchant-funded COD')}}</p>

      <section class="insight-panel">
        <h2>{{ tr('ການຊື້ຊ້ຳ', 'การซื้อซ้ำ', 'Repeat purchases') }}</h2>
        <AppRecordFacts :items="[
          { label:tr('ເຫັນຄັ້ງທຳອິດ · ຊື້ເທື່ອດຽວ', 'พบครั้งแรก · ซื้อครั้งเดียว', 'First observed · once'), value:report.segments.firstObservedOnce },
          { label:tr('ເຫັນຄັ້ງທຳອິດ · ຊື້ຊ້ຳ', 'พบครั้งแรก · ซื้อซ้ำ', 'First observed · repeat'), value:report.segments.firstObservedRepeat },
          { label:tr('ເຄີຍຊື້ກ່ອນຊ່ວງນີ້', 'เคยซื้อก่อนช่วงนี้', 'Purchased before this range'), value:report.segments.returning },
        ]"/>
        <p class="insight-note">{{ tr('ນັບຕາມຊ່ອງທາງ, ເພຈ ແລະ ID ຜູ້ສົ່ງ. ອໍເດີບໍ່ມີຕົວຕົນຄົບ', 'นับตามช่องทาง เพจ และ ID ผู้ส่ง ออเดอร์ที่ไม่มีข้อมูลตัวตนครบ', 'Grouped by channel, Page and sender ID. Delivered orders without complete identity') }} · {{ report.segments.unidentifiedOrders }}</p>
        <p class="insight-note">{{ tr('ຍັງບໍ່ສະແດງ LTV ເພາະປະຫວັດເງິນຮັບ–ຄືນເງິນອາດບໍ່ຄົບ', 'ยังไม่แสดง LTV เพราะหลักฐานรับ–คืนเงินอาจไม่ครอบคลุม', 'Lifetime value is unavailable without complete receipt and refund evidence.') }}</p>
      </section>

      <section class="insight-panel">
        <h2>{{ tr('ສິນຄ້າທີ່ຊື້ຄູ່ກັນ', 'สินค้าที่ซื้อคู่กัน', 'Products bought together') }}</h2>
        <p class="insight-note">{{ tr('ຄູ່ສິນຄ້າທີ່ພົບໃນ 2 ອໍເດີຂຶ້ນໄປ ຈາກອໍເດີສົ່ງສຳເລັດ', 'คู่สินค้าที่พบในอย่างน้อย 2 ออเดอร์ที่ส่งสำเร็จ', 'Pairs found in at least two delivered orders') }} · {{ report.basketsEvaluated }}/{{ report.deliveredOrders }}</p>
        <p v-if="report.basketsSkipped" class="insight-note">{{ tr('ຂ້າມອໍເດີທີ່ບໍ່ມີລາຍການ ຫຼືມີສິນຄ້າເກີນ 20 ຊະນິດ', 'ข้ามออเดอร์ที่ไม่มีรายการหรือมีสินค้าเกิน 20 ชนิด', 'Skipped baskets with missing items or more than 20 distinct products') }} · {{ report.basketsSkipped }}</p>
        <p v-if="!report.pairs.length" class="insight-note">{{ tr('ຫຼັກຖານຍັງບໍ່ພໍ', 'หลักฐานยังไม่เพียงพอ', 'Insufficient evidence for a recurring pair.') }}</p>
        <div v-for="pair in report.pairs" :key="pair.firstId + pair.secondId" class="insight-row">
          <span>{{ pair.firstName }} + {{ pair.secondName }}</span><strong>{{ pair.orders }}</strong>
        </div>
      </section>

      <section class="insight-panel">
        <h2>{{ tr('ອໍເດີລໍຕິດຕາມ', 'ออเดอร์รอติดตาม', 'Order follow-up') }}</h2>
        <AppRecordFacts :items="[
          { label:tr('ກຳລັງດຳເນີນການ', 'กำลังดำเนินการ', 'In progress'), value:report.pendingCount },
          { label:tr('ຕີກັບ', 'ตีกลับ', 'Returned'), value:report.returnsCount },
          { label:tr('ລໍກວດ','รอตรวจ','Review'),value:report.reviewCount??0},
        ]"/>
        <div v-for="order in report.followUp" :key="order.orderId" class="insight-row">
          <div>
            <NuxtLink :to="{path:'/orders',query:{order:order.orderId}}">#{{ order.number }}</NuxtLink>
            <small>{{ orderStatus(order.status) }}<template v-if="order.priorReturn"> · {{ tr('ເຄີຍຕີກັບກ່ອນຊ່ວງນີ້', 'เคยตีกลับก่อนช่วงนี้', 'Prior return before this range') }}</template></small>
          </div>
          <NuxtLink v-if="order.phone" :to="{path:'/orders/customer-history',query:{phone:order.phone}}">{{ tr('ກວດປະຫວັດ', 'ดูประวัติ', 'Phone history') }}</NuxtLink>
        </div>
        <p v-if="report.pendingCount + report.returnsCount + (report.reviewCount??0) > report.followUp.length" class="insight-note">{{ tr('ສະແດງ 20 ອໍເດີຫຼ້າສຸດ', 'แสดง 20 ออเดอร์ล่าสุด', 'Showing the latest 20 orders.') }}</p>
      </section>

      <section class="insight-panel">
        <h2>{{ tr('ລາຍການທີ່ຄວນກວດ', 'รายการที่ควรตรวจ', 'Exceptions to review') }}</h2>
        <div class="insight-row"><NuxtLink to="/orders">{{ tr('ກຸ່ມເລກ Tracking ອາດຊ້ຳ · ທັງຮ້ານ', 'กลุ่มเลขพัสดุอาจซ้ำ · ทั้งร้าน', 'Potential duplicate tracking groups · workspace') }}</NuxtLink><strong>{{ report.alerts.potentialDuplicateTracking }}</strong></div>
        <div class="insight-row"><NuxtLink to="/orders/carrier-inbox">{{ tr('ພັດສະດຸບໍ່ທັນຜູກອໍເດີ · Sync ຫຼ້າສຸດ', 'พัสดุยังไม่ผูกออเดอร์ · ซิงก์ล่าสุด', 'Unlinked parcels · latest saved sync') }}</NuxtLink><strong>{{ report.alerts.unlinkedCarrierParcels ?? '—' }}</strong></div>
        <p v-if="report.alerts.carrierSnapshotAt" class="insight-note">{{ report.alerts.carrierFrom }} – {{ report.alerts.carrierThrough }} · Sync {{ formatBusinessDateTime(report.alerts.carrierSnapshotAt) }}</p>
        <p v-else class="insight-note">{{ tr('ຍັງບໍ່ມີຂໍ້ມູນ Sync ສຳລັບບັນຊີຂົນສົ່ງປັດຈຸບັນ', 'ยังไม่มีข้อมูลซิงก์สำหรับบัญชีขนส่งปัจจุบัน', 'No saved sync coverage for the current carrier account.') }}</p>
        <div class="insight-row"><NuxtLink to="/orders/cod-remittances">{{ tr('COD ສົ່ງແລ້ວ ບໍ່ພົບຫຼັກຖານໂອນ · ຊ່ວງທີ່ເລືອກ', 'COD ส่งแล้วไม่พบหลักฐานโอน · ช่วงที่เลือก', 'Delivered COD with no recorded remittance · selected cohort') }}</NuxtLink><strong>{{ report.alerts.codWithoutRemittance }}</strong></div>
        <div class="insight-row"><NuxtLink to="/warehouses">{{ tr('ຍອດສະຕັອກຕິດລົບ · ທັງຮ້ານ', 'ยอดสต็อกติดลบ · ทั้งร้าน', 'Negative stock balances · workspace') }}</NuxtLink><strong>{{ report.alerts.negativeStockBalances }}</strong></div>
        <p class="insight-note">{{ tr('ເບິ່ງ Ads ຕາມຫຼັກຖານທີ່ Import', 'ดู Ads ตามหลักฐานที่นำเข้า', 'Review imported ad evidence in') }} <NuxtLink to="/orders/owner-overview">{{ tr('ພາບລວມຮ້ານ', 'ภาพรวมร้าน', 'Owner overview') }}</NuxtLink></p>
      <p><NuxtLink to="/orders/finance">{{tr('ບິນຈ່າຍແລ້ວແຕ່ຂາດຫຼັກຖານຮັບເງິນ','บิลจ่ายแล้วแต่ขาดหลักฐานรับเงิน','Paid orders missing receipt evidence')}}: {{report.alerts.missingDirectReceipts}}</NuxtLink></p>
        <p><NuxtLink to="/orders/ad-profit">{{tr('ບັນຊີ Ads ທີ່ຂາດລາຍງານຕົງຊ່ວງ','บัญชี Ads ขาดรายงานตรงช่วง','Observed ad accounts missing period reports')}}: {{report.alerts.missingAdAccountSpend}}</NuxtLink></p>
        <p><NuxtLink to="/orders/profit-statement">{{tr('ອໍເດີຄາດຄະເນຂາດທຶນກ່ອນ Ads','ออเดอร์ประมาณขาดทุนก่อน Ads','Estimated negative margin before ads')}}: {{report.alerts.estimatedNegativeBeforeAds}}</NuxtLink></p>
      </section>
    </div>
  </section>
</template>

<style scoped>
.customer-insights { width:min(100%,1050px); margin-inline:auto; }
.insight-date,.insight-results { display:grid; gap:10px; }
.insight-date { grid-template-columns:repeat(2,minmax(0,1fr)); align-items:end; margin-bottom:14px; }
.insight-date label { display:grid; gap:4px; min-width:0; font-size:13px; }
.insight-date input { width:100%; min-width:0; min-height:44px; padding-inline:8px; }
.insight-date .v-btn { grid-column:1 / -1; }
.insight-panel { min-width:0; padding:14px; border:1px solid var(--color-border-subtle); border-radius:12px; background:var(--color-surface); }
.insight-panel h2 { margin:0 0 10px; font-size:17px; }
.insight-note { margin:8px 0; font-size:12px; color:var(--color-text-secondary); overflow-wrap:anywhere; }
.insight-row { display:grid; grid-template-columns:minmax(0,1fr) auto; gap:10px; align-items:center; min-height:44px; padding-block:6px; overflow-wrap:anywhere; }
.insight-row + .insight-row { border-top:1px solid var(--color-border-subtle); }
.insight-row small { display:block; color:var(--color-text-secondary); }
.insight-panel a { display:inline-flex; align-items:center; min-height:44px; color:var(--color-primary); }
@media(min-width:760px) { .insight-date { grid-template-columns:repeat(2,minmax(0,1fr)) auto; } .insight-date .v-btn { grid-column:auto; } }
</style>
