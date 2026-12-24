<script setup lang="ts">
import type { ItemsResponse, Warehouse } from '../../types/automation'
const { can } = useSession()
if (!can('pages:read')) throw createError({ statusCode: 403 })
const { data, status, refresh } = useResource<ItemsResponse<Warehouse>>('warehouses')
const query = ref('')
const filter = ref('')
const types = [{ value: '', label: 'ທັງໝົດ' }, { value: 'warehouse', label: 'ສາງ' }, { value: 'shop', label: 'ຮ້ານ' }]
const visible = computed(() => (data.value?.items || []).filter(item =>
  (!filter.value || filter.value === item.type) &&
  [item.name, item.code].some(value => value.toLowerCase().includes(query.value.trim().toLowerCase())),
))
</script>
<template>
  <Screen title="ສາງ ແລະ ຮ້ານ" back="/settings">
    <template #header><ActionButton v-if="can('pages:connect')" primary to="/warehouses/new">ເພີ່ມສະຖານທີ່</ActionButton></template>
    <div class="row">
      <FieldInput v-model="query" class="grow" type="search" label="ຄົ້ນຫາ" />
      <FilterDropdown v-model="filter" label="ປະເພດ" :options="types" />
    </div>
    <LoadState :status="status" :empty="!visible.length" @retry="refresh()">
      <Card class="list">
        <ListRow v-for="item in visible" :key="item.id" :title="item.name" :subtitle="item.code" :to="'/warehouses/' + encodeURIComponent(item.id)">
          <StatusBadge :active="item.isActive" />
        </ListRow>
      </Card>
    </LoadState>
  </Screen>
</template>
