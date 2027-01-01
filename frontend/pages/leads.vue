<script setup lang="ts">
import { alertIncomingMessage } from '~/utils/chat-sound'
import { conversationKey } from '~/utils/chat-channel'
import { ref, computed, reactive, watchEffect, watch, onMounted, onUnmounted } from 'vue'
import type { ItemsResponse, Product } from '~/types/automation'

definePageMeta({ middleware: 'auth' })
const { can, activeAccount } = useAuth()
const { l, locale } = useLocale()
const router = useRouter()
const route = useRoute()

if (!can('customers:read')) throw createError({ statusCode: 403 })

interface Lead {
  id: string
  accountId: string
  pageId: string
  senderId: string
  sourceType: string
  sourceId: string
  productId?: string
  name?: string
  phone?: string
  status: string
  assignedUserId: string
  alertRead: boolean
  createdAt: string
}

interface Step {
  delayMinutes: number
  message: string
  isEnabled: boolean
}
interface CAPIHealth {
  state: 'disabled' | 'setup_required' | 'healthy' | 'warning' | 'failing' | 'no_events'
  enabled: boolean
  configured: boolean
  sent: number
  failed: number
  pending: number
  notConfigured: number
  successRate?: number
  lastEventAt?: string
  lastError?: string
}

interface StatusOption {
  key: string
  label: { lo: string; th: string; en: string }
  color: string
  bg: string
  border: string
  icon: string
}

const STATUS_OPTIONS: StatusOption[] = [
  {
    key: 'new',
    label: { lo: 'ໃໝ່', th: 'ลูกค้าใหม่', en: 'New' },
    color: 'var(--color-primary)',
    bg: 'var(--color-primary-soft)',
    border: 'var(--color-info-border)',
    icon: 'mdi-account-plus',
  },
  {
    key: 'in_progress',
    label: { lo: 'ກຳລັງລົມ', th: 'กำลังคุย', en: 'Chatting' },
    color: 'var(--color-purple)',
    bg: 'var(--color-purple-soft)',
    border: 'var(--color-purple-border)',
    icon: 'mdi-chat-processing-outline',
  },
  {
    key: 'pending_payment',
    label: { lo: 'ລໍຖ້າໂອນ', th: 'รอโอนเงิน', en: 'Pending Payment' },
    color: 'var(--color-warning)',
    bg: 'var(--color-warning-soft)',
    border: 'var(--color-warning-border)',
    icon: 'mdi-clock-outline',
  },
  {
    key: 'purchased',
    label: { lo: 'ປິດການຂາຍ', th: 'ซื้อแล้ว / ปิดการขาย', en: 'Purchased' },
    color: 'var(--color-success)',
    bg: 'var(--color-success-soft)',
    border: 'var(--color-success-border)',
    icon: 'mdi-check-circle',
  },
  {
    key: 'follow_up',
    label: { lo: 'ຕິດຕາມຕໍ່', th: 'ติดตามต่อ', en: 'Follow-up' },
    color: 'var(--color-info)',
    bg: 'var(--color-info-soft)',
    border: 'var(--color-info-border)',
    icon: 'mdi-calendar-clock',
  },
  {
    key: 'cancelled',
    label: { lo: 'ຍົກເລີກ / ບໍ່ຊື້', th: 'ยกเลิก / ไม่ซื้อ', en: 'Cancelled' },
    color: 'var(--color-text-muted)',
    bg: 'var(--color-background)',
    border: 'var(--color-border)',
    icon: 'mdi-close-circle-outline',
  },
]

const getStatusInfo = (status?: string): StatusOption => {
  const norm = (status || 'new').toLowerCase()
  return STATUS_OPTIONS.find(s => s.key === norm) || {
    key: norm,
    label: { lo: norm, th: norm, en: norm },
    color: 'var(--color-text-muted)',
    bg: 'var(--color-surface-soft)',
    border: 'var(--color-border-strong)',
    icon: 'mdi-tag-outline',
  }
}

const [
  { data, pending, error, refresh },
  { data: productData },
  { data: config, refresh: refreshConfig },
  { data: capiHealth, refresh: refreshCAPIHealth },
  { data: channelData },
] = await Promise.all([
  useApi<{ items: Lead[] }>('/proxy/api/v1/leads'),
  useApi<ItemsResponse<Product>>('/proxy/api/v1/products'),
  useApi<any>('/proxy/api/v1/leads/settings',{immediate:can('settings:read')}),
  useApi<CAPIHealth>('/proxy/api/v1/leads/capi/health',{immediate:can('settings:read')}),
  useApi<ItemsResponse<{id:string;name:string}>>('/proxy/api/v1/meta/pages?source=saved',{immediate:can('pages:read')}),
])

const leads = computed(() => data.value?.items || [])
const channelNames=computed(()=>new Map((channelData.value?.items||[]).map(page=>[page.id,page.name])))
const channelName=(id:string)=>channelNames.value.get(id)||('Page · '+id.slice(-6))
const capiDetails=ref(false)
const purchaseConfirmation=ref<Lead|null>(null)
const productById = computed(() => new Map((productData.value?.items || []).map(product => [product.id, product])))

const settings = reactive({
  assignmentMode: 'round_robin',
  alertsEnabled: true,
  followUpEnabled: false,
  capiEnabled: false,
  capiDatasetId: '',
  capiToken: '',
})

const steps = ref<Step[]>([])
const saving = ref(false)
const notice = ref('')
const noticeType=ref<'success'|'error'>('success')
const copiedId = ref<string | null>(null)
const settingsDialog = ref(false)
const updatingStatusId = ref<string | null>(null)

// Filtering & Search
const searchQuery = ref('')
useListViewMemory('leads',()=>({search:searchQuery.value}),state=>{searchQuery.value=state.search})
const selectedStatus = ref(route.query.filter==='unread'?'unread':'all')
watch(()=>route.query.filter, value=>{selectedStatus.value=value==='unread'?'unread':'all';if(value==='unread')searchQuery.value=''})
if(route.query.filter==='unread')searchQuery.value=''
const selectedSource = ref('all')
const leadLimit=ref(60)
watch([searchQuery,selectedStatus,selectedSource],()=>{leadLimit.value=60})
watch(()=>activeAccount.value?.id,()=>{purchaseConfirmation.value=null;settingsDialog.value=false;leadLimit.value=60})

