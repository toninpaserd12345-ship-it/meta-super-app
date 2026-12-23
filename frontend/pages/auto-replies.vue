<script setup lang="ts">
import type { AutomationFlow, AutomationTarget, ItemsResponse, MetaAd, MetaAdAccount, MetaCampaign, MetaPage, MetaPost, Product, ReplySet } from '~/types/automation'

definePageMeta({ middleware: 'auth' })
const { can } = useAuth()
const { locale, t } = useLocale()
const { cachedFetch } = useApiClient()
if (!can('pages:read')) throw createError({ statusCode: 403, statusMessage: 'You do not have permission to view Auto Replies.' })

const { data: pageData } = await useApi<ItemsResponse<MetaPage>>('/proxy/api/v1/meta/pages')
const { data: productData } = await useApi<ItemsResponse<Product>>('/proxy/api/v1/products')
const { data: setData } = await useApi<ReplySet[]>('/proxy/api/v1/replies')
const { data: flowData, refresh: refreshFlows } = await useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations')
const pages = computed(() => pageData.value?.items.filter(item => item.connected) || [])
const products = computed(() => productData.value?.items || [])
const replySets = computed(() => setData.value || [])
const flows = computed(() => flowData.value?.items || [])
const usableSets = computed(() => {
  if (replySets.value.length === 0) return []
  const withItems = replySets.value.filter(set => set.items?.some(item => item.isEnabled && item.content.trim()))
  return withItems.length > 0 ? withItems : replySets.value
})

const view = ref<'dashboard' | 'wizard'>('dashboard')
const step = ref(1)
const name = ref('')
const pageId = ref('')
const productId = ref('')
const replySetId = ref('')
const targetType = ref<'post' | 'campaign' | 'ad'>('post')
const targets = ref<AutomationTarget[]>([])
const posts = ref<MetaPost[]>([])
const adAccounts = ref<MetaAdAccount[]>([])
const campaigns = ref<MetaCampaign[]>([])
const adAccountId = useCookie('meta_ad_account_id', { default: () => '', maxAge: 2592000 })
const selectedCampaignIdForAds = ref('')
const campaignAds = ref<MetaAd[]>([])
const loadingAds = ref(false)
const adSearch = ref('')
const manualAdId = ref('')
const manualAdName = ref('')
const commentReplyText = ref('')
const firstMessageOnly = ref(true)
const cooldownSeconds = ref(0)
const loading = ref(false)
const saving = ref(false)
const deletingId = ref('')
const editingId = ref('')
const expandedId = ref('')
const hydrating = ref(false)
const search = ref('')
const flowFilter = ref<'all' | 'active' | 'paused'>('all')
const postSearch = ref('')
const campaignSearch = ref('')
const duplicatingId = ref('')
const notice = ref('')
const noticeType = ref<'success' | 'error' | 'warning'>('success')

const selectedProduct = computed(() => products.value.find(item => item.id === productId.value))
const selectedSet = computed(() => replySets.value.find(item => item.id === replySetId.value))
const selectedPage = computed(() => pages.value.find(item => item.id === pageId.value))
const selectedIds = computed(() => new Set(targets.value.map(item => `${item.type}:${item.value}`)))
const filteredFlows = computed(() => {
  let list = flows.value
  if (flowFilter.value === 'active') list = list.filter(f => f.isActive)
  else if (flowFilter.value === 'paused') list = list.filter(f => !f.isActive)
  const value = search.value.trim().toLowerCase()
  if (!value) return list
  return list.filter(flow => [flow.name, productName(flow.productId), setName(flow.replySetId), pageName(flow.pageId), ...flow.targets.map(item => item.name || item.value)].join(' ').toLowerCase().includes(value))
})
const filteredPosts = computed(() => {
  const query = postSearch.value.trim().toLowerCase()
  if (!query) return posts.value
  return posts.value.filter(p => (p.message || '').toLowerCase().includes(query) || p.id.includes(query))
})
const filteredCampaigns = computed(() => {
  const query = campaignSearch.value.trim().toLowerCase()
  if (!query) return campaigns.value
  return campaigns.value.filter(c => c.name.toLowerCase().includes(query) || c.id.includes(query))
})
const filteredCampaignAds = computed(() => {
  const query = adSearch.value.trim().toLowerCase()
  if (!query) return campaignAds.value
  return campaignAds.value.filter(a => (a.name || '').toLowerCase().includes(query) || a.id.includes(query))
})
const stepReady = computed(() => step.value === 1 ? Boolean(name.value.trim() && pageId.value) : step.value === 2 ? targets.value.length > 0 : step.value === 3 ? Boolean(productId.value && replySetId.value) : true)

function addManualAd() {
  const id = manualAdId.value.trim()
  if (!id) return
  const adName = manualAdName.value.trim() || `Ad ${id}`
  if (!targets.value.some(t => t.type === 'ad' && t.value === id)) {
    targets.value.push({ type: 'ad', value: id, name: adName })
  }
  manualAdId.value = ''
  manualAdName.value = ''
}

async function loadAdsForCampaign() {
  campaignAds.value = []
  if (!selectedCampaignIdForAds.value) return
  loadingAds.value = true
  try {
    campaignAds.value = (await $fetch<ItemsResponse<MetaAd>>(`/api/proxy/api/v1/meta/campaigns/${selectedCampaignIdForAds.value}/ads`)).items || []
  } catch (error) {
    noticeType.value = 'error'
    notice.value = apiError(error, 'Could not load ads.')
  } finally {
    loadingAds.value = false
  }
}
watch(selectedCampaignIdForAds, loadAdsForCampaign)

function selectAllAvailablePosts() {
  const available = posts.value.filter(p => !isUsed('post', p.id))
  targets.value = available.map(p => ({ type: 'post', value: p.id, name: p.message || 'Facebook Post' }))
}
function clearAllTargets() {
  targets.value = []
}

async function duplicateFlow(flow: AutomationFlow) {
  duplicatingId.value = flow.id
  try {
    await $fetch('/api/proxy/api/v1/automations', {
      method: 'POST',
      body: {
        name: `${flow.name} (Copy)`,
        pageId: flow.pageId,
        productId: flow.productId,
        replySetId: flow.replySetId,
        firstMessageOnly: flow.firstMessageOnly,
        cooldownSeconds: flow.cooldownSeconds,
        commentReplyText: flow.commentReplyText || '',
        targets: flow.targets.map(t => ({ type: t.type, value: t.value, name: t.name })),
      },
    })
    await refreshFlows()
    noticeType.value = 'success'
    notice.value = locale.value === 'lo' ? `ຄັດລອກ “${flow.name}” ສຳເລັດ!` : `Duplicated "${flow.name}" successfully!`
  } catch (error) {
    noticeType.value = 'error'
    notice.value = apiError(error, 'Could not duplicate automation.')
  } finally {
    duplicatingId.value = ''
  }
}

