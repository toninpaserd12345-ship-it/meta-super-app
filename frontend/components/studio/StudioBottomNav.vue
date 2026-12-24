<script setup lang="ts">
import { appNavigation } from '~/config/navigation'

const route = useRoute()
const { can } = useAuth()
const { t, l } = useLocale()
const items = computed(() => appNavigation.filter(item => !item.claim || can(item.claim)))
const labels = computed<Record<string, string>>(() => ({
  '/': l({ lo: 'ໜ້າຫຼັກ', th: 'หน้าหลัก', en: 'Home' }),
  '/meta-pages': l({ lo: 'ເພຈ', th: 'เพจ', en: 'Pages' }),
  '/replies': l({ lo: 'ຂໍ້ຄວາມ', th: 'ข้อความ', en: 'Replies' }),
  '/auto-replies': l({ lo: 'ຕອບອັດຕະໂນມັດ', th: 'อัตโนมัติ', en: 'Automation' }),
}))
const active = (path: string) => route.path === path || (path !== '/' && route.path.startsWith(path + '/'))
</script>

<template>
  <nav class="studio-bottom-nav" :aria-label="t('common.allMenus')">
    <NuxtLink v-for="item in items" :key="item.to" :to="item.to" :aria-current="active(item.to) ? 'page' : undefined">
      <v-icon :icon="item.to === '/meta-pages' ? 'mdi-web' : item.icon" size="21" aria-hidden="true"/>
      <span>{{ labels[item.to] || t(item.labelKey) }}</span>
    </NuxtLink>
  </nav>
</template>
