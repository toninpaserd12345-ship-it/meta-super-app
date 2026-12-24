<script setup lang="ts">
import { appNavigation } from '~/config/navigation'

const route = useRoute()
const { user, activeAccount, switchAccount, can } = useAuth()
const { t } = useLocale()
const primary = ['/', '/products', '/meta-pages', '/replies', '/auto-replies']
const items = computed(() => primary.flatMap(path => appNavigation.filter(item => item.to === path && (!item.claim || can(item.claim)))))
const detail = computed(() => /^\/replies\/[^/]+/.test(route.path))
const active = (path: string) => path === '/' ? route.path === path : route.path.startsWith(path)
</script>

<template>
  <div class="pd-shell" :class="{ 'pd-immersive': detail }">
    <header class="pd-header">
      <NuxtLink to="/" class="pd-brand"><span>P</span> Packdee</NuxtLink>
      <div class="pd-account">
        <v-menu v-if="(user?.accounts?.length || 0) > 1">
          <template #activator="{ props }"><v-btn v-bind="props" variant="text" append-icon="mdi-chevron-down">{{ activeAccount?.name }}</v-btn></template>
          <v-list><v-list-item v-for="item in user?.accounts" :key="item.account.id" :title="item.account.name" :active="item.account.id === activeAccount?.id" @click="switchAccount(item.account.id)"/></v-list>
        </v-menu>
        <span v-else>{{ activeAccount?.name }}</span>
      </div>
      <v-btn to="/settings" icon="mdi-cog-outline" variant="text" :aria-label="t('nav.settings')"/>
    </header>
    <main class="pd-content"><slot/></main>
    <nav class="pd-nav" :aria-label="t('common.allMenus')">
      <NuxtLink v-for="item in items" :key="item.to" :to="item.to" :aria-current="active(item.to) ? 'page' : undefined">
        <v-icon :icon="item.to === '/meta-pages' ? 'mdi-web' : item.icon" size="21"/>
        <span>{{ item.to === '/' ? t('nav.overview') : t(item.labelKey) }}</span>
      </NuxtLink>
    </nav>
  </div>
</template>

