<script setup lang="ts">
import { computed } from 'vue'
import type { AutomationFlow, ItemsResponse, MetaPage, Product, ReplySet } from '~/types/automation'

definePageMeta({ middleware: 'auth' })
const route = useRoute()
const {user,activeAccount,can}=useAuth()
const isOwner=computed(()=>user.value?.accounts?.some(m=>m.account.id===activeAccount.value?.id&&m.role==='owner'))
if(isOwner.value && can('analytics:read') && can('settings:update') && !route.query.meta && route.query.view!=='setup') await navigateTo('/orders/owner-overview',{replace:true})
else if(!can('pages:read') && can('orders:create')) await navigateTo('/pos',{replace:true})
else if(!can('pages:read') && can('orders:read')) await navigateTo('/orders',{replace:true})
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

const metrics = computed(() => [
  { to: '/auto-replies', icon: 'mdi-lightning-bolt-outline', label: l({lo:'ກົດທີ່ເປີດໃຊ້',th:'กฎที่เปิดใช้',en:'Active rules'}), value: activeAutomations.value.length, pending: automationPending.value, failed: !!automationError.value },
  { to: '/meta-pages', icon: 'mdi-web', label: l({lo:'ເພຈທີ່ເຊື່ອມແລ້ວ',th:'เพจที่เชื่อมต่อ',en:'Connected Pages'}), value: pages.value.length, pending: pagePending.value, failed: !!pageError.value },
  { to: '/products', icon: 'mdi-package-variant-closed', label: t('nav.products'), value: products.value.length, pending: productPending.value, failed: !!productError.value },
  { to: '/replies', icon: 'mdi-message-text-outline', label: t('nav.replies'), value: replies.value.length, pending: replyPending.value, failed: !!replyError.value },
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
  <section class="workspace-overview">
    <AppPageHeader :title="l({lo:'ພາບລວມຮ້ານ',th:'ภาพรวมร้าน',en:'Workspace overview'})">
      <v-btn icon="mdi-refresh" variant="text" :disabled="dashboardPending" :aria-label="l({lo:'ໂຫຼດໃໝ່',th:'โหลดใหม่',en:'Refresh data'})" @click="refreshAll"/>
    </AppPageHeader>

    <v-alert v-if="justConnected" type="success" variant="tonal" closable class="mb-4">
      {{ l({lo:'ເຊື່ອມ Facebook Page ສຳເລັດ',th:'เชื่อมต่อ Facebook Page สำเร็จ',en:'Facebook Page connected.'}) }}
    </v-alert>
    <v-alert v-if="dashboardError" type="error" variant="tonal" class="mb-4">
      {{ l({lo:'ໂຫຼດຂໍ້ມູນບາງສ່ວນບໍ່ສຳເລັດ',th:'โหลดข้อมูลบางส่วนไม่สำเร็จ',en:'Some workspace data could not be loaded.'}) }}
      <v-btn variant="text" @click="refreshAll">{{ t('common.retry') }}</v-btn>
    </v-alert>

    <nav class="overview-grid" :aria-label="l({lo:'ພາບລວມຮ້ານ',th:'ภาพรวมร้าน',en:'Workspace overview'})">
      <AppMetricCard v-for="metric in metrics" :key="metric.to" v-bind="metric"/>
    </nav>

    <section v-if="!dashboardPending && !dashboardError && readyCount < 4" class="overview-setup">
      <h2>{{ l({lo:'ຕັ້ງຄ່າຮ້ານ',th:'ตั้งค่าร้าน',en:'Finish setup'}) }}</h2>
      <NuxtLink v-for="metric in metrics.filter(item => !item.value && (item.to !== '/auto-replies' || !automations.length))"
        :key="metric.to" :to="metric.to" class="overview-setup-row">
        <v-icon :icon="metric.icon" size="20"/>
        <span>{{ metric.label }}</span>
        <v-icon icon="mdi-chevron-right" size="18"/>
      </NuxtLink>
    </section>
  </section>
</template>

<style scoped>
.workspace-overview { width:min(100%, 1080px); margin-inline:auto; }
.overview-grid { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:10px; }
.overview-setup { margin-top:20px; padding:12px 14px 4px; border:1px solid var(--color-border-subtle); border-radius:16px; background:var(--color-surface); }
.overview-setup h2 { margin:0; font-size:16px; }
.overview-setup-row { display:grid; grid-template-columns:24px minmax(0,1fr) 18px; align-items:center; gap:8px; min-height:48px; text-decoration:none; color:var(--color-text); }
.overview-setup-row + .overview-setup-row { border-top:1px solid var(--color-border-subtle); }
@media (min-width:900px) { .overview-grid { grid-template-columns:repeat(4,minmax(0,1fr)); } }
</style>
