<script setup lang="ts">
import {chatSoundEnabled,setChatSound,unlockChatSound} from '~/utils/chat-sound'
definePageMeta({ middleware: 'auth' })

type NotificationType = 'new_lead' | 'order_updates' | 'ad_performance' | 'connection_health' | 'weekly_summary'
type NotificationFrequency = 'instant' | 'hourly' | 'daily' | 'weekly'
type NotificationPreference = { type: NotificationType; frequency: NotificationFrequency; enabled: boolean }
type NotificationResponse = { items: NotificationPreference[] }

const { l } = useLocale()
const { can,activeAccount,user } = useAuth()
if(!can("dashboard:read"))throw createError({statusCode:403})
const { data, pending, error, refresh } = useApi<NotificationResponse>('/proxy/api/v1/settings/notifications')

const preferences = ref<NotificationPreference[]>([])
const savedPreferences = ref<NotificationPreference[]>([])
const savingType = ref<NotificationType | null>(null)
const savedType = ref<NotificationType | null>(null)
const saveError = ref('')

watch(data, value => {
 if (!value?.items) return
 preferences.value = value.items.map(item => ({ ...item }))
 savedPreferences.value = value.items.map(item => ({ ...item }))
}, { immediate: true })

// Display only operational notifications with an implemented delivery path.
// Retain prior preferences server-side without promising unimplemented digests.
const notificationDefinitions = computed(()=>can('orders:read')?[{
 type:'order_updates' as const,
 icon:'mdi-package-variant-closed-check',
 title:l({lo:'ອໍເດີໃໝ່',th:'ออเดอร์ใหม่',en:'New orders'}),
 description:l({lo:'ແຈ້ງທັນທີເມື່ອມີອໍເດີໃໝ່. ຕ້ອງເປີດ Notification ທີ່ຮູບກະດິ່ງໃນເຄື່ອງນີ້.',th:'แจ้งทันทีเมื่อมีออเดอร์ใหม่ ต้องเปิดการแจ้งเตือนที่ไอคอนกระดิ่งบนอุปกรณ์นี้',en:'Instant new-order alerts. Enable device notifications from the bell.'}),
}]:[])
const sound=ref(true)
onMounted(()=>{sound.value=chatSoundEnabled()})
async function toggleChatSound(){sound.value=!sound.value;setChatSound(sound.value);if(sound.value)await unlockChatSound()}
function isInstantEnabled(type:NotificationType){const pref=preferenceFor(type);return pref?.enabled===true&&pref.frequency==='instant'}

function preferenceFor(type: NotificationType) {
 return preferences.value.find(item => item.type === type)
}

async function updatePreference(type: NotificationType, patch: Partial<NotificationPreference>) {
 if (!can('dashboard:read') || savingType.value) return
 const workspace=activeAccount.value?.id,actor=user.value?.id;if(!workspace||!actor)return
 const target = preferenceFor(type)
 if (!target) return
 Object.assign(target, patch)
 savingType.value = type
 savedType.value = null
 saveError.value = ''
 try {
 const result = await $fetch<NotificationResponse>('/api/proxy/api/v1/settings/notifications', {
 method: 'PUT',
 body: { items: [target] },headers:{'X-Packdee-Workspace':workspace},retry:0,
 })
 if(workspace!==activeAccount.value?.id||actor!==user.value?.id)return
 preferences.value = result.items.map(item => ({ ...item }))
 savedPreferences.value = result.items.map(item => ({ ...item }))
 savedType.value = type
 window.setTimeout(() => { if (savedType.value === type) savedType.value = null }, 1800)
 } catch {
 if(workspace!==activeAccount.value?.id||actor!==user.value?.id)return
 preferences.value = savedPreferences.value.map(item => ({ ...item }))
 saveError.value = l({ lo: 'ບັນທຶກບໍ່ສຳເລັດ. ກະລຸນາລອງໃໝ່.', th: 'บันทึกไม่สำเร็จ โปรดลองอีกครั้ง', en: 'Changes could not be saved. Please try again.' })
 } finally {
 savingType.value = null
 }
}
</script>