function productName(id: string) { return products.value.find(item => item.id === id)?.name || 'No product' }
function productImage(id: string) { return products.value.find(item => item.id === id)?.imageUrl || '' }
function setLabel(set?: ReplySet) { return set?.name || 'Missing Reply Set' }
function setName(id: string) { return setLabel(replySets.value.find(item => item.id === id)) }
function pageName(id: string) { return pages.value.find(item => item.id === id)?.name || id }
function getFlowMediaTypes(flow: AutomationFlow): string[] {
  const set = replySets.value.find(s => s.id === flow.replySetId)
  if (!set || !set.items) return []
  const types = new Set<string>()
  for (const it of set.items) {
    if (it.isEnabled && it.content?.trim()) types.add(it.type)
  }
  return Array.from(types)
}
function apiError(error: unknown, fallback: string) {
  const value = error as { data?: { error?: string | { message?: string }; message?: string }; statusMessage?: string }
  const dataError = value.data?.error
  return (typeof dataError === 'string' ? dataError : dataError?.message) || value.data?.message || value.statusMessage || fallback
}
function startWizard() {
  editingId.value = ''
  name.value = ''; pageId.value = pages.value[0]?.id || ''; productId.value = products.value[0]?.id || ''; replySetId.value = usableSets.value[0]?.id || ''
  targetType.value = 'post'; targets.value = []; commentReplyText.value = ''; firstMessageOnly.value = true; cooldownSeconds.value = 0; step.value = 1; notice.value = ''; view.value = 'wizard'
}
async function editFlow(flow: AutomationFlow) {
  hydrating.value = true
  editingId.value = flow.id; name.value = flow.name; pageId.value = flow.pageId; productId.value = flow.productId; replySetId.value = flow.replySetId
  commentReplyText.value = flow.commentReplyText || ''
  targetType.value = flow.targets[0]?.type === 'campaign' ? 'campaign' : flow.targets[0]?.type === 'ad' ? 'ad' : 'post'; targets.value = flow.targets.map(({ type, value, name }) => ({ type, value, name }))
  firstMessageOnly.value = flow.firstMessageOnly; cooldownSeconds.value = flow.cooldownSeconds; step.value = 1; notice.value = ''; view.value = 'wizard'
  await nextTick()
  hydrating.value = false
  if (targetType.value === 'post') await loadPosts(); else await loadAdAccounts()
}
function toggleTarget(target: AutomationTarget) {
  const key = `${target.type}:${target.value}`
  targets.value = selectedIds.value.has(key) ? targets.value.filter(item => `${item.type}:${item.value}` !== key) : [...targets.value, target]
}
function isSelected(type: string, value: string) { return selectedIds.value.has(`${type}:${value}`) }
function isUsed(type: string, value: string) { return flows.value.some(flow => flow.id !== editingId.value && flow.pageId === pageId.value && flow.targets.some(target => target.type === type && target.value === value)) }
function next() { if (stepReady.value && step.value < 5) step.value++ }
function back() { if (step.value > 1) step.value--; else view.value = 'dashboard' }

async function loadPosts() {
  if (!pageId.value) return
  loading.value = true
  try { posts.value = (await cachedFetch<ItemsResponse<MetaPost>>(`/api/proxy/api/v1/meta/pages/${pageId.value}/posts`, 120_000)).items }
  catch (error) { noticeType.value = 'error'; notice.value = apiError(error, 'Could not load Facebook posts.') }
  finally { loading.value = false }
}
async function loadAdAccounts() {
  if (adAccounts.value.length) {
    if (!campaigns.value.length && adAccountId.value) {
      await loadCampaigns()
    }
    return
  }
  loading.value = true
  try {
    adAccounts.value = (await cachedFetch<ItemsResponse<MetaAdAccount>>('/api/proxy/api/v1/meta/ad-accounts', 300_000)).items || []
    if (!adAccountId.value || !adAccounts.value.some(a => a.id === adAccountId.value)) {
      adAccountId.value = adAccounts.value[0]?.id || ''
    } else {
      await loadCampaigns()
    }
  }
  catch (error) { noticeType.value = 'error'; notice.value = apiError(error, 'Could not load Ad Accounts. Reconnect Facebook with ads_read permission.') }
  finally { loading.value = false }
}
async function loadCampaigns() {
  campaigns.value = []
  if (!adAccountId.value) return
  loading.value = true
  try {
    campaigns.value = (await $fetch<ItemsResponse<MetaCampaign>>(`/api/proxy/api/v1/meta/ad-accounts/${adAccountId.value}/campaigns`)).items || []
    if (campaigns.value.length) {
      if (!selectedCampaignIdForAds.value || !campaigns.value.some(c => c.id === selectedCampaignIdForAds.value)) {
        selectedCampaignIdForAds.value = campaigns.value[0]?.id || ''
      } else if (targetType.value === 'ad' && !campaignAds.value.length) {
        await loadAdsForCampaign()
      }
    }
  }
  catch (error) { noticeType.value = 'error'; notice.value = apiError(error, 'Could not load campaigns.') }
  finally { loading.value = false }
}
async function saveFlow() {
  saving.value = true; notice.value = ''
  try {
    const url = editingId.value ? `/api/proxy/api/v1/automations/${editingId.value}` : '/api/proxy/api/v1/automations'
    await $fetch(url, { method: editingId.value ? 'PUT' : 'POST', body: { name: name.value, pageId: pageId.value, productId: productId.value, replySetId: replySetId.value, commentReplyText: commentReplyText.value, firstMessageOnly: firstMessageOnly.value, cooldownSeconds: cooldownSeconds.value, targets: targets.value } })
    const wasEditing = Boolean(editingId.value)
    await refreshFlows(); noticeType.value = 'success'; notice.value = wasEditing ? (locale.value === 'lo' ? 'ບັນທຶກ Automation ແລ້ວ' : 'Automation updated.') : (locale.value === 'lo' ? 'ສ້າງ Automation ແລ້ວ' : 'Automation created.'); view.value = 'dashboard'; editingId.value = ''
  } catch (error) { noticeType.value = 'error'; notice.value = apiError(error, 'Could not create the automation.') }
  finally { saving.value = false }
}
async function setStatus(flow: AutomationFlow, active: boolean) {
  try { await $fetch(`/api/proxy/api/v1/automations/${flow.id}/status`, { method: 'PATCH', body: { isActive: active } }); await refreshFlows() }
  catch (error) { noticeType.value = 'error'; notice.value = apiError(error, 'Could not update this automation.') }
}
async function deleteFlow(flow: AutomationFlow) {
  if (!confirm(locale.value === 'lo' ? `ລຶບ “${flow.name}” ແລະ ${flow.targets.length} ເປົ້າໝາຍທັງໝົດບໍ?` : `Delete “${flow.name}” and all ${flow.targets.length} targets?`)) return
  deletingId.value = flow.id
  try { await $fetch(`/api/proxy/api/v1/automations/${flow.id}`, { method: 'DELETE' }); await refreshFlows(); noticeType.value = 'success'; notice.value = 'Automation deleted.' }
  catch (error) { noticeType.value = 'error'; notice.value = apiError(error, 'Could not delete this automation.') }
  finally { deletingId.value = '' }
}

