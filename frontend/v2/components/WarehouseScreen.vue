<script setup lang="ts">
import type { ItemsResponse, Warehouse } from '../types/automation'
const props = defineProps<{ id?: string; edit?: boolean }>()
const { can } = useSession()
if (!can(props.edit ? 'pages:connect' : 'pages:read')) throw createError({ statusCode: 403 })
const resource = props.id ? useResource<ItemsResponse<Warehouse>>('warehouses') : null
const item = computed(() => resource?.data.value?.items.find(location => location.id === props.id))
const form = reactive({ code: '', name: '', type: 'warehouse', address: '', phone: '', isActive: true, isDefault: false })
watch(item, value => {
  if (value) Object.assign(form, {
    code: value.code, name: value.name, type: value.type, address: value.address || '', phone: value.phone || '',
    isActive: value.isActive, isDefault: value.isDefault,
  })
}, { immediate: true })
const detail = props.id ? '/warehouses/' + encodeURIComponent(props.id) : '/warehouses'
const error = ref('')
const busy = ref(false)
const confirm = ref(false)
const types = [{ value: 'warehouse', label: 'ສາງ' }, { value: 'shop', label: 'ຮ້ານ' }]
async function commit(remove = false) {
  if (busy.value || !can('pages:connect') || (!remove && (!form.name.trim() || !form.code.trim()))) return
  busy.value = true
  error.value = ''
  try {
    if (remove && props.id) {
      await $fetch(apiPath(detail.slice(1)), { method: 'DELETE' })
    } else {
      const result = await $fetch<Warehouse>(apiPath(props.id ? detail.slice(1) : 'warehouses'), {
        method: props.id ? 'PUT' : 'POST',
        body: { ...form, code: form.code.trim().toUpperCase(), name: form.name.trim(), address: form.address.trim(), phone: form.phone.trim() },
      })
      await navigateTo('/warehouses/' + encodeURIComponent(result.id || props.id || ''))
      return
    }
    await navigateTo('/warehouses')
  } catch (failure) { error.value = errorText(failure) }
  finally { busy.value = false }
}
</script>
<template>
  <Screen :title="edit ? (id ? 'ແກ້ໄຂສະຖານທີ່' : 'ເພີ່ມສະຖານທີ່') : (item?.name || 'ສະຖານທີ່')" :back="edit ? detail : '/warehouses'">
    <template #header><ActionButton v-if="!edit && item && can('pages:connect')" primary :to="detail + '/edit'">ແກ້ໄຂ</ActionButton></template>
    <LoadState :status="resource?.status.value || 'success'" :empty="Boolean(id && !item)" @retry="resource?.refresh()">
      <form v-if="edit" class="stack" @submit.prevent="commit()">
        <Card class="stack">
          <FieldInput v-model="form.name" label="ຊື່" required />
          <FieldInput v-model="form.code" label="ລະຫັດ" required />
          <FieldSelect v-model="form.type" label="ປະເພດ" :options="types" />
          <FieldInput v-model="form.address" label="ທີ່ຢູ່" multiline />
          <FieldInput v-model="form.phone" label="ເບີໂທ" type="tel" />
          <FieldSwitch v-model="form.isDefault" label="ສະຖານທີ່ຫຼັກ" />
          <FieldSwitch v-model="form.isActive" label="ເປີດໃຊ້" />
        </Card>
        <div class="actions"><ActionButton primary submit :disabled="busy">ບັນທຶກ</ActionButton></div>
      </form>
      <Card v-else-if="item" class="stack">
        <p>{{ item.code }} · {{ types.find(type => type.value === item?.type)?.label }}</p>
        <p>{{ item.address }}</p><p>{{ item.phone }}</p>
        <div class="row"><StatusBadge :active="item.isActive" /><small v-if="item.isDefault">ສະຖານທີ່ຫຼັກ</small></div>
        <div v-if="can('pages:connect')"><ActionButton :disabled="busy" @click="confirm = true">ລຶບ</ActionButton></div>
        <ConfirmModal v-model="confirm" title="ລຶບສະຖານທີ່ນີ້ບໍ?" @confirm="commit(true)" />
      </Card>
      <p v-if="error" role="alert" class="error">{{ error }}</p>
    </LoadState>
  </Screen>
</template>
