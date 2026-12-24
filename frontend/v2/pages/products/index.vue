<script setup lang="ts">
import type { ItemsResponse, Product } from '../../types/automation'
const { can } = useSession()
if (!can('pages:read')) throw createError({ statusCode: 403 })
const { data, status, refresh } = useResource<ItemsResponse<Product>>('products')
const query = ref('')
const category = ref('')
const categories = computed(() => [
  { value: '', label: 'ທັງໝົດ' },
  ...[...new Set((data.value?.items || []).flatMap(item => item.category ? [item.category] : []))].sort().map(value => ({ value, label: value })),
])
const visible = computed(() => (data.value?.items || []).filter(item =>
  (!category.value || item.category === category.value) &&
  [item.name, item.code, item.barcode].some(value => value?.toLowerCase().includes(query.value.trim().toLowerCase())),
))
</script>
<template>
  <Screen title="ສິນຄ້າ">
    <template #header><ActionButton v-if="can('pages:connect')" to="/products/new" primary>ເພີ່ມສິນຄ້າ</ActionButton></template>
    <div class="row">
      <FieldInput v-model="query" class="grow" type="search" label="ຄົ້ນຫາສິນຄ້າ" />
      <FilterDropdown v-model="category" label="ໝວດ" :options="categories" />
    </div>
    <LoadState :status="status" :empty="!visible.length" @retry="refresh()">
      <Card class="list">
        <ListRow v-for="item in visible" :key="item.id" :title="item.name" :image="item.imageUrl" :subtitle="item.salePrice == null ? item.price : item.salePrice.toLocaleString('lo-LA') + ' ' + (item.currency || 'LAK')" :to="'/products/' + encodeURIComponent(item.id)">
          <StatusBadge>{{ item.quantity ?? '—' }} ໃນສາງ</StatusBadge>
        </ListRow>
      </Card>
    </LoadState>
  </Screen>
</template>
