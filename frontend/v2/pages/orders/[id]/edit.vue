<script setup lang="ts">
import type { Order } from '../../../types/automation'
const { can } = useSession()
if (!can('pages:connect')) throw createError({ statusCode: 403 })
const id = encodeURIComponent(String(useRoute().params.id))
const path = 'orders/' + id
const { data, status, refresh } = useResource<Order>(path)
const form = reactive({ paymentStatus: '', fulfillmentStatus: '', deliveryCourier: '', deliveryTracking: '', notes: '' })
watch(data, item => {
  if (!item) return
  form.paymentStatus = item.paymentStatus
  form.fulfillmentStatus = item.fulfillmentStatus
  form.deliveryCourier = item.deliveryCourier || ''
  form.deliveryTracking = item.deliveryTracking || ''
  form.notes = item.notes || ''
}, { immediate: true })
const error = ref('')
const busy = ref(false)
const choices = (values: string[]) => values.map(value => ({ value, label: value }))
async function save() {
  if (!data.value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    await $fetch(apiPath(path + '/status'), { method: 'PUT', body: form })
    await navigateTo('/' + path)
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen title="ແກ້ໄຂສະຖານະອໍເດີ" :back="'/' + path">
    <LoadState :status="status" @retry="refresh()">
      <form class="stack" @submit.prevent="save">
        <Card class="stack">
          <FieldSelect v-model="form.paymentStatus" label="ການຊຳລະ" :options="choices(['unpaid', 'paid', 'refunded'])" />
          <FieldSelect v-model="form.fulfillmentStatus" label="ສະຖານະຈັດສົ່ງ" :options="choices(['pending', 'confirmed', 'shipping', 'delivered', 'cancelled'])" />
          <FieldInput v-model="form.deliveryCourier" label="ບໍລິສັດຂົນສົ່ງ" />
          <FieldInput v-model="form.deliveryTracking" label="ເລກຕິດຕາມ" />
          <FieldInput v-model="form.notes" label="ໝາຍເຫດ" multiline />
        </Card>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <div class="actions"><ActionButton primary submit :disabled="busy">ບັນທຶກ</ActionButton></div>
      </form>
    </LoadState>
  </Screen>
</template>
