<script setup lang="ts">
import type { AutomationFlow, AutomationTarget, ItemsResponse, MetaAd, MetaAdAccount, MetaCampaign, MetaPage, MetaPost, Product, ReplySet } from '../types/automation'

type Target = AutomationTarget & { accountId?: string; campaignId?: string }
const props = defineProps<{ id?: string }>()
const { can, session, account } = useSession()
if (!can('pages:connect') || !account.value) throw createError({ statusCode: 403 })
const flows = useResource<ItemsResponse<AutomationFlow>>('automations')
const pages = useResource<ItemsResponse<MetaPage & { tokenReady?: boolean; category?: string }>>('meta/pages')
const products = useResource<ItemsResponse<Product>>('products')
const replies = useResource<ReplySet[]>('replies')
const resources = [flows, pages, products, replies]
const loadStatus = computed(() => resources.some(resource => resource.status.value === 'error') ? 'error' :
  resources.every(resource => resource.status.value === 'success') ? 'success' : 'pending')
const reload = () => Promise.all(resources.map(resource => resource.refresh()))
const existing = computed(() => flows.data.value?.items.find(flow => flow.id === props.id))
const connected = computed(() => (pages.data.value?.items || []).filter(page => page.connected && page.tokenReady !== false && !page.category?.toLowerCase().includes('whatsapp')))
const storeKey = 'packdee.v2.rule:' + JSON.stringify([session.value?.user.id, account.value.id, props.id])
const blank = {
  name: '', pageId: '', productId: '', replySetId: '', commentReplyText: '', firstMessageOnly: true,
  cooldownSeconds: 0 as string | number, targets: [] as Target[], updatedAt: undefined as string | undefined,
}
const draft = ref({ ...blank })
const step = ref(1)
const initialized = ref(false)
const confirm = ref(false)
const saving = ref(false)
const error = ref('')
const selectedPage = computed(() => connected.value.find(page => page.id === draft.value.pageId))
const selectedProduct = computed(() => products.data.value?.items.find(item => item.id === draft.value.productId))
const selectedReply = computed(() => replies.data.value?.find(item => item.id === draft.value.replySetId))
const messages = computed(() => (selectedReply.value?.items || []).filter(item => item.isEnabled).sort((a, b) => a.orderIndex - b.orderIndex))
const previewMessages = computed(() => {
  const product = selectedProduct.value
  if (!product) return messages.value
  const values: Record<string, string> = {
    name: product.name, price: product.price, sale_price: String(product.salePrice ?? ''),
    cost: String(product.cost ?? ''), quantity: String(product.quantity ?? ''),
    currency: product.currency || '', description: product.description,
  }
  return messages.value.map(item => ({
    ...item,
    content: item.content.replace(/\{\{product\.(\w+)\}\}/g, (original, key: string) => values[key] ?? original),
  }))
})
const conflict = computed(() => draft.value.targets.some(target => {
  const key = (item: Target) => item.type + ':' + (item.type === 'post' ? item.value.replace(draft.value.pageId + '_', '') : item.value)
  return (flows.data.value?.items || []).some(flow => flow.id !== props.id && flow.isActive && flow.pageId === draft.value.pageId &&
    flow.targets.some(other => key(other) === key(target) || (other.type === 'campaign' && target.type === 'ad' && other.value === target.campaignId))) ||
    (target.type === 'ad' && draft.value.targets.some(other => other.type === 'campaign' && other.value === target.campaignId))
}))
const timingValid = computed(() => !!draft.value.name.trim() && !!selectedPage.value && !!draft.value.targets.length && !conflict.value)
const replyValid = computed(() => {
  const cooldown = Number(draft.value.cooldownSeconds)
  return !!selectedProduct.value && !!messages.value.length && messages.value.every(item => item.content.trim() && (item.type === 'text' || /^https:\/\//i.test(item.content.trim()))) &&
    Number.isInteger(cooldown) && cooldown >= 0 && cooldown <= 86400
})
watch(loadStatus, status => {
  if (status !== 'success' || initialized.value || (props.id && !existing.value)) return
  if (existing.value) {
    const { name, pageId, productId, replySetId, commentReplyText, firstMessageOnly, cooldownSeconds, targets, updatedAt } = existing.value
    draft.value = { name, pageId, productId, replySetId, commentReplyText: commentReplyText || '', firstMessageOnly, cooldownSeconds, targets: targets || [], updatedAt }
  }
  try {
    const saved = window.localStorage.getItem(storeKey)
    if (saved) {
      const parsed = JSON.parse(saved)
      if (parsed.draft && Array.isArray(parsed.draft.targets) && parsed.draft.updatedAt === draft.value.updatedAt) {
        draft.value = parsed.draft
        step.value = [1, 2, 3].includes(parsed.step) ? parsed.step : 1
      }
    }
  } catch { /* Storage is optional for this session. */ }
  initialized.value = true
}, { immediate: true })
let finished = false
watch([draft, step], () => {
  if (!initialized.value || finished) return
  try { window.localStorage.setItem(storeKey, JSON.stringify({ draft: draft.value, step: step.value })) }
  catch { /* The editor can continue in memory. */ }
}, { deep: true })
const kind = ref('post')
const adAccount = ref('')
const campaign = ref('')
const targetError = ref('')
const loading = ref(false)
const choices = ref<Target[]>([])
const adAccounts = ref<MetaAdAccount[]>([])
const campaigns = ref<MetaCampaign[]>([])
const targetKinds = [{ value: 'post', label: 'ໂພສ' }, { value: 'campaign', label: 'ແຄມເປນ' }, { value: 'ad', label: 'ໂຄສະນາ' }]
const keyOf = (target: Target) => target.type + ':' + target.value
const picked = computed({
  get: () => draft.value.targets.map(keyOf),
  set: keys => {
    draft.value.targets = [
      ...draft.value.targets.filter(target => keys.includes(keyOf(target))),
      ...choices.value.filter(target => keys.includes(keyOf(target)) && !draft.value.targets.some(existingTarget => keyOf(existingTarget) === keyOf(target))),
    ]
  },
})
const options = (items: { id: string; name: string }[]) => [{ value: '', label: 'ເລືອກ' }, ...items.map(item => ({ value: item.id, label: item.name }))]
const fetchItems = async <T,>(path: string) => (await $fetch<ItemsResponse<T>>(apiPath('meta/' + path))).items || []
watch([() => draft.value.pageId, kind, adAccount, campaign], async ([pageId, targetType, accountId, campaignId], _, cleanup) => {
  let current = true
  cleanup(() => { current = false })
  choices.value = []
  targetError.value = ''
  loading.value = true
  try {
    if (!pageId) return
    if (targetType === 'post') {
      const posts = await fetchItems<MetaPost>('pages/' + encodeURIComponent(pageId) + '/posts')
      if (current) choices.value = posts.map(item => ({ type: 'post', value: item.id, name: item.message || item.id }))
      return
    }
    if (!accountId) {
      const result = await fetchItems<MetaAdAccount>('ad-accounts')
      if (current) adAccounts.value = result
      return
    }
    if (targetType === 'campaign' || !campaignId) {
      const result = await fetchItems<MetaCampaign>('ad-accounts/' + encodeURIComponent(accountId) + '/campaigns')
      if (!current) return
      campaigns.value = result
      if (targetType === 'campaign') choices.value = result.map(item => ({ type: 'campaign', value: item.id, name: item.name, accountId }))
      return
    }
    const result = await fetchItems<MetaAd>('campaigns/' + encodeURIComponent(campaignId) + '/ads')
    if (current) choices.value = result.map(item => ({ type: 'ad', value: item.id, name: item.name, accountId, campaignId }))
  } catch (failure) { if (current) targetError.value = errorText(failure) }
  finally { if (current) loading.value = false }
})
const back = props.id ? '/auto-replies/' + encodeURIComponent(props.id) : '/auto-replies'
async function save() {
  if (saving.value || !timingValid.value || !replyValid.value) return
  saving.value = true
  error.value = ''
  try {
    await reload()
    if (loadStatus.value !== 'success' || !timingValid.value || !replyValid.value || (props.id && (!existing.value || existing.value.updatedAt !== draft.value.updatedAt))) throw new Error('ຂໍ້ມູນປ່ຽນແປງ ກະລຸນາກວດຄືນ')
    const { targets, updatedAt: _, ...fields } = draft.value
    const saved = await $fetch<AutomationFlow>(apiPath('automations' + (props.id ? '/' + encodeURIComponent(props.id) : '')), {
      method: props.id ? 'PUT' : 'POST',
      body: {
        ...fields, name: fields.name.trim(), commentReplyText: fields.commentReplyText.trim(), cooldownSeconds: Number(fields.cooldownSeconds),
        targets: targets.map(({ type, value, name }) => ({ type, value, name })),
        targetScopes: Object.fromEntries(targets.filter(target => target.accountId).map(target => [keyOf(target), { accountId: target.accountId, campaignId: target.campaignId }])),
      },
    })
    finished = true
    try { window.localStorage.removeItem(storeKey) } catch { /* Storage may be disabled. */ }
    await navigateTo('/auto-replies/' + encodeURIComponent(saved.id))
  } catch (failure) { error.value = errorText(failure) }
  finally { saving.value = false }
}
</script>
<template>
  <Screen :title="id ? 'ແກ້ໄຂກົດ' : 'ສ້າງກົດ'" :back="back">
    <LoadState :status="loadStatus" :empty="Boolean(id && !existing)" @retry="reload">
      <p class="muted" aria-live="polite">{{ step }} / 3 · {{ ['ເມື່ອໃດ ແລະ ບ່ອນໃດ', 'ຈະຕອບຫຍັງ', 'ກວດຄືນ'][step - 1] }}</p>
      <Card v-if="step === 1" class="stack">
        <FieldInput v-model="draft.name" label="ຊື່ກົດ" required />
        <FieldSelect v-model="draft.pageId" label="ເພຈ" :options="options(connected)" @update:model-value="draft.targets = []" />
        <template v-if="draft.pageId">
          <OptionTabs v-model="kind" :options="targetKinds" />
          <FieldSelect v-if="kind !== 'post'" v-model="adAccount" label="ບັນຊີໂຄສະນາ" :options="options(adAccounts)" @update:model-value="campaign = ''" />
          <FieldSelect v-if="kind === 'ad' && adAccount" v-model="campaign" label="ແຄມເປນ" :options="options(campaigns)" />
          <p v-if="loading" role="status">ກຳລັງໂຫຼດ…</p>
          <p v-else-if="targetError" role="alert" class="error">{{ targetError }}</p>
          <OptionPicker v-else v-model="picked" :options="choices.map(item => ({ value: keyOf(item), label: item.name }))" />
          <details v-if="draft.targets.length">
            <summary>ເລືອກແລ້ວ {{ draft.targets.length }}</summary>
            <label v-for="target in draft.targets" :key="keyOf(target)" class="check"><input v-model="picked" type="checkbox" :value="keyOf(target)" />{{ target.name || target.value }}</label>
          </details>
          <p v-if="conflict" class="error" role="alert">ມີກົດເປີດໃຊ້ກັບເປົ້າໝາຍນີ້ແລ້ວ</p>
        </template>
      </Card>
      <Card v-else-if="step === 2" class="stack">
        <FieldSelect v-model="draft.productId" label="ສິນຄ້າ" :options="options(products.data.value?.items || [])" />
        <FieldSelect v-model="draft.replySetId" label="ຊຸດຂໍ້ຄວາມ" :options="options(replies.data.value || [])" />
        <ReplyPreview :items="previewMessages" />
        <details><summary>ກົດເພີ່ມຕື່ມ</summary>
          <div class="stack">
            <FieldInput v-model="draft.commentReplyText" label="ຂໍ້ຄວາມຕອບຄອມເມັນ" multiline />
            <FieldSwitch v-model="draft.firstMessageOnly" label="ຕອບສະເພາະຂໍ້ຄວາມທຳອິດ" />
            <FieldInput v-model="draft.cooldownSeconds" type="number" label="ໄລຍະລໍຖ້າ (ວິນາທີ)" />
          </div>
        </details>
      </Card>
      <Card v-else class="stack">
        <h2>{{ draft.name }}</h2>
        <p>{{ selectedPage?.name }} · {{ selectedProduct?.name }} · {{ draft.targets.length }} ເປົ້າໝາຍ</p>
        <ReplyPreview :items="previewMessages" />
      </Card>
      <p v-if="error" role="alert" class="error">{{ error }}</p>
      <div class="actions">
        <ActionButton v-if="step > 1" :disabled="saving" @click="step--">ກັບຄືນ</ActionButton>
        <ActionButton v-if="step < 3" primary :disabled="step === 1 ? !timingValid : !replyValid" @click="step++">ຕໍ່ໄປ</ActionButton>
        <ActionButton v-else primary :disabled="saving || !timingValid || !replyValid" @click="confirm = true">{{ id ? 'ບັນທຶກກົດ' : 'ເປີດໃຊ້ກົດ' }}</ActionButton>
      </div>
      <ConfirmModal v-model="confirm" :title="id ? 'ບັນທຶກການແກ້ໄຂບໍ?' : 'ສ້າງ ແລະ ເປີດໃຊ້ກົດນີ້ບໍ?'" @confirm="save" />
    </LoadState>
  </Screen>
</template>
