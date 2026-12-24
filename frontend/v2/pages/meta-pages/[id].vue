<script setup lang="ts">
import type { ItemsResponse, MetaPage } from '../../types/automation'
const { can } = useSession()
if (!can('pages:read')) throw createError({ statusCode: 403 })
const id = String(useRoute().params.id)
const { data, status, refresh } = useResource<ItemsResponse<MetaPage & { category?: string; tokenReady?: boolean }>>('meta/pages')
const page = computed(() => data.value?.items.find(item => item.id === id))
const confirm = ref(false)
const busy = ref(false)
const error = ref('')
async function change() {
  if (!can('pages:connect') || !page.value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    await $fetch(apiPath('meta/pages/' + (page.value.connected ? 'disconnect' : 'connect')), { method: 'POST', body: { pageId: id } })
    await refresh()
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen :title="page?.name || 'Meta Page'" back="/meta-pages">
    <LoadState :status="status" :empty="!page" @retry="refresh()">
      <Card v-if="page" class="stack">
        <div class="row"><p class="grow">{{ page.category || 'Meta' }}</p><StatusBadge :active="page.connected" /></div>
        <div v-if="can('pages:connect')">
          <ActionButton :disabled="busy || (!page.connected && page.tokenReady === false)" @click="confirm = true">{{ page.connected ? 'ຕັດການເຊື່ອມຕໍ່' : 'ເຊື່ອມຕໍ່' }}</ActionButton>
        </div>
        <p v-if="error" role="alert" class="error">{{ error }}</p>
        <ConfirmModal v-model="confirm" :title="page.connected ? 'ຕັດການເຊື່ອມຕໍ່ເພຈນີ້ບໍ?' : 'ເຊື່ອມຕໍ່ເພຈນີ້ບໍ?'" @confirm="change" />
      </Card>
    </LoadState>
  </Screen>
</template>