<template>
 <section class="notification-settings" aria-labelledby="notification-title">
 <header class="section-header">
 <div>
 <h2 id="notification-title">{{ l({ lo: 'ການແຈ້ງເຕືອນ', th: 'การแจ้งเตือน', en: 'Notification settings' }) }}</h2>
 <p>{{ l({ lo: 'ເລືອກການແຈ້ງເຕືອນຂອງເຈົ້າ.', th: 'เลือกการแจ้งเตือนของคุณ', en: 'Choose your notifications.' }) }}</p>
 </div>
 <div class="autosave-note"><v-icon icon="mdi-content-save-check-outline" size="18" />{{ l({ lo: 'ບັນທຶກອັດຕະໂນມັດ', th: 'บันทึกอัตโนมัติ', en: 'Saved automatically' }) }}</div>
 </header>

 <v-alert v-if="error" type="error" variant="tonal" class="mb-5">
 {{ l({ lo: 'ໂຫຼດການຕັ້ງຄ່າບໍ່ສຳເລັດ.', th: 'โหลดการตั้งค่าไม่สำเร็จ', en: 'Notification settings could not be loaded.' }) }}
 <button class="inline-action" type="button" @click="refresh()">{{ l({ lo: 'ລອງໃໝ່', th: 'ลองอีกครั้ง', en: 'Try again' }) }}</button>
 </v-alert>
 <v-alert v-if="saveError" type="error" variant="tonal" closable class="mb-5" @click:close="saveError = ''">{{ saveError }}</v-alert>

 <div v-if="pending" class="notification-list" aria-busy="true">
 <v-skeleton-loader v-for="index in 5" :key="index" type="list-item-avatar-three-line" />
 </div>

 <div v-else class="notification-list">
 <article v-if="(can('pages:read')||can('chat:read'))" class="notification-row" :class="{muted:!sound}">
  <div class="notification-icon" aria-hidden="true"><v-icon :icon="sound?'mdi-volume-high':'mdi-volume-off'" size="22"/></div>
  <div class="notification-copy"><h3>{{l({lo:'ສຽງແຊັດໃໝ່',th:'เสียงข้อความใหม่',en:'New chat sound'})}}</h3><p>{{l({lo:'ສຽງໃນເຄື່ອງນີ້ ເມື່ອເປີດແອັບຢູ່',th:'เสียงบนอุปกรณ์นี้ขณะเปิดแอป',en:'Sound on this device while the app is open'})}}</p></div>
  <button type="button" role="switch" class="preference-toggle sound-toggle" :aria-checked="sound" :aria-label="l({lo:'ສຽງແຊັດໃໝ່',th:'เสียงข้อความใหม่',en:'New chat sound'})" @click="toggleChatSound"><span aria-hidden="true"/></button>
 </article>
 <article v-for="definition in notificationDefinitions" :key="definition.type" class="notification-row" :class="{ muted: !isInstantEnabled(definition.type) }">
 <div class="notification-icon" aria-hidden="true"><v-icon :icon="definition.icon" size="22" /></div>
 <div class="notification-copy">
 <h3>{{ definition.title }}</h3>
 <p>{{ definition.description }}</p>
 </div>

 <div class="notification-state">
 <span class="control-label">{{ l({ lo: 'ສະຖານະ', th: 'สถานะ', en: 'Status' }) }}</span>
 <button type="button" role="switch" class="preference-toggle"
 :aria-checked="isInstantEnabled(definition.type)"
 :disabled="!preferenceFor(definition.type) || savingType !== null"
 :aria-label="definition.title"
 @click="updatePreference(definition.type, { enabled: !isInstantEnabled(definition.type), frequency:'instant' })"><span aria-hidden="true"/></button>
 <strong>{{ isInstantEnabled(definition.type) ? l({ lo: 'ເປີດ', th: 'เปิด', en: 'On' }) : l({ lo: 'ປິດ', th: 'ปิด', en: 'Off' }) }}</strong>
 </div>

 <small v-if="preferenceFor(definition.type)?.enabled&&preferenceFor(definition.type)?.frequency!=='instant'" class="permission-note">{{l({lo:'ຮູບແບບສະຫຼຸບເກົ່າຍັງບໍ່ສົ່ງ. ເປີດເພື່ອແຈ້ງທັນທີ.',th:'สรุปแบบเดิมยังไม่ส่ง เปิดเพื่อแจ้งทันที',en:'Previous digest is not delivered. Turn on to receive instant alerts.'})}}</small>
 <div class="save-state" role="status" aria-live="polite">
 <template v-if="savingType === definition.type"><v-progress-circular indeterminate size="16" width="2" /> {{ l({ lo: 'ກຳລັງບັນທຶກ', th: 'กำลังบันทึก', en: 'Saving' }) }}</template>
 <template v-else-if="savedType === definition.type"><v-icon icon="mdi-check" size="16" /> {{ l({ lo: 'ບັນທຶກແລ້ວ', th: 'บันทึกแล้ว', en: 'Saved' }) }}</template>
 </div>
 </article>
 </div>

 <p v-if="!can('dashboard:read')" class="permission-note"><v-icon icon="mdi-lock-outline" size="18" />{{ l({ lo: 'ບົດບາດຂອງທ່ານເບິ່ງໄດ້ ແຕ່ປ່ຽນການຕັ້ງຄ່າບໍ່ໄດ້.', th: 'บทบาทของคุณดูได้ แต่ไม่สามารถเปลี่ยนการตั้งค่าได้', en: 'Your role can view these preferences but cannot change them.' }) }}</p>
 </section>
</template>

