<script setup lang="ts">
import { computed } from 'vue'
import type { AutomationFlow, ItemsResponse, MetaPage, Product, ReplySet } from '~/types/automation'

definePageMeta({ middleware: 'auth' })
const route = useRoute()
const { activeAccount } = useAuth()
const { t, l } = useLocale()

interface Lead {
  id: string
  accountId: string
  pageId: string
  senderId: string
  sourceType: string
  sourceId: string
  name?: string
  status: string
  assignedUserId: string
  alertRead: boolean
  createdAt: string
}

const { data: pageData, pending: pagePending, error: pageError, refresh: refreshPages } = await useApi<ItemsResponse<MetaPage>>('/proxy/api/v1/meta/pages')
const { data: productData, pending: productPending, error: productError, refresh: refreshProducts } = await useApi<ItemsResponse<Product>>('/proxy/api/v1/products')
const { data: replyData, pending: replyPending, error: replyError, refresh: refreshReplies } = await useApi<ReplySet[]>('/proxy/api/v1/replies')
const { data: automationData, pending: automationPending, error: automationError, refresh: refreshAutomations } = await useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations')
const { refresh: refreshLeads } = await useApi<{ items: Lead[] }>('/proxy/api/v1/leads')

const pages = computed(() => pageData.value?.items.filter(item => item.connected) || [])
const products = computed(() => productData.value?.items || [])
const replies = computed(() => replyData.value || [])
const automations = computed(() => automationData.value?.items || [])
const activeAutomations = computed(() => automations.value.filter(item => item.isActive))

const dashboardPending = computed(() => pagePending.value || productPending.value || replyPending.value || automationPending.value)
const dashboardError = computed(() => pageError.value || productError.value || replyError.value || automationError.value)
const justConnected = computed(() => route.query.meta === 'connected' && pages.value.length > 0)
const readyCount = computed(() => [pages.value.length, products.value.length, replies.value.length, automations.value.length].filter(Boolean).length)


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
    refreshLeads(),
  ])
}

</script>

<template>
  <div>
    <header class="studio-overview">
      <div><p>{{ t('nav.overview') }}</p><h1>{{ activeAccount?.name || 'Packdee' }}</h1></div>
      <v-btn icon="mdi-refresh" variant="text" :aria-label="l({lo:'ໂຫຼດຂໍ້ມູນໃໝ່', th:'โหลดข้อมูลใหม่', en:'Refresh'})" @click="refreshAll"/>
    </header>
    <v-alert v-if="justConnected" type="success" variant="tonal" class="mb-4">{{ l({lo:'ເຊື່ອມເພຈສຳເລັດ', th:'เชื่อมเพจสำเร็จ', en:'Page connected'}) }}</v-alert>
    <v-alert v-if="dashboardError" type="error" variant="tonal" class="mb-4"><v-btn variant="text" @click="refreshAll">{{ t('common.retry') }}</v-btn></v-alert>
    <v-skeleton-loader v-if="dashboardPending" type="article"/>
    <div v-else class="studio-metrics">
      <NuxtLink v-for="metric in [
        { to: '/products', label: t('nav.products'), value: products.length, icon: 'mdi-package-variant-closed' },
        { to: '/meta-pages', label: t('nav.channels'), value: pages.length, icon: 'mdi-web' },
        { to: '/replies', label: t('nav.replies'), value: replies.length, icon: 'mdi-message-text-outline' },
        { to: '/auto-replies', label: t('nav.automation'), value: activeAutomations.length, icon: 'mdi-lightning-bolt-outline' },
      ]" :key="metric.to" :to="metric.to" class="studio-card studio-metric">
        <v-icon :icon="metric.icon" color="primary"/><strong>{{ dashboardError ? '—' : metric.value }}</strong><span>{{ metric.label }}</span>
      </NuxtLink>
    </div>
    <section v-if="!dashboardPending && !dashboardError && readyCount < 4" class="studio-card studio-settings-links mt-4">
      <NuxtLink v-for="item in steps.filter(step => !step.done)" :key="item.to" :to="item.to"><v-icon :icon="item.icon === 'mdi-facebook' ? 'mdi-web' : item.icon"/><span>{{ item.title }}</span><v-icon icon="mdi-chevron-right"/></NuxtLink>
    </section>
  </div>
</template>

<style scoped>
.studio-overview { display:flex; align-items:center; justify-content:space-between; gap:12px; margin-block:12px 24px; }
.studio-overview h1 { margin:0; font-size:clamp(22px,5vw,34px); overflow-wrap:anywhere; }
.studio-overview p { margin:0 0 4px; color:var(--studio-muted); }
</style>
