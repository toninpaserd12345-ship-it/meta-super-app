<script setup lang="ts">
import type { AutomationFlow, AutomationTarget, ItemsResponse, MetaAd, MetaAdAccount, MetaCampaign, MetaPage, MetaPost, Product, ReplySet } from '~/types/automation'

definePageMeta({ middleware: 'auth' })
const { can, user, activeAccount } = useAuth()
const { t, l } = useLocale()
const tr = (lo: string, th: string, en: string) => l({ lo, th, en })
if (!can('pages:read')) throw createError({ statusCode: 403, statusMessage: 'Access denied' })

const { data: pageData, pending: pagePending, error: pageError, refresh: refreshPages } = await useApi<ItemsResponse<MetaPage & { category?: string; tokenReady?: boolean; pictureUrl?: string }>>('/proxy/api/v1/meta/pages')
const { data: productData, pending: productPending, error: productError, refresh: refreshProducts } = await useApi<ItemsResponse<Product>>('/proxy/api/v1/products')
const { data: setData, pending: setPending, error: setError, refresh: refreshSets } = await useApi<ReplySet[]>('/proxy/api/v1/replies')
const { data: flowData, pending: flowPending, error: flowError, refresh: refreshFlows } = await useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations')
const pending = computed(() => pagePending.value || productPending.value || setPending.value || flowPending.value)
const failed = computed(() => pageError.value || productError.value || setError.value || flowError.value)
const reload = () => Promise.all([refreshPages(), refreshProducts(), refreshSets(), refreshFlows()])
const pages = computed(() => pageData.value?.items || [])
const connectedPages = computed(() => pages.value.filter(p => p.connected && p.tokenReady !== false && !p.category?.toLowerCase().includes('whatsapp')))
const products = computed(() => productData.value?.items || [])
const sets = computed(() => setData.value || [])
const flows = computed(() => flowData.value?.items || [])
const enabledMessages = (set?: ReplySet) => (set?.items || []).filter(item => item.isEnabled).sort((a, b) => a.orderIndex - b.orderIndex)
const validSet = (set?: ReplySet) => enabledMessages(set).length > 0 && enabledMessages(set).every(item => !!item.content?.trim() && (item.type === 'text' || /^https:\/\//i.test(item.content.trim())))
const mediaLabel = (type: string) => ({ text: tr('ຂໍ້ຄວາມ', 'ข้อความ', 'Text'), image: tr('ຮູບ', 'รูปภาพ', 'Image'), video: tr('ວິດີໂອ', 'วิดีโอ', 'Video'), audio: tr('ສຽງ', 'เสียง', 'Voice') })[type] || type
const mediaIcon = (type: string) => ({ text: 'mdi-text', image: 'mdi-image-outline', video: 'mdi-video-outline', audio: 'mdi-microphone-outline' })[type] || 'mdi-message-outline'
const displayStatus = (value: string) => ({ ACTIVE: t('common.active'), PAUSED: tr('ຢຸດ', 'หยุด', 'Paused'), ARCHIVED: tr('ເກັບໄວ້', 'เก็บถาวร', 'Archived'), DELETED: tr('ລຶບແລ້ວ', 'ลบแล้ว', 'Deleted'), IN_PROCESS: tr('ກຳລັງດຳເນີນການ', 'กำลังดำเนินการ', 'Processing'), PENDING_REVIEW: tr('ລໍຖ້າກວດສອບ', 'รอตรวจสอบ', 'In review'), CAMPAIGN_PAUSED: tr('ແຄມເປນຢຸດ', 'แคมเปญหยุด', 'Campaign paused'), ADSET_PAUSED: tr('ຊຸດໂຄສະນາຢຸດ', 'ชุดโฆษณาหยุด', 'Ad set paused') })[value] || value
const targetLabel = (type: string) => ({ post: tr('ໂພສ', 'โพสต์', 'Post'), campaign: tr('ແຄມເປນ', 'แคมเปญ', 'Campaign'), ad: tr('ໂຄສະນາ', 'โฆษณา', 'Ad'), adset: tr('ຊຸດໂຄສະນາ', 'ชุดโฆษณา', 'Ad set'), keyword: tr('ຄຳຄົ້ນ', 'คีย์เวิร์ด', 'Keyword') })[type] || type
const pageName = (id: string) => pages.value.find(p => p.id === id)?.name || id
const productName = (id: string) => products.value.find(p => p.id === id)?.name || tr('ບໍ່ພົບສິນຄ້າ', 'ไม่พบสินค้า', 'Missing product')
const setName = (id: string) => sets.value.find(s => s.id === id)?.name || tr('ບໍ່ພົບຊຸດຂໍ້ຄວາມ', 'ไม่พบชุดข้อความ', 'Missing reply set')
const shortTarget = (target: AutomationTarget) => (target.name || target.value).replace(/\s+/g, ' ').slice(0, 110)
const keyOf = (target: AutomationTarget) => target.type + ':' + target.value
const errorText = (error: unknown) => {
  const e = error as { data?: { error?: string | { message?: string }; message?: string }; statusMessage?: string }
  return (typeof e.data?.error === 'string' ? e.data.error : e.data?.error?.message) || e.data?.message || e.statusMessage || (error instanceof Error ? error.message : '') || tr('ກະລຸນາລອງໃໝ່', 'โปรดลองอีกครั้ง', 'Please try again.')
}

type Tab = 'post' | 'campaign' | 'ad'
type Choice = AutomationTarget & { image?: string; status?: string; campaignId?: string; accountId?: string }
type Draft = {
  editingId: string; originalUpdatedAt?: string; name: string; pageId: string; productId: string; replySetId: string
  targets: Choice[]; commentReplyText: string; firstMessageOnly: boolean; cooldownSeconds: number
}
const emptyDraft = (): Draft => ({ editingId: '', name: '', pageId: '', productId: '', replySetId: '', targets: [], commentReplyText: '', firstMessageOnly: true, cooldownSeconds: 0 })
const draft = ref<Draft>(emptyDraft())
const savedDraft = ref<Draft | null>(null)
const view = ref<'list' | 'edit'>('list')
const step = ref(1)
const search = ref('')
const filter = ref<'all' | 'active' | 'paused'>('all')
const expandedId = ref('')
const notice = ref('')
const noticeType = ref<'success' | 'error' | 'warning'>('success')
const saving = ref(false)
const busyId = ref('')
const confirmation = ref<{ kind: 'activate' | 'status' | 'delete'; flow?: AutomationFlow } | null>(null)
const preview = ref(false)
const previewFlow = ref<AutomationFlow | null>(null)
const savedStep = ref(1)
const selectedOnly = ref(false)
const targetPickerOpen = ref(false)
const editorBody = ref<HTMLElement | null>(null)
const viewportHeight = ref<number>()
const updateViewport = () => { viewportHeight.value = window.visualViewport?.height }
onMounted(() => { updateViewport(); window.visualViewport?.addEventListener('resize', updateViewport) })
onUnmounted(() => window.visualViewport?.removeEventListener('resize', updateViewport))
const viewportStyle = computed(() => viewportHeight.value ? { '--editor-height': viewportHeight.value + 'px' } : undefined)
const tab = ref<Tab>('campaign')
const targetQuery = ref('')
const posts = ref<MetaPost[]>([])
const adAccounts = ref<MetaAdAccount[]>([])
const campaigns = ref<MetaCampaign[]>([])
const ads = ref<MetaAd[]>([])
const adAccount = ref('')
const campaign = ref('')
const targetLoading = ref(false)
const targetError = ref('')
let requestVersion = 0
const picker = ref<'page' | 'product' | 'set' | null>(null)
const pickerSearch = ref('')
const workspaceId = activeAccount.value?.id
const storageKey = 'packdee.auto-reply.draft.v1:' + user.value?.id + ':' + workspaceId
const selectedPage = computed(() => connectedPages.value.find(p => p.id === draft.value.pageId))
const selectedProduct = computed(() => products.value.find(p => p.id === draft.value.productId))
const selectedSet = computed(() => sets.value.find(s => s.id === draft.value.replySetId))
const messages = computed(() => enabledMessages(selectedSet.value))
const testMessages = computed(() => previewFlow.value ? enabledMessages(sets.value.find(s => s.id === previewFlow.value?.replySetId)) : messages.value)
const linkedCampaign = computed(() => draft.value.targets.find(target => target.type === 'campaign'))
const selectedKeys = computed(() => new Set(draft.value.targets.map(keyOf)))
const filteredFlows = computed(() => flows.value.filter(f => {
  const query = (search.value || '').trim().toLowerCase()
  return (filter.value === 'all' || f.isActive === (filter.value === 'active')) &&
    [f.name, pageName(f.pageId), productName(f.productId), setName(f.replySetId), ...f.targets.map(target => target.name || target.value)].some(value => value.toLowerCase().includes(query))
}))
const existingFlow = computed(() => flows.value.find(f => f.id === draft.value.editingId))
const normalizedTarget = (target: AutomationTarget, pageId: string) => target.type === 'post' && target.value.startsWith(pageId + '_') ? 'post:' + target.value.slice(pageId.length + 1) : keyOf(target)
const usedBy = (target: AutomationTarget, pageId = draft.value.pageId, except = draft.value.editingId) => flows.value.find(f => f.id !== except && f.isActive && f.pageId === pageId && f.targets.some(item => normalizedTarget(item, pageId) === normalizedTarget(target, pageId) || (item.type === 'campaign' && target.type === 'ad' && (target as Choice).campaignId === item.value)))
const conflicts = computed(() => draft.value.targets.filter(target => usedBy(target)))
const overlap = computed(() => draft.value.targets.some(target => target.type === 'ad' && target.campaignId && draft.value.targets.some(other => other.type === 'campaign' && other.value === target.campaignId)))
const firstReady = computed(() => !!draft.value.name.trim() && !!selectedPage.value && !!draft.value.targets.length && !conflicts.value.length && !overlap.value)
const secondReady = computed(() => !!selectedProduct.value && validSet(selectedSet.value) && Number.isInteger(draft.value.cooldownSeconds) && draft.value.cooldownSeconds >= 0 && draft.value.cooldownSeconds <= 86400)
const ready = computed(() => firstReady.value && secondReady.value && !failed.value && !pending.value && can('pages:connect') && (!draft.value.editingId || !!existingFlow.value))
const targetReady = computed(() => !!draft.value.targets.length && !conflicts.value.length && !overlap.value)
const nextField = computed(() => {
  if (!selectedPage.value) return 'page'
  if (!targetReady.value) return 'target'
  if (!selectedProduct.value) return 'product'
  if (!validSet(selectedSet.value)) return 'reply'
  return ''
})
const stepLabels = computed(() => [tr('ຜູກກັບແຄມເປນ', 'ผูกกับแคมเปญ', 'Link to campaigns'), tr('ຕອບຫຍັງ', 'ตอบอะไร', 'What to reply'), tr('ກວດ ແລະເປີດໃຊ້', 'ตรวจและเปิดใช้', 'Review & activate')])
const choices = computed<Choice[]>(() => {
  if (tab.value === 'post') return posts.value.map(post => ({ type: 'post', value: post.id, name: post.message || targetLabel('post'), image: post.pictureUrl, status: post.createdTime ? post.createdTime.slice(0, 10) : '' }))
  if (tab.value === 'campaign') return campaigns.value.map(item => ({ type: 'campaign', value: item.id, name: item.name, status: displayStatus(item.effectiveStatus || item.status), accountId: adAccount.value }))
  return ads.value.map(item => ({ type: 'ad', value: item.id, name: item.name, image: item.thumbnailUrl || item.imageUrl, status: displayStatus(item.effectiveStatus || item.status), accountId: adAccount.value, campaignId: campaign.value }))
})
const visibleChoices = computed(() => (selectedOnly.value ? draft.value.targets : choices.value).filter(item => (item.name + ' ' + item.value).toLowerCase().includes((targetQuery.value || '').trim().toLowerCase())))
const pickerItems = computed(() => {
  const items = picker.value === 'page' ? connectedPages.value.map(p => ({ id: p.id, name: p.name, image: p.pictureUrl, detail: '', disabled: false })) :
    picker.value === 'product' ? products.value.map(p => ({ id: p.id, name: p.name, image: p.imageUrl, detail: p.price, disabled: false })) :
    sets.value.map(s => ({ id: s.id, name: s.name, image: undefined, detail: enabledMessages(s).length + ' ' + tr('ຂໍ້ຄວາມ', 'ข้อความ', 'messages'), disabled: !validSet(s) }))
  return items.filter(item => item.name.toLowerCase().includes(pickerSearch.value.trim().toLowerCase()))
})

function persistDraft() {
  if (!import.meta.client || !can('pages:connect') || view.value !== 'edit' || activeAccount.value?.id !== workspaceId) return false
  try {
    localStorage.setItem(storageKey, JSON.stringify({ draft: draft.value, step: step.value }))
    savedDraft.value = JSON.parse(JSON.stringify(draft.value))
    savedStep.value = step.value
    return true
  } catch { noticeType.value = 'warning'; notice.value = tr('ບັນທຶກຮ່າງໃນເຄື່ອງບໍ່ໄດ້', 'บันทึกร่างในเครื่องไม่ได้', 'Draft could not be stored on this device.'); return false }
}
function readDraft() {
  try {
    const raw = localStorage.getItem(storageKey)
    if (!raw) return
    const value = JSON.parse(raw)
    if (value.draft && Array.isArray(value.draft.targets)) { savedDraft.value = value.draft; savedStep.value = [1, 2, 3].includes(value.step) ? value.step : 1 }
  } catch { /* malformed or unavailable storage */ }
}
function clearDraft() {
  try { localStorage.removeItem(storageKey) } catch { /* storage disabled */ }
  savedDraft.value = null
}
onMounted(readDraft)
watch([draft, step], persistDraft, { deep: true })
function report(message: string, type: 'success' | 'error' | 'warning' = 'success') { notice.value = message; noticeType.value = type }
function openEditor(flow?: AutomationFlow, duplicate = false) {
  if (!can('pages:connect')) return
  if (savedDraft.value && !confirm(tr('ແທນຮ່າງເກົ່າ?', 'แทนที่ร่างเดิม?', 'Replace the existing local draft?'))) return
  draft.value = flow ? { editingId: duplicate ? '' : flow.id, originalUpdatedAt: duplicate ? undefined : flow.updatedAt, name: duplicate ? flow.name + ' ' + tr('(ສຳເນົາ)', '(สำเนา)', '(Copy)') : flow.name, pageId: flow.pageId, productId: flow.productId, replySetId: flow.replySetId, targets: flow.targets.map(target => ({ ...target })), commentReplyText: flow.commentReplyText || '', firstMessageOnly: flow.firstMessageOnly, cooldownSeconds: flow.cooldownSeconds } : emptyDraft()
  if (!flow && connectedPages.value.length === 1) draft.value.pageId = connectedPages.value[0]!.id
  notice.value = ''
  expandedId.value = ''
  view.value = 'edit'; step.value = 1; tab.value = 'campaign'; selectedOnly.value = false; targetQuery.value = ''
  persistDraft()
}
function resumeDraft() {
  if (!savedDraft.value || !can('pages:connect')) return
  draft.value = JSON.parse(JSON.stringify(savedDraft.value))
  step.value = savedStep.value === 3 && firstReady.value && secondReady.value ? 3 : 1; view.value = 'edit'; selectedOnly.value = false; tab.value = 'campaign'
}
function saveDraft() {
  if (!persistDraft()) return
  view.value = 'list'
  report(tr('ບັນທຶກຮ່າງໃນເຄື່ອງນີ້ແລ້ວ', 'บันทึกร่างในอุปกรณ์นี้แล้ว', 'Draft saved on this device.'))
}
function navigateStep(value: number) {
  if (saving.value) return
  step.value = value
  editorBody.value?.scrollTo(0, 0)
  if (import.meta.client) window.scrollTo({ top: 0, behavior: 'instant' })
}
function openPicker(type: typeof picker.value) { pickerSearch.value = ''; picker.value = type }
function pick(id: string) {
  if (picker.value === 'page' && draft.value.pageId !== id) {
    if (draft.value.targets.length && !confirm(tr('ປ່ຽນເພຈ ແລະລ້າງເປົ້າໝາຍເກົ່າ?', 'เปลี่ยนเพจและล้างเป้าหมายเดิม?', 'Change page and clear the existing targets?'))) return
    draft.value.pageId = id; draft.value.targets = []; selectedOnly.value = false
  } else if (picker.value === 'product') draft.value.productId = id
  else if (picker.value === 'set') draft.value.replySetId = id
  picker.value = null
}
function toggleTarget(item: Choice) {
  if (selectedKeys.value.has(keyOf(item))) draft.value.targets = draft.value.targets.filter(target => keyOf(target) !== keyOf(item))
  else if (!usedBy(item)) draft.value.targets.push({ ...item })
}
async function fetchItems<T>(path: string) { return (await $fetch<ItemsResponse<T>>('/api/proxy/api/v1/meta/' + path)).items || [] }
async function loadTargets() {
  const version = ++requestVersion
  targetError.value = ''; targetLoading.value = true
  posts.value = []; campaigns.value = []; ads.value = []
  try {
    if (!selectedPage.value) return
    if (tab.value === 'post') {
      const result = await fetchItems<MetaPost>('pages/' + encodeURIComponent(draft.value.pageId) + '/posts')
      if (version === requestVersion) posts.value = result
      return
    }
    const accounts = await fetchItems<MetaAdAccount>('ad-accounts')
    if (version !== requestVersion) return
    adAccounts.value = accounts
    if (!accounts.some(a => a.id === adAccount.value)) adAccount.value = accounts[0]?.id || ''
    if (!adAccount.value) return
    const result = await fetchItems<MetaCampaign>('ad-accounts/' + encodeURIComponent(adAccount.value) + '/campaigns')
    if (version !== requestVersion) return
    campaigns.value = result
    if (!result.some(c => c.id === campaign.value)) campaign.value = result[0]?.id || ''
    if (tab.value === 'ad' && campaign.value) {
      const result = await fetchItems<MetaAd>('campaigns/' + encodeURIComponent(campaign.value) + '/ads')
      if (version === requestVersion) ads.value = result
    }
  } catch (error) { if (version === requestVersion) targetError.value = errorText(error) }
  finally { if (version === requestVersion) targetLoading.value = false }
}
function openTargetPicker() {
  if (!selectedPage.value) return
  targetQuery.value = ''
  selectedOnly.value = false
  targetPickerOpen.value = true
  return loadTargets()
}
function changeTab(value: Tab) { tab.value = value; selectedOnly.value = false; targetQuery.value = ''; void loadTargets() }
function renderedContent(content: string, flow?: AutomationFlow | null) {
  const p = flow ? products.value.find(p => p.id === flow.productId) : selectedProduct.value
  if (!p) return content
  const values: Record<string, string> = { name: p.name, price: p.price, sale_price: String(p.salePrice ?? ''), cost: String(p.cost ?? ''), quantity: String(p.quantity ?? ''), currency: p.currency || '', description: p.description }
  return content.replace(/\{\{product\.(\w+)\}\}/g, (original, key: string) => values[key] ?? original)
}
async function activate() {
  if (saving.value || !ready.value || activeAccount.value?.id !== workspaceId) return
  saving.value = true; confirmation.value = null; notice.value = ''
  try {
    await reload()
    if (!ready.value || activeAccount.value?.id !== workspaceId) throw new Error(tr('ຂໍ້ມູນປ່ຽນແປງ ກະລຸນາກວດຄືນ', 'ข้อมูลเปลี่ยนแปลง กรุณาตรวจอีกครั้ง', 'Data changed. Review your selections.'))
    const { editingId, originalUpdatedAt, targets, ...fields } = draft.value
    if (editingId && originalUpdatedAt && existingFlow.value?.updatedAt !== originalUpdatedAt) throw new Error(tr('ກົດຖືກແກ້ໄຂຈາກບ່ອນອື່ນ ກວດຄືນກ່ອນ', 'กฎถูกแก้ไขจากที่อื่น กรุณาตรวจอีกครั้ง', 'The live rule changed since this draft was created. Reopen it to review.'))
    const body = { ...fields, name: fields.name.trim(), commentReplyText: fields.commentReplyText.trim(), targets: targets.map(({ type, value, name }) => ({ type, value, name })), targetScopes: Object.fromEntries(targets.filter(t => t.accountId).map(t => [keyOf(t), { accountId: t.accountId, campaignId: t.campaignId }])) }
    const url = '/api/proxy/api/v1/automations' + (editingId ? '/' + encodeURIComponent(editingId) : '')
    const result = await $fetch<AutomationFlow>(url, { method: editingId ? 'PUT' : 'POST', body })
    if (editingId && !result.isActive) {
      draft.value.originalUpdatedAt = result.updatedAt
      // Retain the saved rule ID if activation fails, so retry updates it rather than creating another.
      await $fetch(url + '/status', { method: 'PATCH', body: { isActive: true } })
    }
    view.value = 'list'; clearDraft(); await refreshFlows()
    report(tr('ເປີດໃຊ້ງານແລ້ວ', 'เปิดใช้งานแล้ว', 'Automation is active.'))
  } catch (error) { report(error instanceof Error && !('data' in error) ? error.message : errorText(error), 'error') }
  finally { saving.value = false }
}
async function changeStatus(flow: AutomationFlow, active: boolean) {
  if (busyId.value || !can('pages:connect')) return
  busyId.value = flow.id; confirmation.value = null
  try {
    if (active) {
      await reload()
      const fresh = flows.value.find(item => item.id === flow.id)
      if (!fresh || fresh.updatedAt !== flow.updatedAt) throw new Error(tr('ກົດນີ້ຖືກປ່ຽນແລ້ວ ກວດຄືນກ່ອນ', 'กฎนี้ถูกแก้ไขแล้ว กรุณาตรวจอีกครั้ง', 'This rule changed. Review it again.'))
      flow = fresh
      if (failed.value || !connectedPages.value.some(p => p.id === flow.pageId) || !products.value.some(p => p.id === flow.productId) || !validSet(sets.value.find(s => s.id === flow.replySetId)) || flow.targets.some(target => usedBy(target, flow.pageId, flow.id))) throw new Error(tr('ກວດເພຈ, ສິນຄ້າ, ຂໍ້ຄວາມ ແລະເປົ້າໝາຍກ່ອນ', 'ตรวจเพจ สินค้า ข้อความ และเป้าหมายก่อน', 'Review the page, product, reply set and conflicting targets first.'))
    }
    await $fetch('/api/proxy/api/v1/automations/' + encodeURIComponent(flow.id) + '/status', { method: 'PATCH', body: { isActive: active } })
    await refreshFlows()
    report(active ? tr('ເປີດໃຊ້ແລ້ວ', 'เปิดใช้งานแล้ว', 'Activated') : tr('ຢຸດຊົ່ວຄາວແລ້ວ', 'หยุดชั่วคราวแล้ว', 'Paused'))
  } catch (error) { report(errorText(error), 'error') }
  finally { busyId.value = '' }
}
async function deleteFlow(flow: AutomationFlow) {
  if (busyId.value || !can('pages:connect')) return
  busyId.value = flow.id; confirmation.value = null
  try {
    await $fetch('/api/proxy/api/v1/automations/' + encodeURIComponent(flow.id), { method: 'DELETE' })
    await refreshFlows(); report(tr('ລຶບແລ້ວ', 'ลบแล้ว', 'Deleted'))
  } catch (error) { report(errorText(error), 'error') }
  finally { busyId.value = '' }
}
function confirmAction() {
  const action = confirmation.value
  if (action?.kind === 'activate') void activate()
  else if (action?.kind === 'status' && action.flow) void changeStatus(action.flow, true)
  else if (action?.kind === 'delete' && action.flow) void deleteFlow(action.flow)
}
</script>

<template>
  <div class="automation-app" :class="{ 'automation-editing': view === 'edit', 'automation-list': view === 'list' }" :style="viewportStyle">
    <header v-if="view === 'edit'" class="titlebar desktop-editor-header">
      <div>
        <h1>{{ draft.editingId ? t('auto.editTitle') : t('auto.newTitle') }}</h1>
      </div>
      <v-btn variant="text" icon="mdi-close" :aria-label="t('common.close')" :disabled="saving" @click="saveDraft"/>
    </header>
    <template v-if="view === 'list'">
    <v-alert v-if="notice" :type="noticeType" variant="tonal" closable class="mb-3" @click:close="notice = ''">{{ notice }}</v-alert>
    <v-alert v-if="failed" type="error" variant="tonal" class="mb-3">{{ tr('ໂຫຼດຂໍ້ມູນບໍ່ສຳເລັດ', 'โหลดข้อมูลไม่สำเร็จ', 'Unable to load workspace data.') }} <v-btn variant="text" @click="reload">{{ t('common.retry') }}</v-btn></v-alert>

    </template>
    <template v-if="view === 'list'">
      <div class="list-tools">
        <div class="automation-masthead">
          <div class="automation-masthead-top">
            <h1>{{ t('auto.title') }}</h1>
            <v-btn v-if="can('pages:connect') && !savedDraft" class="list-create" color="primary" variant="flat" prepend-icon="mdi-plus" :disabled="pending || !!failed" @click="openEditor()">{{ tr('ສ້າງໃໝ່', 'สร้างใหม่', 'New rule') }}</v-btn>
          </div>
          <AppListFilterBar v-model:search="search" v-model:filter="filter" :search-label="t('auto.search')" default-filter="all" :options="[
            { value: 'all', label: tr('ທັງໝົດ', 'ทั้งหมด', 'All') },
            { value: 'active', label: t('common.active') },
            { value: 'paused', label: tr('ຢຸດຊົ່ວຄາວ', 'หยุดชั่วคราว', 'Paused') },
          ]"/>
        </div>
      </div>
      <div v-if="savedDraft && can('pages:connect')" class="draft-banner">
        <v-icon icon="mdi-file-document-edit-outline"/><div><strong>{{ savedDraft.name || tr('ຮ່າງໃໝ່', 'ร่างใหม่', 'Untitled draft') }}</strong><small>{{ tr('ຮ່າງຢູ່ໃນເຄື່ອງນີ້', 'ร่างในอุปกรณ์นี้', 'Draft on this device') }}</small></div>
        <v-btn variant="text" @click="resumeDraft">{{ t('common.edit') }}</v-btn><v-btn variant="text" @click="openEditor()">{{ tr('ໃໝ່', 'ใหม่', 'New') }}</v-btn><v-btn icon="mdi-close" variant="text" :aria-label="tr('ລຶບຮ່າງ', 'ลบร่าง', 'Discard draft')" @click="clearDraft"/>
      </div>
      <v-skeleton-loader v-if="pending" type="list-item-three-line, list-item-three-line"/>
      <div v-else-if="filteredFlows.length" class="rules">
        <article v-for="flow in filteredFlows" :key="flow.id" class="rule" :class="{ 'rule-live': flow.isActive }">
          <div class="rule-top">
            <button class="rule-name" :aria-expanded="can('pages:connect') ? undefined : expandedId === flow.id" :disabled="!!busyId" @click="expandedId = flow.id">
              <v-icon class="rule-channel" icon="mdi-bullhorn-outline" aria-hidden="true"/>
              <span class="rule-copy"><strong>{{ flow.name }}</strong>
              <span>{{ flow.targets.filter(target => target.type === 'campaign').map(shortTarget).join(' · ') || pageName(flow.pageId) }}</span></span>
            </button>
            <div class="rule-controls">
              <span class="campaign-state" :class="{ 'campaign-state-live': flow.isActive }"><span aria-hidden="true"></span>{{ flow.isActive ? t('common.active') : tr('ຢຸດ', 'หยุด', 'Paused') }}</span>
              <v-switch :model-value="flow.isActive" :aria-label="flow.name + ' ' + t('common.active')" color="success" hide-details density="compact" :disabled="!can('pages:connect') || !!busyId" @update:model-value="active => active ? confirmation = { kind: 'status', flow } : changeStatus(flow, false)"/>
              <v-menu>
                <template #activator="{ props }"><v-btn v-bind="props" icon="mdi-dots-vertical" variant="text" :aria-label="t('common.more')"/></template>
                <v-list>
                  <v-list-item :disabled="!can('pages:connect') || !!busyId" prepend-icon="mdi-pencil-outline" :title="t('common.edit')" @click="openEditor(flow)"/>
                  <v-list-item :disabled="!can('pages:connect') || !!busyId" prepend-icon="mdi-content-copy" :title="tr('ສຳເນົາ', 'ทำสำเนา', 'Duplicate')" @click="openEditor(flow, true)"/>
                  <v-list-item prepend-icon="mdi-eye-outline" :title="tr('ເບິ່ງຕົວຢ່າງ', 'ดูตัวอย่าง', 'Preview')" @click="previewFlow = flow; preview = true"/>
                  <v-list-item prepend-icon="mdi-chevron-down" :title="t('common.details')" @click="expandedId = expandedId === flow.id ? '' : flow.id"/>
                  <v-list-item :disabled="!can('pages:connect') || !!busyId" prepend-icon="mdi-delete-outline" :title="t('common.delete')" @click="confirmation = { kind: 'delete', flow }"/>
                </v-list>
              </v-menu>
            </div>
          </div>
          <v-dialog :model-value="expandedId === flow.id" class="pd-full-view" fullscreen scrollable @update:model-value="value => { if (!value) expandedId = '' }">
            <v-card>
              <v-card-title><v-btn icon="mdi-arrow-left" variant="text" :aria-label="t('common.back')" @click="expandedId = ''"/> {{ flow.name }}</v-card-title>
              <v-card-text>
                <section class="pd-detail-group">
                  <v-switch :model-value="flow.isActive" :label="t('common.active')" color="primary" hide-details :disabled="!can('pages:connect') || !!busyId" @update:model-value="active => active ? confirmation = {kind: 'status', flow} : changeStatus(flow, false)"/>
                  <div class="pd-detail-actions">
                    <v-btn color="primary" :disabled="!can('pages:connect') || !!busyId" prepend-icon="mdi-pencil-outline" @click="openEditor(flow)">{{ t('common.edit') }}</v-btn>
                    <v-btn variant="outlined" :disabled="!can('pages:connect') || !!busyId" prepend-icon="mdi-content-copy" @click="openEditor(flow, true)">{{ tr('ສຳເນົາ', 'ทำสำเนา', 'Duplicate') }}</v-btn>
                  </div>
                </section>
                <section class="pd-detail-group detail">
            <div class="detail-pair"><span>{{ t('auto.product') }}</span><strong>{{ productName(flow.productId) }}</strong></div>
            <div class="detail-pair"><span>{{ t('auto.replySet') }}</span><NuxtLink :to="'/replies/' + flow.replySetId">{{ setName(flow.replySetId) }}</NuxtLink></div>
            <div class="detail-pair"><span>{{ t('auto.cooldown') }}</span><strong>{{ flow.cooldownSeconds }}s · {{ flow.firstMessageOnly ? t('auto.firstOnly') : t('auto.everyMatch') }}</strong></div>
            <div v-for="target in flow.targets" :key="keyOf(target)" class="detail-target"><span>{{ targetLabel(target.type) }}</span><strong>{{ shortTarget(target) }}</strong></div>
                </section>
              </v-card-text>
            </v-card>
          </v-dialog>
        </article>
      </div>
      <div v-else-if="!failed" class="empty-content"><v-icon icon="mdi-robot-outline" size="32"/><h2>{{ flows.length ? tr('ບໍ່ພົບກົດ', 'ไม่พบกฎ', 'No matching rules') : t('auto.empty') }}</h2><v-btn v-if="flows.length" variant="text" @click="search = ''; filter = 'all'">{{ tr('ລ້າງຕົວກອງ', 'ล้างตัวกรอง', 'Clear filters') }}</v-btn></div>
    </template>

    <template v-else>
      <header class="mobile-editor-header">
        <v-btn icon="mdi-arrow-left" variant="text" :aria-label="t('common.back')" :disabled="saving" @click="step === 3 ? navigateStep(1) : saveDraft()"/>
        <h1>{{ step === 3 ? stepLabels[2] : (draft.editingId ? t('auto.editTitle') : t('auto.newTitle')) }}</h1>
      </header>
      <div ref="editorBody" class="editor-body">
    <v-alert v-if="notice" :type="noticeType" variant="tonal" closable class="mb-3" @click:close="notice = ''">{{ notice }}</v-alert>
    <v-alert v-if="failed" type="error" variant="tonal" class="mb-3">{{ tr('ໂຫຼດຂໍ້ມູນບໍ່ສຳເລັດ', 'โหลดข้อมูลไม่สำเร็จ', 'Unable to load workspace data.') }} <v-btn variant="text" @click="reload">{{ t('common.retry') }}</v-btn></v-alert>

      <section class="editor-section">
        <div v-if="step !== 3" class="surface setup-panel">
          <h2>{{ stepLabels[0] }}</h2>
          <button class="select-row" :class="{ 'next-field': nextField === 'page' }" @click="openPicker('page')"><v-icon icon="mdi-web"/><span><small>{{ t('auto.page') }}</small><strong>{{ selectedPage?.name || (draft.pageId ? pageName(draft.pageId) + ' · ' + tr('ຕ້ອງເຊື່ອມໃໝ່', 'ต้องเชื่อมใหม่', 'Reconnect required') : tr('ເລືອກເພຈ', 'เลือกเพจ', 'Select a page')) }}</strong></span><v-icon :icon="selectedPage ? 'mdi-check-circle' : 'mdi-chevron-right'" :color="selectedPage ? 'success' : undefined" aria-hidden="true"/></button>
          <p v-if="!connectedPages.length" class="help"><NuxtLink to="/meta-pages">{{ tr('ເຊື່ອມເພຈກ່ອນ', 'เชื่อมเพจก่อน', 'Connect a Facebook Page first') }}</NuxtLink></p>
        <div class="target-summary">
          <button class="select-row target-entry" :disabled="!selectedPage" aria-haspopup="dialog" :class="{ 'next-field': nextField === 'target' }" @click="openTargetPicker">
            <v-icon icon="mdi-bullseye-arrow"/>
            <span><strong>{{ tr('ເລືອກແຄມເປນ', 'เลือกแคมเปญ', 'Choose campaigns') }}</strong><small v-if="linkedCampaign">{{ shortTarget(linkedCampaign) }}</small><small>{{ draft.targets.length }} {{ tr('ເລືອກແລ້ວ', 'เลือกแล้ว', 'selected') }}</small></span>
            <v-icon icon="mdi-chevron-right"/>
          </button>
          <p v-if="conflicts.length || overlap" class="help" role="alert">{{ tr('ກວດເບິ່ງເປົ້າໝາຍທີ່ຊ້ຳກັນ', 'ตรวจเป้าหมายที่ซ้ำกัน', 'Review conflicting targets') }}</p>
        </div>
          <v-text-field v-model="draft.name" :label="t('auto.name')" variant="outlined" maxlength="120" hide-details="auto"/>
        </div>
        <div class="surface">
          <div class="section-head"><h2>{{ step === 3 ? stepLabels[0] : stepLabels[1] }}</h2><v-btn v-if="step === 3" variant="text" :disabled="saving" @click="navigateStep(1)">{{ t('common.edit') }}</v-btn></div>
          <template v-if="step === 3"><div class="detail-pair"><span>{{ t('auto.name') }}</span><strong>{{ draft.name }}</strong></div><div class="detail-pair"><span>{{ t('auto.page') }}</span><strong>{{ selectedPage?.name || draft.pageId }}</strong></div><div v-for="target in draft.targets" :key="keyOf(target)" class="detail-target"><span>{{ targetLabel(target.type) }}</span><strong>{{ shortTarget(target) }}</strong></div><div class="detail-pair"><span>{{ tr('ການສົ່ງ', 'การส่ง', 'Delivery') }}</span><strong>{{ draft.firstMessageOnly ? t('auto.firstOnly') : t('auto.everyMatch') }} · {{ draft.cooldownSeconds }}s</strong></div></template>
          <template v-else>
            <button class="select-row" :class="{ 'next-field': nextField === 'product' }" @click="openPicker('product')"><v-icon icon="mdi-package-variant-closed"/><span><small>{{ t('auto.product') }}</small><strong>{{ selectedProduct?.name || tr('ເລືອກສິນຄ້າ', 'เลือกสินค้า', 'Select product') }}</strong></span><v-icon :icon="selectedProduct ? 'mdi-check-circle' : 'mdi-chevron-right'" :color="selectedProduct ? 'success' : undefined" aria-hidden="true"/></button>
            <button class="select-row" :class="{ 'next-field': nextField === 'reply' }" @click="openPicker('set')"><v-icon icon="mdi-message-text-outline"/><span><small>{{ t('auto.replySet') }}</small><strong>{{ selectedSet?.name || tr('ເລືອກຊຸດຂໍ້ຄວາມ', 'เลือกชุดข้อความ', 'Select reply set') }}</strong></span><v-icon :icon="validSet(selectedSet) ? 'mdi-check-circle' : 'mdi-chevron-right'" :color="validSet(selectedSet) ? 'success' : undefined" aria-hidden="true"/></button>
            <p v-if="!validSet(selectedSet)" class="help">{{ tr('ເລືອກຊຸດທີ່ມີຂໍ້ຄວາມໃຊ້ງານໄດ້', 'เลือกชุดที่มีข้อความพร้อมใช้งาน', 'Choose a reply set with valid enabled messages.') }} <NuxtLink to="/replies">{{ t('nav.replies') }}</NuxtLink></p>
            <details class="advanced"><summary>{{ tr('ຕອບຄອມເມັນສາທາລະນະ', 'ตอบคอมเมนต์สาธารณะ', 'Public comment reply') }}</summary>
            <v-textarea v-model="draft.commentReplyText" :label="tr('ຂໍ້ຄວາມຕອບ', 'ข้อความตอบกลับ', 'Comment text')" :hint="tr('ປະວ່າງເພື່ອໃຊ້ຂໍ້ຄວາມມາດຕະຖານ', 'เว้นว่างเพื่อใช้ข้อความมาตรฐาน', 'Blank uses the default reply.')" persistent-hint variant="outlined" rows="2"/></details>
            <details class="advanced"><summary>{{ tr('ຕັ້ງຄ່າຂັ້ນສູງ', 'ตั้งค่าขั้นสูง', 'Advanced settings') }}</summary><v-switch v-model="draft.firstMessageOnly" color="primary" :label="t('auto.firstLabel')" hide-details/><v-text-field v-model.number="draft.cooldownSeconds" type="number" min="0" max="86400" :label="t('auto.cooldown')" :hint="t('auto.cooldownHelp')" persistent-hint variant="outlined"/></details>
          </template>
        </div>
        <section v-if="step === 3" class="surface preview-surface">
          <div class="section-head"><h2>{{ tr('ຂໍ້ຄວາມສ່ວນຕົວ', 'ข้อความส่วนตัว', 'Private message sequence') }}</h2><v-btn v-if="step === 3" variant="text" :disabled="saving" @click="navigateStep(1)">{{ t('common.edit') }}</v-btn></div>
          <strong v-if="step === 3">{{ productName(draft.productId) }} · {{ setName(draft.replySetId) }}</strong>
          <div class="public-preview"><small>{{ tr('ຄອມເມັນສາທາລະນະ', 'คอมเมนต์สาธารณะ', 'Public comment') }}</small><p>{{ draft.commentReplyText || tr('ຂໍ້ຄວາມມາດຕະຖານຂອງລະບົບ', 'ข้อความมาตรฐานของระบบ', 'Default comment reply') }}</p></div>
          <div v-if="messages.length" class="message-sequence">
            <article v-for="(message, index) in messages" :key="message.id || index" class="message-preview"><small><v-icon :icon="mediaIcon(message.type)" size="16"/> {{ index + 1 }} · {{ mediaLabel(message.type) }}</small><p v-if="message.type === 'text'">{{ renderedContent(message.content) }}</p><img v-else-if="message.type === 'image'" :src="message.content" :alt="mediaLabel(message.type)"/><video v-else-if="message.type === 'video'" :src="message.content" controls preload="none" playsinline/><audio v-else-if="message.type === 'audio'" :src="message.content" controls preload="none"/></article>
          </div>
          <v-alert v-if="step === 3 && !ready" type="warning" variant="tonal">{{ tr('ກວດຂໍ້ມູນໃຫ້ຄົບກ່ອນເປີດໃຊ້', 'ตรวจข้อมูลให้ครบก่อนเปิดใช้', 'Resolve missing or conflicting selections before activation.') }}</v-alert>
          <v-btn v-if="step === 3" variant="outlined" prepend-icon="mdi-eye-outline" @click="previewFlow = null; preview = true">{{ tr('ທົດສອບຕົວຢ່າງ', 'ทดสอบตัวอย่าง', 'Test preview') }}</v-btn>
        </section>
      </section>
      </div>
      <footer class="editor-actions">
        <v-btn class="desktop-editor-back" variant="text" :disabled="saving" @click="step === 3 ? navigateStep(1) : saveDraft()">{{ step > 1 ? t('common.back') : tr('ອອກ', 'ออก', 'Exit') }}</v-btn>
        <v-btn variant="outlined" :disabled="saving" @click="saveDraft">{{ tr('ບັນທຶກຮ່າງ', 'บันทึกร่าง', 'Save draft') }}</v-btn>
        <v-btn v-if="step < 3" color="primary" variant="flat" :disabled="!ready" @click="navigateStep(3)">{{ tr('ກວດຄືນ', 'ตรวจสอบ', 'Review') }} <v-icon icon="mdi-arrow-right" end/></v-btn>
        <v-btn v-else color="primary" variant="flat" :loading="saving" :disabled="!ready" @click="confirmation = { kind: 'activate' }">{{ tr('ເປີດໃຊ້', 'เปิดใช้งาน', 'Activate') }}</v-btn>
      </footer>
    </template>

    <v-dialog v-model="targetPickerOpen" class="target-picker-dialog" :style="viewportStyle" max-width="640" scrollable :aria-label="t('common.targets')">
      <v-card class="target-picker-card">
        <v-card-title class="dialog-head">
          <v-btn icon="mdi-arrow-left" variant="text" :aria-label="t('common.back')" @click="targetPickerOpen = false"/>
          <span>{{ t('common.targets') }}</span>
        </v-card-title>
        <v-card-text class="surface targets-panel">
          <div class="target-picker-filter"><button class="count-button" :class="{ chosen: selectedOnly }" :aria-pressed="selectedOnly" @click="selectedOnly = !selectedOnly; targetQuery = ''">{{ draft.targets.length }} {{ tr('ເລືອກແລ້ວ', 'เลือกแล้ว', 'selected') }} <v-icon :icon="selectedOnly ? 'mdi-close' : 'mdi-chevron-down'" size="17"/></button></div>
          <div v-if="!selectedOnly" class="segments targets-tabs">
            <button v-for="type in (['campaign','ad','post'] as const)" :key="type" :class="{ chosen: tab === type }" :aria-pressed="tab === type" @click="changeTab(type)">{{ targetLabel(type) }} <small v-if="draft.targets.some(t => t.type === type)">{{ draft.targets.filter(t => t.type === type).length }}</small></button>
          </div>
          <p v-if="tab === 'campaign' && !selectedOnly" class="help">{{ tr('ແຄມເປນຄອບຄຸມທຸກໂຄສະນາປັດຈຸບັນ ແລະໃໝ່ພາຍໃນແຄມເປນ', 'แคมเปญครอบคลุมโฆษณาปัจจุบันและใหม่ทั้งหมดในแคมเปญ', 'Campaigns cover current and future ads in that campaign.') }}</p>
          <template v-if="!selectedOnly && tab !== 'post'"><v-autocomplete v-model="adAccount" :items="adAccounts" item-title="name" item-value="id" :label="t('auto.adAccount')" variant="outlined" hide-details @update:model-value="loadTargets"/><v-autocomplete v-if="tab === 'ad'" v-model="campaign" :items="campaigns" item-title="name" item-value="id" :label="targetLabel('campaign')" variant="outlined" hide-details @update:model-value="loadTargets"/></template>
          <v-text-field v-model="targetQuery" :label="tr('ຄົ້ນຫາເປົ້າໝາຍ', 'ค้นหาเป้าหมาย', 'Search targets')" prepend-inner-icon="mdi-magnify" variant="outlined" density="comfortable" hide-details clearable/>
          <v-alert v-if="conflicts.length || overlap" type="warning" variant="tonal">{{ tr('ມີເປົ້າໝາຍຊ້ຳ ຫຼືໂຄສະນາຢູ່ໃນແຄມເປນທີ່ເລືອກແລ້ວ', 'มีเป้าหมายซ้ำหรือโฆษณาอยู่ในแคมเปญที่เลือกแล้ว', 'Conflicting targets or an ad inside a selected campaign. Remove the overlap.') }}</v-alert>
          <div v-if="!selectedOnly && targetLoading" class="loading-row"><v-progress-circular indeterminate size="24" color="primary"/></div>
          <v-alert v-else-if="!selectedOnly && targetError" type="error" variant="tonal">{{ targetError }}<v-btn variant="text" @click="loadTargets">{{ t('common.retry') }}</v-btn></v-alert>
          <div v-else-if="visibleChoices.length" class="target-list">
            <button v-for="item in visibleChoices" :key="keyOf(item)" class="target-row" :class="{ picked: selectedKeys.has(keyOf(item)) }" role="checkbox" :aria-checked="selectedKeys.has(keyOf(item))" :disabled="!selectedKeys.has(keyOf(item)) && !!usedBy(item)" @click="toggleTarget(item)">
              <div class="thumb"><img v-if="item.image" :src="item.image" alt="" loading="lazy"/><v-icon v-else :icon="item.type === 'post' ? 'mdi-post-outline' : 'mdi-bullhorn-outline'"/></div>
              <div class="target-copy"><strong>{{ shortTarget(item) }}</strong><small>{{ targetLabel(item.type) }}{{ usedBy(item) || item.status ? ' · ' + (usedBy(item) ? t('auto.alreadyUsed') : item.status) : '' }}</small><small v-if="item.type !== 'post'" class="target-id">…{{ item.value.slice(-8) }}</small></div>
              <v-icon :icon="selectedKeys.has(keyOf(item)) ? 'mdi-checkbox-marked' : 'mdi-checkbox-blank-outline'" :color="selectedKeys.has(keyOf(item)) ? 'primary' : undefined"/>
            </button>
          </div>
          <p v-else class="help">{{ selectedOnly ? tr('ຍັງບໍ່ເລືອກເປົ້າໝາຍ', 'ยังไม่ได้เลือกเป้าหมาย', 'No selected targets') : tr('ບໍ່ພົບເປົ້າໝາຍ', 'ไม่พบเป้าหมาย', 'No targets found') }}</p>
        </v-card-text>
        <v-card-actions class="target-picker-footer">
          <v-btn color="primary" variant="flat" @click="targetPickerOpen = false">{{ tr('ສຳເລັດ', 'เสร็จ', 'Done') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <v-dialog :model-value="!!picker" class="auto-picker" max-width="520" scrollable @update:model-value="value => { if (!value) picker = null }">
      <v-card><v-card-title class="dialog-head">{{ picker === 'page' ? t('auto.page') : picker === 'product' ? t('auto.product') : t('auto.replySet') }}<v-btn icon="mdi-close" variant="text" :aria-label="t('common.close')" @click="picker = null"/></v-card-title><v-card-text class="picker-field"><v-text-field v-model="pickerSearch" :label="tr('ຄົ້ນຫາ', 'ค้นหา', 'Search')" prepend-inner-icon="mdi-magnify" variant="outlined" hide-details class="mb-3"/>
      <button v-for="item in pickerItems" :key="item.id" class="picker-row" :disabled="item.disabled" @click="pick(item.id)"><div class="thumb"><img v-if="item.image" :src="item.image" :alt="item.name"/><v-icon v-else icon="mdi-check-circle-outline"/></div><span><strong>{{ item.name }}</strong><small>{{ item.disabled ? tr('ຂໍ້ຄວາມບໍ່ພ້ອມ', 'ข้อความไม่พร้อม', 'Invalid messages') : item.detail }}</small></span><v-icon icon="mdi-chevron-right"/></button><p v-if="!pickerItems.length" class="help">{{ tr('ບໍ່ພົບລາຍການ', 'ไม่พบรายการ', 'No results') }}</p></v-card-text></v-card>
    </v-dialog>
    <v-dialog :model-value="!!confirmation" max-width="420" @update:model-value="value => { if (!value) confirmation = null }"><v-card><v-card-title class="text-wrap">{{ confirmation?.kind === 'delete' ? t('common.delete') : tr('ຢືນຢັນເປີດໃຊ້', 'ยืนยันเปิดใช้งาน', 'Confirm activation') }}</v-card-title><v-card-text>{{ confirmation?.flow?.name || draft.name }}<p>{{ confirmation?.kind === 'delete' ? tr('ລຶບກົດນີ້ ແລະເປົ້າໝາຍທັງໝົດ?', 'ลบกฎนี้และเป้าหมายทั้งหมด?', 'Delete this rule and all its targets?') : tr('ກົດນີ້ຈະຕອບລູກຄ້າຈິງເມື່ອກົງເງື່ອນໄຂ', 'กฎนี้จะตอบลูกค้าจริงเมื่อเข้าเงื่อนไข', 'This rule will reply to real customers when a target matches.') }}</p></v-card-text><v-card-actions><v-btn variant="text" @click="confirmation = null">{{ t('common.cancel') }}</v-btn><v-spacer/><v-btn :color="confirmation?.kind === 'delete' ? 'error' : 'primary'" variant="flat" @click="confirmAction">{{ confirmation?.kind === 'delete' ? t('common.delete') : tr('ເປີດໃຊ້', 'เปิดใช้งาน', 'Activate') }}</v-btn></v-card-actions></v-card></v-dialog>
    <v-dialog v-model="preview" max-width="460" scrollable><v-card><v-card-title class="dialog-head">{{ tr('ທົດສອບຕົວຢ່າງ', 'ทดสอบตัวอย่าง', 'Test preview') }}<v-btn icon="mdi-close" variant="text" :aria-label="t('common.close')" @click="preview = false"/></v-card-title><v-card-text><v-alert type="info" variant="tonal" class="mb-3">{{ tr('ສະແດງຕົວຢ່າງໃນເຄື່ອງ ບໍ່ສົ່ງຂໍ້ຄວາມ', 'ตัวอย่างในเครื่อง ไม่มีการส่งข้อความ', 'Local simulation; no messages are sent.') }}</v-alert><div class="public-preview mb-3"><small>{{ tr('ຄອມເມັນສາທາລະນະ', 'คอมเมนต์สาธารณะ', 'Public comment') }}</small><p>{{ (previewFlow ? previewFlow.commentReplyText : draft.commentReplyText) || tr('ຂໍ້ຄວາມມາດຕະຖານຂອງລະບົບ', 'ข้อความมาตรฐานของระบบ', 'Default comment reply') }}</p></div><div class="message-sequence"><article v-for="(message, index) in testMessages" :key="message.id || index" class="message-preview"><small>{{ index + 1 }} · {{ mediaLabel(message.type) }}</small><p v-if="message.type === 'text'">{{ renderedContent(message.content, previewFlow) }}</p><img v-else-if="message.type === 'image'" :src="message.content" :alt="mediaLabel(message.type)"/><video v-else-if="message.type === 'video'" :src="message.content" controls preload="none" playsinline/><audio v-else-if="message.type === 'audio'" :src="message.content" controls preload="none"/></article></div></v-card-text></v-card></v-dialog>
  </div>
</template>

<style scoped>
.automation-app{max-width:1100px;margin:auto;min-width:0;color:var(--color-text)}
.titlebar,.section-head,.dialog-head{display:flex;align-items:center;justify-content:space-between;gap:12px;min-width:0}
.titlebar{margin:4px 0 18px}.titlebar h1{font-size:clamp(21px,4vw,30px);margin:0;overflow-wrap:anywhere}.titlebar p{margin:5px 0 0;color:var(--color-text-secondary);font-size:13px}.titlebar>div{min-width:0}
.list-tools{display:grid;gap:12px;margin-bottom:14px;grid-template-columns:minmax(0,1fr) auto;align-items:center}
.segments{display:flex;gap:4px;padding:4px;border:1px solid var(--color-border);border-radius:12px;background:var(--color-surface);min-width:0}
.segments button,.count-button{border:0;background:transparent;font:inherit;font-size:13px;border-radius:8px;min-height:44px;padding:6px 12px;color:var(--color-text-secondary);cursor:pointer;flex:1;min-width:0;overflow-wrap:anywhere}
.segments button.chosen,.count-button.chosen{background:var(--color-primary-soft);color:var(--color-primary);font-weight:700}
.rules,.target-list,.message-sequence{display:grid;gap:8px;min-width:0}.rule,.surface,.draft-banner{background:var(--color-surface);border:1px solid var(--color-border);border-radius:14px;min-width:0}
.rule-top{display:flex;align-items:center;gap:8px;padding:12px 14px;min-width:0}.rule-name{border:0;background:transparent;min-width:0;flex:1;display:grid;text-align:start;gap:5px;cursor:pointer;color:inherit;font:inherit;padding:4px 0;overflow-wrap:anywhere;min-height:44px}.rule-name strong{font-size:15px}.rule-name span,.rule-name small{font-size:12px;color:var(--color-text-secondary)}.rule-controls{display:flex;align-items:center;gap:4px;flex:none}.status{font-size:12px;color:var(--color-text-secondary);white-space:nowrap}.status.active{color:var(--color-success);font-weight:700}
.detail{padding:12px 14px;border-top:1px solid var(--color-border);display:grid;gap:10px}.detail-pair,.detail-target{display:grid;grid-template-columns:minmax(82px,1fr) minmax(0,2fr);gap:10px;align-items:start;font-size:13px}.detail-pair span,.detail-target span{color:var(--color-text-secondary)}.detail-pair strong,.detail-target strong,.detail-pair a{overflow-wrap:anywhere;min-width:0}.detail-target strong{font-weight:500}
.draft-banner{display:flex;gap:8px;align-items:center;padding:12px;margin-bottom:12px}.draft-banner>div{display:grid;min-width:0;flex:1;overflow-wrap:anywhere}.draft-banner small,.help{font-size:13px;color:var(--color-text-secondary);overflow-wrap:anywhere}.help{margin:4px 0;line-height:1.6}
.empty-content{padding:24px;text-align:center;color:var(--color-text-secondary);display:grid;justify-items:center;gap:10px}.empty-content h2{font-size:18px}
.editor-section{display:grid;grid-template-columns:minmax(0, .85fr) minmax(0,1.15fr);gap:14px;align-items:start}.surface{padding:16px;display:grid;gap:12px}.surface h2,.surface h3{font-size:17px;margin:0;overflow-wrap:anywhere}.surface h3{font-size:15px}
.select-row,.picker-row{display:flex;align-items:center;gap:10px;min-height:60px;border:1px solid var(--color-border);border-radius:10px;background:var(--color-surface);padding:10px;text-align:start;color:inherit;font:inherit;width:100%;min-width:0;cursor:pointer}.select-row>span,.picker-row>span{display:grid;flex:1;min-width:0;overflow-wrap:anywhere;gap:3px}.select-row small,.picker-row small{font-size:12px;color:var(--color-text-secondary)}.picker-row{margin-bottom:8px}.picker-row:disabled{opacity:.55;cursor:not-allowed}
.trigger-info{display:flex;align-items:start;gap:10px;padding:12px;border-radius:10px;background:var(--color-primary-soft);font-size:13px}.trigger-info>div{display:grid;gap:4px;min-width:0}.trigger-info small{color:var(--color-text-secondary)}
.count-button{flex:0 0 auto;color:var(--color-primary);background:var(--color-primary-soft);display:flex;align-items:center;gap:4px}
.target-row{display:flex;align-items:center;gap:10px;width:100%;min-height:68px;padding:9px;border:1px solid var(--color-border);border-radius:11px;background:var(--color-surface);color:inherit;text-align:start;font:inherit;min-width:0;cursor:pointer}.target-row.picked{border-color:var(--color-primary);background:var(--color-primary-soft)}.target-row:disabled{opacity:.55;cursor:not-allowed}.thumb{width:48px;height:48px;flex:none;display:grid;place-items:center;border-radius:9px;overflow:hidden;background:var(--color-surface-soft);color:var(--color-text-secondary)}.thumb img{width:100%;height:100%;object-fit:cover}.target-copy{display:grid;gap:4px;flex:1;min-width:0;overflow-wrap:anywhere}.target-copy strong{font-size:13px;line-height:1.45;display:-webkit-box;-webkit-line-clamp:3;-webkit-box-orient:vertical;overflow:hidden}.target-copy small{font-size:12px;color:var(--color-text-secondary);overflow-wrap:anywhere}.target-row>.v-icon{flex:none}.loading-row{display:grid;place-items:center;padding:24px}
.advanced{border-top:1px solid var(--color-border);padding-top:6px}.advanced summary{min-height:44px;cursor:pointer;display:list-item;font-weight:600;padding:12px 0}
.public-preview{padding:12px;border:1px solid var(--color-border);border-radius:10px;overflow-wrap:anywhere}.public-preview small,.message-preview small{color:var(--color-text-secondary);font-size:12px}.public-preview p,.message-preview p{margin:6px 0 0;white-space:pre-wrap;overflow-wrap:anywhere}
.message-preview{padding:12px;border-radius:12px;background:var(--color-primary-soft);max-width:100%;min-width:0}.message-preview small{display:flex;align-items:center;gap:5px}.message-preview img,.message-preview video{display:block;max-width:100%;max-height:280px;border-radius:8px;margin-top:8px}.message-preview audio{width:100%;max-width:100%;margin-top:8px}
.editor-actions{flex-wrap:wrap;position:sticky;bottom:12px;z-index:5;display:flex;align-items:center;justify-content:flex-end;gap:8px;padding:10px;margin-top:14px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:14px}.automation-app :deep(.v-btn){min-height:44px}.automation-app :deep(.v-btn--icon){min-width:44px}.automation-app :deep(.v-input){min-width:0}.dialog-head{white-space:normal}
@media(max-width:800px){.editor-section{grid-template-columns:minmax(0,1fr)}.list-tools{grid-template-columns:minmax(0,1fr)}}
@media(max-width:640px){.titlebar{align-items:flex-start;flex-wrap:wrap}.titlebar h1{font-size:22px}.titlebar .v-btn{width:100%}.titlebar .v-btn--icon{width:44px}.rule-top{padding:10px;align-items:start}.rule-controls{display:grid;grid-template-columns:auto auto;justify-items:center;gap:0}.status{grid-column:1/-1;font-size:11px}.rule-controls :deep(.v-switch){min-width:48px}.rule-controls :deep(.v-btn){min-width:44px}.rule-name strong{font-size:14px}.surface{padding:12px}.editor-actions{bottom:calc(74px + env(safe-area-inset-bottom));gap:5px;padding:8px;justify-content:stretch}.editor-actions :deep(.v-btn){flex:1;min-width:0;padding-inline:6px;font-size:12px}.editor-actions :deep(.v-btn__content){white-space:normal;text-align:center}.editor-actions :deep(.v-btn__append){display:none}.detail-pair,.detail-target{grid-template-columns:80px minmax(0,1fr)}.draft-banner{flex-wrap:wrap}.target-row{gap:8px}.thumb{width:42px;height:42px}}

.mobile-editor-header { display: none; }
.editor-body :deep(.v-field__input),
.target-picker-card :deep(.v-field__input),
.picker-field :deep(.v-field__input) {
  border: 0;
  border-radius: 0;
  background: transparent;
}
.target-summary { min-width: 0; }

.target-entry:disabled { opacity: .55; cursor: default; }
.target-picker-card .dialog-head { justify-content: flex-start; padding: 8px; }
.target-picker-card .targets-panel { border: 0; border-radius: 0; align-content: start; }
.target-picker-filter { display: flex; justify-content: flex-end; }
.target-picker-footer { justify-content: flex-end; padding-inline: 16px; }
.target-picker-card :deep(.v-btn) { min-height: 44px; }
.target-picker-card :deep(.v-btn--icon) { min-width: 44px; }
.target-id { font-variant-numeric: tabular-nums; }
@media (max-width: 640px) {
  .automation-editing { display: grid; grid-template-rows: auto minmax(0, 1fr) auto; height: var(--editor-height, 100dvh); background: var(--color-surface); }
  .automation-editing .desktop-editor-header,
  .automation-editing .desktop-editor-back { display: none; }
  .mobile-editor-header { display: grid; grid-template-columns: 44px minmax(0, 1fr); align-items: center; gap: 8px; padding: max(8px, env(safe-area-inset-top)) 12px 8px; border-bottom: 1px solid var(--color-border); }
  .mobile-editor-header h1 { font-size: 16px; margin: 0; overflow-wrap: anywhere; }
  .editor-body { min-height: 0; overflow-y: auto; overscroll-behavior: contain; padding: 16px; }
  .editor-section { gap: 24px; }
  .editor-section .surface + .surface { border-top: 1px solid var(--color-border); padding-top: 16px; }
  .editor-section .surface, .editor-section .trigger-info { border: 0; border-radius: 0; padding: 0; background: transparent; }
  .editor-section .select-row { border: 0; border-bottom: 1px solid var(--color-border); border-radius: 0; padding-inline: 0; }
  .automation-editing .editor-actions { position: static; margin: 0; border: 0; border-top: 1px solid var(--color-border); border-radius: 0; padding: 8px 16px max(8px, env(safe-area-inset-bottom)); }
  .target-picker-card .target-row { border: 0; border-bottom: 1px solid var(--color-border); border-radius: 0; }
  .target-picker-card .target-list { gap: 0; }
}
.editor-section .select-row.next-field {
  background: var(--color-primary-soft);
  border: 1px solid var(--color-primary);
  border-radius: 10px;
  padding-inline: 12px;
}


.automation-list .list-tools { grid-template-columns: minmax(0, 1fr); gap: 8px; }
.automation-masthead {
  display: grid;
  gap: 14px;
  padding: 8px 0 4px;
  color: var(--color-text);
}
.automation-masthead-top { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
.automation-masthead h1 { margin: 0; font-size: clamp(17px, 4.8vw, 24px); line-height: 1.35; }
.list-create { flex-shrink: 0; }
.list-tools :deep(.v-field__input) { border: 0; border-radius: 0; background: transparent; }
.automation-list .rules { gap: 12px; grid-template-columns: repeat(auto-fit, minmax(min(100%, 320px), 1fr)); }
.automation-list .rule { border-radius: 14px; overflow: clip; border-color: var(--color-border); }
.automation-list .rule-top { display: grid; grid-template-columns: minmax(0, 1fr); gap: 0; padding: 0; }
.automation-list .rule-controls { display: flex; align-items: center; gap: 4px; padding: 0 8px 0 14px; border-top: 1px solid var(--color-border); }
.campaign-state { display: inline-flex; align-items: center; gap: 6px; margin-inline-end: auto; color: var(--color-text-secondary); font-size: 12px; }
.campaign-state > span { width: 7px; height: 7px; border-radius: 50%; background: currentColor; }
.campaign-state-live { color: var(--color-success); }
.automation-list .rule-name { display: flex; align-items: center; gap: 12px; padding: 12px 14px; }
.automation-list .rule-channel { width: 46px; height: 46px; flex: none; border-radius: 12px; background: var(--color-surface-soft); color: var(--color-text-secondary); font-size: 18px; }
.automation-list .rule-live .rule-channel { background: var(--color-primary-soft); color: var(--color-primary); }
.automation-list .rule-copy { display: grid; min-width: 0; gap: 3px; }
.automation-list .rule-copy > span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
@media (max-width: 640px) {
  .automation-masthead { padding: 4px 0; }
  .list-create { padding-inline: 10px; font-size: 12px; }
}

</style>
<style>
@media(max-width:640px){.auto-picker.v-dialog>.v-overlay__content{align-self:flex-end;margin:0!important;width:100%!important;max-width:100%!important;max-height:calc(85dvh - env(safe-area-inset-top))}.auto-picker.v-dialog .v-card{border-radius:20px 20px 0 0!important;padding-bottom:env(safe-area-inset-bottom)}}
</style>

<style>
@media (max-width: 640px) {
  .target-picker-dialog.v-dialog > .v-overlay__content {
    width: 100%; max-width: 100% !important; margin: 0;
    height: var(--editor-height, 100dvh); max-height: var(--editor-height, 100dvh);
    align-self: flex-start;
  }
  .target-picker-dialog .target-picker-card { height: 100%; border-radius: 0 !important; padding-top: env(safe-area-inset-top); }
  .target-picker-dialog .target-picker-footer { padding-bottom: max(8px, env(safe-area-inset-bottom)); }
}
</style>
