<script setup lang="ts">
import type { ItemsResponse, Product, AutomationFlow, MetaPage } from '../types/automation'
const { account, can } = useSession()
const products = can('pages:read') ? useResource<ItemsResponse<Product>>('products') : null
const rules = can('pages:read') ? useResource<ItemsResponse<AutomationFlow>>('automations') : null
const pages = can('pages:read') ? useResource<ItemsResponse<MetaPage>>('meta/pages') : null
const metrics = computed(() => [
  { label: 'ສິນຄ້າ', to: '/products', value: products?.data.value?.items.length, status: products?.status.value },
  { label: 'ເພຈທີ່ເຊື່ອມຕໍ່', to: '/meta-pages', value: pages?.data.value?.items.filter(item => item.connected).length, status: pages?.status.value },
  { label: 'ກົດທີ່ເປີດໃຊ້', to: '/auto-replies', value: rules?.data.value?.items.filter(item => item.isActive).length, status: rules?.status.value },
])
</script>
<template>
  <Screen title="Packdee">
    <div><small>Workspace</small><h2>{{ account?.name }}</h2></div>
    <div v-if="can('pages:read')" class="grid">
      <Card v-for="item in metrics" :key="item.to">
        <NuxtLink :to="item.to"><small>{{ item.label }}</small><h1>{{ item.value ?? (item.status === 'error' ? 'ໂຫຼດບໍ່ສຳເລັດ' : '…') }}</h1></NuxtLink>
      </Card>
    </div>
    <Card v-if="can('pages:read')" class="list">
      <ListRow title="ອໍເດີ" to="/orders" />
      <ListRow title="ຊຸດຂໍ້ຄວາມ" to="/replies" />
      <ListRow title="Meta Pages" to="/meta-pages" />
    </Card>
  </Screen>
</template>