const filteredLeads = computed(() => {
  let list = leads.value
  if (selectedStatus.value === 'unread') {
    list = list.filter(l => !l.alertRead)
  } else if (selectedStatus.value !== 'all') {
    list = list.filter(l => (l.status || 'new').toLowerCase() === selectedStatus.value)
  }
  if (selectedSource.value !== 'all') {
    list = list.filter(l => l.sourceType === selectedSource.value)
  }
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    list = list.filter(l =>
      (l.senderId && l.senderId.toLowerCase().includes(q)) ||
      (l.name && l.name.toLowerCase().includes(q)) ||
      (l.sourceId && l.sourceId.toLowerCase().includes(q)) ||
      (l.pageId && (l.pageId+' '+channelName(l.pageId)).toLowerCase().includes(q)) ||
      (l.phone && l.phone.toLowerCase().includes(q))
    )
  }
  return list
})

const shownLeads=computed(()=>filteredLeads.value.slice(0,leadLimit.value))
const statusCounts = computed(() => {
  const counts: Record<string, number> = { all: leads.value.length, unread: leads.value.filter(l=>!l.alertRead).length }
  for (const opt of STATUS_OPTIONS) counts[opt.key] = 0
  for (const lead of leads.value) {
    const st = (lead.status || 'new').toLowerCase()
    counts[st] = (counts[st] ?? 0) + 1
  }
  return counts
})

watchEffect(() => {
  if (config.value?.settings) {
    const s = config.value.settings
    settings.assignmentMode = s.assignmentMode || 'round_robin'
    settings.alertsEnabled = s.alertsEnabled
    settings.followUpEnabled = s.followUpEnabled
    settings.capiEnabled = s.capiEnabled
    settings.capiDatasetId = s.capiDatasetId || ''
    settings.capiToken = config.value.capiConfigured ? '********' : ''
    steps.value = (config.value.steps || []).map((x: any) => ({
      delayMinutes: x.delayMinutes,
      message: x.message,
      isEnabled: x.isEnabled,
    }))
  }
})

function addStep() {
  steps.value.push({ delayMinutes: 60, message: '', isEnabled: true })
}

async function saveSettings() {
  if(!can('settings:update')||saving.value)return
  noticeType.value='success'
  saving.value = true
  notice.value = ''
  try {
    await $fetch('/api/proxy/api/v1/leads/settings', {
      method: 'PUT',
      body: { settings, steps: steps.value },
    })
    notice.value = l({ lo: 'ບັນທຶກການຕັ້ງຄ່າຮຽບຮ້ອຍແລ້ວ', th: 'บันทึกการตั้งค่าเรียบร้อยแล้ว', en: 'Settings saved.' })
    settingsDialog.value = false
    await refreshConfig()
    await refreshCAPIHealth()
    setTimeout(() => { notice.value = '' }, 4000)
  } catch { noticeType.value='error';notice.value=l({lo:'ບັນທຶກການຕັ້ງຄ່າບໍ່ສຳເລັດ',th:'บันทึกการตั้งค่าไม่สำเร็จ',en:'Could not save settings.'}) } finally {
    saving.value = false
  }
}

async function markLeadRead(lead: Lead) {
  const workspace=activeAccount.value?.id
  if(lead.alertRead||!can('customers:update')||!workspace||lead.accountId!==workspace)return
  try{
    await $fetch('/api/proxy/api/v1/leads/'+encodeURIComponent(lead.id)+'/read',{method:'PATCH',headers:{'X-Packdee-Workspace':workspace},retry:0})
    if(workspace===activeAccount.value?.id)await refresh()
  }catch{noticeType.value='error';notice.value=l({lo:'ກວດສະຖານະອ່ານບໍ່ສຳເລັດ',th:'อัปเดตสถานะอ่านไม่สำเร็จ',en:'Could not mark as read.'})}
}
function requestLeadStatus(lead:Lead,newStatus:string){
  if(!can('customers:update')||!lead.pageId||updatingStatusId.value)return
  if(newStatus==='purchased'&&lead.status!=='purchased'){purchaseConfirmation.value=lead;return}
  void updateLeadStatus(lead,newStatus)
}
async function updateLeadStatus(lead:Lead,newStatus:string){
  const workspace=activeAccount.value?.id
  if(!workspace||lead.accountId!==workspace||!lead.pageId||!lead.senderId||!can('customers:update')||updatingStatusId.value)return
  updatingStatusId.value=lead.id
  noticeType.value='success'
  try{
    await $fetch('/api/proxy/api/v1/leads/'+encodeURIComponent(lead.senderId)+'/status',{method:'PUT',query:{pageId:lead.pageId},headers:{'X-Packdee-Workspace':workspace},body:{status:newStatus},retry:0})
    if(workspace!==activeAccount.value?.id)return
    purchaseConfirmation.value=null
    notice.value=l({lo:'ອັບເດດສະຖານະສຳເລັດ',th:'อัปเดตสถานะสำเร็จ',en:'Lead status updated.'})
    await refresh()
  }catch{
    noticeType.value='error';notice.value=l({lo:'ອັບເດດສະຖານະບໍ່ສຳເລັດ',th:'อัปเดตสถานะไม่สำเร็จ',en:'Failed to update status.'})
  }finally{updatingStatusId.value=null}
}
function copySenderId(senderId: string) {
  navigator.clipboard.writeText(senderId)
  copiedId.value = senderId
  setTimeout(() => { copiedId.value = null }, 2000)
}

function openLiveChat(lead:Lead) {
  if(!lead.pageId||!lead.senderId||!can('pages:read'))return
  void router.push({path:'/live-chat',query:{c:conversationKey(lead.pageId,lead.senderId)}})
}

