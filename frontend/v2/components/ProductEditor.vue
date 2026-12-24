<script setup lang="ts">
import type { ItemsResponse, Product } from '../types/automation'
const props = defineProps<{ id?: string }>()
const { can } = useSession()
if (!can('pages:connect')) throw createError({ statusCode: 403 })
const resource = props.id ? useResource<ItemsResponse<Product>>('products') : null
const original = computed(() => resource?.data.value?.items.find(item => item.id === props.id))
const textFields = [
  ['code', 'ລະຫັດ'], ['barcode', 'ບາໂຄດ'], ['category', 'ໝວດ'], ['unit', 'ຫົວໜ່ວຍ'],
  ['currency', 'ສະກຸນເງິນ'], ['colors', 'ສີ'], ['sizes', 'ຂະໜາດ'],
] as const
const numbers = [
  ['salePrice', 'ລາຄາຂາຍ'], ['cost', 'ຕົ້ນທຶນ'], ['quantity', 'ຈຳນວນ'], ['minStock', 'ສະຕັອກຂັ້ນຕ່ຳ'],
  ['weight', 'ນ້ຳໜັກ'], ['packagingCost', 'ຄ່າຫຸ້ມຫໍ່'], ['shippingCostStore', 'ຄ່າຈັດສົ່ງ'], ['targetProfit', 'ກຳໄລເປົ້າໝາຍ'],
] as const
const form = reactive({
  name: '', price: '', description: '', imageUrl: '', galleryUrls: '', status: 'active', variants: '',
  code: '', barcode: '', category: '', unit: '', currency: 'LAK', colors: '', sizes: '',
  salePrice: '', cost: '', quantity: '', minStock: '', weight: '', packagingCost: '', shippingCostStore: '', targetProfit: '',
})
const initialized = ref(false)
watch(original, item => {
  if (!item || initialized.value) return
  for (const key of Object.keys(form) as (keyof typeof form)[]) form[key] = String(item[key] ?? '')
  initialized.value = true
}, { immediate: true })
const busy = ref(false)
const error = ref('')
const back = props.id ? '/products/' + encodeURIComponent(props.id) : '/products'
async function pick(event: Event) {
  const file = (event.target as HTMLInputElement).files?.[0]
  if (!file || busy.value) return
  busy.value = true
  error.value = ''
  try { form.imageUrl = await uploadMedia(file) }
  catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
async function save() {
  if (busy.value || !form.name.trim() || (!form.price.trim() && form.salePrice === '')) return
  busy.value = true
  error.value = ''
  try {
    const numeric = Object.fromEntries(numbers.map(([key]) => [key, form[key] === '' ? null : Number(form[key])]))
    if (Object.values(numeric).some(value => value !== null && (!Number.isFinite(value) || value < 0))) throw new Error('ກວດຄືນຄ່າຕົວເລກ')
    if (form.variants && !Array.isArray(JSON.parse(form.variants))) throw new Error('ຂໍ້ມູນຕົວເລືອກບໍ່ຖືກຕ້ອງ')
    await $fetch(apiPath('products'), {
      method: 'POST',
      body: { ...form, ...numeric, id: props.id, name: form.name.trim(), price: form.price.trim() || form.salePrice + ' ' + form.currency },
    })
    await navigateTo(back)
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen :title="id ? 'ແກ້ໄຂສິນຄ້າ' : 'ເພີ່ມສິນຄ້າ'" :back="back">
    <LoadState :status="resource?.status.value || 'success'" :empty="Boolean(id && !original)" @retry="resource?.refresh()">
      <form class="stack" @submit.prevent="save">
        <Card class="stack">
          <FieldInput v-model="form.name" label="ຊື່ສິນຄ້າ" required />
          <FieldInput v-model="form.price" label="ລາຄາສະແດງ" />
          <FieldInput v-model="form.salePrice" label="ລາຄາຂາຍ" type="number" />
          <FieldInput v-model="form.description" label="ລາຍລະອຽດ" multiline />
          <FieldInput v-model="form.imageUrl" label="URL ຮູບສິນຄ້າ" />
          <label class="field">ອັບໂຫຼດຮູບ<input type="file" accept="image/*" :disabled="busy" @change="pick" /></label>
          <details>
            <summary>ຂໍ້ມູນເພີ່ມຕື່ມ</summary>
            <div class="grid">
              <FieldInput v-for="[key, label] in textFields" :key="key" v-model="form[key]" :label="label" />
              <FieldInput v-for="[key, label] in numbers.slice(1)" :key="key" v-model="form[key]" :label="label" type="number" />
              <FieldSelect v-model="form.status" label="ສະຖານະ" :options="[{ value: 'active', label: 'ເປີດໃຊ້' }, { value: 'inactive', label: 'ປິດໃຊ້' }]" />
              <FieldInput v-model="form.galleryUrls" label="Gallery URLs" multiline />
              <FieldInput v-model="form.variants" label="Variants (JSON)" multiline />
            </div>
          </details>
        </Card>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <div class="actions"><ActionButton primary submit :disabled="busy || !form.name.trim() || (!form.price.trim() && form.salePrice === '')">ບັນທຶກ</ActionButton></div>
      </form>
    </LoadState>
  </Screen>
</template>