watch(pageId, () => { if (hydrating.value) return; targets.value = []; if (targetType.value === 'post') loadPosts() })
watch(targetType, async value => {
  if (hydrating.value) return
  if (value === 'post') {
    await loadPosts()
  } else {
    await loadAdAccounts()
    if (value === 'ad' && selectedCampaignIdForAds.value && !campaignAds.value.length) {
      await loadAdsForCampaign()
    }
  }
})
watch(adAccountId, loadCampaigns)
</script>

<template>
  <section class="app-page-head">
    <div class="head-content">
      <h1>{{ view === 'dashboard' ? t('auto.title') : editingId ? t('auto.editTitle') : t('auto.newTitle') }}</h1>
      <p>{{ t('auto.subtitle') }}</p>
    </div>
    <div class="head-actions">
      <v-btn v-if="view==='dashboard'" color="primary" variant="flat" prepend-icon="mdi-plus" :disabled="!can('pages:connect')" @click="startWizard">{{ t('auto.new') }}</v-btn>
    </div>
  </section>
  <v-alert v-if="notice" :type="noticeType" variant="tonal" closable class="mb-4" @click:close="notice=''">{{ notice }}</v-alert>

  <template v-if="view==='dashboard'">
    <section class="app-kpi-grid mb-4">
      <article class="app-kpi-card accent-primary">
        <div class="kpi-header">
          <span class="kpi-label">{{ t('auto.list') }}</span>
          <span class="kpi-icon"><v-icon icon="mdi-robot-happy-outline" size="16"/></span>
        </div>
        <strong class="kpi-value">{{ flows.length }}</strong>
        <div class="kpi-sub"><span>Flows ທັງໝົດ</span></div>
      </article>

      <article class="app-kpi-card accent-info">
        <div class="kpi-header">
          <span class="kpi-label">{{ t('auto.connected') }}</span>
          <span class="kpi-icon"><v-icon icon="mdi-target" size="16"/></span>
        </div>
        <strong class="kpi-value">{{ flows.reduce((sum,item)=>sum+item.targets.length,0) }}</strong>
        <div class="kpi-sub"><span>ໂພສ / Campaign ທີ່ຜູກແລ້ວ</span></div>
      </article>

      <article class="app-kpi-card accent-success">
        <div class="kpi-header">
          <span class="kpi-label">{{ t('common.active') }}</span>
          <span class="kpi-icon"><v-icon icon="mdi-check-circle-outline" size="16"/></span>
        </div>
        <strong class="kpi-value text-success">{{ flows.filter(item=>item.isActive).length }}</strong>
        <div class="kpi-sub"><span>ພ້ອມຕອບກັບລູກຄ້າ</span></div>
      </article>
    </section>
    <v-alert v-if="!products.length || !usableSets.length || !pages.length" type="info" variant="tonal" class="mb-4">{{ t('auto.setupNeeded') }}</v-alert>
    <section class="rules-panel">
      <div class="panel-head flex-wrap gap-2">
        <div><small>LIVE CONFIGURATION</small><h3>{{ t('auto.list') }}</h3></div>
        <div class="d-flex align-center gap-2 flex-wrap">
          <v-btn-toggle v-model="flowFilter" mandatory density="compact" color="primary" variant="outlined">
            <v-btn value="all" size="small">{{ locale==='lo'?'ທັງໝົດ':'All' }} ({{ flows.length }})</v-btn>
            <v-btn value="active" size="small" color="success">{{ locale==='lo'?'ເປີດຢູ່':'Active' }} ({{ flows.filter(f => f.isActive).length }})</v-btn>
            <v-btn value="paused" size="small">{{ locale==='lo'?'ປິດຢູ່':'Paused' }} ({{ flows.filter(f => !f.isActive).length }})</v-btn>
          </v-btn-toggle>
          <v-text-field v-model="search" :label="t('auto.search')" density="compact" variant="outlined" prepend-inner-icon="mdi-magnify" hide-details clearable style="min-width: 200px;"/>
        </div>
      </div>
      <div v-if="filteredFlows.length" class="rule-list">
        <div v-for="flow in filteredFlows" :key="flow.id" class="flow-block">
          <article class="flow-row">
            <div class="flow-icon"><v-icon icon="mdi-robot-happy-outline"/></div>
            <div class="rule-main">
              <strong>{{ flow.name }}</strong>
              <span>{{ productName(flow.productId) }} → {{ setName(flow.replySetId) }}</span>
              <small>{{ pageName(flow.pageId) }} · {{ flow.targets.length }} {{ t('common.targets') }} · {{ flow.firstMessageOnly ? t('auto.firstOnly') : t('auto.everyMatch') }}</small>
              <div class="chips">
                <v-chip v-for="target in flow.targets.slice(0,3)" :key="target.id || `${target.type}:${target.value}`" size="x-small" variant="tonal">{{ target.type }} · {{ target.name || target.value }}</v-chip>
                <v-chip v-if="flow.targets.length>3" size="x-small">+{{ flow.targets.length-3 }}</v-chip>
                <v-chip
                  v-for="mType in getFlowMediaTypes(flow)"
                  :key="mType"
                  size="x-small"
                  :color="mType === 'audio' ? 'error' : mType === 'video' ? 'purple' : mType === 'image' ? 'info' : 'default'"
                  variant="flat"
                >
                  <v-icon :icon="mType === 'audio' ? 'mdi-microphone' : mType === 'video' ? 'mdi-video' : mType === 'image' ? 'mdi-image' : 'mdi-text'" size="11" class="mr-1"/>
                  {{ mType === 'audio' ? 'ສຽງ (Voice)' : mType === 'video' ? 'ວິດີໂອ (Video)' : mType === 'image' ? 'ຮູບພາບ' : 'ຂໍ້ຄວາມ' }}
                </v-chip>
              </div>
            </div>
            <v-switch :model-value="flow.isActive" color="success" hide-details density="compact" :aria-label="t('common.active')" :disabled="!can('pages:connect')" @update:model-value="setStatus(flow,Boolean($event))"/>
            <div class="flow-actions">
              <v-btn icon="mdi-content-copy" :aria-label="locale==='lo'?'ຄັດລອກ':'Duplicate'" :title="locale==='lo'?'ຄັດລອກ Automation':'Duplicate'" variant="text" size="small" :loading="duplicatingId===flow.id" :disabled="!can('pages:connect')" @click.stop="duplicateFlow(flow)"/>
              <v-btn icon="mdi-pencil-outline" :aria-label="t('common.edit')" variant="text" size="small" :disabled="!can('pages:connect')" @click="editFlow(flow)"/>
              <v-btn :icon="expandedId===flow.id?'mdi-chevron-up':'mdi-chevron-down'" :aria-label="t('common.details')" variant="text" size="small" @click="expandedId=expandedId===flow.id?'':flow.id"/>
              <v-btn icon="mdi-delete-outline" :aria-label="t('common.delete')" variant="text" size="small" color="error" :loading="deletingId===flow.id" :disabled="!can('pages:connect')" @click="deleteFlow(flow)"/>
            </div>
          </article>
          <section v-if="expandedId===flow.id" class="flow-details">
            <div><span>{{ t('auto.page') }}</span><strong>{{ pageName(flow.pageId) }}</strong></div>
            <div><span>{{ t('auto.product') }}</span><strong>{{ productName(flow.productId) }}</strong></div>
            <div><span>{{ t('auto.replySet') }}</span><strong>{{ setName(flow.replySetId) }}</strong></div>
            <div><span>{{ t('auto.cooldown') }}</span><strong>{{ flow.cooldownSeconds }}s</strong></div>
            <div v-if="flow.commentReplyText" style="grid-column: 1 / -2;">
              <span>{{ locale==='lo' ? 'ຂໍ້ຄວາມຕອບໜ້າຄອມເມັ້ນ (Public Comment Reply)' : 'Public Comment Reply' }}</span>
              <strong class="text-body-2" style="white-space: normal;">“{{ flow.commentReplyText }}”</strong>
            </div>
            <div class="detail-targets">
              <span>{{ t('common.targets') }}</span>
              <div class="chips">
                <v-chip v-for="target in flow.targets" :key="target.id || `${target.type}:${target.value}`" size="small" color="primary" variant="tonal">{{ target.type }} · {{ target.name || target.value }}</v-chip>
              </div>
            </div>
            <div class="d-flex align-center gap-2 flex-wrap">
              <v-btn color="primary" variant="tonal" prepend-icon="mdi-pencil-outline" :disabled="!can('pages:connect')" @click="editFlow(flow)">{{ t('common.edit') }}</v-btn>
              <v-btn color="secondary" variant="tonal" prepend-icon="mdi-message-text-outline" :to="`/replies/${flow.replySetId}`">{{ locale==='lo'?'ແກ້ໄຂຊຸດຂໍ້ຄວາມ':'Reply Set' }}</v-btn>
            </div>
          </section>
        </div>
      </div>
      <div v-else class="empty"><v-icon icon="mdi-robot-happy-outline" size="38"/><h3>{{ t('auto.empty') }}</h3><p>{{ t('auto.emptyHelp') }}</p><v-btn color="primary" prepend-icon="mdi-plus" :disabled="!products.length || !usableSets.length || !pages.length" @click="startWizard">{{ t('auto.new') }}</v-btn><v-btn variant="text" to="/automation-guide">{{ t('auto.guide') }}</v-btn></div>
    </section>
  </template>

  <template v-else>
    <nav class="steps"><button v-for="item in [{n:1,label:t('auto.step.setup')},{n:2,label:t('auto.step.trigger')},{n:3,label:t('auto.step.response')},{n:4,label:t('auto.step.behavior')},{n:5,label:t('auto.step.review')}]" :key="item.n" :class="{active:step===item.n,done:step>item.n}" :disabled="item.n>step" @click="step=item.n"><span>{{ step>item.n?'✓':item.n }}</span><b>{{ item.label }}</b></button></nav>
    <section class="wizard-card">
      <template v-if="step===1"><div class="section-title"><small>STEP 1</small><h3>{{ t('auto.setupTitle') }}</h3><p>{{ t('auto.setupHelp') }}</p></div><div class="form-grid"><v-text-field v-model="name" :label="t('auto.name')" :placeholder="t('auto.nameExample')" variant="outlined"/><v-select v-model="pageId" :items="pages" item-title="name" item-value="id" :label="t('auto.page')" variant="outlined"/></div></template>
      <template v-else-if="step===2">
        <div class="section-title"><small>STEP 2</small><h3>{{ t('auto.triggerTitle') }}</h3><p>{{ t('auto.triggerHelp') }}</p></div>
        <v-btn-toggle v-model="targetType" mandatory color="primary" class="target-toggle mb-3">
          <v-btn value="post" prepend-icon="mdi-post-outline">
            {{ t('auto.posts') }}
            <v-badge v-if="targets.filter(t=>t.type==='post').length" :content="targets.filter(t=>t.type==='post').length" color="primary" inline class="ml-1"/>
          </v-btn>
          <v-btn value="campaign" prepend-icon="mdi-bullhorn-outline">
            {{ t('auto.campaigns') }}
            <v-badge v-if="targets.filter(t=>t.type==='campaign').length" :content="targets.filter(t=>t.type==='campaign').length" color="success" inline class="ml-1"/>
          </v-btn>
          <v-btn value="ad" prepend-icon="mdi-bullhorn">
            {{ locale==='lo' ? 'ໂຄສະນາ (Ad ID)' : 'Ads (Ad ID)' }}
            <v-badge v-if="targets.filter(t=>t.type==='ad').length" :content="targets.filter(t=>t.type==='ad').length" color="purple" inline class="ml-1"/>
          </v-btn>
        </v-btn-toggle>

        <!-- Selected targets summary bar across all tabs -->
        <div v-if="targets.length" class="mb-3 d-flex align-center gap-2 flex-wrap pa-2" style="background: var(--color-surface-soft); border-radius: 10px; border: 1px solid var(--color-border-subtle);">
          <span class="text-caption font-weight-bold ml-1">
            {{ locale==='lo' ? `ເລືອກແລ້ວທັງໝົດ (${targets.length}):` : `Total Selected (${targets.length}):` }}
          </span>
          <v-chip
            v-for="t in targets"
            :key="`${t.type}:${t.value}`"
            size="small"
            closable
            :color="t.type === 'post' ? 'primary' : t.type === 'campaign' ? 'success' : 'purple'"
            variant="tonal"
            @click:close="toggleTarget(t)"
          >
            <v-icon :icon="t.type === 'post' ? 'mdi-post' : t.type === 'campaign' ? 'mdi-bullhorn-outline' : 'mdi-bullhorn'" size="13" class="mr-1"/>
            {{ t.type }} · {{ (t.name || t.value).length > 28 ? (t.name || t.value).slice(0, 28) + '…' : (t.name || t.value) }}
          </v-chip>
          <v-btn size="x-small" variant="text" color="error" class="ml-auto" @click="clearAllTargets">
            {{ locale==='lo' ? 'ລ້າງທັງໝົດ' : 'Clear all' }}
          </v-btn>
        </div>

        <div v-if="loading" class="loading"><v-progress-circular indeterminate color="primary"/></div>
        <div v-else-if="targetType==='post'">
          <div class="d-flex align-center gap-2 mb-3 flex-wrap">
            <v-text-field v-model="postSearch" :label="locale==='lo'?'ຄົ້ນຫາໂພສ...':'Search posts...'" density="compact" variant="outlined" prepend-inner-icon="mdi-magnify" hide-details clearable style="max-width: 360px; min-width: 200px;"/>
            <v-btn size="small" variant="tonal" color="primary" prepend-icon="mdi-checkbox-multiple-marked-outline" @click="selectAllAvailablePosts">{{ locale==='lo'?'ເລືອກທຸກໂພສທີ່ວ່າງ':'Select all available' }}</v-btn>
            <v-btn size="small" variant="text" :disabled="!targets.filter(t=>t.type==='post').length" @click="targets = targets.filter(t=>t.type!=='post')">{{ locale==='lo'?'ລ້າງໂພສ':'Clear posts' }}</v-btn>
            <v-spacer/>
            <span class="text-caption text-medium-emphasis">{{ targets.filter(t=>t.type==='post').length }} {{ locale==='lo'?'ໂພສຖືກເລືອກ':'posts selected' }}</span>
          </div>
          <div class="target-list">
            <button v-for="post in filteredPosts" :key="post.id" :disabled="isUsed('post',post.id)" :class="{selected:isSelected('post',post.id),disabled:isUsed('post',post.id)}" @click="toggleTarget({type:'post',value:post.id,name:post.message || 'Facebook Post'})">
              <v-checkbox-btn :model-value="isSelected('post',post.id)"/>
              <img v-if="post.pictureUrl" :src="post.pictureUrl" :alt="post.message || 'Facebook post'" loading="lazy" class="target-image">
              <div><strong>{{ post.message || 'Facebook Post' }}</strong><span>{{ post.id }}</span><small v-if="isUsed('post',post.id)">{{ t('auto.alreadyUsed') }}</small></div>
            </button>
          </div>
        </div>
        <div v-else-if="targetType==='campaign'">
          <div class="d-flex align-center gap-2 mb-3 flex-wrap">
            <v-select v-model="adAccountId" :items="adAccounts.map(item=>({...item,label:`${item.accountType==='business'?'Business':'Personal'} · ${item.name}`}))" item-title="label" item-value="id" :label="t('auto.adAccount')" variant="outlined" density="compact" hide-details style="max-width: 320px;"/>
            <v-text-field v-model="campaignSearch" :label="locale==='lo'?'ຄົ້ນຫາແຄມເປນ...':'Search campaigns...'" density="compact" variant="outlined" prepend-inner-icon="mdi-magnify" hide-details clearable style="max-width: 320px;"/>
            <v-spacer/>
            <span class="text-caption text-medium-emphasis">{{ targets.filter(t=>t.type==='campaign').length }} {{ locale==='lo'?'ແຄມເປນຖືກເລືອກ':'campaigns selected' }}</span>
          </div>
          <div class="target-list">
            <button v-for="campaign in filteredCampaigns" :key="campaign.id" :disabled="isUsed('campaign',campaign.id)" :class="{selected:isSelected('campaign',campaign.id),disabled:isUsed('campaign',campaign.id)}" @click="toggleTarget({type:'campaign',value:campaign.id,name:campaign.name})">
              <v-checkbox-btn :model-value="isSelected('campaign',campaign.id)"/>
              <div><strong>{{ campaign.name }}</strong><span>{{ campaign.adSetCount }} ad sets · {{ campaign.adCount }} ads</span><small>{{ isUsed('campaign',campaign.id)?t('auto.alreadyUsed'):campaign.effectiveStatus }}</small></div>
            </button>
          </div>
        </div>
        <div v-else-if="targetType==='ad'">
          <div class="mb-4 pa-3" style="background: var(--color-surface-soft); border-radius: 12px; border: 1px solid var(--color-border);">
            <div class="text-subtitle-2 mb-2"><strong>{{ locale==='lo' ? 'ເພີ່ມ Ad ID ໂດຍກົງ' : 'Add Ad ID directly' }}</strong></div>
            <div class="d-flex align-center gap-2 flex-wrap">
              <v-text-field v-model="manualAdId" :label="locale==='lo'?'Ad ID':'Ad ID'" density="compact" variant="outlined" hide-details style="max-width: 280px; min-width: 200px;"/>
              <v-text-field v-model="manualAdName" :label="locale==='lo'?'ຊື່ໂຄສະນາ':'Ad Name'" density="compact" variant="outlined" hide-details style="max-width: 240px; min-width: 160px;"/>
              <v-btn color="primary" size="small" prepend-icon="mdi-plus" :disabled="!manualAdId.trim()" @click="addManualAd">{{ locale==='lo' ? 'ເພີ່ມ Ad ID' : 'Add Ad' }}</v-btn>
            </div>
          </div>
          <div class="d-flex align-center gap-2 mb-3 flex-wrap">
            <v-select v-model="adAccountId" :items="adAccounts.map(item=>({...item,label:`${item.accountType==='business'?'Business':'Personal'} · ${item.name}`}))" item-title="label" item-value="id" :label="t('auto.adAccount')" variant="outlined" density="compact" hide-details style="max-width: 260px;"/>
            <v-select v-model="selectedCampaignIdForAds" :items="campaigns" item-title="name" item-value="id" :label="locale==='lo'?'ເລືອກແຄມເປນເພື່ອດຶງໂຄສະນາ':'Select Campaign for Ads'" variant="outlined" density="compact" hide-details style="max-width: 280px;"/>
            <v-text-field v-model="adSearch" :label="locale==='lo'?'ຄົ້ນຫາໂຄສະນາ...':'Search ads...'" density="compact" variant="outlined" prepend-inner-icon="mdi-magnify" hide-details clearable style="max-width: 220px;"/>
            <v-spacer/>
            <span class="text-caption text-medium-emphasis">{{ targets.filter(t=>t.type==='ad').length }} {{ locale==='lo'?'ໂຄສະນາຖືກເລືອກ':'ads selected' }}</span>
          </div>
          <div v-if="loadingAds" class="loading"><v-progress-circular indeterminate color="primary"/></div>
          <div v-else-if="campaignAds.length" class="target-list">
            <button v-for="ad in filteredCampaignAds" :key="ad.id" :disabled="isUsed('ad', ad.id)" :class="{selected:isSelected('ad', ad.id), disabled:isUsed('ad', ad.id)}" @click="toggleTarget({type:'ad', value:ad.id, name:ad.name || ('Ad ' + ad.id)})">
              <v-checkbox-btn :model-value="isSelected('ad', ad.id)"/>
              <img v-if="ad.thumbnailUrl || ad.imageUrl" :src="ad.thumbnailUrl || ad.imageUrl" :alt="ad.name" loading="lazy" class="target-image">
              <div><strong>{{ ad.name || ('Ad ' + ad.id) }}</strong><span>ID: {{ ad.id }}</span><small>{{ isUsed('ad', ad.id) ? t('auto.alreadyUsed') : ad.effectiveStatus || ad.status }}</small></div>
            </button>
          </div>
          <div v-else-if="!targets.length && selectedCampaignIdForAds" class="text-center pa-4 text-medium-emphasis">
            {{ locale==='lo' ? 'ບໍ່ພົບໂຄສະນາໃນແຄມເປນນີ້ ຫຼື ຍັງບໍ່ໄດ້ດຶງຂໍ້ມູນ' : 'No ads found in this campaign.' }}
          </div>
        </div>
      </template>
      <template v-else-if="step===3">
        <div class="section-title">
          <small>STEP 3</small>
          <h3>{{ t('auto.responseTitle') }}</h3>
          <p>{{ t('auto.responseHelp') }}</p>
        </div>
        <div class="form-grid">
          <v-select v-model="productId" :items="products" item-title="name" item-value="id" :label="t('auto.product')" variant="outlined"/>
          <div>
            <v-select v-model="replySetId" :items="usableSets" :item-title="setLabel" item-value="id" :label="t('auto.replySet')" variant="outlined"/>
            <div class="d-flex align-center gap-2 mt-2 flex-wrap">
              <v-btn
                v-if="replySetId"
                color="primary"
                variant="tonal"
                size="small"
                prepend-icon="mdi-pencil-outline"
                :to="`/replies/${replySetId}`"
                target="_blank"
              >
                {{ locale==='lo' ? 'ແກ້ໄຂຊຸດຂໍ້ຄວາມ (ເພີ່ມສຽງ , ວິດີໂອ , ຮູບ )' : 'Edit Reply Set (Add Voice, Video, Image)' }}
              </v-btn>
              <v-btn
                color="success"
                variant="tonal"
                size="small"
                prepend-icon="mdi-plus"
                to="/replies"
                target="_blank"
              >
                {{ locale==='lo' ? '+ ສ້າງຊຸດຂໍ້ຄວາມໃໝ່ (ສຽງ/ວິດີໂອ)' : '+ Create New Reply Set' }}
              </v-btn>
            </div>
          </div>
        </div>
        <div v-if="selectedProduct || selectedSet" class="response-preview mt-3">
          <img v-if="selectedProduct?.imageUrl" :src="selectedProduct.imageUrl" :alt="selectedProduct.name" loading="lazy">
          <div>
            <strong>{{ selectedProduct?.name }}</strong>
            <span>{{ setLabel(selectedSet) }}</span>
            <small class="mb-1">{{ selectedSet?.items?.filter(item=>item.isEnabled).length || 0 }} {{ t('auto.enabledMessages') }} · {{ t('auto.sendOrder') }}</small>
            <div v-if="selectedSet?.items?.length" class="d-flex align-center gap-1 flex-wrap mt-1">
              <v-chip
                v-for="(it, i) in selectedSet.items.filter(item => item.isEnabled)"
                :key="i"
                size="x-small"
                :color="it.type === 'audio' ? 'error' : it.type === 'video' ? 'purple' : it.type === 'image' ? 'info' : 'default'"
                variant="tonal"
              >
                <v-icon :icon="it.type === 'audio' ? 'mdi-microphone' : it.type === 'video' ? 'mdi-video' : it.type === 'image' ? 'mdi-image' : 'mdi-text'" size="11" class="mr-1"/>
                {{ it.type === 'audio' ? 'ສຽງ (Voice)' : it.type === 'video' ? 'ວິດີໂອ (Video)' : it.type === 'image' ? 'ຮູບພາບ' : 'ຂໍ້ຄວາມ' }}
              </v-chip>
            </div>
          </div>
        </div>
      </template>
      <template v-else-if="step===4">
        <div class="section-title"><small>STEP 4</small><h3>{{ t('auto.behaviorTitle') }}</h3><p>{{ t('auto.behaviorHelp') }}</p></div>
        <v-textarea
          v-model="commentReplyText"
          rows="3"
          variant="outlined"
          :label="locale==='lo' ? 'ຂໍ້ຄວາມຕອບໜ້າຄອມເມັ້ນ (Public Comment Reply)' : 'Public Comment Reply Text'"
          :placeholder="locale==='lo' ? 'ສະບາຍດີ! ທາງຮ້ານໄດ້ແຈ້ງລາຍລະອຽດໃຫ້ທາງ Inbox ແລ້ວເດີ້ ກວດເບິ່ງແຊັດໄດ້ເລີຍເຈົ້າ ' : 'Hello! We sent details to your inbox '"
          :hint="locale==='lo' ? 'ຂໍ້ຄວາມທີ່ຈະຕອບກັບຄອມເມັ້ນລູກຄ້າໂດຍກົງຢູ່ໜ້າ Facebook Post/Ad (ຫາກປະວ່າງ ລະບົບຈະໃຊ້ຂໍ້ຄວາມມາດຕະຖານ)' : 'Message to reply directly to user comments publicly on the post/ad (leave blank for default)'"
          persistent-hint
          class="mb-4"
        />
        <v-switch v-model="firstMessageOnly" color="primary" :label="t('auto.firstLabel')" inset/>
        <v-text-field v-model.number="cooldownSeconds" type="number" min="0" max="86400" :label="t('auto.cooldown')" :hint="t('auto.cooldownHelp')" persistent-hint variant="outlined"/>
      </template>
      <template v-else>
        <div class="section-title"><small>STEP 5</small><h3>{{ t('auto.reviewTitle') }}</h3><p>{{ t('auto.reviewHelp') }}</p></div>
        <div class="review">
          <article><span>{{ t('auto.automation') }}</span><strong>{{ name }}</strong><small>{{ selectedPage?.name }}</small></article>
          <article><span>{{ t('auto.response') }}</span><strong>{{ selectedProduct?.name }}</strong><small>{{ setLabel(selectedSet) }}</small></article>
          <article><span>{{ t('common.targets') }}</span><strong>{{ targets.length }} {{ locale==='lo' ? 'ເປົ້າໝາຍ' : 'targets' }}</strong><small>{{ firstMessageOnly?t('auto.firstOnly'):t('auto.everyMatch') }}</small></article>
        </div>
        <div v-if="commentReplyText.trim()" class="pa-3 mb-3" style="background: var(--color-surface-soft); border-radius: 12px; border: 1px solid var(--color-border-subtle);">
          <div class="text-caption font-weight-bold mb-1 text-medium-emphasis">{{ locale==='lo' ? 'ຂໍ້ຄວາມຕອບໜ້າຄອມເມັ້ນ (Public Comment Reply):' : 'Public Comment Reply:' }}</div>
          <div class="text-body-2 font-weight-medium">“{{ commentReplyText }}”</div>
        </div>
        <div class="chips">
          <v-chip v-for="target in targets" :key="`${target.type}:${target.value}`" color="primary" variant="tonal">{{ target.type }} · {{ target.name || target.value }}</v-chip>
        </div>
      </template>
    </section>
    <footer class="wizard-actions"><v-btn variant="text" @click="back">{{ step===1?t('common.cancel'):t('common.back') }}</v-btn><v-spacer/><v-btn v-if="step<5" color="primary" append-icon="mdi-arrow-right" :disabled="!stepReady" @click="next">{{ t('common.continue') }}</v-btn><v-btn v-else color="primary" prepend-icon="mdi-check" :loading="saving" @click="saveFlow">{{ editingId ? t('auto.update') : t('auto.create') }}</v-btn></footer>
  </template>
