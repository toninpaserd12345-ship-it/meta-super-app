<script setup lang="ts">
import type { ItemsResponse, MetaPage, Order, Product, Warehouse } from '../../types/automation'
const { can } = useSession()
if (!can('pages:connect')) throw createError({ statusCode: 403 })
const products = useResource<ItemsResponse<Product>>('products')
const warehouses = useResource<ItemsResponse<Warehouse>>('warehouses')
const pages = useResource<ItemsResponse<MetaPage>>('meta/pages')
const options = (items: { id: string; name: string }[], placeholder: string) => [
  { value: '', label: placeholder }, ...items.map(item => ({ value: item.id, label: item.name })),
]
const form = reactive({
  customerName: '', customerPhone: '', customerAddress: '', warehouseId: '', pageId: '',
  discount: 0, shippingFee: 0, currency: 'LAK', paymentStatus: 'unpaid', paymentMethod: 'Bank Transfer',
  deliveryCourier: '', deliveryTracking: '', notes: '',
})
const items = ref([{ productId: '', quantity: 1, unitPrice: 0, color: '', size: '' }])
const busy = ref(false)
const confirm = ref(false)
const error = ref('')
const subtotal = computed(() => items.value.reduce((sum, item) => sum + Number(item.quantity) * Number(item.unitPrice), 0))
const total = computed(() => Math.max(0, subtotal.value + Number(form.shippingFee) - Number(form.discount)))
function setProduct(item: typeof items.value[number]) {
  const product = products.data.value?.items.find(value => value.id === item.productId)
  item.unitPrice = product?.salePrice ?? 0
  item.color = ''
  item.size = ''
}
function validOrder() {
  return !!form.customerName.trim() && items.value.length > 0 &&
    [form.discount, form.shippingFee].every(value => Number.isFinite(Number(value)) && Number(value) >= 0) &&
    items.value.every(item => products.data.value?.items.some(product => product.id === item.productId) &&
      Number.isInteger(Number(item.quantity)) && Number(item.quantity) > 0 && Number.isFinite(Number(item.unitPrice)) && Number(item.unitPrice) >= 0)
}
async function submit() {
  if (busy.value || !validOrder()) return
  busy.value = true
  error.value = ''
  try {
    const result = await $fetch<Order>(apiPath('orders'), {
      method: 'POST',
      body: {
        ...form, customerName: form.customerName.trim(), customerPhone: form.customerPhone.trim(),
        discount: Number(form.discount), shippingFee: Number(form.shippingFee),
        fulfillmentStatus: form.paymentStatus === 'paid' ? 'confirmed' : 'pending',
        items: items.value.map(item => ({ ...item, quantity: Number(item.quantity), unitPrice: Number(item.unitPrice) })),
      },
    })
    await navigateTo('/orders/' + encodeURIComponent(result.id))
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen title="ສ້າງອໍເດີ" back="/orders">
    <form class="stack" @submit.prevent="confirm = validOrder()">
      <Card class="stack">
        <h2>ລູກຄ້າ</h2>
        <FieldInput v-model="form.customerName" label="ຊື່ລູກຄ້າ" required />
        <FieldInput v-model="form.customerPhone" label="ເບີໂທ" type="tel" />
        <FieldInput v-model="form.customerAddress" label="ທີ່ຢູ່" multiline />
        <FieldSelect v-model="form.warehouseId" label="ສາງ" :options="options(warehouses.data.value?.items.filter(item => item.isActive) || [], 'ສາງຫຼັກ')" />
        <FieldSelect v-model="form.pageId" label="ເພຈ" :options="options(pages.data.value?.items || [], 'ເລືອກເພຈ')" />
      </Card>
      <LoadState :status="products.status.value" @retry="products.refresh()">
        <Card v-for="(item, index) in items" :key="index" class="stack">
          <div class="row"><h2 class="grow">ສິນຄ້າ {{ index + 1 }}</h2><ActionButton :disabled="items.length === 1" @click="items.splice(index, 1)">ລຶບ</ActionButton></div>
          <FieldSelect v-model="item.productId" label="ສິນຄ້າ" :options="options(products.data.value?.items || [], 'ເລືອກສິນຄ້າ')" required @update:model-value="setProduct(item)" />
          <div class="grid">
            <FieldInput v-model="item.quantity" label="ຈຳນວນ" type="number" required />
            <FieldInput v-model="item.unitPrice" label="ລາຄາຕໍ່ອັນ" type="number" required />
            <FieldInput v-model="item.color" label="ສີ" />
            <FieldInput v-model="item.size" label="ຂະໜາດ" />
          </div>
        </Card>
        <div><ActionButton @click="items.push({ productId: '', quantity: 1, unitPrice: 0, color: '', size: '' })">ເພີ່ມສິນຄ້າ</ActionButton></div>
      </LoadState>
      <Card class="stack">
        <h2>ການຊຳລະ ແລະ ຈັດສົ່ງ</h2>
        <div class="grid">
          <FieldInput v-model="form.discount" label="ສ່ວນຫຼຸດ" type="number" />
          <FieldInput v-model="form.shippingFee" label="ຄ່າຈັດສົ່ງ" type="number" />
          <FieldInput v-model="form.currency" label="ສະກຸນເງິນ" />
          <FieldSelect v-model="form.paymentStatus" label="ສະຖານະຊຳລະ" :options="[{ value: 'unpaid', label: 'ຄ້າງຊຳລະ' }, { value: 'paid', label: 'ຊຳລະແລ້ວ' }]" />
          <FieldSelect v-model="form.paymentMethod" label="ວິທີຊຳລະ" :options="['Bank Transfer', 'Cash', 'COD'].map(value => ({ value, label: value }))" />
          <FieldInput v-model="form.deliveryCourier" label="ບໍລິສັດຂົນສົ່ງ" />
          <FieldInput v-model="form.deliveryTracking" label="ເລກຕິດຕາມ" />
        </div>
        <FieldInput v-model="form.notes" label="ໝາຍເຫດ" multiline />
        <strong>ລວມ {{ total.toLocaleString('lo-LA') }} {{ form.currency }}</strong>
      </Card>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <div class="actions"><ActionButton primary submit :disabled="busy || !validOrder()">ກວດຄືນອໍເດີ</ActionButton></div>
      <ConfirmModal v-model="confirm" title="ສ້າງອໍເດີນີ້ບໍ?" @confirm="submit"><p>{{ total.toLocaleString('lo-LA') }} {{ form.currency }}</p></ConfirmModal>
    </form>
  </Screen>
</template>
