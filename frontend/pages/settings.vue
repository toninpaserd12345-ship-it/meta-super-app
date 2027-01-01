<script setup lang="ts">
const { t, l } = useLocale()
const route = useRoute()
const {can}=useAuth()
const carrierFocus=computed(()=>route.path==='/settings/shipping'||route.path==='/settings/anousith')
const isIndex = computed(() => route.path.replace(/\/$/, '') === '/settings')

const links = computed(() => [
  { to: '/settings', icon: 'mdi-account-outline', label: l({lo:'ໂປຣໄຟລ໌',th:'โปรไฟล์',en:'Profile'}) },
  ...(can('users:read')?[{to:'/settings/team',icon:'mdi-account-multiple-outline',label:l({lo:'ສະມາຊິກທີມ',th:'สมาชิกทีม',en:'Team members'})}]:[]),
  ...(can('users:read')&&can('users:update')?[{to:'/settings/warehouse-access',icon:'mdi-shield-account-outline',label:l({lo:'ສິດເຂົ້າເຖິງສາງ',th:'สิทธิ์เข้าถึงคลัง',en:'Warehouse access'})}]:[]),
  ...(can('dashboard:read')?[{to:'/settings/notifications',icon:'mdi-bell-outline',label:l({lo:'ການແຈ້ງເຕືອນ',th:'การแจ้งเตือน',en:'Notifications'})}]:[]),
  ...(can('settings:read')||can('settings:update')?[{to:'/settings/shipping',icon:'mdi-truck-outline',label:l({lo:'ຂົນສົ່ງ',th:'ขนส่ง',en:'Shipping'})}]:[]),
  ...(can('billing:read')?[{to:'/settings/billing',icon:'mdi-credit-card-outline',label:l({lo:'ການຊຳລະ ແລະແພັກເກດ',th:'การเรียกเก็บเงินและแพ็กเกจ',en:'Billing & plans'})}]:[]),
])
definePageMeta({ middleware: 'auth' })
</script>

<template>
  <NuxtPage v-if="carrierFocus"/>
  <div v-else class="settings-page">
    <AppPageHeader :title="t('nav.settings')">
      <v-btn v-if="!isIndex" to="/settings" variant="text" prepend-icon="mdi-arrow-left">{{ t('common.back') }}</v-btn>
    </AppPageHeader>
    <div class="settings-workspace" :class="{ 'settings-detail': !isIndex }">
      <nav class="settings-menu" :aria-label="t('nav.settings')">
        <NuxtLink v-for="link in links" :key="link.to" :to="link.to" class="settings-menu-row" :class="{active:route.path===link.to,'profile-menu':link.to==='/settings'}" :aria-current="route.path===link.to?'page':undefined">
          <v-icon :icon="link.icon" size="22" aria-hidden="true"/><span>{{link.label}}</span><v-icon icon="mdi-chevron-right" size="18" aria-hidden="true"/>
        </NuxtLink>
      </nav>
      <section class="settings-content"><NuxtPage/></section>
    </div>
  </div>
</template>

<style scoped>
.settings-workspace { display:grid; gap:16px; min-width:0; }
.settings-menu { display:grid; align-content:start; background:var(--color-surface); border:1px solid var(--color-border-subtle); border-radius:12px; padding:6px 10px; }
.settings-menu-row{display:grid;grid-template-columns:22px minmax(0,1fr) 18px;gap:12px;align-items:center;min-height:56px;padding:10px 12px;color:var(--color-text);text-decoration:none;font-size:14px;font-weight:500;border-radius:8px}.settings-menu-row+.settings-menu-row{border-top:1px solid var(--color-border-subtle)}.settings-menu-row.active{background:var(--color-primary-softer);color:var(--color-primary);font-weight:600}.settings-menu-row:hover{background:var(--color-surface-hover)}
.settings-content { min-width:0; padding:16px; background:var(--color-surface); border:1px solid var(--color-border-subtle); border-radius:16px; }
@media (max-width:899px) { .settings-detail .settings-menu { display:none; } .settings-workspace:not(.settings-detail) .settings-content{order:-1} .settings-workspace:not(.settings-detail) .profile-menu{display:none} .settings-workspace:not(.settings-detail) .settings-menu-row:nth-child(2){border-top:0} }
@media (min-width:900px) { .settings-workspace { grid-template-columns:minmax(220px,.75fr) minmax(0,2fr); align-items:start; } }
</style>
