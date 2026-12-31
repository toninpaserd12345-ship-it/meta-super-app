<script setup lang="ts">
import type { ReplyItem, ReplySet } from '~/types/automation'

definePageMeta({ middleware: 'auth' })

const router = useRouter()
const { can } = useAuth()
const { locale, l } = useLocale()
if (!can('pages:read')) throw createError({ statusCode: 403, statusMessage: 'You do not have permission to view Reply Sets.' })

const { data: setData, pending, error, refresh } = await useApi<ReplySet[]>('/proxy/api/v1/replies')
const sets = computed(() => setData.value || [])

const createDialog = ref(false)
const deleteDialog = ref(false)
const newSetName = ref('')
const creating = ref(false)
const deleting = ref(false)
const setToDelete = ref<ReplySet | null>(null)
const notice = ref('')
const noticeType = ref<'success' | 'error'>('success')

const search = ref('')
const sourceFilter = ref<'all' | 'admin' | 'user'>('all')
const filteredSets = computed(() => {
  const query = search.value.trim().toLowerCase()
  return sets.value.filter(set => {
    const matchesSource = sourceFilter.value === 'all' || (set.source || 'user') === sourceFilter.value
    const matchesQuery = !query || set.name.toLowerCase().includes(query)
    return matchesSource && matchesQuery
  })
})

async function copyTriggerCode(name: string) {
  try { await navigator.clipboard.writeText(`#${name}`) } catch {
    noticeType.value = 'error'; notice.value = `Could not copy #${name}. Select and copy the code manually.`; return
  }
  noticeType.value = 'success'
  notice.value = locale.value === 'lo' ? `ຄັດລອກລະຫັດ #${name} ສຳເລັດ! ພ້ອມນຳໄປພິມໃນແຊັດ.` : `คัดลอกรหัส #${name} สำเร็จ! พร้อมนำไปพิมพ์ในแชท.`
}

function openCreateDialog() {
  newSetName.value = ''
  createDialog.value = true
}

function itemStats(items: ReplyItem[]) {
  return items.reduce<Record<string, number>>((result, item) => {
    result[item.type] = (result[item.type] || 0) + 1
    return result
  }, {})
}

function errorMessage(error: unknown, fallback: string) {
  const value = error as { data?: { error?: string | { message?: string }; message?: string }; statusMessage?: string }
  const upstream = value.data?.error
  return (typeof upstream === 'string' ? upstream : upstream?.message) || value.data?.message || value.statusMessage || fallback
}

async function createSet() {
  const name = newSetName.value.trim()
  if (!name || creating.value || !can('pages:connect')) return
  creating.value = true
  notice.value = ''
  try {
    const created = await $fetch<ReplySet>('/api/proxy/api/v1/replies', {
      method: 'POST',
      body: { name },
    })
    clearApiCache('/proxy/api/v1/replies')
    createDialog.value = false
    newSetName.value = ''
    await router.push(`/replies/${created.id}`)
  } catch (error) {
    noticeType.value = 'error'
    notice.value = errorMessage(error, 'Unable to create the Reply Set.')
  } finally {
    creating.value = false
  }
}

function requestDelete(set: ReplySet) {
  setToDelete.value = set
  deleteDialog.value = true
}

async function deleteSet() {
  if (!setToDelete.value || deleting.value || !can('pages:connect')) return
  deleting.value = true
  notice.value = ''
  try {
    await $fetch(`/api/proxy/api/v1/replies/${setToDelete.value.id}`, { method: 'DELETE' })
    deleteDialog.value = false
    noticeType.value = 'success'
    notice.value = `Deleted “${setToDelete.value.name}”.`
    clearApiCache('/proxy/api/v1/replies')
    await refresh()
  } catch (error) {
    noticeType.value = 'error'
    notice.value = errorMessage(error, 'Unable to delete the Reply Set.')
  } finally {
    deleting.value = false
    if (!deleteDialog.value) setToDelete.value = null
  }
}
</script>

