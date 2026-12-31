<script setup lang="ts">
import { useNavDrawer } from '~/composables/useNavDrawer'

const { user, activeAccount, switchingAccount, switchAccount } = useAuth()
const { t, l } = useLocale()
const { toggle: toggleDrawer } = useNavDrawer()
const accountError = ref(false)

async function changeAccount(event: Event) {
  const select = event.currentTarget as HTMLSelectElement
  accountError.value = false
  try {
    await switchAccount(select.value)
  } catch {
    select.value = activeAccount.value?.id || ''
    accountError.value = true
  }
}
</script>

<template>
  <header class="app-header">
    <button type="button" class="mobile-drawer-toggle" :aria-label="t('common.allMenus')" @click="toggleDrawer">
      <v-icon icon="mdi-menu" size="22"/>
    </button>
    <div v-if="(user?.accounts?.length || 0) > 1" class="workspace-select">
      <select :value="activeAccount?.id" :disabled="switchingAccount" :aria-label="t('common.workspace')" @change="changeAccount">
        <option v-for="item in user?.accounts" :key="item.account.id" :value="item.account.id">{{ item.account.name }}</option>
      </select>
      <v-icon icon="mdi-chevron-down" size="18" aria-hidden="true"/>
    </div>
    <span v-else class="workspace-name">{{ activeAccount?.name || 'Packdee' }}</span>
    <OrderNotificationControl/>
    <NuxtLink to="/settings" class="settings-link" :aria-label="t('nav.settings')">
      <v-icon icon="mdi-cog-outline" size="22"/>
    </NuxtLink>
    <p v-if="accountError" class="workspace-error" role="alert">
      {{ l({lo:'ສະຫຼັບຮ້ານບໍ່ສຳເລັດ',th:'สลับร้านไม่สำเร็จ',en:'Could not switch workspaces.'}) }}
    </p>
  </header>
</template>

<style scoped>
.app-header { display:flex; align-items:center; flex-wrap:wrap; gap:8px; min-height:60px; margin:0; }
.mobile-drawer-toggle,.settings-link { display:grid; place-items:center; width:44px; height:44px; flex:none; border:0; border-radius:10px; background:transparent; color:var(--color-text); text-decoration:none; }
.mobile-drawer-toggle { display:none; }
.workspace-select,.workspace-name { flex:1; min-width:0; }
.settings-link:hover,.mobile-drawer-toggle:hover {background:var(--color-surface-hover)}
.workspace-name { overflow:hidden; text-overflow:ellipsis; white-space:nowrap; font-size:15px; font-weight:700; }
.workspace-select { position:relative; max-width:320px; }
.workspace-select select { appearance:none; width:100%; min-height:44px; padding:0 32px 0 8px; border:0; background:transparent; color:var(--color-text); text-overflow:ellipsis; font-weight:700; }
.workspace-select .v-icon { position:absolute; inset-inline-end:8px; top:50%; transform:translateY(-50%); pointer-events:none; }
.settings-link { margin-inline-start:auto; }
.workspace-error { flex-basis:100%; margin:0 0 8px; color:var(--color-error); font-size:13px; }
@media (max-width:640px) { .app-header { min-height:var(--packdee-mobile-header-height); gap:4px; } .mobile-drawer-toggle { display:grid; } }
</style>
