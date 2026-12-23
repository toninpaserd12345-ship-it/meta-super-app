<script setup lang="ts">
import { appNavigation } from '~/config/navigation'

const route = useRoute()
const { can } = useAuth()
const { t } = useLocale()

const primaryRoutes = ['/', '/products', '/meta-pages', '/replies', '/auto-replies']
const allItems = computed(() => appNavigation.filter(item => !item.claim || can(item.claim)))
const items = computed(() => {
  return primaryRoutes
    .map(path => allItems.value.find(item => item.to === path))
    .filter((item): item is NonNullable<typeof item> => Boolean(item))
})

const isActive = (path: string) => path === '/' ? route.path === '/' : route.path.startsWith(path)
</script>

<template>
  <nav class="mobile-navigation" :aria-label="t('common.allMenus')">
    <NuxtLink v-for="item in items" :key="item.to" :to="item.to" :class="{ active: isActive(item.to) }">
      <v-icon :icon="item.icon" size="23" />
      <span>{{ t(item.labelKey) }}</span>
    </NuxtLink>
  </nav>
</template>

<style scoped>
.mobile-navigation{display:none}
@media(max-width:640px){.mobile-navigation{position:fixed;z-index:80;inset:auto 0 0;display:grid;grid-template-columns:repeat(5,1fr);min-height:calc(66px + env(safe-area-inset-bottom));padding:5px 5px calc(5px + env(safe-area-inset-bottom));background:color-mix(in srgb,var(--color-surface) 96%,transparent);border-top:1px solid var(--color-border);box-shadow:0 -8px 30px rgba(13,24,41,.08)}.mobile-navigation a{min-width:0;min-height:52px;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:2px;border:0;border-radius:10px;background:transparent;color:var(--color-text-muted);text-decoration:none;font:inherit;font-size:12px;font-weight:650;cursor:pointer}.mobile-navigation a.active{color:var(--color-primary);background:var(--color-primary-soft)}.mobile-navigation span{max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}}
</style>
