<script setup lang="ts">
import type { ItemsResponse, Order } from '../../types/automation'
const { can } = useSession()
if (!can('pages:read')) throw createError({ statusCode: 403 })
const { data, status, refresh } = useResource<ItemsResponse<Order>>('orders')
const query = ref('')
const filter = ref('')
const filters = [{ value: '', label: 'ທັງໝົດ' }, { value: 'paid', label: 'ຊຳລະແລ້ວ' }, { value: 'unpaid', label: 'ຄ້າງຊຳລະ' }, { value: 'refunded', label: 'ຄືນເງິນແລ້ວ' }]
const visible = computed(() => (data.value?.items || []).filter(item =>
  (!filter.value || item.paymentStatus === filter.value) &&
  [item.orderNumber, item.customerName, item.customerPhone].some(value => value?.toLowerCase().includes(query.value.trim().toLowerCase())),
))
</script>
<template>
  <Screen title="ອໍເດີ" back="/">
    <template #header><ActionButton v-if="can('pages:connect')" primary to="/orders/new">ສ້າງອໍເດີ</ActionButton></template>
    <div class="row">
      <FieldInput v-model="query" label="ຄົ້ນຫາອໍເດີ" type="search" class="grow" />
      <FilterDropdown v-model="filter" label="ການຊຳລະ" :options="filters" />
    </div>
    <LoadState :status="status" :empty="!visible.length" @retry="refresh()">
      <Card class="list">
        <ListRow v-for="item in visible" :key="item.id" :title="item.orderNumber" :subtitle="item.customerName" :to="'/orders/' + encodeURIComponent(item.id)">
          <span>{{ item.totalAmount.toLocaleString('lo-LA') }} {{ item.currency }}</span>
        </ListRow>
      </Card>
    </LoadState>
  </Screen>
</template>