let evtSource: EventSource | null = null
onMounted(() => {
  const streamWorkspace=activeAccount.value?.id
  evtSource = new EventSource('/api/proxy/api/v1/chat/stream')
  evtSource.onmessage = (e) => {
    try {
      const parsed = JSON.parse(e.data)
      if(streamWorkspace===activeAccount.value?.id&&streamWorkspace)alertIncomingMessage(streamWorkspace,parsed)
      if (parsed.type === 'lead_alert'&&streamWorkspace===activeAccount.value?.id) {
        noticeType.value='success'
        notice.value = l({ lo: ' ມີ Lead ໃໝ່ເຂົ້າມາທັນທີ!', th: ' มี Lead ใหม่เข้ามาทันที!', en: ' New lead incoming!' })
        void refresh()
      }
    } catch {}
  }
})

onUnmounted(() => {
  if (evtSource) evtSource.close()
})
</script>

<template>
  <div class="leads-page">
    <!-- Header Hero Banner -->
    <AppPageHeader :title="l({ lo: 'ລູກຄ້າທີ່ສົນໃຈ', th: 'ลูกค้าที่สนใจ', en: 'Leads' })" :subtitle="l({ lo: 'ຕິດຕາມແຊັດ ແລະສະຖານະການຂາຍ', th: 'ติดตามแชทและสถานะการขาย', en: 'Follow conversations and sales status.' })">
        <v-btn v-if="can('pages:read')" prepend-icon="mdi-forum-outline" color="primary" variant="flat" to="/live-chat">
          {{ l({ lo: 'ໄປທີ່ Live Chat', th: 'ไปที่ Live Chat', en: 'Open Live Chat' }) }}
        </v-btn>
        <v-btn v-if="can('settings:update')" icon="mdi-cog-outline" :aria-label="l({lo:'ຕັ້ງຄ່າ Lead',th:'ตั้งค่า Lead',en:'Lead settings'})" variant="text" @click="settingsDialog = true">

        </v-btn>
        <v-btn icon="mdi-refresh" variant="text" :loading="pending" @click="refresh()" :title="l({lo:'ໂຫຼດໃໝ່',th:'รีเฟรช',en:'Refresh'})"/>
      </AppPageHeader>

    <v-alert v-if="notice" :type="noticeType" variant="tonal" closable class="mb-4" @click:close="notice = ''">
      {{ notice }}
    </v-alert>

    <section v-if="!pending&&!error" class="lead-summary" aria-label="Lead status">
      <button v-for="opt in [{key:'all',label:{lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'}}, {key:'unread',label:{lo:'ຍັງບໍ່ກວດ',th:'ยังไม่ตรวจ',en:'Unreviewed'}}, ...STATUS_OPTIONS.filter(opt=>['pending_payment','purchased'].includes(opt.key))]" :key="opt.key" type="button" :aria-pressed="selectedStatus===opt.key" @click="selectedStatus=opt.key"><small>{{l(opt.label)}}</small><strong>{{statusCounts[opt.key]||0}}</strong></button>
    </section>
    <!-- Main Content Panel -->
    <section class="leads-main-panel">
      <!-- Search & Filter Controls -->
      <AppListControls v-model:search="searchQuery" v-model:filter="selectedStatus"
        :search-label="l({lo:'ຄົ້ນຫາ Lead',th:'ค้นหา Lead',en:'Search leads'})"
        :options="[{value:'all',label:l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'})}, {value:'unread',label:l({lo:'ຍັງບໍ່ກວດ',th:'ยังไม่ตรวจ',en:'Unreviewed'})}, ...STATUS_OPTIONS.map(option => ({value:option.key,label:l(option.label)}))]"/>

      <!-- Lead Cards / List -->
      <v-progress-linear v-if="pending" indeterminate class="my-4"/>
      <v-alert v-else-if="error" type="error" variant="tonal" class="my-4">
        {{ l({ lo: 'ໂຫຼດ Lead ບໍ່ສຳເລັດ', th: 'โหลด Lead ไม่สำเร็จ', en: 'Unable to load leads.' }) }}
      </v-alert>

      <div v-else-if="filteredLeads.length" class="lead-cards-list">
        <article
          v-for="lead in shownLeads"
          :key="lead.id"
          class="lead-card"
          :class="{ unread: !lead.alertRead }"
          @click="markLeadRead(lead)"
        >
          <div class="lead-main-col">
            <div class="lead-avatar">
              <v-icon icon="mdi-account" size="24"/>
            </div>

            <div class="lead-info">
              <div class="lead-name-row">
                <strong>{{ lead.name || `${l({lo:'ລູກຄ້າ',th:'ลูกค้า',en:'Customer'})} · ${lead.senderId.slice(-4)}` }}</strong>
                <span class="id-tag">
                  ID: …{{ lead.senderId.slice(-6) }}
                  <button
                    type="button"
                    class="copy-id-btn"
                    :title="l({lo:'ຄັດລອກ ID',th:'คัดลอก ID',en:'Copy ID'})"
                    @click.stop="copySenderId(lead.senderId)"
                  >
                    <v-icon :icon="copiedId === lead.senderId ? 'mdi-check' : 'mdi-content-copy'" size="13"/>
                  </button>
                </span>
                <span v-if="!lead.alertRead" class="unread-dot" :title="l({lo:'ໃໝ່ຍັງບໍ່ໄດ້ອ່ານ',th:'ใหม่ยังไม่ได้อ่าน',en:'New Unread'})"/>
              </div>

              <div class="lead-tags-row">
                <span class="meta-pill page"><v-icon icon="mdi-flag" size="12"/> {{ channelName(lead.pageId) }}</span>
                <span v-if="lead.sourceId" class="meta-pill ad" :title="lead.sourceId"><v-icon icon="mdi-bullhorn" size="12"/> Ad: {{ lead.sourceId }}</span>
                <span v-if="lead.productId && productById.get(lead.productId)" class="meta-pill product"><v-icon icon="mdi-package-variant-closed" size="12"/> {{ productById.get(lead.productId)?.name }} · {{ productById.get(lead.productId)?.price }}</span>
                <span class="meta-pill time"><v-icon icon="mdi-calendar-clock" size="12"/> {{ new Date(lead.createdAt).toLocaleString([], { dateStyle: 'short', timeStyle: 'short' }) }}</span>
              </div>
            </div>
          </div>

          <!-- Quick Actions & Status Control -->
          <div class="lead-actions-col" @click.stop>
            <!-- Pancake Status Dropdown -->
            <v-menu location="bottom end">
              <template #activator="{ props }">
                <button
                  type="button"
                  v-bind="props"
                  class="lead-status-btn"
                  :style="{
                    color: getStatusInfo(lead.status).color,
                    backgroundColor: getStatusInfo(lead.status).bg,
                    borderColor: getStatusInfo(lead.status).border
                  }"
                  :disabled="!can('customers:update')||updatingStatusId===lead.id||!lead.pageId"
                >
                  <v-icon :icon="getStatusInfo(lead.status).icon" size="15" class="mr-1"/>
                  <span>{{ l(getStatusInfo(lead.status).label) }}</span>
                  <v-icon icon="mdi-chevron-down" size="15" class="ml-1"/>
                </button>
              </template>
              <v-list density="compact" class="status-menu-popup">
                <v-list-subheader>{{ l({lo:'ປ່ຽນສະຖານະລູກຄ້າ',th:'เปลี่ยนสถานะลูกค้า',en:'Change Status'}) }}</v-list-subheader>
                <v-list-item
                  v-for="opt in STATUS_OPTIONS"
                  :key="opt.key"
                  class="status-menu-item"
                  :class="{ active: (lead.status || 'new') === opt.key }"
                  @click="requestLeadStatus(lead,opt.key)"
                >
                  <template #prepend>
                    <span class="menu-dot" :style="{ backgroundColor: opt.color }"></span>
                  </template>
                  <v-list-item-title :style="{ color: opt.color, fontWeight: (lead.status || 'new') === opt.key ? 750 : 500 }">
                    {{ l(opt.label) }}
                  </v-list-item-title>
                  <template #append v-if="(lead.status || 'new') === opt.key">
                    <v-icon icon="mdi-check" size="16" :style="{ color: opt.color }"/>
                  </template>
                </v-list-item>
              </v-list>
            </v-menu>

            <!-- 1-Click Purchase Shortcut (Meta CAPI) -->
            <button
              v-if="(lead.status || 'new') !== 'purchased'"
              type="button"
              class="quick-buy-btn"
              @click="requestLeadStatus(lead,'purchased')" :disabled="!can('customers:update')||!lead.pageId||!!updatingStatusId"
              :title="l({lo:'ປິດການຂາຍທັນທີ (ສົ່ງ Meta CAPI)',th:'ปิดการขายทันที (ส่ง Meta CAPI)',en:'Mark Purchased (Meta CAPI)'})"
            >
              <v-icon icon="mdi-lightning-bolt" size="14" class="mr-1"/>
              <span>{{ locale === 'lo' ? 'ປິດການຂາຍ' : (locale === 'th' ? 'ปิดการขาย' : 'Close Deal') }}</span>
            </button>
            <span v-else class="purchased-badge">
              <v-icon icon="mdi-check-circle" size="14" class="mr-1"/>
              {{ locale === 'lo' ? 'ປິດການຂາຍແລ້ວ' : (locale === 'th' ? 'ซื้อแล้ว' : 'Purchased') }}
            </span>

            <!-- Direct Live Chat Jump -->
            <button
              type="button"
              class="open-chat-btn"
              @click="openLiveChat(lead)" :disabled="!can('pages:read')||!lead.pageId"
              :title="l({lo:'ເປີດແຊັດສົນທະນາກັບລູກຄ້າ',th:'เปิดแชทสนทนากับลูกค้า',en:'Open Chat with Lead'})"
            >
              <v-icon icon="mdi-message-text-outline" size="16"/>
              <span>{{ l({lo:'ແຊັດເລີຍ',th:'แชทเลย',en:'Chat'}) }}</span>
            </button>
          </div>
        </article>
        <v-btn v-if="shownLeads.length<filteredLeads.length" block variant="text" @click="leadLimit+=60">{{l({lo:'ເບິ່ງເພີ່ມ',th:'ดูเพิ่มเติม',en:'Show more'})}} · {{shownLeads.length}} / {{filteredLeads.length}}</v-btn>
      </div>

      <div v-else class="empty-leads">
        <v-icon icon="mdi-account-search-outline" size="52" color="grey"/>
        <h3>{{ l({lo:'ບໍ່ພົບ Lead ທີ່ກົງກັບເງື່ອນໄຂ',th:'ไม่พบ Lead ที่ตรงกับเงื่อนไข',en:'No leads matching filters.'}) }}</h3>
        <p>{{ l({lo:'ເມື່ອມີລູກຄ້າທັກແຊັດ ຫຼື ຄອມເມັ້ນຈາກໂຄສະນາ/Page ລະບົບຈະບັນທຶກ Lead ຢູ່ນີ້ອັດຕະໂນມັດ',th:'เมื่อมีลูกค้าทักแชทหรือคอมเมนต์จากโฆษณา/เพจ ระบบจะบันทึก Lead ที่นี่อัตโนมัติ',en:'New incoming messages or comments will automatically appear as leads here.'}) }}</p>
        <v-btn color="primary" prepend-icon="mdi-chat" to="/live-chat" class="mt-2">
          {{ l({lo:'ໄປທີ່ Live Chat',th:'ไปที่ Live Chat',en:'Open Live Chat'}) }}
        </v-btn>
      </div>
    </section>

    <section v-if="capiHealth" class="lead-capi">
      <button class="capi-toggle" type="button" :aria-expanded="capiDetails" @click="capiDetails=!capiDetails"><v-icon icon="mdi-access-point-network" size="22"/><span>{{l({lo:'ສະຖານະ CAPI',th:'สถานะ CAPI',en:'CAPI status'})}} · {{ capiHealth.state==='healthy'?l({lo:'ປົກກະຕິ',th:'ปกติ',en:'Healthy'}):capiHealth.state==='disabled'?l({lo:'ຍັງບໍ່ເປີດ',th:'ยังไม่เปิด',en:'Disabled'}):l({lo:'ຕ້ອງກວດສອບ',th:'ต้องตรวจสอบ',en:'Needs review'}) }}</span><v-icon :icon="capiDetails?'mdi-chevron-up':'mdi-chevron-down'" size="18"/></button>
      <div v-show="capiDetails" class="capi-expanded"><AppRecordFacts :items="[{label:l({lo:'ສົ່ງສຳເລັດ',th:'ส่งสำเร็จ',en:'Sent'}),value:capiHealth.sent},{label:l({lo:'ບໍ່ສຳເລັດ',th:'ล้มเหลว',en:'Failed'}),value:capiHealth.failed},{label:'Success',value:capiHealth.successRate==null?'—':capiHealth.successRate.toFixed(1)+'%'}]"/><p v-if="capiHealth.lastError" class="capi-note">{{capiHealth.lastError}}</p><v-btn v-if="can('settings:update')" variant="outlined" @click="settingsDialog=true">{{l({lo:'ຕັ້ງຄ່າ CAPI',th:'ตั้งค่า CAPI',en:'Configure CAPI'})}}</v-btn></div>
    </section>

    <v-dialog :model-value="!!purchaseConfirmation" max-width="440" :persistent="!!updatingStatusId" @update:model-value="open=>{if(!open)purchaseConfirmation=null}">
      <v-card v-if="purchaseConfirmation"><v-card-title>{{l({lo:'ຢືນຢັນການຂາຍ',th:'ยืนยันการขาย',en:'Confirm purchase'})}}</v-card-title><v-card-text><p>{{purchaseConfirmation.name||l({lo:'ລູກຄ້າ',th:'ลูกค้า',en:'Customer'})}} · {{channelName(purchaseConfirmation.pageId)}}</p><p>{{l({lo:'ໃຊ້ສະເພາະການຂາຍທີ່ເກີດຂຶ້ນຈິງ. ສະຖານະນີ້ອາດສົ່ງ Purchase Event ຫາ Meta.',th:'ใช้เฉพาะการขายที่เกิดขึ้นจริง สถานะนี้อาจส่ง Purchase Event ไป Meta',en:'Confirm only a real sale. This status may send a Purchase Event to Meta.'})}}</p></v-card-text><v-card-actions><v-btn variant="text" :disabled="!!updatingStatusId" @click="purchaseConfirmation=null">{{l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'})}}</v-btn><v-btn color="primary" :loading="!!updatingStatusId" :disabled="!can('customers:update')" @click="updateLeadStatus(purchaseConfirmation,'purchased')">{{l({lo:'ຢືນຢັນ',th:'ยืนยัน',en:'Confirm'})}}</v-btn></v-card-actions></v-card>
    </v-dialog>
    <!-- Automation & CAPI Settings Dialog -->
    <v-dialog v-model="settingsDialog" max-width="640">
      <v-card class="settings-dialog-card">
        <v-card-title class="dialog-header">
          <v-icon icon="mdi-robot-outline" color="primary" class="mr-2"/>
          <span>{{ l({lo:'ຕັ້ງຄ່າ Lead Automation & Meta CAPI',th:'ตั้งค่า Lead Automation & Meta CAPI',en:'Lead Automation & Meta CAPI Settings'}) }}</span>
        </v-card-title>
        <v-card-text class="dialog-content">
          <v-select
            v-model="settings.assignmentMode"
            :items="[
              { title: l({lo:'ແບ່ງໃຫ້ທີມງານຕາມລຳດັບ (Round-Robin)',th:'แบ่งให้ทีมตามลำดับ (Round-Robin)',en:'Round-robin team assignment'}), value: 'round_robin' },
              { title: l({lo:'ບໍ່ຈັດຄົນອັດຕະໂນມັດ',th:'ไม่มอบหมายอัตโนมัติ',en:'No automatic assignment'}), value: 'none' }
            ]"
            item-title="title"
            item-value="value"
            :label="l({lo:'ຮູບແບບການແບ່ງ Lead',th:'รูปแบบการมอบหมาย Lead',en:'Lead Assignment Mode'})"
            variant="outlined"
            density="compact"
            class="mb-3"
          />

          <div class="toggle-row">
            <v-switch v-model="settings.alertsEnabled" color="primary" hide-details :label="l({lo:'ແຈ້ງເຕືອນ Real-Time ເມື່ອມີ Lead ໃໝ່',th:'แจ้งเตือน Real-Time เมื่อมี Lead ใหม่',en:'Instant new-lead real-time alert'})"/>
          </div>

          <div class="toggle-row">
            <v-switch v-model="settings.capiEnabled" color="primary" hide-details :label="l({lo:'ສົ່ງ Lead & Purchase ໄປ Meta Conversions API (CAPI)',th:'ส่ง Lead & Purchase ไป Meta Conversions API (CAPI)',en:'Send Leads & Purchases to Meta CAPI'})"/>
          </div>

          <!-- CAPI Configuration Section -->
          <div v-if="settings.capiEnabled" class="capi-config-box my-3">
            <v-alert type="info" variant="tonal" density="compact" class="mb-3 text-caption">
              <strong>{{ l({lo:'ວິທີເອົາ Token ຈາກ Facebook Events Manager:',th:'วิธีรับ Token จาก Facebook Events Manager:',en:'How to get your Token:'}) }}</strong>
              <ol class="pl-4 mt-1">
                <li>{{ l({lo:'ໄປທີ່',th:'ไปที่',en:'Go to'}) }} <a href="https://business.facebook.com/events_manager2" target="_blank" class="text-primary font-weight-bold">Meta Events Manager <v-icon icon="mdi-open-in-new" size="12"/></a></li>
                <li>{{ l({lo:'ເລືອກ Data Source (Pixel ID) ທີ່ຕ້ອງການ',th:'เลือก Data Source (Pixel ID) ที่ต้องการ',en:'Select your Data Source / Pixel'}) }}</li>
                <li>{{ l({lo:'ໄປແທັບ Settings > ເລື່ອນລົງຫາ Conversions API',th:'ไปแท็บ Settings > เลื่อนลงหา Conversions API',en:'Go to Settings > Conversions API'}) }}</li>
                <li>{{ l({lo:'ກົດປຸ່ມ "Generate access token"',th:'กดปุ่ม "Generate access token"',en:'Click "Generate access token"'}) }}</li>
              </ol>
            </v-alert>
            <v-text-field
              v-model="settings.capiDatasetId"
              label="Dataset ID (Pixel ID)"
              placeholder="e.g. 100376625971155"
              variant="outlined"
              density="compact"
              class="mb-2"
            />
            <v-text-field
              v-model="settings.capiToken"
              label="Meta Access Token (EAAB...)"
              placeholder="Paste CAPI Access Token here"
              type="password"
              variant="outlined"
              density="compact"
            />
          </div>

          <div class="toggle-row">
            <v-switch v-model="settings.followUpEnabled" color="primary" hide-details :label="l({lo:'ເປີດ Follow-up Sequence (ຕິດຕາມລູກຄ້າອັດຕະໂນມັດ)',th:'เปิด Follow-up Sequence (ติดตามลูกค้าอัตโนมัติ)',en:'Enable automatic follow-up sequence'})"/>
          </div>

          <!-- Follow-up Steps Builder -->
          <div v-if="settings.followUpEnabled" class="followup-builder my-3">
            <div class="d-flex justify-space-between align-center mb-2">
              <strong>{{ l({lo:'ຂັ້ນຕອນຕິດຕາມ (Steps)',th:'ขั้นตอนติดตาม (Steps)',en:'Follow-up Steps'}) }}</strong>
              <v-btn size="small" variant="tonal" prepend-icon="mdi-plus" @click="addStep">
                {{ l({lo:'ເພີ່ມຂັ້ນຕອນ',th:'เพิ่มขั้นตอน',en:'Add step'}) }}
              </v-btn>
            </div>
            <div v-for="(step, i) in steps" :key="i" class="step-card mb-2">
              <div class="d-flex align-center gap-2 mb-2">
                <span class="step-badge">Step {{ i + 1 }}</span>
                <NumericField suffix="min"
                  v-model.number="step.delayMinutes"
                  min="1"
                  :label="l({lo:'ລໍຖ້າ (ນາທີ)',th:'รอ (นาที)',en:'Wait (mins)'})"
                  density="compact"
                  variant="outlined"
                  hide-details
                  style="max-width: 140px;"
                />
                <v-btn icon="mdi-delete-outline" color="error" variant="text" size="small" aria-label="Remove follow-up step" @click="steps.splice(i, 1)"/>
              </div>
              <v-textarea
                v-model="step.message"
                rows="2"
                :label="l({lo:'ຂໍ້ຄວາມຕິດຕາມ',th:'ข้อความติดตาม',en:'Follow-up message'})"
                density="compact"
                variant="outlined"
                hide-details
              />
            </div>
          </div>
        </v-card-text>
        <v-card-actions class="dialog-actions">
          <v-btn variant="text" @click="settingsDialog = false">{{ l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'}) }}</v-btn>
          <v-btn color="primary" :disabled="!can('settings:update')" :loading="saving" @click="saveSettings">{{ l({lo:'ບັນທຶກການຕັ້ງຄ່າ',th:'บันทึกการตั้งค่า',en:'Save Settings'}) }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<style scoped>
.leads-page {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.leads-hero {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 24px;
  padding: 26px 28px;
  background: linear-gradient(135deg, var(--color-text) 0%, var(--color-text) 100%);
  border-radius: var(--radius-lg);
  color: var(--color-surface);
  border: 1px solid rgba(255, 255, 255, 0.08);
}
.hero-tag {
  color: #38bdf8;
  font-weight: 850;
  font-size: 12px;
  letter-spacing: 0.12em;
}
.hero-text h2 {
  margin: 6px 0 8px;
  font-size: clamp(22px, 2.5vw, 30px);
  font-weight: 800;
}
.hero-text p {
  margin: 0;
  color: var(--color-text-faint);
  font-size: 13.5px;
  max-width: 640px;
  line-height: 1.5;
}
.hero-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-shrink: 0;
}
.hero-btn {
  border-radius: 12px;
  font-weight: 750;
}

/* KPI Cards Grid */
.capi-health{display:grid;grid-template-columns:auto 1fr auto auto;align-items:center;gap:14px;margin-bottom:16px;padding:14px 16px;border:1px solid var(--color-border);border-radius:16px;background:var(--color-surface)}
.capi-health-icon{width:42px;height:42px;display:grid;place-items:center;border-radius:12px;color:var(--color-primary);background:var(--color-primary-soft)}
.capi-health-copy{display:grid;min-width:0}.capi-health-copy small{color:var(--color-text-muted);font-size: 12px;font-weight:800;letter-spacing:.09em}.capi-health-copy strong{font-size:14px}.capi-health-copy span{overflow:hidden;color:var(--color-text-secondary);font-size: 12px;text-overflow:ellipsis;white-space:nowrap}
.capi-health-metrics{display:flex;gap:8px}.capi-health-metrics>div{display:grid;min-width:70px;padding:8px 10px;border-radius:10px;background:var(--color-background)}.capi-health-metrics small{color:var(--color-text-muted);font-size: 12px}.capi-health-metrics strong{font-size:15px}
.capi-health.healthy{border-color:rgba(22,163,74,.3)}.capi-health.healthy .capi-health-icon{color:var(--color-success);background:rgba(22,163,74,.1)}.capi-health.failing{border-color:rgba(239,68,68,.35)}.capi-health.failing .capi-health-icon{color:var(--color-error);background:rgba(239,68,68,.1)}
.kpi-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: 14px;
}
.kpi-card {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 16px 18px;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-md);
  cursor: pointer;
  transition: all 0.15s ease;
}
.kpi-card:hover {
  transform: translateY(-2px);
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.06);
  border-color: var(--color-primary);
}
.kpi-card.highlight-purchased {
  border-color: var(--color-success-border);
  background: var(--color-success-soft);
}
.kpi-icon {
  width: 44px;
  height: 44px;
  border-radius: 12px;
  display: grid;
  place-items: center;
}
.kpi-icon.all { background: var(--color-surface-soft); color: var(--color-text-secondary); }
.kpi-icon.new { background: var(--color-primary-soft); color: var(--color-primary); }
.kpi-icon.in_progress { background: var(--color-purple-soft); color: var(--color-purple); }
.kpi-icon.pending_payment { background: var(--color-warning-soft); color: var(--color-warning); }
.kpi-icon.purchased { background: var(--color-success-soft); color: var(--color-success); }
.kpi-content {
  display: flex;
  flex-direction: column;
}
.kpi-content small {
  font-size: 12px;
  color: var(--color-text-secondary);
  font-weight: 600;
}
.kpi-content strong {
  font-size: 22px;
  font-weight: 850;
}

/* Main Leads Panel */
.leads-main-panel {
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  padding: 20px;
}

.filter-bar {
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin-bottom: 20px;
}

.search-box {
  position: relative;
  display: flex;
  align-items: center;
  width: 100%;
}
.search-box input {
  width: 100%;
  height: 42px;
  padding: 0 36px 0 40px;
  border: 1px solid var(--color-border);
  border-radius: 21px;
  background: var(--color-background);
  color: var(--color-text);
  font-size: 13.5px;
  outline: none;
  transition: border-color 0.15s ease;
}
.search-box input:focus {
  border-color: var(--color-primary);
}
.search-box .search-icon {
  position: absolute;
  left: 14px;
  color: var(--color-text-muted);
}
.search-box .clear-btn {
  position: absolute;
  right: 12px;
  background: none;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
}

.status-tabs {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow-x: auto;
  white-space: nowrap;
  padding-bottom: 2px;
  -webkit-overflow-scrolling: touch;
  scrollbar-width: none;
}
.status-tabs::-webkit-scrollbar { display: none; }

.tab-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 14px;
  border-radius: 20px;
  font-size: 12px;
  font-weight: 750;
  border: 1px solid var(--color-border);
  background: var(--color-background);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: all 0.15s ease;
  flex-shrink: 0;
}
.tab-btn:hover {
  border-color: var(--color-primary);
  color: var(--color-primary);
}
.tab-btn.active {
  background: var(--color-primary);
  border-color: var(--color-primary);
  color: var(--color-surface) !important;
}
.count-badge {
  padding: 1px 6px;
  border-radius: 10px;
  background: rgba(0,0,0,0.06);
  font-size: 12px;
}
.tab-btn.active .count-badge {
  background: rgba(255,255,255,0.25);
  color: var(--color-surface);
}
.status-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  display: inline-block;
}

