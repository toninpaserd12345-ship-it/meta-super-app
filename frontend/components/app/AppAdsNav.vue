<script setup lang="ts">
const {l}=useLocale()
const route=useRoute()
const items=computed(()=>[
 {to:'/ads',label:l({lo:'ຜົນໂຄສະນາ',th:'ผลโฆษณา',en:'Performance'})},
 {to:'/ads-intelligence',label:l({lo:'ວິເຄາະ',th:'วิเคราะห์',en:'Analysis'})},
 {to:'/ads-battle',label:l({lo:'ປຽບທຽບ',th:'เปรียบเทียบ',en:'Compare'})},
 {to:'/ads-playbook',label:l({lo:'ຄູ່ມື',th:'คู่มือ',en:'Guide'})},
])
</script>
<template>
  <nav class="ads-workflow-nav" :aria-label="l({lo:'ຈັດການ Ads',th:'จัดการ Ads',en:'Ads workspace'})">
    <NuxtLink v-for="item in items" :key="item.to" :to="item.to" :aria-current="route.path===item.to?'page':undefined">{{item.label}}</NuxtLink>
  </nav>
</template>
<style scoped>
.ads-workflow-nav{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:3px;padding:3px;margin:0 0 16px;background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:10px;min-width:0}
.ads-workflow-nav a{display:grid;place-items:center;text-align:center;min-height:44px;padding:8px 3px;font-size:13px;font-weight:600;line-height:1.5;color:var(--color-text-secondary);text-decoration:none;overflow-wrap:anywhere;border-radius:7px}
.ads-workflow-nav a[aria-current=page]{background:var(--color-primary-softer);color:var(--color-primary)}
.ads-workflow-nav a:hover{background:var(--color-surface-hover)}
</style>
