<script setup lang="ts">
import { appNavigation, navigationSections } from '~/config/navigation'
import { useNavDrawer } from '~/composables/useNavDrawer'

const route = useRoute()
const { can, logout } = useAuth()
const { locale, setLocale, t, l } = useLocale()
const { isOpen, close } = useNavDrawer()

const items = computed(() => appNavigation.filter(item => !item.claim || can(item.claim)))
const groupedItems = computed(() => navigationSections
  .map(section => ({ ...section, items: items.value.filter(item => item.sectionKey === section.key) }))
  .filter(section => section.items.length))

function isActive(path: string) {
  return path === '/' ? route.path === '/' : route.path.startsWith(path)
}

watch(() => route.fullPath, close)
</script>

<template>
  <div>
    <button v-if="isOpen" class="nav-backdrop" :aria-label="t('common.close')" @click="close" />
    <aside class="app-sidebar" :class="{ open: isOpen }" aria-label="Primary navigation">
      <div class="sidebar-grip" aria-hidden="true" />
      <div class="sidebar-brand">
        <NuxtLink to="/" class="brand-mark" @click="close" aria-label="Packdee home">P</NuxtLink>
        <div class="brand-copy">
          <strong>Packdee</strong>
          <span>{{ l({ lo: 'ຈັດການຮ້ານຄ້າ', th: 'จัดการร้านค้า', en: 'Commerce workspace' }) }}</span>
        </div>
        <button class="sheet-close" :aria-label="t('common.close')" @click="close"><v-icon icon="mdi-close" /></button>
      </div>

      <nav class="sidebar-nav">
        <section v-for="section in groupedItems" :key="section.key" class="nav-section">
          <h2>{{ l(section.title) }}</h2>
          <NuxtLink
            v-for="item in section.items"
            :key="item.to"
            :to="item.to"
            :class="{ active: isActive(item.to) }"
            @click="close"
          >
            <v-icon :icon="item.icon" size="21" />
            <span>{{ t(item.labelKey) }}</span>
            <span v-if="isActive(item.to)" class="active-dot" aria-hidden="true" />
          </NuxtLink>
        </section>
      </nav>

      <footer class="sidebar-footer">
        <div class="language-switch" :aria-label="t('common.language')">
          <button :class="{ active: locale === 'lo' }" @click="setLocale('lo')">ລາວ</button>
          <button :class="{ active: locale === 'th' }" @click="setLocale('th')">ไทย</button>
          <button :class="{ active: locale === 'en' }" @click="setLocale('en')">EN</button>
        </div>
        <button class="logout-button" @click="logout">
          <v-icon icon="mdi-logout" size="20" />
          <span>{{ t('common.signOut') }}</span>
        </button>
      </footer>
    </aside>
  </div>
</template>

