<script setup lang="ts">
import { useDisplay } from 'vuetify'
const route = useRoute()
const {mobile}=useDisplay({mobileBreakpoint:641})
const appRoutes = ['/', '/products', '/meta-pages', '/replies', '/auto-replies']
const corePage = computed(() => appRoutes.some(path => path === '/' ? route.path === path : route.path === path || route.path.startsWith(path + '/')))
</script>
<template>
  <div class="app-layout" :class="{ 'core-workspace': corePage, 'mobile-inbox-workspace': route.path === '/live-chat', 'operator-workspace': ['/orders','/pos','/live-chat','/settings/anousith','/settings/shipping'].includes(route.path) }">
    <AppSidebar/>
    <main class="app-main">
      <div v-if="route.path!=='/live-chat'||!mobile" class="workspace-bar"><AppHeader/></div>
      <div class="content-container"><slot/></div>
    </main>
    <AppMobileNav/>
  </div>
</template>
<style scoped>
.app-layout{min-height:100dvh;background:var(--color-background)}.app-main{min-width:0;margin-left:var(--sidebar-width);min-height:100dvh}.content-container{width:100%;max-width:var(--content-max-width);margin:0 auto;padding:24px clamp(20px,2.5vw,40px) 52px}
@media(max-width:1023px) and (min-width:641px){.app-main{margin-left:var(--sidebar-compact-width)}.content-container{padding:18px 22px 44px}}
 .workspace-bar{max-width:var(--content-max-width);margin-inline:auto;padding:0 clamp(20px,2.5vw,40px)}
@media(max-width:640px){
.app-main{margin-left:0}
.workspace-bar{position:sticky;top:0;z-index:30;padding:env(safe-area-inset-top) 12px 0;background:var(--color-surface);border-bottom:1px solid var(--color-border-subtle)}
.content-container{padding:16px 16px calc(var(--packdee-mobile-nav-height) + 16px + env(safe-area-inset-bottom))}
.app-layout:has(.packdee-focus-editor) .workspace-bar,.mobile-inbox-workspace .workspace-bar{display:none}
.mobile-inbox-workspace .content-container{padding:0 0 calc(var(--packdee-mobile-nav-height) + env(safe-area-inset-bottom))}
}
.app-layout.operator-workspace{background:var(--color-background)}
</style>
