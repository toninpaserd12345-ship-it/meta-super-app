<script setup lang="ts">
import { appNavigation } from '~/config/navigation'

const route = useRoute()
const { can } = useAuth()
const { t, l } = useLocale()
const labels = computed(()=>[
  l({lo:'ໜ້າຫຼັກ',th:'หน้าหลัก',en:'Home'}),
  l({lo:'ແຊັດ',th:'แชท',en:'Chat'}),
  l({lo:'ອໍເດີ',th:'ออเดอร์',en:'Orders'}),
  l({lo:'ຂາຍ',th:'ขาย',en:'POS'}), t('nav.products'),l({lo:'ອັດຕະໂນມັດ',th:'อัตโนมัติ',en:'Automation'})
])
const primaryRoutes = ['/', '/live-chat', '/orders', '/pos', '/products', '/auto-replies']
const allItems = computed(() => appNavigation.filter(item => !item.claim || can(item.claim)))
const items = computed(() => {
  const routes=can('pages:connect')?primaryRoutes.filter(p=>p!=='/auto-replies'):primaryRoutes.filter(p=>p!=='/pos')
  return routes
    .map(path => allItems.value.find(item => item.to === path))
    .filter((item): item is NonNullable<typeof item> => Boolean(item))
})

const isActive = (path: string) => path === '/' ? route.path === '/' : route.path.startsWith(path)
</script>

<template>
  <nav class="mobile-navigation" :aria-label="t('common.allMenus')">
    <NuxtLink v-for="item in items" :key="item.to" :to="item.to" :class="{ active: isActive(item.to) }" :aria-current="isActive(item.to) ? 'page' : undefined" :aria-label="t(item.labelKey)">
      <v-icon :icon="item.icon" size="23" />
      <span>{{ labels[primaryRoutes.indexOf(item.to)] }}</span>
    </NuxtLink>
  </nav>
</template>

<style scoped>
.mobile-navigation{display:none}
@media(max-width:640px){.mobile-navigation{position:fixed;z-index:80;inset:auto 0 0;display:grid;grid-auto-flow:column;grid-auto-columns:minmax(0,1fr);min-height:calc(66px + env(safe-area-inset-bottom));padding:5px 5px calc(5px + env(safe-area-inset-bottom));background:var(--color-surface);border-top:1px solid var(--color-border-subtle)}.mobile-navigation a{min-width:0;min-height:52px;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:2px;border:0;border-radius:10px;background:transparent;color:var(--color-text-muted);text-decoration:none;font:inherit;font-size:11px;font-weight:650;cursor:pointer}.mobile-navigation a.active{color:var(--color-primary);background:transparent}.mobile-navigation span{max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:normal;text-align:center;line-height:1.4}}
</style>
