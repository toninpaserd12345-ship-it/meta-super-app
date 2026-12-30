<script setup lang="ts">
import type { Order } from '~/types/automation'
import { shippingForm } from '~/utils/shipping-providers'
import AnousithShipmentPreparation from './AnousithShipmentPreparation.vue'

const props=defineProps<{order:Order}>()
const emit=defineEmits<{saved:[result?:{state:string;parcelId?:string;trackingId?:string}];close:[]}>()
const {l}=useLocale()
const form=computed(()=>shippingForm(props.order.deliveryCourier))
</script>
<template>
  <AnousithShipmentPreparation v-if="form==='anousith'" :order="order" @close="emit('close')" @saved="emit('saved',$event)"/>
  <AppEditorDialog v-else :model-value="true" max-width="420" @update:model-value="!$event&&emit('close')">
    <v-card class="pa-4">
      <h2 class="text-h6 mb-2">{{order.deliveryCourier}}</h2>
      <p class="mb-4">{{l({lo:'ຂົນສົ່ງນີ້ຍັງບໍ່ຮອງຮັບ Sync. ຈອງກັບຂົນສົ່ງແລ້ວໃສ່ Tracking ໃນ Order.',th:'ขนส่งนี้ยังไม่รองรับ Sync จองกับขนส่งแล้วใส่เลข Tracking ในออเดอร์',en:'This carrier uses manual booking. Add the tracking number to the order after booking.'})}}</p>
      <v-btn block color="primary" variant="flat" @click="emit('close')">{{l({lo:'ກັບໄປ Order',th:'กลับไปออเดอร์',en:'Back to order'})}}</v-btn>
    </v-card>
  </AppEditorDialog>
</template>
