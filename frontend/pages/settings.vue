<script setup lang="ts">
const { locale, setLocale, t, l } = useLocale()
const { logout } = useAuth()
definePageMeta({ middleware: 'auth' })
</script>


<template>
  <div class="pd-settings">
    <h1>{{ t('nav.settings') }}</h1>
    <nav class="studio-card studio-settings-links">
      <NuxtLink v-for="row in [
        { to: '/settings', icon: 'mdi-account-outline', name: l({lo:'ໂປຣໄຟລ໌', th:'โปรไฟล์', en:'Profile'}) },
        { to: '/settings/team', icon: 'mdi-account-multiple-outline', name: l({lo:'ສະມາຊິກທີມ', th:'สมาชิกทีม', en:'Team'}) },
        { to: '/settings/notifications', icon: 'mdi-bell-outline', name: l({lo:'ການແຈ້ງເຕືອນ', th:'การแจ้งเตือน', en:'Notifications'}) },
        { to: '/settings/billing', icon: 'mdi-credit-card-outline', name: l({lo:'ການຊຳລະ ແລະແພັກເກດ', th:'การเรียกเก็บเงินและแพ็กเกจ', en:'Billing & plans'}) },
      ]" :key="row.to" :to="row.to"><v-icon :icon="row.icon"/><span>{{ row.name }}</span><v-icon icon="mdi-chevron-right"/></NuxtLink>
    </nav>
    <StudioCard><NuxtPage/></StudioCard>
    <section v-if="$route.path === '/settings'" class="studio-card pd-settings-account">
      <v-select :model-value="locale" :items="[{title:'ລາວ',value:'lo'},{title:'ไทย',value:'th'},{title:'English',value:'en'}]" :label="t('common.language')" variant="outlined" hide-details @update:model-value="value => setLocale(value)"/>
      <v-btn variant="text" prepend-icon="mdi-logout" @click="logout">{{ t('common.signOut') }}</v-btn>
    </section>
  </div>
</template>
<style scoped>
.pd-settings { display:grid; gap:14px; }
.pd-settings-account { display:grid; gap:12px; }
.pd-settings h1 { margin:0; }
</style>