<style scoped>
.notification-settings { display: grid; gap: 20px; }
.section-header { display: flex; align-items: flex-start; justify-content: space-between; gap: 24px; }
.section-header h2 { margin: 0 0 6px; color: var(--color-text); font-size: 22px; line-height: 1.25; }
.section-header p { max-width: 68ch; margin: 0; color: var(--color-text-secondary); font-size: 14px; line-height: 1.65; }
.autosave-note { display: inline-flex; align-items: center; flex: 0 0 auto; gap: 7px; min-height: 36px; padding: 6px 10px; border-radius: 9px; background: var(--color-surface-soft); color: var(--color-text-secondary); font-size: 12px; font-weight: 650; }
.notification-list { overflow: hidden; border: 1px solid var(--color-border); border-radius: 12px; background: var(--color-surface); }
.notification-row { display: grid; grid-template-columns: 24px minmax(0, 1fr) 126px; grid-template-areas: "icon copy state" ". copy save" ". note note"; align-items: center; column-gap: 14px; row-gap: 4px; min-height: 102px; padding: 17px 18px; transition: background-color var(--transition-fast); }
.notification-row + .notification-row { border-top: 1px solid var(--color-border); }
.notification-row:hover { background: var(--color-background); }
.notification-icon { grid-area: icon; display: grid; place-items:center; width:24px; height:24px; color:var(--color-text-secondary); }
.notification-copy { grid-area: copy; min-width: 0; }
.notification-copy h3 { margin: 0 0 5px; color: var(--color-text); font-size: 15px; line-height: 1.35; }
.notification-copy p { max-width: 62ch; margin: 0; color: var(--color-text-secondary); font-size: 13px; line-height: 1.55; }
.control-label { color: var(--color-text-muted); font-size: 12px; font-weight: 650; }
.notification-state { grid-area: state; display: grid; grid-template-columns: auto auto; grid-template-areas: "label label" "switch value"; align-items: center; justify-content: start; column-gap: 4px; }
.notification-state .control-label { grid-area: label; margin-bottom: 3px; }
.notification-state .preference-toggle { grid-area: switch; }
.sound-toggle { grid-area: state; justify-self: end; }
.preference-toggle { display:grid; place-items:center; width:52px; height:44px; padding:0; border:0; background:transparent; cursor:pointer; }
.preference-toggle span { width:44px; height:26px; border-radius:20px; background:#78899a; padding:3px; display:flex; align-items:center; }
.preference-toggle span::before { content:""; display:block; width:20px; height:20px; border-radius:50%; background:#fff; transition:transform .15s; }
.preference-toggle[aria-checked="true"] span { background:var(--color-primary); }
.preference-toggle[aria-checked="true"] span::before { transform:translateX(18px); }
.preference-toggle:disabled { opacity:.5; cursor:not-allowed; }
.preference-toggle:focus-visible { outline:2px solid var(--color-primary); outline-offset:2px; }
.notification-row > .permission-note { grid-area:note; }
.notification-state strong { grid-area: value; color: var(--color-text); font-size: 13px; }
.frequency-control { grid-area: frequency; display: grid; gap: 7px; min-width: 0; }
.select-wrap { position: relative; display: block; }
.select-wrap select { width: 100%; min-height: 44px; appearance: none; border: 1px solid var(--color-border-strong); border-radius: 10px; padding: 0 40px 0 12px; background: var(--color-surface); color: var(--color-text); font: inherit; font-size: 13px; font-weight: 650; cursor: pointer; }
.select-wrap select:focus-visible { outline: 3px solid color-mix(in srgb, var(--color-primary) 24%, transparent); outline-offset: 2px; border-color: var(--color-primary); }
.select-wrap select:disabled { cursor: not-allowed; background: var(--color-surface-soft); color: var(--color-text-muted); }
.select-wrap .v-icon { position: absolute; top: 50%; right: 12px; translate: 0 -50%; pointer-events: none; color: var(--color-text-muted); }
.save-state { grid-area: save; display: flex; justify-content: flex-end; align-items: center; gap: 6px; min-height: 20px; color: var(--color-success); font-size: 12px; }
.notification-row.muted .notification-icon { color: var(--color-text-muted); }
.permission-note { display: flex; align-items: flex-start; gap: 8px; margin: 0; padding: 12px 14px; border-radius: 10px; background: var(--color-warning-soft); color: var(--color-text-secondary); font-size: 13px; line-height: 1.5; }
.inline-action { min-height: 32px; margin-left: 8px; border: 0; background: transparent; color: var(--color-primary); font: inherit; font-weight: 700; text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }

@media (max-width: 920px) {
 .notification-row { grid-template-columns: 24px minmax(0, 1fr) 126px; grid-template-areas: "icon copy state" ". copy save" ". note note"; }
 .frequency-control { margin-top: 10px; }
}

@media (max-width: 640px) {
 .section-header { display: grid; gap: 12px; }
 .autosave-note { width: fit-content; }
 .notification-row { grid-template-columns: 24px minmax(0, 1fr); grid-template-areas: "icon copy" ". state" ". note" ". save"; align-items: start; min-height: 0; padding: 17px 15px; }
 .notification-state { margin-top: 10px; }
 .frequency-control { width: 100%; }
 .save-state { justify-content: flex-start; }
}
</style>
