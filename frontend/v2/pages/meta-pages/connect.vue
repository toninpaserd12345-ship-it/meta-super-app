<script setup lang="ts">
const { can } = useSession()
if (!can('pages:connect')) throw createError({ statusCode: 403 })
const platform = ref('facebook')
const permissions = ref<string[]>([])
const scopes = [
  { value: 'pages_manage_posts', label: 'ຈັດການໂພສ' },
  { value: 'pages_manage_engagement', label: 'ຈັດການຄອມເມັນ' },
  { value: 'read_insights', label: 'ອ່ານຂໍ້ມູນ Insights' },
  { value: 'ads_management', label: 'ຈັດການໂຄສະນາ' },
]
const accessToken = ref('')
const wabaId = ref('')
const phoneNumberId = ref('')
const error = ref('')
const busy = ref(false)
async function connect() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    if (platform.value === 'facebook') {
      const result = await $fetch<{ authorizationUrl: string }>(apiPath('meta/oauth/start'), {
        method: 'POST', body: { permissions: permissions.value }, timeout: 10000,
      })
      window.location.assign(result.authorizationUrl)
    } else {
      await $fetch(apiPath('meta/whatsapp/direct-connect'), {
        method: 'POST', timeout: 30000,
        body: { accessToken: accessToken.value.trim(), wabaId: wabaId.value.trim(), phoneNumberId: phoneNumberId.value.trim() },
      })
      accessToken.value = ''
      await navigateTo('/meta-pages')
    }
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen title="ເຊື່ອມຕໍ່ບັນຊີ" back="/meta-pages">
    <Card class="stack">
      <OptionTabs v-model="platform" :options="[{ value: 'facebook', label: 'Facebook' }, { value: 'whatsapp', label: 'WhatsApp' }]" />
      <form class="stack" @submit.prevent="connect">
        <template v-if="platform === 'facebook'">
          <h2>ສິດເພີ່ມຕື່ມ</h2>
          <label v-for="scope in scopes" :key="scope.value" class="check"><input v-model="permissions" type="checkbox" :value="scope.value" />{{ scope.label }}</label>
        </template>
        <template v-else>
          <FieldInput v-model="accessToken" label="WhatsApp Access Token" type="password" autocomplete="off" required />
          <FieldInput v-model="wabaId" label="WhatsApp Business Account ID" />
          <FieldInput v-model="phoneNumberId" label="Phone Number ID" />
        </template>
        <p v-if="error" class="error" role="alert">{{ error }}</p>
        <ActionButton primary submit :disabled="busy">ເຊື່ອມຕໍ່</ActionButton>
      </form>
    </Card>
  </Screen>
</template>
