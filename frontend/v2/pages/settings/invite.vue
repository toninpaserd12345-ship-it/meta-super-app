<script setup lang="ts">
const { can } = useSession()
if (!can('users:invite')) throw createError({ statusCode: 403 })
const form = reactive({ name: '', email: '', role: 'employee' })
const roles = ['employee', 'manager', 'admin'].map(value => ({ value, label: value }))
const result = ref<{ password?: string }>()
const busy = ref(false)
const error = ref('')
async function invite() {
  if (busy.value || result.value) return
  busy.value = true
  error.value = ''
  try {
    result.value = await $fetch(apiPath('team/invite'), { method: 'POST', body: form })
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen title="ເຊີນສະມາຊິກ" back="/settings/team">
    <Card v-if="result" class="stack" role="status">
      <h2>ເພີ່ມສະມາຊິກແລ້ວ</h2>
      <p v-if="result.password">ລະຫັດຊົ່ວຄາວ <strong>{{ result.password }}</strong></p>
    </Card>
    <Card v-else>
      <form class="stack" @submit.prevent="invite">
        <FieldInput v-model="form.name" label="ຊື່" autocomplete="name" />
        <FieldInput v-model="form.email" label="ອີເມວ" autocomplete="email" type="email" required />
        <FieldSelect v-model="form.role" label="ບົດບາດ" :options="roles" required />
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <ActionButton primary submit :disabled="busy">ເຊີນສະມາຊິກ</ActionButton>
      </form>
    </Card>
  </Screen>
</template>
