<script setup lang="ts">
const { t, l } = useLocale()
const route = useRoute()
const carrierFocus=computed(()=>route.path==='/settings/shipping'||route.path==='/settings/anousith')
const isIndex = computed(() => route.path.replace(/\/$/, '') === '/settings')

const links = computed(() => [
  { to: '/settings', icon: 'mdi-account-outline', label: l({lo:'ໂປຣໄຟລ໌',th:'โปรไฟล์',en:'Profile'}) },
  { to: '/settings/team', icon: 'mdi-account-multiple-outline', label: l({lo:'ສະມາຊິກທີມ',th:'สมาชิกทีม',en:'Team members'}) },
  { to: '/settings/notifications', icon: 'mdi-bell-outline', label: l({lo:'ການແຈ້ງເຕືອນ',th:'การแจ้งเตือน',en:'Notifications'}) },
  { to: '/settings/shipping', icon: 'mdi-truck-outline', label: l({lo:'ຂົນສົ່ງ',th:'ขนส่ง',en:'Shipping'}) },
  { to: '/settings/billing', icon: 'mdi-credit-card-outline', label: l({lo:'ການຊຳລະ ແລະແພັກເກດ',th:'การเรียกเก็บเงินและแพ็กเกจ',en:'Billing & plans'}) },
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
        <AppRecordRow v-for="link in links" :key="link.to" :title="link.label" :icon="link.icon" :to="link.to">
          <v-icon icon="mdi-chevron-right" size="18" aria-hidden="true"/>
        </AppRecordRow>
      </nav>
      <section class="settings-content"><NuxtPage/></section>
    </div>
  </div>
</template>

<style scoped>
.settings-workspace { display:grid; gap:16px; min-width:0; }
.settings-menu { display:grid; gap:8px; align-content:start; }
.settings-content { min-width:0; padding:16px; background:var(--color-surface); border:1px solid var(--color-border-subtle); border-radius:16px; }
@media (max-width:720px) { .settings-detail .settings-menu { display:none; } }
@media (min-width:900px) { .settings-workspace { grid-template-columns:minmax(220px,.75fr) minmax(0,2fr); align-items:start; } }
</style>
