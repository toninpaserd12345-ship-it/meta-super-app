<script setup lang="ts">
type Preference = { type: string; frequency: string; enabled: boolean }
const { can } = useSession()
if (!can('settings:read')) throw createError({ statusCode: 403 })
const { data, status, refresh } = useResource<{ items: Preference[] }>('settings/notifications')
const items = ref<Preference[]>([])
const busy = ref(false)
const error = ref('')
const saved = ref(false)
const names: Record<string, string> = {
  new_lead: 'ລູກຄ້າໃໝ່', order_updates: 'ສະຖານະອໍເດີ', ad_performance: 'ຜົນໂຄສະນາ',
  connection_health: 'ສະຖານະການເຊື່ອມຕໍ່', weekly_summary: 'ສະຫຼຸບປະຈຳອາທິດ',
}
const frequencies: Record<string, string[]> = {
  new_lead: ['instant', 'hourly', 'daily'], order_updates: ['instant', 'daily'],
  ad_performance: ['instant', 'daily', 'weekly'], connection_health: ['instant', 'daily'], weekly_summary: ['weekly'],
}
const labels: Record<string, string> = { instant: 'ທັນທີ', hourly: 'ທຸກຊົ່ວໂມງ', daily: 'ທຸກມື້', weekly: 'ທຸກອາທິດ' }
watch(data, value => { if (value) items.value = value.items.map(item => ({ ...item })) }, { immediate: true })
async function submit() {
  if (!can('settings:update') || busy.value) return
  busy.value = true
  saved.value = false
  error.value = ''
  try {
    const result = await $fetch<{ items: Preference[] }>(apiPath('settings/notifications'), { method: 'PUT', body: { items: items.value } })
    items.value = result.items.map(item => ({ ...item }))
    saved.value = true
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen title="ການແຈ້ງເຕືອນ" back="/settings">
    <LoadState :status="status" :empty="!items.length" @retry="refresh()">
      <form class="stack" @submit.prevent="submit" @change="saved = false">
        <Card v-for="item in items" :key="item.type" class="stack">
          <h2>{{ names[item.type] || item.type }}</h2>
          <template v-if="can('settings:update')">
            <FieldSwitch v-model="item.enabled" label="ເປີດແຈ້ງເຕືອນ" :disabled="busy" />
            <FieldSelect v-model="item.frequency" label="ຄວາມຖີ່" :options="(frequencies[item.type] || [item.frequency]).map(value => ({ value, label: labels[value] || value }))" :disabled="busy" />
          </template>
          <p v-else>{{ item.enabled ? labels[item.frequency] || item.frequency : 'ປິດໄວ້' }}</p>
        </Card>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <p v-if="saved" role="status">ບັນທຶກແລ້ວ</p>
        <div v-if="can('settings:update')" class="actions"><ActionButton primary submit :disabled="busy">ບັນທຶກ</ActionButton></div>
      </form>
    </LoadState>
  </Screen>
</template>