<style scoped>
.app-sidebar{position:fixed;inset:0 auto 0 0;z-index:90;width:var(--sidebar-width);display:flex;flex-direction:column;background:var(--shell-rail);color:var(--shell-rail-text);border-right:1px solid rgba(255,255,255,.08);overflow:hidden}.sidebar-grip,.sheet-close{display:none}.sidebar-brand{height:76px;display:flex;align-items:center;gap:12px;padding:14px 18px;border-bottom:1px solid rgba(255,255,255,.08)}.brand-mark{width:42px;height:42px;display:grid;place-items:center;flex:0 0 auto;border-radius:12px;background:var(--color-primary);color:white;text-decoration:none;font-size:20px;font-weight:800}.brand-copy{min-width:0;display:grid;gap:1px}.brand-copy strong{font-size:16px;line-height:1.3;color:white}.brand-copy span{font-size:12px;color:var(--shell-rail-muted);white-space:nowrap}.sidebar-nav{flex:1;overflow:auto;padding:14px 10px 24px;scrollbar-width:thin}.nav-section{margin-bottom:18px}.nav-section h2{margin:0;padding:0 10px 7px;color:var(--shell-rail-muted);font-size:11px;font-weight:700;letter-spacing:.08em;text-transform:uppercase}.nav-section a{position:relative;min-height:44px;display:flex;align-items:center;gap:12px;margin:2px 0;padding:9px 10px;border-radius:10px;color:var(--shell-rail-muted);text-decoration:none;font-size:14px;font-weight:600;transition:background .16s ease,color .16s ease}.nav-section a:hover{background:rgba(255,255,255,.07);color:white}.nav-section a.active{background:rgba(255,255,255,.12);color:white}.active-dot{width:6px;height:6px;margin-left:auto;border-radius:50%;background:var(--color-primary-bright)}.sidebar-footer{padding:12px;border-top:1px solid rgba(255,255,255,.08)}.language-switch{display:grid;grid-template-columns:repeat(3,1fr);gap:3px;padding:3px;background:rgba(255,255,255,.06);border-radius:10px}.language-switch button,.logout-button{min-height:40px;border:0;border-radius:8px;background:transparent;color:var(--shell-rail-muted);font:inherit;font-size:12px;font-weight:700;cursor:pointer}.language-switch button.active{background:rgba(255,255,255,.13);color:white}.logout-button{width:100%;display:flex;align-items:center;gap:10px;margin-top:8px;padding:0 10px;font-size:14px}.logout-button:hover{background:rgba(255,255,255,.07);color:white}.nav-backdrop{display:none}
@media(max-width:1023px) and (min-width:641px){.app-sidebar{width:var(--sidebar-compact-width)}.brand-copy,.nav-section h2,.nav-section a span:not(.active-dot),.language-switch,.logout-button span{display:none}.sidebar-brand{justify-content:center;padding-inline:8px}.nav-section a{justify-content:center;padding:10px}.sidebar-footer{padding:8px}.logout-button{justify-content:center;padding:0}}
@media(max-width:640px){.nav-backdrop{display:block;position:fixed;inset:0;z-index:98;border:0;background:rgba(13,24,41,.52);backdrop-filter:blur(2px)}.app-sidebar{inset:auto 0 0;z-index:99;width:100%;max-height:min(82dvh,720px);border:0;border-radius:22px 22px 0 0;background:var(--color-surface);color:var(--color-text);box-shadow:0 -20px 60px rgba(13,24,41,.24);transform:translateY(105%);transition:transform .24s cubic-bezier(.2,.8,.2,1);padding-bottom:env(safe-area-inset-bottom)}.app-sidebar.open{transform:translateY(0)}.sidebar-grip{display:block;width:38px;height:4px;margin:8px auto 0;border-radius:4px;background:var(--color-border-strong)}.sidebar-brand{height:64px;padding:8px 16px;border-color:var(--color-border)}.brand-copy strong{color:var(--color-text)}.brand-copy span{color:var(--color-text-secondary)}.sheet-close{display:grid;place-items:center;width:44px;height:44px;margin-left:auto;border:0;border-radius:12px;background:var(--color-surface-soft);color:var(--color-text);cursor:pointer}.sidebar-nav{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px;padding:10px 16px 20px}.nav-section{margin:0}.nav-section h2{padding:0 4px 6px;color:var(--color-text-muted)}.nav-section a{color:var(--color-text-secondary)}.nav-section a:hover{background:var(--color-surface-soft);color:var(--color-text)}.nav-section a.active{background:var(--color-primary-soft);color:var(--color-primary)}.sidebar-footer{display:flex;align-items:center;gap:8px;padding:12px 16px;border-color:var(--color-border)}.language-switch{flex:1;background:var(--color-surface-soft)}.language-switch button,.logout-button{color:var(--color-text-secondary)}.language-switch button.active{background:var(--color-surface);color:var(--color-text);box-shadow:var(--shadow-xs)}.logout-button{width:44px;margin:0;padding:0;justify-content:center;border:1px solid var(--color-border)}.logout-button span{display:none}}
@media(max-width:380px){.sidebar-nav{grid-template-columns:1fr;gap:8px}.app-sidebar{max-height:88dvh}.nav-section{margin-bottom:4px}}
</style>
