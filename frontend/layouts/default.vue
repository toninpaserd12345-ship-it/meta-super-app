<script setup lang="ts">
const route = useRoute()
const appRoutes = ['/', '/products', '/meta-pages', '/replies', '/auto-replies']
const corePage = computed(() => appRoutes.some(path => path === '/' ? route.path === path : route.path === path || route.path.startsWith(path + '/')))
</script>
<template>
  <div class="app-layout" :class="{ 'core-workspace': corePage, 'operator-workspace': ['/orders','/live-chat','/settings/anousith','/settings/shipping'].includes(route.path) }">
    <AppSidebar/>
    <main class="app-main">
      <div class="workspace-bar"><AppHeader/></div>
      <div class="content-container"><slot/></div>
    </main>
    <AppMobileNav/>
  </div>
</template>
<style scoped>
.app-layout{min-height:100dvh;background:linear-gradient(155deg, #eaf2ff 0, #f7f8fc 330px, var(--color-background) 680px)}.app-main{min-width:0;margin-left:var(--sidebar-width);min-height:100dvh}.content-container{width:100%;max-width:var(--content-max-width);margin:0 auto;padding:20px clamp(20px,2.5vw,40px) 52px}
@media(max-width:1023px) and (min-width:641px){.app-main{margin-left:var(--sidebar-compact-width)}.content-container{padding:18px 22px 44px}}
 .workspace-bar{max-width:var(--content-max-width);margin-inline:auto;padding:0 clamp(20px,2.5vw,40px)}
@media(max-width:640px){
.app-main{margin-left:0}
.workspace-bar{position:sticky;top:0;z-index:30;padding:env(safe-area-inset-top) 12px 0;background:var(--color-surface);border-bottom:1px solid var(--color-border-subtle)}
.content-container{padding:12px 12px calc(92px + env(safe-area-inset-bottom))}
.app-layout:has(.packdee-focus-editor) .workspace-bar{display:none}
}
.app-layout.operator-workspace{background:#f4f6fa}
</style>
