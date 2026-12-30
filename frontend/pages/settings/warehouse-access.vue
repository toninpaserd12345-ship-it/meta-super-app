<script setup lang="ts">
definePageMeta({ middleware: 'auth' })
const { can, activeAccount, user } = useAuth()
if (!can('users:read') || !can('users:update')) throw createError({ statusCode: 403 })
type Mode = 'restricted' | 'unrestricted'
interface Member { userId: string; name: string; role: string; mode: Mode; warehouseIds: string[] }
interface Warehouse { id: string; name: string }
interface Settings { members: Member[]; warehouses: Warehouse[] }

const settings = shallowRef<Settings>()
const target = ref('')
const mode = ref<Mode | ''>('')
const warehouseIds = ref<string[]>([])
const confirmed = ref(false)
const loading = ref(false), saving = ref(false)
const error = ref(''), success = ref('')
const role = computed(() => user.value?.accounts?.find(member => member.account.id === activeAccount.value?.id)?.role)
const selected = computed(() => settings.value?.members.find(member => member.userId === target.value))
const unavailable = computed(() => warehouseIds.value.filter(id => !settings.value?.warehouses.some(warehouse => warehouse.id === id)))
const valid = computed(() => !!selected.value && confirmed.value && (mode.value === 'unrestricted' ||
  mode.value === 'restricted' && warehouseIds.value.length > 0 && warehouseIds.value.length <= 100 && !unavailable.value.length))
const base = '/api/proxy/api/v1/team/warehouse-scopes'
let epoch = 0

function resetForm() {
  mode.value = ''
  warehouseIds.value = [...(selected.value?.warehouseIds ?? [])]
  confirmed.value = false
}
watch(target, resetForm)
watch([mode, warehouseIds], () => { confirmed.value = false }, { deep: true })

async function load() {
  const workspace = activeAccount.value?.id
  if (!workspace || (role.value !== 'owner' && role.value !== 'admin')) return
  const request = ++epoch
  loading.value = true
  error.value = ''
  settings.value = undefined
  try {
    const result = await $fetch<Settings>(base, { headers: { 'X-Packdee-Workspace': workspace }, retry: 0 })
    if (request !== epoch || workspace !== activeAccount.value?.id) return
    settings.value = result
    if (!selected.value) target.value = ''
    resetForm()
  } catch {
    if (request === epoch) error.value = 'ໂຫຼດສິດເຂົ້າເຖິງສາງບໍ່ສຳເລັດ'
  } finally {
    if (request === epoch) loading.value = false
  }
}

async function save() {
  const workspace = activeAccount.value?.id
  const member = selected.value
  if (!workspace || !member || !valid.value || saving.value) return
  const request = epoch
  saving.value = true
  error.value = ''
  success.value = ''
  try {
    await $fetch(base + '/' + encodeURIComponent(member.userId), {
      method: 'PUT', headers: { 'X-Packdee-Workspace': workspace }, retry: 0,
      body: {
        mode: mode.value, warehouseIds: mode.value === 'restricted' ? warehouseIds.value : [],
        previousMode: member.mode, previousWarehouseIds: member.warehouseIds,
      },
    })
    if (request !== epoch || workspace !== activeAccount.value?.id) return
    success.value = 'ບັນທຶກສິດເຂົ້າເຖິງສາງແລ້ວ'
    await load()
  } catch (cause) {
    if (request === epoch && workspace === activeAccount.value?.id) {
      error.value = (cause as { statusCode?: number }).statusCode === 409
        ? 'ສິດຖືກປ່ຽນແລ້ວ. ໂຫຼດຄືນ ແລະ ກວດອີກຄັ້ງ.'
        : 'ບັນທຶກບໍ່ສຳເລັດ. ກວດເບິ່ງສາງ ແລະ ສິດຂອງທ່ານ.'
    }
  } finally {
    if (workspace === activeAccount.value?.id) saving.value = false
  }
}

watch(() => activeAccount.value?.id, () => {
  epoch++
  settings.value = undefined
  target.value = ''
  success.value = ''
  error.value = ''
  saving.value = false
  loading.value = false
  void load()
}, { flush: 'sync' })
onMounted(load)
</script>

