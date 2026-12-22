<script setup lang="ts">
import { useNavDrawer } from '~/composables/useNavDrawer'

const { user, activeAccount, switchAccount } = useAuth()
const { l } = useLocale()
const { toggle } = useNavDrawer()
const switching = ref(false)
const membership = computed(() => user.value?.accounts.find(item => item.account.id === activeAccount.value?.id))

async function changeWorkspace(event: Event) {
  const accountId = (event.target as HTMLSelectElement).value
  if (!accountId || accountId === activeAccount.value?.id) return
  switching.value = true
  try { await switchAccount(accountId) } finally { switching.value = false }
}
</script>

<template>
  <header class="app-header">
    <div class="workspace-control">
      <span class="workspace-avatar" aria-hidden="true">{{ activeAccount?.name?.slice(0, 1).toUpperCase() || 'P' }}</span>
      <label>
        <span>{{ l({ lo: 'ຮ້ານຄ້າ', th: 'ร้านค้า', en: 'Workspace' }) }}</span>
        <select :value="activeAccount?.id" :disabled="switching" @change="changeWorkspace">
          <option v-for="item in user?.accounts" :key="item.account.id" :value="item.account.id">{{ item.account.name }}</option>
        </select>
      </label>
      <v-icon :icon="switching ? 'mdi-loading mdi-spin' : 'mdi-chevron-down'" size="18" class="workspace-chevron" />
    </div>

    <div class="header-actions">
      <span v-if="membership?.role" class="workspace-role">{{ membership.role }}</span>
      <NuxtLink to="/settings" class="profile-button" :aria-label="l({ lo: 'ໂປຣໄຟລ໌ ແລະຕັ້ງຄ່າ', th: 'โปรไฟล์และการตั้งค่า', en: 'Profile and settings' })">
        {{ user?.name?.slice(0, 2).toUpperCase() || 'U' }}
      </NuxtLink>
      <button class="more-button" :aria-label="l({ lo: 'ເປີດເມນູ', th: 'เปิดเมนู', en: 'Open menu' })" @click="toggle">
        <v-icon icon="mdi-dots-horizontal" size="22" />
      </button>
    </div>
  </header>
</template>

<style scoped>
.app-header{min-height:64px;display:flex;align-items:center;justify-content:space-between;gap:16px;margin-bottom:20px;padding:8px 0;border-bottom:1px solid var(--color-border)}.workspace-control{position:relative;min-width:0;display:flex;align-items:center;gap:10px}.workspace-avatar,.profile-button{display:grid;place-items:center;flex:0 0 auto;width:40px;height:40px;border-radius:12px;background:var(--color-primary-soft);color:var(--color-primary);font-size:15px;font-weight:800;text-decoration:none}.workspace-control label{min-width:0;display:grid}.workspace-control label>span{font-size:11px;font-weight:650;color:var(--color-text-muted)}.workspace-control select{max-width:min(38vw,360px);height:26px;padding:0 24px 0 0;border:0;background:transparent;color:var(--color-text);font:inherit;font-size:15px;font-weight:750;appearance:none;white-space:nowrap;text-overflow:ellipsis;cursor:pointer}.workspace-control select:focus-visible{outline:0}.workspace-chevron{position:absolute;right:0;bottom:4px;color:var(--color-text-muted);pointer-events:none}.header-actions{display:flex;align-items:center;gap:8px}.workspace-role{padding:5px 9px;border-radius:7px;background:var(--color-surface-soft);color:var(--color-text-secondary);font-size:11px;font-weight:750;text-transform:uppercase}.profile-button{background:var(--shell-rail);color:white}.more-button{display:none;width:44px;height:44px;border:1px solid var(--color-border);border-radius:12px;background:var(--color-surface);color:var(--color-text);cursor:pointer}
@media(max-width:640px){.app-header{position:sticky;z-index:40;top:0;min-height:58px;margin:0 -12px 14px;padding:7px 12px;background:color-mix(in srgb,var(--color-background) 96%,transparent);backdrop-filter:blur(10px)}.workspace-avatar{width:38px;height:38px}.workspace-control select{max-width:52vw;font-size:14px}.workspace-role,.profile-button{display:none}.more-button{display:grid;place-items:center}}
</style>
