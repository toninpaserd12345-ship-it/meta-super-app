<script setup lang="ts">
import type { AutomationFlow, ItemsResponse, MetaPage } from '../../../types/automation'
const { can } = useSession()
if (!can('pages:read')) throw createError({ statusCode: 403 })
const id = String(useRoute().params.id)
const path = 'automations/' + encodeURIComponent(id)
const { data, status, refresh } = useResource<ItemsResponse<AutomationFlow>>('automations')
const { data: pages } = useResource<ItemsResponse<MetaPage>>('meta/pages')
const flow = computed(() => data.value?.items.find(item => item.id === id))
const page = computed(() => pages.value?.items.find(item => item.id === flow.value?.pageId)?.name || flow.value?.pageId)
const confirm = ref(false)
const mode = ref<'delete' | 'status'>('status')
const busy = ref(false)
const error = ref('')
function ask(action: typeof mode.value) {
  mode.value = action
  confirm.value = true
}
async function apply() {
  if (!flow.value || busy.value || !can('pages:connect')) return
  busy.value = true
  error.value = ''
  try {
    if (mode.value === 'delete') {
      await $fetch(apiPath(path), { method: 'DELETE' })
      await navigateTo('/auto-replies')
    } else {
      await $fetch(apiPath(path + '/status'), { method: 'PATCH', body: { isActive: !flow.value.isActive } })
      await refresh()
    }
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen :title="flow?.name || 'ລາຍລະອຽດກົດ'" back="/auto-replies">
    <template #header><ActionButton v-if="flow && can('pages:connect')" :to="'/auto-replies/' + encodeURIComponent(id) + '/edit'" primary>ແກ້ໄຂ</ActionButton></template>
    <LoadState :status="status" :empty="!flow" @retry="refresh()">
      <Card v-if="flow" class="stack">
        <div class="row"><h2 class="grow">{{ page }}</h2><StatusBadge :active="flow.isActive" /></div>
        <ul><li v-for="target in flow.targets" :key="target.type + ':' + target.value">{{ target.name || target.value }}</li></ul>
        <div v-if="can('pages:connect')" class="row">
          <ActionButton :disabled="busy" @click="ask('status')">{{ flow.isActive ? 'ປິດໃຊ້' : 'ເປີດໃຊ້' }}</ActionButton>
          <ActionButton :disabled="busy" @click="ask('delete')">ລຶບກົດ</ActionButton>
        </div>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <ConfirmModal v-model="confirm" :title="mode === 'delete' ? 'ລຶບກົດນີ້ບໍ?' : flow.isActive ? 'ປິດໃຊ້ກົດນີ້ບໍ?' : 'ເປີດໃຊ້ກົດນີ້ບໍ?'" @confirm="apply" />
      </Card>
    </LoadState>
  </Screen>
</template>
