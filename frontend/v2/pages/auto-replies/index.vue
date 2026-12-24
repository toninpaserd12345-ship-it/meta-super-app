<script setup lang="ts">
import type { AutomationFlow, ItemsResponse, MetaPage } from '../../types/automation'
const { can } = useSession()
if (!can('pages:read')) throw createError({ statusCode: 403 })
const { data, status, refresh } = useResource<ItemsResponse<AutomationFlow>>('automations')
const { data: pages } = useResource<ItemsResponse<MetaPage>>('meta/pages')
const query = ref('')
const filter = ref('')
const filters = [{ value: '', label: 'ທັງໝົດ' }, { value: 'active', label: 'ເປີດໃຊ້' }, { value: 'paused', label: 'ປິດໃຊ້' }]
const pageName = (id: string) => pages.value?.items.find(item => item.id === id)?.name || id
const visible = computed(() => (data.value?.items || []).filter(item =>
  (!filter.value || item.isActive === (filter.value === 'active')) &&
  [item.name, pageName(item.pageId)].some(label => label.toLowerCase().includes(query.value.trim().toLowerCase())),
))
</script>
<template>
  <Screen title="ຕອບອັດຕະໂນມັດ">
    <template #header><ActionButton v-if="can('pages:connect')" to="/auto-replies/new" primary>ສ້າງກົດ</ActionButton></template>
    <div class="row">
      <FieldInput v-model="query" class="grow" type="search" label="ຄົ້ນຫາກົດ" />
      <FilterDropdown v-model="filter" label="ສະຖານະ" :options="filters" />
    </div>
    <LoadState :status="status" :empty="!visible.length" @retry="refresh()">
      <Card v-for="item in visible" :key="item.id">
        <ListRow :title="item.name" :subtitle="pageName(item.pageId) + ' · ' + (item.targets?.length || 0) + ' ເປົ້າໝາຍ'" :to="'/auto-replies/' + encodeURIComponent(item.id)">
          <StatusBadge :active="item.isActive" />
        </ListRow>
        <details><summary>ເປົ້າໝາຍ</summary><p v-for="target in item.targets" :key="target.type + ':' + target.value">{{ target.name || target.value }}</p></details>
      </Card>
    </LoadState>
  </Screen>
</template>