/* Lead Cards List */
.lead-cards-list {
  display: grid;
  gap: 12px;
}
.lead-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 16px 18px;
  border: 1px solid var(--color-border);
  border-radius: 14px;
  background: var(--color-background);
  transition: all 0.15s ease;
}
.lead-card:hover {
  border-color: var(--color-primary);
  background: var(--color-surface);
  box-shadow: 0 4px 14px rgba(0,0,0,0.04);
}
.lead-card.unread {
  border-color: rgba(var(--color-primary-rgb, 59, 130, 246), 0.5);
  background: var(--color-primary-soft);
}

.lead-main-col {
  display: flex;
  align-items: center;
  gap: 14px;
  min-width: 0;
}
.lead-avatar {
  width: 44px;
  height: 44px;
  border-radius: 50%;
  background: var(--color-surface-soft);
  display: grid;
  place-items: center;
  color: var(--color-text-secondary);
  flex-shrink: 0;
  border: 1px solid var(--color-border);
}
.lead-info {
  display: flex;
  flex-direction: column;
  gap: 5px;
  min-width: 0;
}
.lead-name-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.lead-name-row strong {
  font-size: 14.5px;
  font-weight: 750;
  color: var(--color-text);
}
.id-tag {
  font-size: 12px;
  color: var(--color-text-muted);
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  padding: 2px 7px;
  border-radius: 8px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.copy-id-btn {
  background: none;
  border: none;
  cursor: pointer;
  color: var(--color-text-muted);
  display: grid;
  place-items: center;
}
.copy-id-btn:hover { color: var(--color-primary); }
.unread-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--color-primary);
}