<template>
  <AppPageHeader :title="l({lo:'ຊຸດຂໍ້ຄວາມ',th:'ชุดข้อความ',en:'Reply sets'})">
      <v-btn variant="text" prepend-icon="mdi-lightning-bolt-outline" to="/auto-replies">{{ locale==='lo'?'ຈັດການ Automation':'Manage Automations' }}</v-btn>
      <v-btn color="primary" prepend-icon="mdi-plus" :disabled="!can('pages:connect')" @click="openCreateDialog">{{l({lo:'ສ້າງຊຸດໃໝ່',th:'สร้างชุดใหม่',en:'New reply set'})}}</v-btn>
  </AppPageHeader>

  <v-alert v-if="notice" :type="noticeType" variant="tonal" closable class="mb-4" @click:close="notice=''">{{ notice }}</v-alert>

  <AppListControls v-model:search="search" v-model:filter="sourceFilter"
    :search-label="locale === 'lo' ? 'ຄົ້ນຫາຊຸດຂໍ້ຄວາມ' : 'Search reply sets'"
    :options="[
      { value: 'all', label: locale === 'lo' ? 'ທັງໝົດ' : 'All' },
      { value: 'admin', label: 'Admin' },
      { value: 'user', label: locale === 'lo' ? 'ຜູ້ໃຊ້' : 'User' },
    ]"/>

  <v-alert v-if="error" type="error" variant="tonal" class="mb-4">
    Reply Sets could not be loaded. <button class="inline-action" @click="refresh()">Try again</button>
  </v-alert>

  <section v-if="pending" class="set-grid" aria-busy="true">
    <v-skeleton-loader v-for="index in 3" :key="index" type="card"/>
  </section>

  <section v-else-if="filteredSets.length" class="packdee-record-list">
    <AppRecordRow v-for="set in filteredSets" :key="set.id" :title="set.name" icon="mdi-message-text-outline"
      :to="`/replies/${set.id}`" :subtitle="`${set.items?.length || 0} ${locale === 'lo' ? 'ຂໍ້ຄວາມ' : 'messages'}`">
      <v-menu>
        <template #activator="{ props }"><v-btn v-bind="props" icon="mdi-dots-vertical" variant="text" :aria-label="locale === 'lo' ? 'ເມນູ' : 'More'"/></template>
        <v-list>
          <v-list-item prepend-icon="mdi-content-copy" :title="'#' + set.name" @click="copyTriggerCode(set.name)"/>
          <v-list-item prepend-icon="mdi-lightning-bolt-outline"  :title="l({lo:'ສ້າງ Automation ຈາກຊຸດນີ້',th:'สร้าง Automation จากชุดนี้',en:'Create automation from this set'})" :to="{path:'/auto-replies',query:{replySet:set.id}}"/>
          <v-list-item prepend-icon="mdi-delete-outline" :title="locale === 'lo' ? 'ລຶບ' : 'Delete'" :disabled="!can('pages:connect')" @click="requestDelete(set)"/>
        </v-list>
      </v-menu>
      <template #facts>
        <AppRecordFacts :items="[
          { label: locale === 'lo' ? 'ເປີດໃຊ້' : 'Enabled', value: set.items?.filter(item => item.isEnabled).length || 0 },
          { label: locale === 'lo' ? 'ທັງໝົດ' : 'Total messages', value: set.items?.length || 0 },
        ]"/>
      </template>
    </AppRecordRow>
  </section>

  <section v-else-if="!error" class="empty-state">
    <div><v-icon icon="mdi-message-plus-outline" size="30"/></div>
    <h2>{{ (search || sourceFilter !== 'all') ? (locale==='lo'?'ບໍ່ພົບຊຸດຂໍ້ຄວາມທີ່ຄົ້ນຫາ':'No matching Reply Sets') : (locale==='lo'?'ສ້າງຊຸດຂໍ້ຄວາມທຳອິດຂອງທ່ານ':'Create your first Reply Set') }}</h2>
    <p>{{ (search || sourceFilter !== 'all') ? (locale==='lo'?'ລອງປ່ຽນຄຳຄົ້ນຫາໃໝ່':'Try adjusting your search query') : (locale==='lo'?'ເພີ່ມຂໍ້ຄວາມ, ຮູບ, ວິດີໂອຕາມລຳດັບທີ່ຕ້ອງການສົ່ງໃຫ້ລູກຄ້າ':'Add text, images, video or audio in the exact order customers should receive them.') }}</p>
    <v-btn v-if="!search && sourceFilter === 'all'" color="primary" prepend-icon="mdi-plus" :disabled="!can('pages:connect')" @click="openCreateDialog">{{ locale==='lo'?'ສ້າງຊຸດຂໍ້ຄວາມ':'Create Reply Set' }}</v-btn>
    <v-btn v-else variant="outlined" @click="search=''; sourceFilter='all'">{{ locale==='lo'?'ລ້າງການຄົ້ນຫາ':'Clear search' }}</v-btn>
  </section>

  <AppEditorDialog v-model="createDialog" max-width="500">
    <v-card class="dialog-card">
      <v-card-title>{{l({lo:'ສ້າງຊຸດຂໍ້ຄວາມ',th:'สร้างชุดข้อความ',en:'Create reply set'})}}</v-card-title>
      <v-card-text>
        <v-alert v-if="notice && noticeType === 'error'" type="error" variant="tonal" class="mb-3">{{ notice }}</v-alert>
        <v-text-field v-model="newSetName"  :label="l({lo:'ຊື່ຊຸດຂໍ້ຄວາມ',th:'ชื่อชุดข้อความ',en:'Set name'})" :placeholder="l({lo:'ຕົວຢ່າງ: ລາຄາສິນຄ້າ',th:'ตัวอย่าง: ราคาสินค้า',en:'e.g. Product prices'})" variant="outlined" maxlength="120" counter @keyup.enter="createSet"/>
        <p class="dialog-hint">{{l({lo:'ຊື່ຊຸດນີ້ອາດໃຊ້ເປັນຄຳສັ່ງຕອບກັບ. ໃຊ້ຊື່ທີ່ຈື່ງ່າຍ ແລະບໍ່ຊ້ຳກັນ.',th:'ชื่อชุดนี้อาจใช้เป็นคำสั่งตอบกลับ ตั้งชื่อที่จำง่ายและไม่ซ้ำ',en:'This name can trigger replies. Choose a distinct, memorable name.'})}}</p>
      </v-card-text>
      <v-card-actions>
        <v-btn variant="text" @click="createDialog=false">{{l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'})}}</v-btn><v-spacer/>
        <v-btn color="primary" :loading="creating" :disabled="!newSetName.trim()" @click="createSet">{{l({lo:'ສ້າງແລະແກ້ໄຂ',th:'สร้างและแก้ไข',en:'Create and edit'})}}</v-btn>
      </v-card-actions>
    </v-card>
  </AppEditorDialog>

  <v-dialog class="core-dialog" v-model="deleteDialog" max-width="430">
    <v-card class="dialog-card">
      <v-card-title>Delete Reply Set?</v-card-title>
      <v-card-text><v-alert v-if="notice && noticeType === 'error'" type="error" variant="tonal" class="mb-3">{{ notice }}</v-alert>“{{ setToDelete?.name }}” will no longer be available for new Auto Replies. This action cannot be undone.</v-card-text>
      <v-card-actions>
        <v-btn variant="text" @click="deleteDialog=false">Cancel</v-btn><v-spacer/>
        <v-btn color="error" :loading="deleting" @click="deleteSet">Delete</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<style scoped>
.page-head{display:flex;align-items:flex-start;justify-content:space-between;gap:24px;margin-bottom:18px;padding:24px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg)}.page-head p{margin:0 0 7px;color:var(--color-primary);font-size: 12px;font-weight:800;letter-spacing:.13em}.page-head h2{margin:0 0 7px;font-size:24px}.page-head span{color:var(--color-text-secondary);font-size:13px}.head-actions{display:flex;gap:10px;flex-wrap:wrap;justify-content:flex-end}.set-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px}.set-card{display:grid;grid-template-columns:auto 1fr auto;gap:15px;align-items:start;min-width:0;padding:20px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg);cursor:pointer;transition:var(--transition-fast)}.set-card:hover{border-color:color-mix(in srgb,var(--color-primary) 45%,var(--color-border));box-shadow:var(--shadow-card);transform:translateY(-2px)}.set-icon{width:48px;height:48px;display:grid;place-items:center;color:var(--color-primary);background:var(--color-primary-soft);border-radius:14px}.set-copy{min-width:0}.set-copy h3{margin:1px 0 4px;font-size:15px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.set-copy p{margin:0 0 12px;color:var(--color-text-secondary);font-size:12px}.chips{display:flex;align-items:center;gap:6px;flex-wrap:wrap}.chips>span{color:var(--color-text-muted);font-size: 12px}.set-actions{display:flex}.empty-state{min-height:390px;display:grid;place-items:center;align-content:center;text-align:center;padding:36px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg)}.empty-state>div{width:58px;height:58px;display:grid;place-items:center;color:var(--color-primary);background:var(--color-primary-soft);border-radius:17px}.empty-state h2{margin:18px 0 6px}.empty-state p{max-width:480px;margin:0 0 20px;color:var(--color-text-secondary);line-height:1.6}.inline-action{border:0;color:var(--color-primary);background:none;font-weight:800;cursor:pointer}.dialog-card{border-radius:var(--radius-lg)!important}.dialog-hint{margin:0;color:var(--color-text-secondary);font-size:12px;line-height:1.5}
@media(max-width:900px){.set-grid{grid-template-columns:1fr}}
@media(max-width:640px){.page-head{display:grid;padding:20px}.head-actions{display:grid;grid-template-columns:1fr 1fr;width:100%}.set-card{grid-template-columns:auto 1fr}.set-actions{grid-column:1/-1;justify-content:flex-end}}

