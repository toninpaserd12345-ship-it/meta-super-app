<script setup lang="ts">
const { session, account, can, switchWorkspace, logout } = useSession()
const chosen = ref(account.value?.id || '')
const busy = ref(false)
const error = ref('')
async function run(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try { await action() }
  catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen title="ຕັ້ງຄ່າ">
    <Card class="stack">
      <div><h2>{{ session?.user.name }}</h2><p class="muted">{{ session?.user.email }}</p></div>
      <FieldSelect v-model="chosen" label="Workspace" :options="session?.user.accounts.map(item => ({ value: item.account.id, label: item.account.name })) || []" />
      <div class="row">
        <ActionButton :disabled="busy || !chosen || chosen === account?.id" @click="run(() => switchWorkspace(chosen))">ປ່ຽນ Workspace</ActionButton>
        <ActionButton :disabled="busy" @click="run(logout)">ອອກຈາກລະບົບ</ActionButton>
      </div>
      <p v-if="error" role="alert" class="error">{{ error }}</p>
    </Card>
    <Card class="list" v-if="can('settings:read') || can('pages:read') || can('users:read')">
      <ListRow v-if="can('users:read')" title="ສະມາຊິກທີມ" to="/settings/team" />
      <ListRow v-if="can('settings:read')" title="ການແຈ້ງເຕືອນ" to="/settings/notifications" />
      <ListRow v-if="can('pages:read')" title="ສາງ ແລະ ຮ້ານ" to="/warehouses" />
    </Card>
  </Screen>
</template>
