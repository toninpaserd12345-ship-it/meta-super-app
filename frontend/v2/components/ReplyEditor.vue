<script setup lang="ts">
import type { ReplyItem, ReplySet } from '../types/automation'
const props = defineProps<{ id?: string }>()
const { can } = useSession()
if (!can('pages:connect')) throw createError({ statusCode: 403 })
const draftId = ref(props.id)
const path = () => 'replies/' + encodeURIComponent(draftId.value || '')
const resource = props.id ? useResource<ReplySet>(path()) : null
const name = ref('')
const originalName = ref('')
const items = ref<ReplyItem[]>([])
const busy = ref(false)
const error = ref('')
const types = [
  { value: 'text', label: 'ຂໍ້ຄວາມ' }, { value: 'image', label: 'ຮູບ' },
  { value: 'video', label: 'ວິດີໂອ' }, { value: 'audio', label: 'ສຽງ' },
]
watch(() => resource?.data.value, set => {
  if (!set) return
  name.value = originalName.value = set.name
  items.value = [...(set.items || [])].sort((a, b) => a.orderIndex - b.orderIndex).map(item => ({ ...item }))
}, { immediate: true })
const valid = computed(() => name.value.trim() && items.value.every(item => item.content.trim() && (item.type === 'text' || /^https:\/\//i.test(item.content.trim()))))
function move(index: number, offset: number) {
  const target = index + offset
  const item = items.value[index]
  const other = items.value[target]
  if (!item || !other) return
  items.value[index] = other
  items.value[target] = item
}
async function upload(event: Event, item: ReplyItem) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file || busy.value) return
  busy.value = true
  error.value = ''
  try { item.content = await uploadMedia(file) }
  catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
async function save() {
  if (!valid.value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const trimmed = name.value.trim()
    if (!draftId.value) {
      draftId.value = (await $fetch<ReplySet>(apiPath('replies'), { method: 'POST', body: { name: trimmed } })).id
      originalName.value = trimmed
    } else if (originalName.value !== trimmed) {
      await $fetch(apiPath(path()), { method: 'PUT', body: { name: trimmed } })
      originalName.value = trimmed
    }
    await $fetch(apiPath(path() + '/items'), { method: 'PUT', body: { items: items.value.map((item, orderIndex) => ({ ...item, orderIndex, content: item.content.trim() })) } })
    await navigateTo('/' + path())
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen :title="id ? 'ແກ້ໄຂຊຸດຂໍ້ຄວາມ' : 'ສ້າງຊຸດຂໍ້ຄວາມ'" :back="id ? '/' + path() : '/replies'">
    <LoadState :status="resource?.status.value || 'success'" @retry="resource?.refresh()">
      <form class="stack" @submit.prevent="save">
        <Card><FieldInput v-model="name" label="ຊື່ຊຸດຂໍ້ຄວາມ" required /></Card>
        <Card v-for="(item, index) in items" :key="index" class="stack">
          <div class="row">
            <h2 class="grow">ຂໍ້ຄວາມ {{ index + 1 }}</h2>
            <ActionButton :disabled="busy || index === 0" aria-label="ເລື່ອນຂຶ້ນ" @click="move(index, -1)">↑</ActionButton>
            <ActionButton :disabled="busy || index === items.length - 1" aria-label="ເລື່ອນລົງ" @click="move(index, 1)">↓</ActionButton>
            <ActionButton :disabled="busy" @click="items.splice(index, 1)">ລຶບ</ActionButton>
          </div>
          <FieldSelect v-model="item.type" label="ປະເພດ" :options="types" />
          <FieldInput v-model="item.content" :label="item.type === 'text' ? 'ຂໍ້ຄວາມ' : 'HTTPS URL'" :multiline="item.type === 'text'" required />
          <label v-if="item.type !== 'text'" class="field">ອັບໂຫຼດ
            <input type="file" :accept="item.type + '/*'" :disabled="busy" @change="upload($event, item)" />
          </label>
          <FieldSwitch v-model="item.isEnabled" label="ເປີດໃຊ້ຂໍ້ຄວາມ" />
        </Card>
        <div><ActionButton :disabled="busy" @click="items.push({ type: 'text', content: '', isEnabled: true, orderIndex: items.length })">ເພີ່ມຂໍ້ຄວາມ</ActionButton></div>
        <Card v-if="items.length">
          <details><summary>ເບິ່ງຕົວຢ່າງ</summary><ReplyPreview :items="items.filter(item => item.isEnabled && !!item.content)" /></details>
        </Card>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <div class="actions"><ActionButton primary submit :disabled="busy || !valid">ບັນທຶກ</ActionButton></div>
      </form>
    </LoadState>
  </Screen>
</template>
