<script setup lang="ts">
import {onBeforeRouteLeave,onBeforeRouteUpdate} from 'vue-router'
import {detailHistoryMarker,detailHistoryBack} from '~/config/navigation'
import {formatPlainProductPrice} from "~/utils/product-price-text"
import type { AutomationFlow, AutomationTarget, ItemsResponse, MetaAd, MetaAdAccount, MetaCampaign, MetaPage, MetaPost, Product, ReplySet } from '~/types/automation'

definePageMeta({ middleware: 'auth' })
const { can, user, activeAccount } = useAuth()
const route=useRoute()
const router=useRouter()
const { t, l } = useLocale()
const tr = (lo: string, th: string, en: string) => l({ lo, th, en })
if (!can('pages:read')) throw createError({ statusCode: 403, statusMessage: 'Access denied' })

const [
  { data: pageData, pending: pagePending, error: pageError, refresh: refreshPages },
  { data: productData, pending: productPending, error: productError, refresh: refreshProducts },
  { data: setData, pending: setPending, error: setError, refresh: refreshSets },
  { data: flowData, pending: flowPending, error: flowError, refresh: refreshFlows },
] = await Promise.all([
  useApi<ItemsResponse<MetaPage & { category?: string; tokenReady?: boolean; pictureUrl?: string }>>('/proxy/api/v1/meta/pages?source=saved'),
  useApi<ItemsResponse<Product>>('/proxy/api/v1/products'),
  useApi<ReplySet[]>('/proxy/api/v1/replies'),
  useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations'),
])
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
const mediaTypes = (set?: ReplySet) => [...new Set(enabledMessages(set).map(item => item.type))]
const mediaLabel = (type: string) => ({ text: tr('ຂໍ້ຄວາມ', 'ข้อความ', 'Text'), image: tr('ຮູບ', 'รูปภาพ', 'Image'), video: tr('ວິດີໂອ', 'วิดีโอ', 'Video'), audio: tr('ສຽງ', 'เสียง', 'Voice') })[type] || type
const mediaIcon = (type: string) => ({ text: 'mdi-text', image: 'mdi-image-outline', video: 'mdi-video-outline', audio: 'mdi-microphone-outline' })[type] || 'mdi-message-outline'
const displayStatus = (value: string) => ({ ACTIVE: t('common.active'), PAUSED: tr('ຢຸດ', 'หยุด', 'Paused'), ARCHIVED: tr('ເກັບໄວ້', 'เก็บถาวร', 'Archived'), DELETED: tr('ລຶບແລ້ວ', 'ลบแล้ว', 'Deleted'), IN_PROCESS: tr('ກຳລັງດຳເນີນການ', 'กำลังดำเนินการ', 'Processing'), PENDING_REVIEW: tr('ລໍຖ້າກວດສອບ', 'รอตรวจสอบ', 'In review'), CAMPAIGN_PAUSED: tr('ແຄມເປນຢຸດ', 'แคมเปญหยุด', 'Campaign paused'), ADSET_PAUSED: tr('ຊຸດໂຄສະນາຢຸດ', 'ชุดโฆษณาหยุด', 'Ad set paused') })[value] || value
const targetLabel = (type: string) => ({ post: tr('ໂພສ', 'โพสต์', 'Post'), campaign: tr('ແຄມເປນ', 'แคมเปญ', 'Campaign'), ad: tr('ໂຄສະນາ', 'โฆษณา', 'Ad'), adset: tr('ຊຸດໂຄສະນາ', 'ชุดโฆษณา', 'Ad set'), keyword: tr('ຄຳຄົ້ນ', 'คีย์เวิร์ด', 'Keyword') })[type] || type
const pageName = (id: string) => pages.value.find(p => p.id === id)?.name || id
const productName = (id: string) => products.value.find(p => p.id === id)?.name || tr('ບໍ່ພົບສິນຄ້າ', 'ไม่พบสินค้า', 'Missing product')
const setName = (id: string) => sets.value.find(s => s.id === id)?.name || tr('ບໍ່ພົບຊຸດຂໍ້ຄວາມ', 'ไม่พบชุดข้อความ', 'Missing reply set')
function choiceTitle(item:unknown){
 if(!item||typeof item!=='object')return String(item||'')
 const {id,name}=item as {id?:string;name?:string}
 return !name||name===id?id||'':name+' · ID '+(id||'')
}
const shortTarget = (target: AutomationTarget) => (target.name || target.value).replace(/\s+/g, ' ').slice(0, 110)
const keyOf = (target: AutomationTarget) => target.type + ':' + target.value
const errorText = (error: unknown) => {
  const e = error as { data?: { error?: string | { message?: string }; message?: string }; statusMessage?: string }
  return (typeof e.data?.error === 'string' ? e.data.error : e.data?.error?.message) || e.statusMessage || e.data?.message || (error instanceof Error ? error.message : '') || tr('ກະລຸນາລອງໃໝ່', 'โปรดลองอีกครั้ง', 'Please try again.')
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
const meaningfulDraft = computed(() => Boolean(draft.value.editingId || draft.value.name.trim() || draft.value.pageId || draft.value.productId || draft.value.replySetId || draft.value.targets.length || draft.value.commentReplyText.trim() || !draft.value.firstMessageOnly || draft.value.cooldownSeconds))
const view = ref<'list' | 'edit'>('list')
const search = ref('')
const filter = ref<'all' | 'active' | 'paused'>('all')
const expandedId = ref('')
const detailFlow = computed(() => flows.value.find(flow => flow.id === expandedId.value))
const pausedLabel = computed(() => tr('ຢຸດຊົ່ວຄາວ', 'หยุดชั่วคราว', 'Paused'))
const flowStatus = (flow: AutomationFlow) => flow.isActive ? t('common.active') : pausedLabel.value
const flowImage = (flow: AutomationFlow) => pages.value.find(page => page.id === flow.pageId)?.pictureUrl
const notice = ref('')
const inaccessibleFlow = ref<AutomationFlow>()
const noticeType = ref<'success' | 'error' | 'warning'>('success')
const saving = ref(false)
const busyId = ref('')
const confirmation = ref<{ kind: 'activate' | 'status' | 'delete'; flow?: AutomationFlow } | null>(null)
const preview = ref(false)
const previewFlow = ref<AutomationFlow | null>(null)
const selectedOnly = ref(false)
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
const contextSet = computed(()=>sets.value.find(s=>s.id===route.query.replySet && validSet(s)))
function openContextEditor(){
  if(!contextSet.value)return
  openEditor()
  if(view.value!=='edit')return
  draft.value.replySetId=contextSet.value.id
  persistDraft()
}
const messages = computed(() => enabledMessages(selectedSet.value))
const commentPrivatePreview = computed(()=>{
 const texts=messages.value.filter(m=>m.type==='text').map(m=>renderedContent(m.content).trim()).filter(t=>t&&!t.includes('{{product.'))
 const joined=texts.join('\n\n')
 if(joined&&[...joined].length<=2000)return joined
 const p=selectedProduct.value;if(!p?.name?.trim())return ''
 const price=p.price?.trim()||(p.salePrice!=null&&p.salePrice>0&&p.currency?String(p.salePrice)+' '+p.currency:'')
 return [...[p.name.trim(),price?'ລາຄາ: '+price:'',p.description?.trim()||''].filter(Boolean).join('\n')].slice(0,2000).join('')
})
const testMessages = computed(() => previewFlow.value ? enabledMessages(sets.value.find(s => s.id === previewFlow.value?.replySetId)) : messages.value)
const selectedKeys = computed(() => new Set(draft.value.targets.map(keyOf)))
const activeFlowCount = computed(() => flows.value.filter(flow => flow.isActive).length)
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
const stepLabels = computed(() => [tr('ຜູກກັບແຄມເປນ', 'ผูกกับแคมเปญ', 'Link to campaigns'), tr('ຕອບຫຍັງ', 'ตอบอะไร', 'What to reply')])
const choices = computed<Choice[]>(() => {
  if (tab.value === 'post') return posts.value.map(post => ({ type: 'post', value: post.id, name: post.message || targetLabel('post'), image: post.pictureUrl, status: post.createdTime ? post.createdTime.slice(0, 10) : '' }))
  if (tab.value === 'campaign') return campaigns.value.map(item => ({ type: 'campaign', value: item.id, name: item.name, status: displayStatus(item.effectiveStatus || item.status), accountId: adAccount.value }))
  return ads.value.map(item => ({ type: 'ad', value: item.id, name: item.name, image: item.thumbnailUrl || item.imageUrl, status: displayStatus(item.effectiveStatus || item.status), accountId: adAccount.value, campaignId: campaign.value }))
})
const visibleChoices = computed(() => (selectedOnly.value ? draft.value.targets : choices.value).filter(item => (item.name + ' ' + item.value).toLowerCase().includes((targetQuery.value || '').trim().toLowerCase())))
const pickerItems = computed(() => {
  const items = picker.value === 'page' ? connectedPages.value.map(p => ({ id: p.id, name: p.name, image: p.pictureUrl, detail: '', disabled: false })) :
    picker.value === 'product' ? products.value.map(p => ({ id: p.id, name: p.name, image: p.imageUrl, detail: formatPlainProductPrice(p.price||""), disabled: false })) :
    sets.value.map(s => ({ id: s.id, name: s.name, image: undefined, detail: enabledMessages(s).length + ' ' + tr('ຂໍ້ຄວາມ', 'ข้อความ', 'messages'), disabled: !validSet(s) }))
  return items.filter(item => item.name.toLowerCase().includes(pickerSearch.value.trim().toLowerCase()))
})

function persistDraft() {
  if (!import.meta.client || !can('pages:connect') || view.value !== 'edit' || activeAccount.value?.id !== workspaceId) return false
  if (!meaningfulDraft.value) { clearDraft(); return true }
  try {
    localStorage.setItem(storageKey, JSON.stringify({ draft: draft.value }))
    savedDraft.value = JSON.parse(JSON.stringify(draft.value))
    return true
  } catch { noticeType.value = 'warning'; notice.value = tr('ບັນທຶກຮ່າງໃນເຄື່ອງບໍ່ໄດ້', 'บันทึกร่างในเครื่องไม่ได้', 'Draft could not be stored on this device.'); return false }
}
function readDraft() {
  try {
    const raw = localStorage.getItem(storageKey)
    if (!raw) return
    const value = JSON.parse(raw)
    if (value.draft && Array.isArray(value.draft.targets)) savedDraft.value = value.draft
  } catch { /* malformed or unavailable storage */ }
}
function clearDraft() {
  try { localStorage.removeItem(storageKey) } catch { /* storage disabled */ }
  savedDraft.value = null
}
onMounted(readDraft)
watch(draft, persistDraft, { deep: true })
function report(message: string, type: 'success' | 'error' | 'warning' = 'success') {
  inaccessibleFlow.value = undefined
  notice.value = message
  noticeType.value = type
}

function editInaccessibleTargets() {
  const flow = inaccessibleFlow.value
  if (!flow) return
  openEditor(flow)
  if (view.value === 'edit') selectedOnly.value = true
}
function openEditor(flow?: AutomationFlow, duplicate = false) {
  if (!can('pages:connect')) return
  if (savedDraft.value && !confirm(tr('ແທນຮ່າງເກົ່າ?', 'แทนที่ร่างเดิม?', 'Replace the existing local draft?'))) return
  draft.value = flow ? { editingId: duplicate ? '' : flow.id, originalUpdatedAt: duplicate ? undefined : flow.updatedAt, name: duplicate ? flow.name + ' ' + tr('(ສຳເນົາ)', '(สำเนา)', '(Copy)') : flow.name, pageId: flow.pageId, productId: flow.productId, replySetId: flow.replySetId, targets: flow.targets.map(target => ({ ...target })), commentReplyText: flow.commentReplyText || '', firstMessageOnly: flow.firstMessageOnly, cooldownSeconds: flow.cooldownSeconds } : emptyDraft()
  notice.value = ''
  expandedId.value = ''
  view.value = 'edit'; tab.value = 'campaign'; selectedOnly.value = false; targetQuery.value = ''
  persistDraft()
  void loadTargets()
}
function resumeDraft() {
  if (!savedDraft.value || !can('pages:connect')) return
  draft.value = JSON.parse(JSON.stringify(savedDraft.value))
  view.value = 'edit'; selectedOnly.value = false; tab.value = 'campaign'
  void loadTargets()
}
function saveDraft() {
  if (!persistDraft()) return
  view.value = 'list'
  if (!meaningfulDraft.value) { notice.value = ''; return }
  report(tr('ບັນທຶກຮ່າງໃນເຄື່ອງນີ້ແລ້ວ', 'บันทึกร่างในอุปกรณ์นี้แล้ว', 'Draft saved on this device.'))
}
function openPicker(type: typeof picker.value) { pickerSearch.value = ''; picker.value = type }
function pick(id: string) {
  if (picker.value === 'page' && draft.value.pageId !== id) {
    if (draft.value.targets.length && !confirm(tr('ປ່ຽນເພຈ ແລະລ້າງເປົ້າໝາຍເກົ່າ?', 'เปลี่ยนเพจและล้างเป้าหมายเดิม?', 'Change page and clear the existing targets?'))) return
    draft.value.pageId = id; draft.value.targets = []; selectedOnly.value = false; void loadTargets()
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
    if (draft.value.editingId) await refreshFlows()
    if (!ready.value || activeAccount.value?.id !== workspaceId) throw new Error(tr('ຂໍ້ມູນປ່ຽນແປງ ກະລຸນາກວດຄືນ', 'ข้อมูลเปลี่ยนแปลง กรุณาตรวจอีกครั้ง', 'Data changed. Review your selections.'))
    const { editingId, originalUpdatedAt, targets, ...fields } = draft.value
    if (editingId && originalUpdatedAt && existingFlow.value?.updatedAt !== originalUpdatedAt) throw new Error(tr('ກົດຖືກແກ້ໄຂຈາກບ່ອນອື່ນ ກວດຄືນກ່ອນ', 'กฎถูกแก้ไขจากที่อื่น กรุณาตรวจอีกครั้ง', 'The live rule changed since this draft was created. Reopen it to review.'))
    const body = { ...fields, name: fields.name.trim(), commentReplyText: fields.commentReplyText.trim(), targets: targets.map(({ type, value, name }) => ({ type, value, name })), targetScopes: Object.fromEntries(targets.filter(t => t.accountId).map(t => [keyOf(t), { accountId: t.accountId, campaignId: t.campaignId }])) }
    const url = '/api/proxy/api/v1/automations' + (editingId ? '/' + encodeURIComponent(editingId) : '')
    const result = await $fetch<AutomationFlow>(url, {
      method: editingId ? 'PUT' : 'POST',
      body: editingId ? { ...body, activate: true } : body,
    })
    if (!result.isActive) {
      if (editingId) draft.value.originalUpdatedAt = result.updatedAt
      throw new Error(tr('ບັນທຶກແລ້ວ ແຕ່ API ຍັງລາຍງານວ່າກົດຢຸດຢູ່', 'บันทึกแล้ว แต่ API ยังรายงานว่ากฎหยุดอยู่', 'Saved, but the API still reports the rule as paused.'))
    }
    view.value = 'list'; clearDraft(); clearApiCache('/proxy/api/v1/automations'); await refreshFlows()
    saving.value=false
    if(route.query.autoEditor==='1')closeAutoLayer('autoEditor')
    report(tr('ເປີດໃຊ້ງານແລ້ວ', 'เปิดใช้งานแล้ว', 'Automation is active.'))
  } catch (error) { report(error instanceof Error && !('data' in error) ? error.message : errorText(error), 'error') }
  finally { saving.value = false }
}
async function changeStatus(flow: AutomationFlow, active: boolean) {
  if (busyId.value || !can('pages:connect') || activeAccount.value?.id !== workspaceId) return
  busyId.value = flow.id; confirmation.value = null
  try {
    if (active) {
      await refreshFlows()
      if (flowError.value) throw flowError.value
      const fresh = flows.value.find(item => item.id === flow.id)
      if (!fresh || fresh.updatedAt !== flow.updatedAt) throw new Error(tr('ກົດນີ້ຖືກປ່ຽນແລ້ວ ກວດຄືນກ່ອນ', 'กฎนี้ถูกแก้ไขแล้ว กรุณาตรวจอีกครั้ง', 'This rule changed. Review it again.'))
      flow = fresh
      // The status endpoint validates the Page, reply set, product and targets
      // in this workspace. Avoid blocking the write on a separate list refresh.
    }
    if (activeAccount.value?.id !== workspaceId) return
    await $fetch('/api/proxy/api/v1/automations/' + encodeURIComponent(flow.id) + '/status', { method: 'PATCH', body: { isActive: active } })
    clearApiCache('/proxy/api/v1/automations')
    await refreshFlows()
    report(active ? tr('ເປີດໃຊ້ແລ້ວ', 'เปิดใช้งานแล้ว', 'Activated') : tr('ຢຸດຊົ່ວຄາວແລ້ວ', 'หยุดชั่วคราวแล้ว', 'Paused'))
  } catch (error) {
    const message = errorText(error)
    report(message, 'error')
    if (active && message.startsWith('selected ad target is not accessible to this workspace')) inaccessibleFlow.value = flow
  }
  finally { busyId.value = '' }
}
async function deleteFlow(flow: AutomationFlow) {
  if (busyId.value || !can('pages:connect')) return
  busyId.value = flow.id; confirmation.value = null
  try {
    await $fetch('/api/proxy/api/v1/automations/' + encodeURIComponent(flow.id), { method: 'DELETE' })
    clearApiCache('/proxy/api/v1/automations')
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

// URL contains only view selectors, never draft content. Draft remains scoped
// to the existing actor/workspace storage and survives list/Back navigation.
type AutoLayer='autoRule'|'autoEditor'|'autoPicker'|'autoPreview'
const navigationScope=()=>workspaceId&&activeAccount.value?.id===workspaceId&&user.value?.id!=null?workspaceId+':'+user.value.id:''
function layerValue(value:unknown){return typeof value==='string'?value:''}
function openAutoLayer(key:AutoLayer,value:string){
 const current=router.currentRoute.value
 if(current.query[key]===value)return
 return router.push({path:current.path,query:{...current.query,[key]:value},state:{['packdee_'+key]:detailHistoryMarker(navigationScope(),value,current.fullPath)}})
}
function closeAutoLayer(key:AutoLayer){
 const current=router.currentRoute.value,value=layerValue(current.query[key])
 if(!value)return
 const state=router.options.history.state
 if(detailHistoryBack(state['packdee_'+key],state.back,navigationScope(),value,current.fullPath)){router.back();return}
 const query={...current.query};delete query[key]
 void router.replace({path:current.path,query})
}
function openRule(flow:AutomationFlow){void openAutoLayer('autoRule',flow.id)}
function navigateEditor(flow?:AutomationFlow,duplicate=false){
 openEditor(flow,duplicate)
 if(view.value==='edit')void openAutoLayer('autoEditor','1')
}
function navigateContextEditor(){openContextEditor();if(view.value==='edit')void openAutoLayer('autoEditor','1')}
function navigateResumeDraft(){resumeDraft();if(view.value==='edit')void openAutoLayer('autoEditor','1')}
function navigateInaccessible(){editInaccessibleTargets();if(view.value==='edit')void openAutoLayer('autoEditor','1')}
function finishEditor(){saveDraft();if(view.value==='list')closeAutoLayer('autoEditor')}
function navigatePicker(type:NonNullable<typeof picker.value>){openPicker(type);void openAutoLayer('autoPicker',type)}
function choosePicker(id:string){pick(id);if(!picker.value)closeAutoLayer('autoPicker')}
function navigatePreview(flow?:AutomationFlow){previewFlow.value=flow||null;preview.value=true;void openAutoLayer('autoPreview',flow?.id||'draft')}
function allowAutoExit(){
 if(saving.value||busyId.value)return false
 if(view.value==='edit'&&!persistDraft())return false
 return true
}
onBeforeRouteLeave(()=>allowAutoExit())
onBeforeRouteUpdate((to,from)=>{
 if(saving.value||busyId.value)return false
 if(from.query.autoEditor==='1'&&to.query.autoEditor!=='1'&&view.value==='edit')return persistDraft()
 return true
})
function syncAutoEditor(value:unknown){
 if(value==='1'&&can('pages:connect')){
  if(view.value!=='edit'){
   readDraft()
   if(savedDraft.value)resumeDraft()
   else openEditor()
  }
  expandedId.value=''
 }else if(view.value==='edit'){
  view.value='list';requestVersion++
 }
 expandedId.value=view.value==='list'?layerValue(route.query.autoRule):''
}
watch(()=>route.query.autoEditor,syncAutoEditor)
watch(()=>route.query.autoRule,value=>{if(view.value==='list')expandedId.value=layerValue(value)})
watch(()=>route.query.autoPicker,value=>{
 const selected=layerValue(value)
 picker.value=view.value==='edit'&&['page','product','set'].includes(selected)?selected as NonNullable<typeof picker.value>:null
 pickerSearch.value=''
})
watch(()=>route.query.autoPreview,value=>{
 const selected=layerValue(value)
 previewFlow.value=flows.value.find(flow=>flow.id===selected)||null
 preview.value=!!previewFlow.value||selected==='draft'&&view.value==='edit'
})
onMounted(()=>{
 syncAutoEditor(route.query.autoEditor)
 if(typeof route.query.autoPicker==='string'&&view.value==='edit'&&['page','product','set'].includes(route.query.autoPicker))picker.value=route.query.autoPicker as NonNullable<typeof picker.value>
 if(typeof route.query.autoPreview==='string'){
  previewFlow.value=flows.value.find(flow=>flow.id===route.query.autoPreview)||null
  preview.value=!!previewFlow.value||route.query.autoPreview==='draft'&&view.value==='edit'
 }
})
</script>

<template>
  <div class="automation-app" :class="{ 'packdee-focus-editor': view === 'edit' || !!detailFlow }">
    <AppPageHeader v-if="!detailFlow" :title="view === 'list' ? t('auto.title') : draft.editingId ? t('auto.editTitle') : t('auto.newTitle')">
      <v-btn v-if="view === 'list' && can('pages:connect')" class="automation-create" color="primary" variant="flat" prepend-icon="mdi-plus"
        :aria-label="tr('ສ້າງກົດໃໝ່', 'สร้างกฎใหม่', 'New rule')" :disabled="pending || !!failed" @click="navigateEditor()">{{tr('ສ້າງກົດໃໝ່', 'สร้างกฎใหม่', 'New rule')}}</v-btn>
      <v-btn v-else-if="view === 'edit'" variant="text" icon="mdi-close" :aria-label="t('common.close')" :disabled="saving" @click="finishEditor"/>
    </AppPageHeader>
    <v-alert v-if="notice" :type="noticeType" variant="tonal" closable class="mb-3" @click:close="notice = ''">
      {{ notice }}
      <v-btn v-if="inaccessibleFlow && view === 'list'" variant="text" @click="navigateInaccessible">
        {{ tr('ແກ້ໄຂ Campaign / Ad', 'แก้ไขแคมเปญ / โฆษณา', 'Edit Campaign / Ad') }}
      </v-btn>
    </v-alert>
    <v-alert v-if="failed" type="error" variant="tonal" class="mb-3">{{ tr('ໂຫຼດຂໍ້ມູນບໍ່ສຳເລັດ', 'โหลดข้อมูลไม่สำเร็จ', 'Unable to load workspace data.') }} <v-btn variant="text" @click="reload">{{ t('common.retry') }}</v-btn></v-alert>

    <template v-if="view === 'list' && detailFlow">
      <header class="automation-detail-head">
        <v-btn icon="mdi-arrow-left" variant="text" :aria-label="t('common.back')" @click="closeAutoLayer('autoRule')"/>
        <div>
          <h1>{{ detailFlow.name }}</h1>
          <p><span class="packdee-status" :data-active="detailFlow.isActive">{{ flowStatus(detailFlow) }}</span> · {{ pageName(detailFlow.pageId) }}</p>
        </div>
        <v-switch :model-value="detailFlow.isActive" :aria-label="t('common.active')" color="primary" hide-details density="compact"
          :disabled="!can('pages:connect') || !!busyId"
          @update:model-value="active => detailFlow && (active ? confirmation = { kind: 'status', flow: detailFlow } : changeStatus(detailFlow, false))"/>
      </header>
      <div class="automation-detail-actions">
        <v-btn variant="outlined" prepend-icon="mdi-pencil-outline" :disabled="!can('pages:connect') || !!busyId" @click="navigateEditor(detailFlow)">{{ t('common.edit') }}</v-btn>
        <v-btn variant="outlined" prepend-icon="mdi-content-copy" :disabled="!can('pages:connect') || !!busyId" @click="navigateEditor(detailFlow, true)">{{ tr('ສຳເນົາ', 'ทำสำเนา', 'Duplicate') }}</v-btn>
      </div>
      <section class="automation-detail-group">
        <div class="detail-pair"><span>{{ t('auto.product') }}</span><strong>{{ productName(detailFlow.productId) }}</strong></div>
        <div class="detail-pair"><span>{{ t('auto.replySet') }}</span><NuxtLink :to="'/replies/' + detailFlow.replySetId">{{ setName(detailFlow.replySetId) }}</NuxtLink></div>
        <div class="detail-pair"><span>{{ t('auto.cooldown') }}</span><strong>{{ detailFlow.cooldownSeconds }}s · {{ detailFlow.firstMessageOnly ? t('auto.firstOnly') : t('auto.everyMatch') }}</strong></div>
      </section>
      <h2 class="automation-list-title">{{ t('common.targets') }}</h2>
      <section class="automation-detail-group">
        <div v-for="target in detailFlow.targets" :key="keyOf(target)" class="detail-target"><span>{{ targetLabel(target.type) }}</span><strong>{{ target.name || target.value }}</strong></div>
      </section>
    </template>

    <template v-else-if="view === 'list'">
      <AppListControls v-model:search="search" v-model:filter="filter" :search-label="t('auto.search')" :options="[
        { value: 'all', label: tr('ທັງໝົດ', 'ทั้งหมด', 'All') },
        { value: 'active', label: t('common.active') },
        { value: 'paused', label: tr('ຢຸດຊົ່ວຄາວ', 'หยุดชั่วคราว', 'Paused') },
      ]"/>
      <AppRecordFacts v-if="!pending && !failed" class="automation-overview" :items="[
        { label: tr('ກົດທັງໝົດ', 'กฎทั้งหมด', 'Total rules'), value: flows.length },
        { label: t('common.active'), value: activeFlowCount },
        { label: tr('ຢຸດຊົ່ວຄາວ', 'หยุดชั่วคราว', 'Paused'), value: flows.length - activeFlowCount },
      ]"/>
      <div v-if="savedDraft && can('pages:connect')" class="automation-draft">
        <v-btn variant="text" prepend-icon="mdi-file-document-edit-outline" @click="navigateResumeDraft">
          {{ tr('ສືບຕໍ່ຮ່າງ', 'ทำร่างต่อ', 'Resume draft') }} · {{ savedDraft.name || tr('ກົດໃໝ່', 'กฎใหม่', 'New rule') }}
        </v-btn>
        <v-btn icon="mdi-close" variant="text" :aria-label="tr('ລຶບຮ່າງ', 'ลบร่าง', 'Discard draft')" @click="clearDraft"/>
      </div>
      <div v-if="contextSet && can('pages:connect')" class="draft-banner context-reply-banner"><div><strong>{{ contextSet.name }}</strong><small>{{ tr('ໃຊ້ຊຸດຂໍ້ຄວາມນີ້ໃນກົດໃໝ່','ใช้ชุดข้อความนี้ในกฎใหม่','Use this reply set in a new rule') }}</small></div><v-btn variant="flat" color="primary" prepend-icon="mdi-plus" @click="navigateContextEditor">{{tr('ສ້າງຮ່າງ','สร้างร่าง','Create draft')}}</v-btn></div>
      <h2 v-if="!pending && filteredFlows.length" class="automation-list-title">{{ tr('ກົດຕອບກັບ', 'กฎตอบกลับ', 'Reply rules') }}</h2>
      <v-skeleton-loader v-if="pending" type="list-item-three-line, list-item-three-line"/>
      <div v-else-if="filteredFlows.length" class="packdee-record-list">
        <div v-for="flow in filteredFlows" :key="flow.id">
          <AppRecordRow :title="flow.name" icon="mdi-lightning-bolt-outline"
            :image="flowImage(flow)" @open="openRule(flow)">
            <template #summary>
              <small><span class="packdee-status" :data-active="flow.isActive">{{ flowStatus(flow) }}</span> · {{ pageName(flow.pageId) }}</small>
            </template>
              <v-menu>
                <template #activator="{ props }"><v-btn v-bind="props" icon="mdi-dots-vertical" variant="text" :aria-label="t('common.more')"/></template>
                <v-list>
                  <v-list-item :disabled="!can('pages:connect') || !!busyId" prepend-icon="mdi-pencil-outline" :title="t('common.edit')" @click="navigateEditor(flow)"/>
                  <v-list-item :disabled="!can('pages:connect') || !!busyId" prepend-icon="mdi-content-copy" :title="tr('ສຳເນົາ', 'ทำสำเนา', 'Duplicate')" @click="navigateEditor(flow, true)"/>
                  <v-list-item prepend-icon="mdi-eye-outline" :title="tr('ເບິ່ງຕົວຢ່າງ', 'ดูตัวอย่าง', 'Preview')" @click="navigatePreview(flow)"/>
                  <v-list-item prepend-icon="mdi-chevron-down" :title="t('common.details')" @click="openRule(flow)"/>
                  <v-list-item :disabled="!can('pages:connect') || !!busyId" prepend-icon="mdi-delete-outline" :title="t('common.delete')" @click="confirmation = { kind: 'delete', flow }"/>
                </v-list>
              </v-menu>
            <template #facts>
              <AppRecordFacts :items="[
                { label: t('common.targets'), value: flow.targets.length },
                { label: targetLabel('campaign'), value: flow.targets.find(target => target.type === 'campaign' && target.name)?.name || '—' },
                { label: t('auto.replySet'), value: setName(flow.replySetId) },
              ]"/>
            </template>
          </AppRecordRow>
        </div>
      </div>
      <div v-else-if="!failed" class="empty-content"><v-icon icon="mdi-robot-outline" size="32"/><h2>{{ flows.length ? tr('ບໍ່ພົບກົດ', 'ไม่พบกฎ', 'No matching rules') : t('auto.empty') }}</h2><v-btn v-if="flows.length" variant="text" @click="search = ''; filter = 'all'">{{ tr('ລ້າງຕົວກອງ', 'ล้างตัวกรอง', 'Clear filters') }}</v-btn></div>
    </template>

    <template v-else>
      <section class="editor-section">
        <div class="surface">
          <h2>{{ stepLabels[0] }}</h2>
          <v-text-field v-model="draft.name" :label="t('auto.name')" variant="outlined" maxlength="120" hide-details="auto"/>
          <button class="select-row" @click="navigatePicker('page')"><v-icon icon="mdi-facebook"/><span><small>{{ t('auto.page') }}</small><strong>{{ selectedPage?.name || (draft.pageId ? pageName(draft.pageId) + ' · ' + tr('ຕ້ອງເຊື່ອມໃໝ່', 'ต้องเชื่อมใหม่', 'Reconnect required') : tr('ເລືອກເພຈ', 'เลือกเพจ', 'Select a page')) }}</strong></span><v-icon icon="mdi-chevron-right"/></button>
          <p v-if="!connectedPages.length" class="help"><NuxtLink to="/meta-pages">{{ tr('ເຊື່ອມເພຈກ່ອນ', 'เชื่อมเพจก่อน', 'Connect a Facebook Page first') }}</NuxtLink></p>
          <div class="trigger-info"><v-icon icon="mdi-comment-processing-outline"/><div><strong>{{ tr('ເມື່ອລູກຄ້າຄອມເມັນ ຫຼືເລີ່ມແຊັດຈາກເປົ້າໝາຍ', 'เมื่อลูกค้าคอมเมนต์หรือเริ่มแชตจากเป้าหมาย', 'When customers comment or start a chat from a target') }}</strong><small>{{ tr('ການຈັບຄູ່ຕາມໂພສ ແລະໂຄສະນາ', 'จับคู่ตามโพสต์และโฆษณา', 'Matches posts and ad referrals') }}</small></div></div>
        </div>
        <section class="surface targets-panel">
          <div class="section-head"><h2>{{ t('common.targets') }}</h2><button class="count-button" :class="{ chosen: selectedOnly }" :aria-pressed="selectedOnly" :disabled="!selectedOnly&&!draft.targets.length" :title="tr('ສະແດງລາຍການທີ່ເລືອກ','แสดงรายการที่เลือก','Show selected targets')" @click="selectedOnly = !selectedOnly">{{ draft.targets.length }} {{ tr('ເລືອກແລ້ວ', 'เลือกแล้ว', 'selected') }} <v-icon :icon="selectedOnly ? 'mdi-close' : 'mdi-chevron-down'" size="17"/></button></div>
          <p v-if="!selectedPage && !selectedOnly" class="help">{{tr('ເລືອກ Facebook Page ກ່ອນ ເພື່ອເບິ່ງໂພສແລະໂຄສະນາ','เลือก Facebook Page ก่อนเพื่อดูโพสต์และโฆษณา','Choose a Facebook Page to view its posts and ads.')}}</p>
          <template v-else>
          <div v-if="!selectedOnly" class="segments targets-tabs">
            <button v-for="type in (['campaign','ad','post'] as const)" :key="type" :class="{ chosen: tab === type }" :aria-pressed="tab === type" @click="changeTab(type)">{{ targetLabel(type) }} <small v-if="draft.targets.some(t => t.type === type)">{{ draft.targets.filter(t => t.type === type).length }}</small></button>
          </div>
          <p v-if="tab === 'campaign' && !selectedOnly" class="help">{{ tr('ແຄມເປນຄອບຄຸມທຸກໂຄສະນາປັດຈຸບັນ ແລະໃໝ່ພາຍໃນແຄມເປນ', 'แคมเปญครอบคลุมโฆษณาปัจจุบันและใหม่ทั้งหมดในแคมเปญ', 'Campaigns cover current and future ads in that campaign.') }}</p>
          <template v-if="!selectedOnly && tab !== 'post'"><v-autocomplete v-model="adAccount" :items="adAccounts" :item-title="choiceTitle" item-value="id" :label="t('auto.adAccount')" variant="outlined" hide-details @update:model-value="loadTargets"/><v-autocomplete v-if="tab === 'ad'" v-model="campaign" :items="campaigns" :item-title="choiceTitle" item-value="id" :label="targetLabel('campaign')" variant="outlined" hide-details @update:model-value="loadTargets"/></template>
          <v-text-field v-model="targetQuery" :label="tr('ຄົ້ນຫາເປົ້າໝາຍ', 'ค้นหาเป้าหมาย', 'Search targets')" prepend-inner-icon="mdi-magnify" variant="outlined" density="comfortable" hide-details clearable/>
          <v-alert v-if="conflicts.length || overlap" type="warning" variant="tonal">{{ tr('ມີເປົ້າໝາຍຊ້ຳ ຫຼືໂຄສະນາຢູ່ໃນແຄມເປນທີ່ເລືອກແລ້ວ', 'มีเป้าหมายซ้ำหรือโฆษณาอยู่ในแคมเปญที่เลือกแล้ว', 'Conflicting targets or an ad inside a selected campaign. Remove the overlap.') }}</v-alert>
          <div v-if="!selectedOnly && targetLoading" class="loading-row"><v-progress-circular indeterminate size="24" color="primary"/></div>
          <v-alert v-else-if="!selectedOnly && targetError" type="error" variant="tonal">{{ targetError }}<v-btn variant="text" @click="loadTargets">{{ t('common.retry') }}</v-btn></v-alert>
          <div v-else-if="visibleChoices.length" class="target-list">
            <button v-for="item in visibleChoices" :key="keyOf(item)" class="target-row" :class="{ picked: selectedKeys.has(keyOf(item)) }" :aria-pressed="selectedKeys.has(keyOf(item))" :disabled="!selectedKeys.has(keyOf(item)) && !!usedBy(item)" @click="toggleTarget(item)">
              <div class="thumb"><img v-if="item.image" :src="item.image" :alt="shortTarget(item)" loading="lazy"/><v-icon v-else :icon="item.type === 'post' ? 'mdi-post-outline' : 'mdi-bullhorn-outline'"/></div>
              <div class="target-copy"><strong>{{ shortTarget(item) }}</strong><small>{{ targetLabel(item.type) }} · {{ usedBy(item) ? t('auto.alreadyUsed') : item.status || item.value }}</small><small v-if="item.name!==item.value" class="target-id">ID {{item.value}}</small></div>
              <v-icon :icon="selectedKeys.has(keyOf(item)) ? (selectedOnly ? 'mdi-close-circle-outline' : 'mdi-check-circle') : 'mdi-circle-outline'" :color="selectedKeys.has(keyOf(item)) ? 'primary' : undefined"/>
            </button>
          </div>
          <p v-else class="help">{{ selectedOnly ? tr('ຍັງບໍ່ເລືອກເປົ້າໝາຍ', 'ยังไม่ได้เลือกเป้าหมาย', 'No selected targets') : tr('ບໍ່ພົບເປົ້າໝາຍ', 'ไม่พบเป้าหมาย', 'No targets found') }}</p>
          </template>
        </section>
      </section>

      <section class="editor-section reply-section">
        <div class="surface">
          <h2>{{ stepLabels[1] }}</h2>
            <button class="select-row" @click="navigatePicker('product')"><v-icon icon="mdi-package-variant-closed"/><span><small>{{ t('auto.product') }}</small><strong>{{ selectedProduct?.name || tr('ເລືອກສິນຄ້າ', 'เลือกสินค้า', 'Select product') }}</strong></span><v-icon icon="mdi-chevron-right"/></button>
            <button class="select-row" @click="navigatePicker('set')"><v-icon icon="mdi-message-text-outline"/><span><small>{{ t('auto.replySet') }}</small><strong>{{ selectedSet?.name || tr('ເລືອກຊຸດຂໍ້ຄວາມ', 'เลือกชุดข้อความ', 'Select reply set') }}</strong></span><v-icon icon="mdi-chevron-right"/></button>
            <p v-if="!validSet(selectedSet)" class="help">{{ tr('ເລືອກຊຸດທີ່ມີຂໍ້ຄວາມໃຊ້ງານໄດ້', 'เลือกชุดที่มีข้อความพร้อมใช้งาน', 'Choose a reply set with valid enabled messages.') }} <NuxtLink to="/replies">{{ t('nav.replies') }}</NuxtLink></p>
            <h3>{{ tr('ຕອບຄອມເມັນສາທາລະນະ', 'ตอบคอมเมนต์สาธารณะ', 'Public comment reply') }}</h3>
            <v-textarea v-model="draft.commentReplyText" :label="tr('ຂໍ້ຄວາມຕອບ', 'ข้อความตอบกลับ', 'Comment text')" :hint="tr('ປະວ່າງເພື່ອໃຊ້ຂໍ້ຄວາມມາດຕະຖານ', 'เว้นว่างเพื่อใช้ข้อความมาตรฐาน', 'Blank uses the default reply.')" persistent-hint variant="outlined" rows="3"/>
            <details class="advanced"><summary>{{ tr('ຕັ້ງຄ່າຂັ້ນສູງ', 'ตั้งค่าขั้นสูง', 'Advanced settings') }}</summary><v-switch v-model="draft.firstMessageOnly" color="primary" :label="t('auto.firstLabel')" hide-details/><NumericField suffix="s" v-model.number="draft.cooldownSeconds"  min="0" max="86400" :label="t('auto.cooldown')" :hint="t('auto.cooldownHelp')" persistent-hint variant="outlined"/></details>
        </div>
        <section class="surface preview-surface">
          <div class="section-head"><h2>{{ tr('Comment → Inbox', 'Comment → Inbox', 'Comment → Inbox') }}</h2></div>
          <div class="public-preview" data-testid="comment-private-preview"><small>{{tr('1. ຂໍ້ຄວາມ Inbox ຈາກ Comment','1. ข้อความ Inbox จากคอมเมนต์','1. Private comment reply')}}</small><p style="white-space:pre-wrap;overflow-wrap:anywhere">{{commentPrivatePreview||tr('ຍັງບໍ່ມີຂໍ້ມູນສິນຄ້າ','ยังไม่มีข้อมูลสินค้า','No product information yet')}}</p></div>
          <div class="public-preview"><small>{{ tr('2. ຕອບ Comment ຫຼັງສົ່ງ Inbox ສຳເລັດ', '2. ตอบคอมเมนต์หลังส่ง Inbox สำเร็จ', '2. Public reply after private send') }}</small><p>{{ draft.commentReplyText || tr('ຂໍ້ຄວາມມາດຕະຖານຂອງລະບົບ', 'ข้อความมาตรฐานของระบบ', 'Default comment reply') }}</p></div>
          <p class="help">{{tr('Meta ອະນຸຍາດ Inbox ໄດ້ 1 ຂໍ້ຄວາມຕໍ່ Comment ພາຍໃນ 7 ວັນ. ຖ້າສົ່ງບໍ່ສຳເລັດ ຈະຕອບເຊີນໃຫ້ລູກຄ້າທັກ Inbox.','Meta อนุญาต 1 ข้อความส่วนตัวต่อคอมเมนต์ภายใน 7 วัน ถ้าส่งไม่สำเร็จจะชวนลูกค้าทัก Inbox','Meta allows one private message per comment within 7 days. If unconfirmed, the public reply invites the customer to message the Page.')}}</p>
          <h3>{{tr('ຊຸດຂໍ້ຄວາມສຳລັບ Chat','ชุดข้อความสำหรับแชต','Chat reply set')}}</h3>
          <div v-if="messages.length" class="message-sequence">
            <article v-for="(message, index) in messages" :key="message.id || index" class="message-preview"><small><v-icon :icon="mediaIcon(message.type)" size="16"/> {{ index + 1 }} · {{ mediaLabel(message.type) }}</small><p v-if="message.type === 'text'">{{ renderedContent(message.content) }}</p><img v-else-if="message.type === 'image'" :src="message.content" :alt="mediaLabel(message.type)"/><video v-else-if="message.type === 'video'" :src="message.content" controls preload="none" playsinline/><audio v-else-if="message.type === 'audio'" :src="message.content" controls preload="none"/></article>
          </div>
          <p v-else class="help">{{ tr('ເລືອກຊຸດຂໍ້ຄວາມເພື່ອເບິ່ງຕົວຢ່າງ', 'เลือกชุดข้อความเพื่อดูตัวอย่าง', 'Choose a reply set to preview the sequence.') }}</p>
          <p class="help">{{ tr('ຮູບ, ວິດີໂອ ແລະສຽງ ໃຊ້ໃນ Chat; ບໍ່ສົ່ງເປັນໄຟລ໌ຈາກ Comment', 'รูป วิดีโอและเสียงใช้ในแชต ไม่ส่งเป็นไฟล์จากคอมเมนต์', 'Images, videos and audio are for Chat, not sent as attachments from comments.') }}</p>
          <v-alert v-if="!ready" type="warning" variant="tonal">{{ tr('ກວດຂໍ້ມູນໃຫ້ຄົບກ່ອນເປີດໃຊ້', 'ตรวจข้อมูลให้ครบก่อนเปิดใช้', 'Resolve missing or conflicting selections before activation.') }}</v-alert>
          <v-btn v-if="messages.length" variant="outlined" prepend-icon="mdi-eye-outline" @click="navigatePreview()">{{ tr('ທົດສອບຕົວຢ່າງ', 'ทดสอบตัวอย่าง', 'Test preview') }}</v-btn>
        </section>
      </section>
      <footer class="editor-actions">
        <v-btn variant="outlined" :disabled="saving || !meaningfulDraft" @click="finishEditor">{{ tr('ບັນທຶກຮ່າງ', 'บันทึกร่าง', 'Save draft') }}</v-btn>
        <v-btn color="primary" variant="flat" :loading="saving" :disabled="!ready" @click="confirmation = { kind: 'activate' }">{{ tr('ເປີດໃຊ້', 'เปิดใช้งาน', 'Activate') }}</v-btn>
      </footer>
    </template>

    <v-dialog :model-value="!!picker" :close-on-back="false" class="auto-picker" max-width="520" scrollable @update:model-value="value => { if (!value) closeAutoLayer('autoPicker') }">
      <v-card><v-card-title class="dialog-head">{{ picker === 'page' ? t('auto.page') : picker === 'product' ? t('auto.product') : t('auto.replySet') }}<v-btn icon="mdi-close" variant="text" :aria-label="t('common.close')" @click="closeAutoLayer('autoPicker')"/></v-card-title><v-card-text><v-text-field v-model="pickerSearch" :label="tr('ຄົ້ນຫາ', 'ค้นหา', 'Search')" prepend-inner-icon="mdi-magnify" variant="outlined" hide-details class="mb-3"/>
      <button v-for="item in pickerItems" :key="item.id" class="picker-row" :disabled="item.disabled" @click="choosePicker(item.id)"><div class="thumb"><img v-if="item.image" :src="item.image" :alt="item.name"/><v-icon v-else icon="mdi-check-circle-outline"/></div><span><strong>{{ item.name }}</strong><small>{{ item.disabled ? tr('ຂໍ້ຄວາມບໍ່ພ້ອມ', 'ข้อความไม่พร้อม', 'Invalid messages') : item.detail }}</small></span><v-icon icon="mdi-chevron-right"/></button><p v-if="!pickerItems.length" class="help">{{ tr('ບໍ່ພົບລາຍການ', 'ไม่พบรายการ', 'No results') }}</p></v-card-text></v-card>
    </v-dialog>
    <v-dialog :model-value="!!confirmation" max-width="420" @update:model-value="value => { if (!value) confirmation = null }"><v-card><v-card-title class="text-wrap">{{ confirmation?.kind === 'delete' ? t('common.delete') : tr('ຢືນຢັນເປີດໃຊ້', 'ยืนยันเปิดใช้งาน', 'Confirm activation') }}</v-card-title><v-card-text>{{ confirmation?.flow?.name || draft.name }}<p>{{ confirmation?.kind === 'delete' ? tr('ລຶບກົດນີ້ ແລະເປົ້າໝາຍທັງໝົດ?', 'ลบกฎนี้และเป้าหมายทั้งหมด?', 'Delete this rule and all its targets?') : tr('ກົດນີ້ຈະຕອບລູກຄ້າຈິງເມື່ອກົງເງື່ອນໄຂ', 'กฎนี้จะตอบลูกค้าจริงเมื่อเข้าเงื่อนไข', 'This rule will reply to real customers when a target matches.') }}</p></v-card-text><v-card-actions><v-btn variant="text" @click="confirmation = null">{{ t('common.cancel') }}</v-btn><v-spacer/><v-btn :color="confirmation?.kind === 'delete' ? 'error' : 'primary'" variant="flat" @click="confirmAction">{{ confirmation?.kind === 'delete' ? t('common.delete') : tr('ເປີດໃຊ້', 'เปิดใช้งาน', 'Activate') }}</v-btn></v-card-actions></v-card></v-dialog>
    <v-dialog :model-value="preview" :close-on-back="false" @update:model-value="value=>{if(!value)closeAutoLayer('autoPreview')}" max-width="460" scrollable><v-card><v-card-title class="dialog-head">{{ tr('ທົດສອບຕົວຢ່າງ', 'ทดสอบตัวอย่าง', 'Test preview') }}<v-btn icon="mdi-close" variant="text" :aria-label="t('common.close')" @click="closeAutoLayer('autoPreview')"/></v-card-title><v-card-text><v-alert type="info" variant="tonal" class="mb-3">{{ tr('ສະແດງຕົວຢ່າງໃນເຄື່ອງ ບໍ່ສົ່ງຂໍ້ຄວາມ', 'ตัวอย่างในเครื่อง ไม่มีการส่งข้อความ', 'Local simulation; no messages are sent.') }}</v-alert><div class="public-preview mb-3"><small>{{ tr('ຄອມເມັນສາທາລະນະ', 'คอมเมนต์สาธารณะ', 'Public comment') }}</small><p>{{ (previewFlow ? previewFlow.commentReplyText : draft.commentReplyText) || tr('ຂໍ້ຄວາມມາດຕະຖານຂອງລະບົບ', 'ข้อความมาตรฐานของระบบ', 'Default comment reply') }}</p></div><div class="message-sequence"><article v-for="(message, index) in testMessages" :key="message.id || index" class="message-preview"><small>{{ index + 1 }} · {{ mediaLabel(message.type) }}</small><p v-if="message.type === 'text'">{{ renderedContent(message.content, previewFlow) }}</p><img v-else-if="message.type === 'image'" :src="message.content" :alt="mediaLabel(message.type)"/><video v-else-if="message.type === 'video'" :src="message.content" controls preload="none" playsinline/><audio v-else-if="message.type === 'audio'" :src="message.content" controls preload="none"/></article></div></v-card-text></v-card></v-dialog>
  </div>