<template>
  <section class="warehouse-access">
    <AppPageHeader title="ສິດເຂົ້າເຖິງສາງ">
      <v-btn to="/settings/team" variant="text" prepend-icon="mdi-arrow-left">ທີມງານ</v-btn>
    </AppPageHeader>
    <p>ຈຳກັດສາງໄດ້ຕາມສະມາຊິກ. ສິດຕາມບົດບາດຍັງມີຜົນ.</p>
    <p v-if="role !== 'owner' && role !== 'admin'" role="alert">ສະເພາະເຈົ້າຂອງ ຫຼື ຜູ້ດູແລທີ່ມີສິດເຂົ້າທຸກສາງ.</p>
    <p v-if="loading" role="status">ກຳລັງໂຫຼດ…</p>
    <p v-if="error" role="alert">{{ error }} <v-btn variant="text" :disabled="saving || loading" @click="load">ໂຫຼດຄືນ</v-btn></p>
    <p v-if="success" role="status">{{ success }}</p>
    <p v-if="settings && !settings.members.length">ບໍ່ມີສະມາຊິກທີ່ທ່ານຈັດການໄດ້.</p>
    <form v-if="settings?.members.length" class="panel" @submit.prevent="save">
      <fieldset :disabled="saving">
        <label>ສະມາຊິກ
          <select v-model="target" required><option value="">ເລືອກສະມາຊິກ</option><option v-for="member in settings.members" :key="member.userId" :value="member.userId">{{ member.name }} · {{ member.role }}</option></select>
        </label>
        <template v-if="selected">
          <p>ສິດປັດຈຸບັນ · {{ selected.mode === 'restricted' ? 'ຈຳກັດ ' + selected.warehouseIds.length + ' ສາງ' : 'ທຸກສາງ' }}</p>
          <label>ສິດໃໝ່
            <select v-model="mode" required><option value="">ເລືອກສິດ</option><option value="restricted">ສະເພາະສາງທີ່ເລືອກ</option><option value="unrestricted">ທຸກສາງ</option></select>
          </label>
          <fieldset v-if="mode === 'restricted'">
            <legend>ສາງທີ່ອະນຸຍາດ</legend>
            <p v-if="!settings.warehouses.length">ບໍ່ມີສາງທີ່ເປີດໃຊ້ງານ.</p>
            <label v-for="warehouse in settings.warehouses" :key="warehouse.id" class="check"><input v-model="warehouseIds" type="checkbox" :value="warehouse.id">{{ warehouse.name }}</label>
            <label v-for="id in unavailable" :key="id" class="check"><input v-model="warehouseIds" type="checkbox" :value="id">ສາງບໍ່ເປີດໃຊ້ງານ · {{ id }}</label>
            <p v-if="unavailable.length">ຍົກເລີກການເລືອກສາງທີ່ປິດໃຊ້ງານກ່ອນບັນທຶກ.</p>
          </fieldset>
          <label v-if="mode" class="check"><input v-model="confirmed" type="checkbox">ຢືນຢັນການປ່ຽນສິດສາງຂອງ {{ selected.name }}</label>
          <v-btn type="submit" color="primary" :loading="saving" :disabled="!valid">ບັນທຶກສິດ</v-btn>
        </template>
      </fieldset>
    </form>
  </section>
</template>

<style scoped>
.warehouse-access { max-width: 780px; margin: auto; padding-bottom: 24px; }
.panel { padding: 16px; border-radius: 12px; border: 1px solid var(--color-border, #dce2ea); background: var(--color-surface, white); }
fieldset { display: grid; gap: 10px; min-inline-size: 0; border: 0; margin: 0; padding: 0; }
label { display: grid; min-width: 0; gap: 4px; overflow-wrap: anywhere; }
select { min-height: 44px; min-width: 0; width: 100%; font: inherit; border: 1px solid #cbd5e1; border-radius: 8px; padding: 6px; }
.check { display: flex; align-items: center; gap: 8px; min-height: 44px; }
.check input { width: 20px; height: 20px; flex: none; }
:deep(.v-btn) { min-height: 44px; }
</style>
