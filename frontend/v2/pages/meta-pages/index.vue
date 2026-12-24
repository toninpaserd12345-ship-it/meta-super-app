<script setup lang="ts">
import type { ItemsResponse, MetaPage } from '../../types/automation'
const { can } = useSession()
if (!can('pages:read')) throw createError({ statusCode: 403 })
const { data, status, refresh } = useResource<ItemsResponse<MetaPage & { category?: string; pictureUrl?: string }>>('meta/pages')
const route = useRoute()
const query = ref('')
const filter = ref('')
const filters = [{ label: 'ທັງໝົດ', value: '' }, { label: 'ເຊື່ອມຕໍ່ແລ້ວ', value: 'connected' }, { label: 'ຍັງບໍ່ເຊື່ອມຕໍ່', value: 'available' }]
const visible = computed(() => (data.value?.items || []).filter(page =>
  (!filter.value || page.connected === (filter.value === 'connected')) && page.name.toLowerCase().includes(query.value.trim().toLowerCase()),
))
</script>
<template>
  <Screen title="Meta Pages" back="/">
    <template #header><ActionButton v-if="can('pages:connect')" primary to="/meta-pages/connect">ເຊື່ອມຕໍ່</ActionButton></template>
    <Card v-if="route.query.meta === 'connected'" role="status">ເຊື່ອມຕໍ່ Facebook ແລ້ວ</Card>
    <Card v-else-if="route.query.meta === 'error'" role="alert">{{ route.query.reason || 'ເຊື່ອມຕໍ່ Facebook ບໍ່ສຳເລັດ' }}</Card>
    <div class="row">
      <FieldInput v-model="query" type="search" label="ຄົ້ນຫາເພຈ" class="grow" />
      <FilterDropdown v-model="filter" label="ສະຖານະ" :options="filters" />
    </div>
    <LoadState :status="status" :empty="!visible.length" @retry="refresh()">
      <Card class="list">
        <ListRow v-for="page in visible" :key="page.id" :title="page.name" :subtitle="page.category" :image="page.pictureUrl" :to="'/meta-pages/' + encodeURIComponent(page.id)">
          <StatusBadge :active="page.connected" />
        </ListRow>
      </Card>
    </LoadState>
  </Screen>
</template>