/* Mobile-first reply library. */
.page-head{align-items:flex-end;margin-bottom:14px;padding:4px 2px 18px;border:0;border-bottom:1px solid var(--color-border);border-radius:0;background:transparent}.page-head>div:first-child{max-width:680px}.page-head h2{margin:0 0 6px;font-size:clamp(24px,5vw,31px);line-height:1.2;letter-spacing:-.025em}.page-head span{display:block;line-height:1.65}
.head-actions :deep(.v-btn){min-height:44px}.set-grid{grid-template-columns:1fr;gap:10px}.set-card{grid-template-columns:46px minmax(0,1fr) auto;align-items:center;padding:14px;border-radius:15px;box-shadow:none}.set-card:hover{transform:none;box-shadow:none;background:var(--color-surface-soft)}.set-icon{width:44px;height:44px;border-radius:12px}.set-actions :deep(.v-btn){min-width:44px;min-height:44px}
@media(max-width:640px){.page-head{display:grid;gap:14px;padding:0 0 14px}.head-actions{display:grid;grid-template-columns:1fr 1fr}.head-actions :deep(.v-btn){width:100%;padding-inline:10px}.set-grid{margin:0 -14px}.set-card{grid-template-columns:44px minmax(0,1fr);gap:11px;padding:14px;border-right:0;border-left:0;border-radius:0}.set-actions{grid-column:2;display:flex!important;align-items:center!important;justify-content:space-between!important;flex-direction:row!important;border-top:1px solid var(--color-border-subtle);padding-top:8px}.empty-state{margin:0 -14px;border-right:0;border-left:0;border-radius:0}.mb-4.pa-3{margin-right:-14px!important;margin-left:-14px!important;border-right:0!important;border-left:0!important;border-radius:0!important}.mb-4.pa-3 :deep(.v-text-field){min-width:0!important;max-width:none!important;width:100%}.mb-4.pa-3 .d-flex{display:grid!important;grid-template-columns:1fr auto}.mb-4.pa-3 .text-caption{grid-column:1/-1}}
</style>