.lead-tags-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.meta-pill {
  font-size: 12px;
  padding: 2px 8px;
  border-radius: 10px;
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--color-text-secondary);
  background: var(--color-surface);
  border: 1px solid var(--color-border-subtle);
}
.meta-pill.ad { background: var(--color-warning-soft); color: var(--color-warning); }
.meta-pill.page { background: var(--color-primary-soft); color: var(--color-primary-hover); }
.meta-pill.time { color: var(--color-text-muted); }

/* Lead Actions Column */
.lead-actions-col {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}
.lead-status-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 6px 12px;
  border-radius: 18px;
  font-size: 12px;
  font-weight: 750;
  border: 1px solid transparent;
  cursor: pointer;
  transition: all 0.15s ease;
}
.lead-status-btn:hover { opacity: 0.88; }

.quick-buy-btn {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  background: var(--color-success);
  color: var(--color-surface);
  border: none;
  padding: 6px 12px;
  border-radius: 18px;
  font-size: 12px;
  font-weight: 750;
  cursor: pointer;
  transition: background 0.15s ease;
}
.quick-buy-btn:hover { background: var(--color-success); }

.purchased-badge {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  background: var(--color-success-soft);
  color: var(--color-success);
  border: 1px solid var(--color-success-border);
  padding: 5px 10px;
  border-radius: 18px;
  font-size: 12px;
  font-weight: 750;
}

