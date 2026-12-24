<script setup lang="ts">
import type { ItemsResponse, Warehouse, WarehouseStock } from '../types/automation'
const props = defineProps<{ id: string }>()
const { can } = useSession()
const path = 'products/' + encodeURIComponent(props.id) + '/stock'
const { data, status, refresh } = useResource<ItemsResponse<WarehouseStock>>(path)
const { data: locations } = useResource<ItemsResponse<Warehouse>>('warehouses')
const workspace = ref('')
const quantity = ref<string | number>('')
const threshold = ref<string | number>('')
const busy = ref(false)
const error = ref('')
const saved = ref(false)
const options = computed(() => [
  { value: '', label: 'ເລືອກສາງ' },
  ...(locations.value?.items || []).map(item => ({ value: item.id, label: item.name })),
])
watch(workspace, id => {
  const stock = data.value?.items.find(item => item.warehouseId === id)
  quantity.value = stock?.quantity ?? 0
  threshold.value = stock?.alertThreshold ?? 0
  saved.value = false
})
async function submit() {
  const validCount = (value: string | number) => value !== '' && Number.isInteger(Number(value)) && Number(value) >= 0
  if (busy.value || !workspace.value || !can('pages:connect') || !validCount(quantity.value) || !validCount(threshold.value)) return
  busy.value = true
  saved.value = false
  error.value = ''
  try {
    await $fetch(apiPath(path), { method: 'POST', body: { warehouseId: workspace.value, quantity: Number(quantity.value), alertThreshold: Number(threshold.value) } })
    await refresh()
    saved.value = true
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Card class="stack">
    <h2>ສະຕັອກແຍກຕາມສາງ</h2>
    <LoadState :status="status" @retry="refresh()">
      <p v-for="item in data?.items || []" :key="item.id">{{ item.warehouse?.name || options.find(option => option.value === item.warehouseId)?.label || item.warehouseId }} · {{ item.quantity }}</p>
      <p v-if="!data?.items.length" class="muted">ຍັງບໍ່ມີສະຕັອກໃນສາງ</p>
      <details v-if="can('pages:connect') && options.length > 1">
        <summary>ປັບສະຕັອກ</summary>
        <form class="stack" @submit.prevent="submit">
          <FieldSelect v-model="workspace" label="ສາງ" :options="options" required />
          <FieldInput v-model="quantity" type="number" label="ຈຳນວນ" required />
          <FieldInput v-model="threshold" type="number" label="ຈຳນວນເຕືອນ" required />
          <p v-if="error" role="alert" class="error">{{ error }}</p>
          <p v-if="saved" role="status">ບັນທຶກແລ້ວ</p>
          <ActionButton primary submit :disabled="busy || !workspace">ບັນທຶກ</ActionButton>
        </form>
      </details>
    </LoadState>
  </Card>
</template>
