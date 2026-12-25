<script setup lang="ts">
import { computed } from 'vue'
import type { AutomationFlow, ItemsResponse, MetaPage, Product, ReplySet } from '~/types/automation'

definePageMeta({ middleware: 'auth' })
const route = useRoute()
const { activeAccount } = useAuth()
const { t, l } = useLocale()

const [
  { data: pageData, pending: pagePending, error: pageError, refresh: refreshPages },
  { data: productData, pending: productPending, error: productError, refresh: refreshProducts },
  { data: replyData, pending: replyPending, error: replyError, refresh: refreshReplies },
  { data: automationData, pending: automationPending, error: automationError, refresh: refreshAutomations },
] = await Promise.all([
  useApi<ItemsResponse<MetaPage>>('/proxy/api/v1/meta/pages?source=saved'),
  useApi<ItemsResponse<Product>>('/proxy/api/v1/products'),
  useApi<ReplySet[]>('/proxy/api/v1/replies'),
  useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations'),
])

const pages = computed(() => pageData.value?.items.filter(item => item.connected) || [])
const products = computed(() => productData.value?.items || [])
const replies = computed(() => replyData.value || [])
const automations = computed(() => automationData.value?.items || [])
const activeAutomations = computed(() => automations.value.filter(item => item.isActive))

const dashboardPending = computed(() => pagePending.value || productPending.value || replyPending.value || automationPending.value)
const dashboardError = computed(() => pageError.value || productError.value || replyError.value || automationError.value)
const justConnected = computed(() => route.query.meta === 'connected' && pages.value.length > 0)
const readyCount = computed(() => [pages.value.length, products.value.length, replies.value.length, automations.value.length].filter(Boolean).length)

// KPI calculations

const steps = computed(() => [
  { done: pages.value.length > 0, icon: 'mdi-facebook', title: l({ lo: 'ເຊື່ອມ Facebook Page', th: 'เชื่อมต่อ Facebook Page', en: 'Connect Facebook Page' }), detail: pages.value.length ? `${pages.value.length} ${l({ lo: 'Page ເຊື່ອມແລ້ວ', th: 'เพจที่เชื่อมต่อแล้ว', en: 'Page(s) connected' })}` : l({ lo: 'ຈຳເປັນສຳລັບຮັບຂໍ້ຄວາມ', th: 'จำเป็นสำหรับรับข้อความ', en: 'Required to receive messages' }), to: '/meta-pages' },
  { done: products.value.length > 0, icon: 'mdi-package-variant-closed', title: l({ lo: 'ສ້າງສິນຄ້າ', th: 'สร้างสินค้า', en: 'Create a Product' }), detail: `${products.value.length} ${t('nav.products')}`, to: '/products' },
  { done: replies.value.length > 0, icon: 'mdi-message-text-fast-outline', title: l({ lo: 'ສ້າງຊຸດຂໍ້ຄວາມ', th: 'สร้างชุดข้อความ', en: 'Build a Reply Set' }), detail: `${replies.value.length} ${t('nav.replies')}`, to: '/replies' },
  { done: automations.value.length > 0, icon: 'mdi-robot-happy-outline', title: l({ lo: 'ສ້າງ Automation', th: 'สร้าง Automation', en: 'Create an Automation' }), detail: `${activeAutomations.value.length} ${l({ lo: 'ເປີດໃຊ້ຢູ່', th: 'กำลังใช้งาน', en: 'active' })}`, to: '/auto-replies' },
])

async function refreshAll() {
  await Promise.all([
    refreshPages(),
    refreshProducts(),
    refreshReplies(),
    refreshAutomations(),
  ])
}

</script>