</template>

<style scoped>
.target-id{overflow-wrap:anywhere;font-size:11px;opacity:.8}.automation-app{max-width:1100px;margin:auto;min-width:0;color:var(--color-text)}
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
.reply-section{margin-top:14px}.editor-section{display:grid;grid-template-columns:minmax(0, .85fr) minmax(0,1.15fr);gap:14px;align-items:start}.surface{padding:16px;display:grid;gap:12px}.surface h2,.surface h3{font-size:17px;margin:0;overflow-wrap:anywhere}.surface h3{font-size:15px}
.select-row,.picker-row{display:flex;align-items:center;gap:10px;min-height:60px;border:1px solid var(--color-border);border-radius:10px;background:var(--color-surface);padding:10px;text-align:start;color:inherit;font:inherit;width:100%;min-width:0;cursor:pointer}.select-row>span,.picker-row>span{display:grid;flex:1;min-width:0;overflow-wrap:anywhere;gap:3px}.select-row small,.picker-row small{font-size:12px;color:var(--color-text-secondary)}.picker-row{margin-bottom:8px}.picker-row:disabled{opacity:.55;cursor:not-allowed}
.trigger-info{display:flex;align-items:start;gap:10px;padding:12px;border-radius:10px;background:var(--color-primary-soft);font-size:13px}.trigger-info>div{display:grid;gap:4px;min-width:0}.trigger-info small{color:var(--color-text-secondary)}
.count-button{flex:0 0 auto;color:var(--color-primary);background:var(--color-primary-soft);display:flex;align-items:center;gap:4px}
.target-row{display:flex;align-items:center;gap:10px;width:100%;min-height:68px;padding:9px;border:1px solid var(--color-border);border-radius:11px;background:var(--color-surface);color:inherit;text-align:start;font:inherit;min-width:0;cursor:pointer}.target-row.picked{border-color:var(--color-primary);background:var(--color-primary-soft)}.target-row:disabled{opacity:.55;cursor:not-allowed}.thumb{width:48px;height:48px;flex:none;display:grid;place-items:center;border-radius:9px;overflow:hidden;background:var(--color-surface-soft);color:var(--color-text-secondary)}.thumb img{width:100%;height:100%;object-fit:cover}.target-copy{display:grid;gap:4px;flex:1;min-width:0;overflow-wrap:anywhere}.target-copy strong{font-size:13px;line-height:1.45;display:-webkit-box;-webkit-line-clamp:3;-webkit-box-orient:vertical;overflow:hidden}.target-copy small{font-size:12px;color:var(--color-text-secondary);overflow-wrap:anywhere}.target-row>.v-icon{flex:none}.loading-row{display:grid;place-items:center;padding:24px}
.advanced{border-top:1px solid var(--color-border);padding-top:6px}.advanced summary{min-height:44px;cursor:pointer;display:list-item;font-weight:600;padding:12px 0}
.public-preview{padding:12px;border:1px solid var(--color-border);border-radius:10px;overflow-wrap:anywhere}.public-preview small,.message-preview small{color:var(--color-text-secondary);font-size:12px}.public-preview p,.message-preview p{margin:6px 0 0;white-space:pre-wrap;overflow-wrap:anywhere}
.message-preview{padding:12px;border-radius:12px;background:var(--color-primary-soft);max-width:100%;min-width:0}.message-preview small{display:flex;align-items:center;gap:5px}.message-preview img,.message-preview video{display:block;max-width:100%;max-height:280px;border-radius:8px;margin-top:8px}.message-preview audio{width:100%;max-width:100%;margin-top:8px}
.editor-actions{position:sticky;bottom:12px;z-index:5;display:flex;align-items:center;justify-content:flex-end;gap:8px;padding:10px;margin-top:14px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:14px}.automation-app :deep(.v-btn){min-height:44px}.automation-app :deep(.v-btn--icon){min-width:44px}.automation-app :deep(.v-input){min-width:0}.dialog-head{white-space:normal}
@media(max-width:800px){.editor-section{grid-template-columns:minmax(0,1fr)}.list-tools{grid-template-columns:minmax(0,1fr)}}
@media(max-width:640px){.automation-app:has(input:focus,textarea:focus) .editor-actions{position:static}.titlebar{align-items:flex-start;flex-wrap:wrap}.titlebar h1{font-size:22px}.titlebar .v-btn{width:100%}.titlebar .v-btn--icon{width:44px}.rule-top{padding:10px;align-items:start}.rule-controls{display:grid;grid-template-columns:auto auto;justify-items:center;gap:0}.status{grid-column:1/-1;font-size:12px}.rule-controls :deep(.v-switch){min-width:48px}.rule-controls :deep(.v-btn){min-width:44px}.rule-name strong{font-size:14px}.surface{padding:12px}.editor-actions{bottom:calc(74px + env(safe-area-inset-bottom));gap:5px;padding:8px;justify-content:stretch}.editor-actions :deep(.v-btn){flex:1;min-width:0;padding-inline:6px;font-size:12px}.editor-actions :deep(.v-btn__content){white-space:normal;text-align:center}.editor-actions :deep(.v-btn__append){display:none}.detail-pair,.detail-target{grid-template-columns:80px minmax(0,1fr)}.draft-banner{flex-wrap:wrap}.target-row{gap:8px}.thumb{width:42px;height:42px}}
.automation-app .packdee-record-list { gap:12px; }
.automation-detail-head { display:grid; grid-template-columns:auto minmax(0,1fr) auto; align-items:center; gap:8px; margin-bottom:16px; }
.automation-detail-head h1 { margin:0; font-size:clamp(20px, 4vw, 24px); overflow-wrap:anywhere; }
.automation-detail-head p { margin:4px 0 0; color:var(--color-text-secondary); font-size:13px; overflow-wrap:anywhere; }
.automation-detail-actions { display:flex; gap:8px; margin-bottom:16px; }
.automation-detail-actions .v-btn { background:var(--color-surface); border-color:var(--color-border); text-transform:none; letter-spacing:normal; padding-inline:8px; }
.automation-detail-group { min-width:0; border:1px solid var(--color-border-subtle); border-radius:12px; background:var(--color-surface); padding-inline:16px; }
.automation-detail-group > div { min-height:52px; padding-block:12px; }
.automation-detail-group > div + div { border-top:1px solid var(--color-border-subtle); }
@media(max-width:640px){
.automation-app.packdee-focus-editor:has(.editor-actions){padding-bottom:82px}
.automation-app.packdee-focus-editor .editor-actions{position:fixed;inset:auto 0 0;margin:0;padding:9px 16px calc(9px + env(safe-area-inset-bottom));z-index:35;border-radius:0;border:0;border-top:1px solid var(--color-border)}
.automation-app.packdee-focus-editor .editor-actions :deep(.v-btn){flex:1;min-width:0}
:global(html.packdee-keyboard-open .automation-app.packdee-focus-editor .editor-actions){position:static;margin-top:12px;padding:8px;border:1px solid var(--color-border);border-radius:10px}
}
.context-reply-banner>div{display:grid;min-width:0}.context-reply-banner small{color:var(--color-text-secondary)}.context-reply-banner strong{overflow-wrap:anywhere}.context-reply-banner{margin-bottom:12px}
</style>
<style>
@media(max-width:640px){.auto-picker.v-dialog>.v-overlay__content{align-self:flex-end;margin:0!important;width:100%!important;max-width:100%!important;max-height:calc(85dvh - env(safe-area-inset-top))}.auto-picker.v-dialog .v-card{border-radius:20px 20px 0 0!important;padding-bottom:env(safe-area-inset-bottom)}}
</style>
