<script setup lang="ts">
import type { ItemsResponse, Product } from '../../../types/automation'
const { can } = useSession()
if (!can('pages:read')) throw createError({ statusCode: 403 })
const id = String(useRoute().params.id)
const { data, status, refresh } = useResource<ItemsResponse<Product>>('products')
const item = computed(() => data.value?.items.find(product => product.id === id))
const confirm = ref(false)
const busy = ref(false)
const error = ref('')
async function remove() {
  if (!can('pages:connect') || busy.value) return
  busy.value = true
  try {
    await $fetch(apiPath('products/' + encodeURIComponent(id)), { method: 'DELETE' })
    await navigateTo('/products')
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen :title="item?.name || 'ລາຍລະອຽດສິນຄ້າ'" back="/products">
    <template #header><ActionButton v-if="item && can('pages:connect')" :to="'/products/' + encodeURIComponent(id) + '/edit'" primary>ແກ້ໄຂ</ActionButton></template>
    <LoadState :status="status" :empty="!item" @retry="refresh()">
      <Card v-if="item" class="stack">
        <img v-if="item.imageUrl" :src="item.imageUrl" width="240" :alt="item.name" />
        <h2>{{ item.salePrice == null ? item.price : item.salePrice.toLocaleString('lo-LA') + ' ' + (item.currency || 'LAK') }}</h2>
        <p>{{ item.description }}</p>
        <p class="muted">{{ item.code }} · {{ item.category }} · {{ item.quantity ?? '—' }} ໃນສາງ</p>
        <div v-if="can('pages:connect')"><ActionButton :disabled="busy" @click="confirm = true">ລຶບສິນຄ້າ</ActionButton></div>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <ConfirmModal v-model="confirm" title="ລຶບສິນຄ້ານີ້ບໍ?" @confirm="remove" />
      </Card>
      <ProductStock v-if="item" :id="item.id" />
    </LoadState>
  </Screen>
</template>