<template>
  <div class="dashboard-container">
    <section class="mobile-command">
      <v-alert v-if="justConnected" type="success" variant="tonal" closable class="command-alert">
        {{ l({ lo: 'ເຊື່ອມ Facebook Page ສຳເລັດແລ້ວ', th: 'เชื่อมต่อ Facebook Page สำเร็จแล้ว', en: 'Facebook Page connected.' }) }}
      </v-alert>


      <header class="command-header">
        <div>
          <h1>{{ activeAccount?.name || 'Packdee Shop' }}</h1>
        </div>
        <button type="button" class="command-refresh" :aria-label="l({ lo: 'ໂຫຼດຂໍ້ມູນໃໝ່', th: 'โหลดข้อมูลใหม่', en: 'Refresh data' })" @click="refreshAll">
          <v-icon icon="mdi-refresh" size="21" />
        </button>
      </header>

      <v-alert v-if="dashboardError" type="error" variant="tonal" class="mb-4">Some workspace data could not be loaded. <v-btn variant="text" @click="refreshAll">Retry</v-btn></v-alert>
      <v-skeleton-loader v-if="dashboardPending" type="list-item-three-line, list-item-three-line"/>
      <template v-else>
      <section class="readiness-strip" :aria-label="l({ lo: 'ຄວາມພ້ອມຂອງຮ້ານ', th: 'ความพร้อมของร้าน', en: 'Store readiness' })">
        <div class="readiness-copy">
          <strong>{{ dashboardError ? "—" : readyCount + "/4" }}</strong>
          <span>{{ l({ lo: 'ສ່ວນຕັ້ງຄ່າແລ້ວ', th: 'ส่วนที่ตั้งค่าแล้ว', en: 'parts ready' }) }}</span>
        </div>
        <div v-if="!dashboardError" class="readiness-track"><span :style="{ width: `${readyCount * 25}%` }" /></div>
      </section>

      <nav class="command-list" :aria-label="l({ lo: 'ຟັງຊັນຫຼັກ', th: 'ฟังก์ชันหลัก', en: 'Core functions' })">
        <NuxtLink to="/products" class="command-row">
          <span class="row-icon"><v-icon icon="mdi-package-variant-closed" size="22" /></span>
          <span class="row-copy"><strong>{{ t('nav.products') }}</strong><small>{{ products.length }} {{ l({ lo: 'ລາຍການ', th: 'รายการ', en: 'items' }) }}</small></span>
          <v-icon icon="mdi-chevron-right" size="22" />
        </NuxtLink>
        <NuxtLink to="/meta-pages" class="command-row">
          <span class="row-icon"><v-icon icon="mdi-facebook" size="22" /></span>
          <span class="row-copy"><strong>{{ t('nav.channels') }}</strong><small>{{ pagePending ? '…' : pages.length }} {{ l({ lo: 'ເຊື່ອມແລ້ວ', th: 'เชื่อมต่อแล้ว', en: 'connected' }) }}</small></span>
          <v-icon icon="mdi-chevron-right" size="22" />
        </NuxtLink>
        <NuxtLink to="/replies" class="command-row">
          <span class="row-icon"><v-icon icon="mdi-message-text-fast-outline" size="22" /></span>
          <span class="row-copy"><strong>{{ t('nav.replies') }}</strong><small>{{ replies.length }} {{ l({ lo: 'ຊຸດ', th: 'ชุด', en: 'sets' }) }}</small></span>
          <v-icon icon="mdi-chevron-right" size="22" />
        </NuxtLink>
        <NuxtLink to="/auto-replies" class="command-row">
          <span class="row-icon"><v-icon icon="mdi-robot-happy-outline" size="22" /></span>
          <span class="row-copy"><strong>{{ t('nav.automation') }}</strong><small>{{ activeAutomations.length }} {{ l({ lo: 'ເປີດໃຊ້', th: 'เปิดใช้งาน', en: 'active' }) }}</small></span>
          <v-icon icon="mdi-chevron-right" size="22" />
        </NuxtLink>
      </nav>

      <section v-if="!dashboardError && readyCount < 4" class="setup-section">
        <div class="setup-heading">
          <h2>{{ l({ lo: 'ຕັ້ງຄ່າໃຫ້ພ້ອມໃຊ້', th: 'ตั้งค่าให้พร้อมใช้งาน', en: 'Finish setup' }) }}</h2>
          <span>{{ readyCount }}/4</span>
        </div>
        <NuxtLink v-for="step in steps.filter(item => !item.done)" :key="step.to" :to="step.to" class="setup-row">
          <span class="setup-state" :class="{ done: step.done }"><v-icon :icon="step.done ? 'mdi-check' : step.icon" size="18" /></span>
          <span><strong>{{ step.title }}</strong><small>{{ step.detail }}</small></span>
          <v-icon icon="mdi-chevron-right" size="20" />
        </NuxtLink>
      </section>
      </template>
    </section>

  </div>
