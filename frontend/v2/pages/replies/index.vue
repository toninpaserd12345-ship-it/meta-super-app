<script setup lang="ts">
import type { ReplySet } from '../../types/automation'
const { can } = useSession()
if (!can('pages:read')) throw createError({ statusCode: 403 })
const { data, status, refresh } = useResource<ReplySet[]>('replies')
const query = ref('')
const visible = computed(() => (data.value || []).filter(item => item.name.toLowerCase().includes(query.value.trim().toLowerCase())))
</script>
<template>
  <Screen title="ຊຸດຂໍ້ຄວາມ">
    <template #header><ActionButton v-if="can('pages:connect')" to="/replies/new" primary>ສ້າງຊຸດ</ActionButton></template>
    <FieldInput v-model="query" type="search" label="ຄົ້ນຫາຊຸດຂໍ້ຄວາມ" />
    <LoadState :status="status" :empty="!visible.length" @retry="refresh()">
      <Card class="list">
        <ListRow v-for="item in visible" :key="item.id" :title="item.name" :subtitle="(item.items?.length ?? 0) + ' ຂໍ້ຄວາມ'" :to="'/replies/' + encodeURIComponent(item.id)" />
      </Card>
    </LoadState>
  </Screen>
</template>
