<script setup lang="ts">
import type { Order } from '../../../types/automation'
const { can, account } = useSession()
if (!can('pages:read')) throw createError({ statusCode: 403 })
const id = encodeURIComponent(String(useRoute().params.id))
const { data, status, refresh } = useResource<Order>('orders/' + id)
const print = () => window.print()
</script>
<template>
  <Screen :title="data?.orderNumber || 'ລາຍລະອຽດອໍເດີ'" back="/orders">
    <template #header><ActionButton v-if="data && can('pages:connect')" primary :to="'/orders/' + id + '/edit'">ແກ້ໄຂ</ActionButton></template>
    <LoadState :status="status" @retry="refresh()">
      <Card v-if="data" class="stack receipt">
        <h2>{{ account?.name }} · {{ data.orderNumber }}</h2>
        <p>{{ data.customerName }} · {{ data.customerPhone }}</p>
        <p>{{ data.customerAddress }}</p>
        <p class="muted">{{ data.paymentStatus }} · {{ data.fulfillmentStatus }} · {{ data.deliveryTracking }}</p>
        <ul><li v-for="item in data.items" :key="item.id">{{ item.productName }} {{ item.color }} {{ item.size }} × {{ item.quantity }} · {{ item.totalPrice.toLocaleString('lo-LA') }}</li></ul>
        <p>ສ່ວນຫຼຸດ {{ data.discount.toLocaleString('lo-LA') }} · ຄ່າຈັດສົ່ງ {{ data.shippingFee.toLocaleString('lo-LA') }}</p>
        <strong>ລວມ {{ data.totalAmount.toLocaleString('lo-LA') }} {{ data.currency }}</strong>
        <div class="no-print"><ActionButton @click="print">ພິມໃບບິນ</ActionButton></div>
      </Card>
    </LoadState>
  </Screen>
</template>
<style>
@media print {
  .bar, .bottom, .no-print { display: none; }
  .receipt { border: 0; }
}
</style>