</template>

<style scoped>
.mobile-command{width:min(100%,760px);margin:0 auto;padding:0 0 28px;color:var(--color-text)}
.command-alert{margin-bottom:12px}
.command-header{display:flex;align-items:flex-start;justify-content:space-between;gap:16px;padding:8px 2px 20px}
.command-header h1{margin:0 0 6px;font-size:clamp(23px,6vw,32px);line-height:1.22;letter-spacing:-.025em}
.command-refresh{width:44px;height:44px;display:grid;place-items:center;flex:0 0 44px;border:1px solid var(--color-border);border-radius:12px;background:var(--color-surface);color:var(--color-text);cursor:pointer}
.command-refresh:focus-visible,.command-row:focus-visible,.setup-row:focus-visible{outline:3px solid color-mix(in srgb,var(--color-primary) 28%,transparent);outline-offset:2px}
.readiness-strip{display:grid;grid-template-columns:auto minmax(100px,1fr);align-items:center;gap:16px;padding:16px 18px;margin-bottom:12px;border-radius:14px;background:var(--color-primary-deep);color:white}
.readiness-copy{display:flex;align-items:baseline;gap:8px}.readiness-copy strong{font-size:24px;font-variant-numeric:tabular-nums}.readiness-copy span{color:var(--color-brand-caption);font-size:12px}
.readiness-track{height:7px;overflow:hidden;border-radius:4px;background:rgba(255,255,255,.18)}.readiness-track span{display:block;height:100%;border-radius:inherit;background:#68a9ff;transition:width .35s cubic-bezier(.2,.8,.2,1)}
.command-list{overflow:hidden;margin-bottom:24px;border:1px solid var(--color-border);border-radius:16px;background:var(--color-surface)}
.command-row{min-height:76px;display:grid;grid-template-columns:44px minmax(0,1fr) auto;align-items:center;gap:13px;padding:13px 16px;color:var(--color-text);text-decoration:none;border-bottom:1px solid var(--color-border-subtle)}
.command-row:last-child{border-bottom:0}.command-row:hover{background:var(--color-surface-soft)}
.row-icon{width:44px;height:44px;display:grid;place-items:center;border-radius:12px;color:var(--color-primary);background:var(--color-primary-soft)}
.row-copy{display:grid;gap:3px;min-width:0}.row-copy strong{font-size:15px}.row-copy small{color:var(--color-text-secondary);font-size:12px}
.setup-section{overflow:hidden;border:1px solid var(--color-border);border-radius:16px;background:var(--color-surface)}
.setup-heading{min-height:58px;display:flex;align-items:center;justify-content:space-between;gap:12px;padding:12px 16px;border-bottom:1px solid var(--color-border-subtle)}
.setup-heading h2{margin:0;font-size:17px;letter-spacing:-.015em}.setup-heading span{color:var(--color-text-secondary);font-size:13px;font-variant-numeric:tabular-nums}
.setup-row{min-height:68px;display:grid;grid-template-columns:38px minmax(0,1fr) auto;align-items:center;gap:12px;padding:11px 16px;color:var(--color-text);text-decoration:none;border-bottom:1px solid var(--color-border-subtle)}.setup-row:last-child{border-bottom:0}
.setup-state{width:34px;height:34px;display:grid;place-items:center;border-radius:50%;color:var(--color-text-secondary);background:var(--color-surface-soft)}.setup-state.done{color:white;background:var(--color-success)}
.setup-row>span:nth-child(2){display:grid;gap:2px;min-width:0}.setup-row strong{font-size:13px}.setup-row small{overflow:hidden;color:var(--color-text-secondary);font-size:12px;text-overflow:ellipsis;white-space:nowrap}
@media(max-width:640px){.mobile-command{width:100%}.command-header{padding:2px 2px 16px}.readiness-strip{grid-template-columns:1fr;padding:15px 16px}.command-list,.setup-section{border-right:0;border-left:0;border-radius:0;margin-right:-14px;margin-left:-14px}.command-row,.setup-row{padding-right:16px;padding-left:16px}.command-list{margin-bottom:18px}}
</style>
