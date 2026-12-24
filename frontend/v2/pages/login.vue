<script setup lang="ts">
const { login } = useSession()
const email = ref('')
const password = ref('')
const busy = ref(false)
const error = ref('')
async function submit() {
  if (busy.value) return
  error.value = ''
  busy.value = true
  try { await login(email.value, password.value) }
  catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen title="Packdee" standalone>
    <Card>
      <form class="stack" @submit.prevent="submit">
        <h2>ເຂົ້າລະບົບ</h2>
        <FieldInput v-model="email" label="ອີເມວ" type="email" autocomplete="username" required />
        <FieldInput v-model="password" label="ລະຫັດຜ່ານ" type="password" autocomplete="current-password" required />
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <ActionButton primary submit :disabled="busy">ເຂົ້າລະບົບ</ActionButton>
      </form>
    </Card>
  </Screen>
</template>
