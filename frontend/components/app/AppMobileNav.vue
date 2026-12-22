<script setup lang="ts">
import { appNavigation } from '~/config/navigation'
import { useNavDrawer } from '~/composables/useNavDrawer'

const route = useRoute()
const { can } = useAuth()
const { t, l } = useLocale()
const { toggle, isOpen } = useNavDrawer()

const items = computed(() => appNavigation.filter(item => item.mobilePrimary && (!item.claim || can(item.claim))))
const chatDetailOpen = computed(() => route.path === '/live-chat' && Boolean(route.query.c))
const isActive = (path: string) => route.path.startsWith(path)
</script>

<template>
  <nav class="mobile-navigation" :class="{ hidden: chatDetailOpen }" aria-label="Mobile navigation">
    <NuxtLink v-for="item in items" :key="item.to" :to="item.to" :class="{ active: isActive(item.to) }">
      <v-icon :icon="item.icon" size="23" />
      <span>{{ t(item.labelKey) }}</span>
    </NuxtLink>
    <button :class="{ active: isOpen }" @click="toggle">
      <v-icon icon="mdi-dots-grid" size="23" />
      <span>{{ l({ lo: 'ເພີ່ມເຕີມ', th: 'เพิ่มเติม', en: 'More' }) }}</span>
    </button>
  </nav>
</template>

<style scoped>
.mobile-navigation{display:none}
@media(max-width:640px){.mobile-navigation{position:fixed;z-index:80;inset:auto 0 0;display:grid;grid-template-columns:repeat(5,1fr);min-height:calc(66px + env(safe-area-inset-bottom));padding:5px 5px calc(5px + env(safe-area-inset-bottom));background:color-mix(in srgb,var(--color-surface) 96%,transparent);border-top:1px solid var(--color-border);box-shadow:0 -8px 30px rgba(13,24,41,.08)}.mobile-navigation.hidden{display:none}.mobile-navigation a,.mobile-navigation button{min-width:0;min-height:52px;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:2px;border:0;border-radius:10px;background:transparent;color:var(--color-text-muted);text-decoration:none;font:inherit;font-size:10.5px;font-weight:650;cursor:pointer}.mobile-navigation a.active,.mobile-navigation button.active{color:var(--color-primary);background:var(--color-primary-soft)}.mobile-navigation span{max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}}
</style>