.open-chat-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  background: var(--color-primary);
  color: var(--color-surface);
  border: none;
  padding: 6px 12px;
  border-radius: 18px;
  font-size: 12px;
  font-weight: 750;
  cursor: pointer;
  transition: background 0.15s ease;
}
.open-chat-btn:hover { background: var(--color-primary-dark); }

.status-menu-popup {
  min-width: 190px;
  border-radius: 12px !important;
  padding: 6px !important;
}
.status-menu-item {
  border-radius: 8px !important;
  cursor: pointer !important;
  padding: 6px 12px !important;
}
.menu-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  display: inline-block;
  margin-right: 8px;
}

.empty-leads {
  text-align: center;
  padding: 50px 20px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  color: var(--color-text-secondary);
}
.empty-leads h3 { margin: 0; font-size: 18px; color: var(--color-text); }
.empty-leads p { margin: 0; max-width: 480px; font-size: 13px; line-height: 1.5; }

/* Dialog Styles */
.settings-dialog-card {
  border-radius: 20px !important;
}
.dialog-header {
  padding: 20px 24px 14px;
  font-size: 18px;
  font-weight: 750;
  display: flex;
  align-items: center;
}
.dialog-content {
  padding: 0 24px 16px;
}
.dialog-actions {
  padding: 12px 24px 20px;
}
.toggle-row {
  margin-bottom: 12px;
}
.capi-config-box {
  background: var(--color-background);
  border: 1px solid var(--color-border);
  border-radius: 14px;
  padding: 14px;
}
.step-card {
  background: var(--color-background);
  border: 1px solid var(--color-border);
  border-radius: 12px;
  padding: 12px;
}
.step-badge {
  background: var(--color-primary-soft);
  color: var(--color-primary);
  font-weight: 800;
  font-size: 12px;
  padding: 4px 8px;
  border-radius: 6px;
}
.count-new{color:var(--color-info)}.count-progress{color:var(--color-purple)}.count-pending{color:var(--color-warning)}.count-purchased{color:var(--color-success)}