</template>

<style scoped>
.page-head{display:flex;justify-content:space-between;align-items:center;gap:22px;margin-bottom:16px;padding:24px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg)}.page-head>div:first-child{max-width:720px}.page-head p,.section-title small,.panel-head small{margin:0 0 6px;color:var(--color-primary);font-size: 12px;font-weight:800;letter-spacing:.13em}.page-head h2{margin:0 0 6px;font-size:clamp(22px,3vw,28px)}.page-head span,.section-title p{color:var(--color-text-secondary);font-size:13px;line-height:1.6}.head-actions{display:flex;gap:8px;flex-wrap:wrap;align-items:center}.summary-grid{display:grid;grid-template-columns:repeat(3,1fr);gap:12px;margin-bottom:16px}.summary-grid article{display:flex;align-items:center;gap:14px;padding:18px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg);color:var(--color-primary)}.summary-grid article>div{display:grid}.summary-grid strong{color:var(--color-text);font-size:22px}.summary-grid span{color:var(--color-text-secondary);font-size: 12px}.rules-panel,.wizard-card{background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg)}.panel-head{display:flex;align-items:center;justify-content:space-between;gap:20px;padding:18px 20px;border-bottom:1px solid var(--color-border)}.panel-head h3{margin:0}.panel-head :deep(.v-input){width:min(100%,340px)}.flow-row{display:grid;grid-template-columns:auto minmax(0,1fr) auto auto;align-items:center;gap:14px;padding:18px 20px;border-bottom:1px solid var(--color-border-subtle)}.flow-row:last-child{border:0}.flow-icon{width:44px;height:44px;display:grid;place-items:center;color:var(--color-primary);background:var(--color-primary-soft);border-radius:12px}.rule-main{display:grid;gap:4px;min-width:0}.rule-main strong,.rule-main span,.rule-main small{overflow:hidden;text-overflow:ellipsis}.rule-main span,.rule-main small{color:var(--color-text-secondary);font-size: 12px}.chips{display:flex;gap:6px;flex-wrap:wrap;margin-top:6px}.empty{min-height:310px;display:grid;place-items:center;align-content:center;text-align:center;padding:30px;color:var(--color-text-muted)}.empty h3{margin:12px 0 3px;color:var(--color-text)}.empty p{max-width:560px;margin:0 0 15px;line-height:1.6}.steps{display:grid;grid-template-columns:repeat(5,1fr);margin-bottom:14px;padding:8px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg)}.steps button{min-height:48px;display:flex;align-items:center;justify-content:center;gap:8px;padding:8px;border:0;border-radius:11px;background:none;color:var(--color-text-muted);cursor:pointer}.steps button span{flex:0 0 28px;width:28px;height:28px;display:grid;place-items:center;border-radius:50%;background:var(--color-surface-soft);font-size: 12px}.steps button.active{color:var(--color-primary);background:var(--color-primary-soft)}.steps button.done{color:var(--color-primary)}.steps button.active span,.steps button.done span{color:white;background:var(--color-primary)}.wizard-card{min-height:430px;padding:clamp(18px,3vw,30px)}.section-title{max-width:780px}.section-title h3{margin:0 0 6px;font-size:21px}.section-title p{margin:0 0 20px}.form-grid,.review{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px}.target-toggle{margin-bottom:16px}.target-list{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:10px}.target-list>button{min-height:76px;display:grid;grid-template-columns:auto minmax(0,1fr);align-items:center;gap:10px;padding:13px;border:1px solid var(--color-border);border-radius:13px;background:white;text-align:left;color:var(--color-text);cursor:pointer}.target-list>button:hover:not(:disabled){border-color:var(--color-primary)}.target-list>button.selected{border-color:var(--color-primary);background:var(--color-primary-soft)}.target-list>button.disabled{opacity:.55;cursor:not-allowed}.target-list>button>div,.response-preview{display:grid;min-width:0}.target-list strong,.target-list span{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.target-list span,.target-list small,.response-preview span,.response-preview small{color:var(--color-text-secondary);font-size: 12px}.response-preview{padding:17px;background:var(--color-surface-soft);border-radius:14px}.loading{min-height:220px;display:grid;place-items:center}.review{grid-template-columns:repeat(3,1fr);margin-bottom:14px}.review article{display:grid;gap:5px;padding:18px;background:var(--color-surface-soft);border-radius:14px}.review span,.review small{color:var(--color-text-secondary);font-size: 12px}.wizard-actions{position:sticky;bottom:12px;z-index:5;display:flex;align-items:center;margin-top:14px;padding:12px 14px;background:rgba(255,255,255,.96);border:1px solid var(--color-border);border-radius:var(--radius-lg);box-shadow:0 10px 30px rgba(31,35,75,.1);}
.flow-block{border-bottom:1px solid var(--color-border-subtle)}.flow-block:last-child{border:0}.flow-block .flow-row{border-bottom:0}.flow-actions{display:flex;align-items:center;gap:2px}.flow-details{display:grid;grid-template-columns:repeat(4,minmax(0,1fr)) auto;align-items:end;gap:12px;padding:16px 20px 20px 78px;background:var(--color-surface-soft)}.flow-details>div{display:grid;gap:3px;min-width:0}.flow-details span{color:var(--color-text-secondary);font-size: 12px}.flow-details strong{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.flow-details .detail-targets{grid-column:1/-2}
.target-list>button:has(.target-image){grid-template-columns:auto 64px minmax(0,1fr)}
.target-image,.response-preview>img{width:64px;height:64px;object-fit:cover;border-radius:10px;background:var(--color-surface-soft)}
.response-preview:has(>img){display:grid;grid-template-columns:72px minmax(0,1fr);align-items:center;gap:12px}
.response-preview>div{display:grid;min-width:0}
.flow-icon{overflow:hidden}.flow-icon img{width:100%;height:100%;object-fit:cover}
@media(max-width:850px){.summary-grid,.review,.form-grid,.target-list{grid-template-columns:1fr}.flow-details{grid-template-columns:repeat(2,minmax(0,1fr));padding-left:20px}.flow-details .detail-targets{grid-column:1/-1}.steps b{display:none}.steps button{padding-inline:4px}.review article{padding:14px}}
@media(max-width:640px){.page-head{display:grid;align-items:stretch;padding:16px}.head-actions{display:grid;grid-template-columns:1fr 1fr}.head-actions>*{width:100%}.summary-grid{grid-template-columns:1fr 1fr}.summary-grid article{padding:12px}.summary-grid article:first-child{grid-column:1/-1}.wizard-card{min-height:390px;padding:14px}.flow-row{grid-template-columns:auto minmax(0,1fr);padding:14px 12px;gap:10px}.flow-row>.v-switch,.flow-actions{grid-column:2}.flow-actions{justify-content:flex-end}.flow-details{grid-template-columns:1fr;padding:14px}.flow-details .detail-targets{grid-column:1}.flow-details>.v-btn{width:100%}.flow-icon{width:38px;height:38px}.panel-head{display:grid;padding:14px}.panel-head :deep(.v-input){width:100%!important;max-width:none!important}.steps{gap:2px;padding:4px;overflow-x:auto;-webkit-overflow-scrolling:touch;scrollbar-width:none}.steps button{min-width:44px}.target-toggle{display:grid!important;grid-template-columns:1fr 1fr;width:100%}.target-toggle :deep(.v-btn){width:100%}.wizard-actions{bottom:calc(78px + env(safe-area-inset-bottom))}.wizard-actions :deep(.v-btn){min-width:100px}.target-list button{padding:10px;text-align:left}.d-flex.align-center.gap-2.mb-3.flex-wrap :deep(.v-input){max-width:100%!important;width:100%!important}}

/* Mobile-first automation builder. */
.app-page-head{display:flex;align-items:flex-end;justify-content:space-between;gap:20px;margin-bottom:14px;padding:4px 2px 18px;border-bottom:1px solid var(--color-border)}
.head-content{max-width:680px}.head-content h1{margin:0 0 6px;font-size:clamp(24px,5vw,31px);line-height:1.2;letter-spacing:-.025em}.head-content p{margin:0;color:var(--color-text-secondary);font-size:14px;line-height:1.6}.head-actions :deep(.v-btn){min-height:44px}
.app-kpi-grid{display:flex;gap:0;overflow:hidden;border:1px solid var(--color-border);border-radius:14px;background:var(--color-surface)}.app-kpi-card{min-height:88px;flex:1;padding:14px 16px;border:0;border-right:1px solid var(--color-border-subtle);border-radius:0;box-shadow:none}.app-kpi-card:last-child{border-right:0}.kpi-icon{display:none}.kpi-value{font-size:23px;font-variant-numeric:tabular-nums}
.rules-panel,.wizard-card{border-radius:15px;box-shadow:none}.panel-head small{display:none}.flow-row{min-height:78px}.flow-icon{border-radius:12px}.flow-actions :deep(.v-btn){width:44px;height:44px}.steps{position:sticky;top:0;z-index:7;padding:5px;border-radius:14px;background:var(--color-surface)}.wizard-actions{background:var(--color-surface)}
@media(max-width:640px){.app-page-head{display:grid;gap:14px;padding:0 0 14px}.head-actions{display:grid;grid-template-columns:1fr}.head-actions :deep(.v-btn){width:100%}.app-kpi-grid{margin-right:-14px!important;margin-left:-14px!important;border-right:0;border-left:0;border-radius:0}.app-kpi-card{min-width:0;padding:12px 10px}.kpi-label,.kpi-sub{font-size:12px!important}.rules-panel{margin:0 -14px;border-right:0;border-left:0;border-radius:0}.panel-head{padding:12px 14px}.flow-row{grid-template-columns:44px minmax(0,1fr) auto;padding:12px 14px}.flow-row>.v-switch{grid-column:3;grid-row:1}.flow-actions{grid-column:2/-1;justify-content:flex-start;border-top:1px solid var(--color-border-subtle);padding-top:7px}.flow-details{padding:14px}.steps{top:-1px;margin-right:-14px;margin-left:-14px;border-right:0;border-left:0;border-radius:0}.steps button{min-width:54px;flex:1}.wizard-card{margin:0 -14px;padding:16px 14px;border-right:0;border-left:0;border-radius:0}.wizard-actions{right:0;bottom:calc(64px + env(safe-area-inset-bottom));left:0;margin:0 -14px;padding:10px 14px;border-right:0;border-left:0;border-radius:0}.target-list{grid-template-columns:1fr}.target-list>button{min-height:72px}.section-title small{display:none}}
</style>
