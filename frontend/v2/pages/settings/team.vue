<script setup lang="ts">
type Member = { role: string; user: { id: string; name: string; email: string } }
const { can, session } = useSession()
if (!can('users:read')) throw createError({ statusCode: 403 })
const { data, status, refresh } = useResource<Member[]>('team')
const roles = ['employee', 'manager', 'admin'].map(value => ({ value, label: value }))
const query = ref('')
const memberToRemove = ref<Member>()
const confirmation = ref(false)
const busy = ref(false)
const error = ref('')
const visible = computed(() => (data.value || []).filter(item =>
  [item.user.name, item.user.email].some(value => value.toLowerCase().includes(query.value.trim().toLowerCase())),
))
const ownAccount = (member: Member) => String(session.value?.user.id) === member.user.id
function ask(member: Member) {
  memberToRemove.value = member
  confirmation.value = true
}
async function update(member: Member, action: 'PUT' | 'DELETE', role?: string) {
  if (busy.value || member.role === 'owner' || (action === 'PUT' && (!can('users:update') || !role || role === member.role)) ||
    (action === 'DELETE' && (!can('users:remove') || ownAccount(member)))) return
  busy.value = true
  error.value = ''
  try {
    await $fetch(apiPath('team/' + encodeURIComponent(member.user.id)), { method: action, body: role ? { role } : undefined })
  } catch (failure) { error.value = errorText(failure) }
  finally { await refresh(); busy.value = false }
}
</script>
<template>
  <Screen title="ສະມາຊິກທີມ" back="/settings">
    <template #header><ActionButton v-if="can('users:invite')" to="/settings/invite" primary>ເຊີນສະມາຊິກ</ActionButton></template>
    <FieldInput v-model="query" label="ຄົ້ນຫາສະມາຊິກ" type="search" />
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <LoadState :status="status" :empty="!visible.length" @retry="refresh()">
      <Card v-for="item in visible" :key="item.user.id" class="stack">
        <div><h2>{{ item.user.name }}</h2><p class="muted">{{ item.user.email }}</p></div>
        <div class="row">
          <FieldSelect v-if="item.role !== 'owner' && can('users:update')" :key="item.role" :model-value="item.role" label="ບົດບາດ" :options="roles.some(role => role.value === item.role) ? roles : [{ value: item.role, label: item.role }, ...roles]" :disabled="busy" @update:model-value="update(item, 'PUT', $event)" />
          <StatusBadge v-else>{{ item.role }}</StatusBadge>
          <ActionButton v-if="item.role !== 'owner' && !ownAccount(item) && can('users:remove')" :disabled="busy" @click="ask(item)">ຖອນອອກ</ActionButton>
        </div>
      </Card>
    </LoadState>
    <ConfirmModal v-model="confirmation" title="ຖອນສະມາຊິກນີ້ອອກບໍ?" @confirm="memberToRemove && update(memberToRemove, 'DELETE')">
      <p>{{ memberToRemove?.user.name }}</p>
    </ConfirmModal>
  </Screen>
</template>