@media (max-width: 760px) {
  .capi-health { grid-template-columns: auto 1fr; align-items: start; }
  .capi-health-metrics { grid-column: 1/-1; display: grid; grid-template-columns: repeat(3, 1fr); }
  .capi-health > .v-btn { grid-column: 1/-1; width: 100%; }
  .leads-hero {
    flex-direction: column;
    align-items: flex-start;
    padding: 18px 16px;
  }
  .hero-actions {
    width: 100%;
    flex-wrap: wrap;
  }
  .lead-card {
    flex-direction: column;
    align-items: stretch;
    padding: 14px 12px;
  }
  .lead-actions-col {
    width: 100%;
    justify-content: space-between;
    flex-wrap: wrap;
    border-top: 1px solid var(--color-border-subtle);
    padding-top: 10px;
    margin-top: 6px;
  }
}
@media (max-width: 640px) {
  .leads-hero {
    padding: 16px 14px;
    border-radius: 16px;
  }
  .tab-btn {
    padding: 8px 12px;
    font-size: 12px;
    min-height: 38px;
    touch-action: manipulation;
  }
  .lead-actions-col {
    gap: 8px;
  }
  .lead-status-btn, .quick-buy-btn {
    flex: 1;
    justify-content: center;
    min-height: 42px;
    padding: 8px 12px;
    font-size: 12px;
    touch-action: manipulation;
  }
  .chat-now-btn {
    width: 42px;
    height: 42px;
    min-height: 42px;
    border-radius: 12px;
    display: inline-grid;
    place-items: center;
    touch-action: manipulation;
  }
  .lead-main {
    gap: 10px;
  }
  .lead-avatar {
    width: 40px;
    height: 40px;
  }
}
.lead-summary{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));border:1px solid var(--color-border-subtle);border-radius:12px;background:var(--color-surface);padding:0;overflow:hidden}
.lead-summary button{min-height:64px;min-width:0;display:grid;align-content:start;gap:3px;padding:12px 10px;border:0;border-inline-end:1px solid var(--color-border-subtle);background:transparent;text-align:left;color:var(--color-text);cursor:pointer}.lead-summary button small{font-size:12px;overflow-wrap:anywhere;color:var(--color-text-secondary)}.lead-summary button strong{font-size:20px;font-variant-numeric:tabular-nums}.lead-summary button[aria-pressed=true]{background:var(--color-primary-softer)}.lead-summary button[aria-pressed=true] strong{color:var(--color-primary)}
.lead-capi{background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:12px;padding:0 12px;min-width:0}
.capi-toggle{display:grid;grid-template-columns:22px minmax(0,1fr) 18px;align-items:center;gap:8px;min-height:50px;background:none;border:0;color:var(--color-text);text-align:left;width:100%;cursor:pointer;font-size:13px}.capi-expanded{padding:8px 0 12px;display:grid;gap:10px}.capi-note{font-size:12px;overflow-wrap:anywhere;color:var(--color-text-secondary)}
.lead-info,.lead-main-col,.lead-tags-row{min-width:0;max-width:100%}.meta-pill{max-width:100%;min-width:0;overflow:hidden;overflow-wrap:anywhere;white-space:normal}.meta-pill .v-icon{flex:none}.lead-status-btn,.quick-buy-btn,.open-chat-btn{min-height:44px}.lead-card{min-width:0}
@media(max-width:640px){.lead-summary{grid-template-columns:repeat(4,minmax(0,1fr))}.lead-summary button{min-height:60px;border-bottom:1px solid var(--color-border-subtle)}.lead-summary button:last-child{border-inline-end:0}.lead-summary button{border-bottom:0;padding:9px 6px}.leads-main-panel{min-width:0}.lead-tags-row .meta-pill{display:inline-flex;max-width:100%;overflow-wrap:anywhere}}
</style>
