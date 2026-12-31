<script setup lang="ts">
import { computed, watch } from 'vue'
import {homeDestination} from '~/config/navigation'
import type { AutomationFlow, ItemsResponse, MetaPage, Product, ReplySet } from '~/types/automation'

definePageMeta({ middleware: 'auth' })
const route = useRoute()
const {can}=useAuth()
const setupMode=computed(()=>route.query.view==='setup'||!!route.query.meta)
const destination=computed(()=>homeDestination(can,setupMode.value))
if(destination.value)await navigateTo(destination.value,{replace:true})
watch(destination,path=>{if(path&&route.path==='/')void navigateTo(path,{replace:true})})
const { t, l } = useLocale()

const [
  { data: pageData, pending: pagePending, error: pageError, refresh: refreshPages },
  { data: productData, pending: productPending, error: productError, refresh: refreshProducts },
  { data: replyData, pending: replyPending, error: replyError, refresh: refreshReplies },
  { data: automationData, pending: automationPending, error: automationError, refresh: refreshAutomations },
] = await Promise.all([
  useApi<ItemsResponse<MetaPage>>('/proxy/api/v1/meta/pages?source=saved',{immediate:setupMode.value&&can('pages:read')}),
  useApi<ItemsResponse<Product>>('/proxy/api/v1/products',{immediate:setupMode.value&&can('pages:read')}),
  useApi<ReplySet[]>('/proxy/api/v1/replies',{immediate:setupMode.value&&can('pages:read')}),
  useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations',{immediate:setupMode.value&&can('pages:read')}),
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
  if(!can('pages:read'))return
  await Promise.all([
    refreshPages(),
    refreshProducts(),
    refreshReplies(),
    refreshAutomations(),
  ])
}

watch(setupMode,value=>{if(value&&can('pages:read'))void refreshAll()})
const daily=computed(()=>[
 {to:'/live-chat',icon:'mdi-forum-outline',title:t('nav.chat'),description:l({lo:'ຕອບລູກຄ້າ ແລະຂຶ້ນອໍເດີ',th:'ตอบลูกค้าและสร้างออเดอร์',en:'Reply to customers and create orders'}),allowed:can('pages:read')},
 {to:'/orders',icon:'mdi-receipt-text-outline',title:t('nav.orders'),description:l({lo:'ກວດອໍເດີ ແລະການຈັດສົ່ງ',th:'ตรวจออเดอร์และการจัดส่ง',en:'Review orders and delivery'}),allowed:can('orders:read')},
 {to:'/pos',icon:'mdi-cash-register',title:'POS',description:l({lo:'ຂາຍໜ້າຮ້ານ ແລະອອກບິນ',th:'ขายหน้าร้านและออกบิล',en:'Counter sales and receipts'}),allowed:can('orders:create')},
 {to:'/products',icon:'mdi-package-variant-closed',title:t('nav.products'),description:l({lo:'ກວດລາຄາ ແລະ SKU',th:'ตรวจราคาและ SKU',en:'Review prices and SKUs'}),allowed:can('pages:read')},
 {to:'/leads',icon:'mdi-account-group-outline',title:t('nav.leads'),description:l({lo:'ຕິດຕາມການຂາຍ',th:'ติดตามการขาย',en:'Sales follow-up'}),allowed:can('customers:read')},
 {to:'/auto-replies',icon:'mdi-lightning-bolt-outline',title:t('nav.automation'),description:l({lo:'ກວດກົດຕອບກັບ',th:'ตรวจระบบตอบกลับ',en:'Review automated replies'}),allowed:can('pages:connect')},
].filter(x=>x.allowed))
</script>

<template>
  <section v-if="!setupMode" class="workspace-overview daily-home">
    <AppPageHeader :title="l({lo:'ວຽກປະຈຳວັນ',th:'งานประจำวัน',en:'Daily work'})" :subtitle="l({lo:'ເລືອກວຽກທີ່ຕ້ອງເຮັດ',th:'เลือกงานที่ต้องทำ',en:'Choose what you need to do.'})"><v-btn v-if="can('pages:connect')" to="/?view=setup" variant="text" prepend-icon="mdi-cog-outline">{{l({lo:'ຕັ້ງຄ່າຮ້ານ',th:'ตั้งค่าร้าน',en:'Shop setup'})}}</v-btn></AppPageHeader>
    <nav v-if="daily.length" class="daily-links" :aria-label="t('common.allMenus')"><NuxtLink v-for="item in daily" :key="item.to" :to="item.to"><v-icon :icon="item.icon" size="24"/><span><strong>{{item.title}}</strong><small>{{item.description}}</small></span><v-icon icon="mdi-chevron-right" size="20"/></NuxtLink></nav>
    <p v-else>{{l({lo:'ບໍ່ມີວຽກທີ່ສິດປັດຈຸບັນເຂົ້າໄດ້. ຕິດຕໍ່ Owner ຂອງຮ້ານ.',th:'สิทธิ์ปัจจุบันยังไม่มีงานที่เข้าถึงได้ ติดต่อเจ้าของร้าน',en:'No tasks are available with your current access. Contact the shop owner.'})}}</p>
  </section>
  <section v-else class="workspace-overview">
    <AppPageHeader :title="l({lo:'ຕັ້ງຄ່າຮ້ານ',th:'ตั้งค่าร้าน',en:'Shop setup'})">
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
.daily-links{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));border:1px solid var(--color-border-subtle);border-radius:12px;background:var(--color-surface);padding:0 16px;gap:0 20px}
.daily-links a{display:grid;grid-template-columns:24px minmax(0,1fr) 20px;align-items:center;gap:12px;padding:14px 0;min-height:76px;border-bottom:1px solid var(--color-border-subtle);text-decoration:none;color:var(--color-text)}
.daily-links a span{display:grid;gap:4px;min-width:0;overflow-wrap:anywhere}
.daily-links small{color:var(--color-text-secondary);font-size:13px}.daily-links a:hover{color:var(--color-primary)}.daily-links a .v-icon{color:var(--color-primary)}
@media(max-width:640px){.daily-links{grid-template-columns:1fr}}
</style>
