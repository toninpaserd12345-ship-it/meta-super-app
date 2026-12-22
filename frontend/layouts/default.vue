<template>
  <div class="app-layout">
    <AppSidebar />
    <main class="app-main">
      <div class="content-container">
        <AppHeader />
        <slot />
      </div>
    </main>
    <AppMobileNav />
  </div>
</template>

<style scoped>
.app-layout{min-height:100dvh;background:var(--color-background)}.app-main{min-width:0;min-height:100dvh;margin-left:var(--sidebar-width)}.content-container{width:100%;max-width:var(--content-max-width);margin:0 auto;padding:0 clamp(20px,2.5vw,40px) 56px}
@media(max-width:1023px) and (min-width:641px){.app-main{margin-left:var(--sidebar-compact-width)}.content-container{padding:0 22px 48px}}
@media(max-width:640px){.app-main{margin-left:0}.content-container{padding:0 12px calc(84px + env(safe-area-inset-bottom))}}
</style>
