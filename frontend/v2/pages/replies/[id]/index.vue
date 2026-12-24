<script setup lang="ts">
import type { ReplySet } from '../../../types/automation'
const { can } = useSession()
if (!can('pages:read')) throw createError({ statusCode: 403 })
const path = 'replies/' + encodeURIComponent(String(useRoute().params.id))
const { data, status, refresh } = useResource<ReplySet>(path)
const confirm = ref(false)
const busy = ref(false)
const error = ref('')
const items = computed(() => [...(data.value?.items || [])].sort((a, b) => a.orderIndex - b.orderIndex))
async function remove() {
  if (!can('pages:connect') || busy.value) return
  busy.value = true
  try {
    await $fetch(apiPath(path), { method: 'DELETE' })
    await navigateTo('/replies')
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen :title="data?.name || 'ຊຸດຂໍ້ຄວາມ'" back="/replies">
    <template #header><ActionButton v-if="data && can('pages:connect')" :to="'/' + path + '/edit'" primary>ແກ້ໄຂ</ActionButton></template>
    <LoadState :status="status" :empty="!data" @retry="refresh()">
      <Card class="stack">
        <ReplyPreview :items="items.filter(item => item.isEnabled)" />
        <p v-if="!items.some(item => item.isEnabled)" class="muted">ຍັງບໍ່ມີຂໍ້ຄວາມເປີດໃຊ້</p>
        <div v-if="can('pages:connect')"><ActionButton :disabled="busy" @click="confirm = true">ລຶບຊຸດຂໍ້ຄວາມ</ActionButton></div>
        <p v-if="error" role="alert" class="error">{{ error }}</p>
        <ConfirmModal v-model="confirm" title="ລຶບຊຸດຂໍ້ຄວາມນີ້ບໍ?" @confirm="remove" />
      </Card>
    </LoadState>
  </Screen>
</template>
