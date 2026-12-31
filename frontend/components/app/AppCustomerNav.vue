<script setup lang="ts">
const {can}=useAuth()
const {l}=useLocale()
const route=useRoute()
const items=computed(()=>[
 {to:'/orders/customers',label:l({lo:'ລາຍຊື່ລູກຄ້າ',th:'รายชื่อลูกค้า',en:'Customers'}),allowed:can('customers:read')&&can('orders:read')},
 {to:'/orders/customer-history',label:l({lo:'ຄົ້ນປະຫວັດ',th:'ค้นประวัติ',en:'Phone history'}),allowed:can('orders:read')},
 {to:'/orders/customer-insights',label:l({lo:'ວິເຄາະ',th:'วิเคราะห์',en:'Insights'}),allowed:can('customers:read')&&can('orders:read')&&can('analytics:read')&&can('settings:update')},
].filter(x=>x.allowed))
</script>
<template>
  <nav v-if="items.length>1" class="customer-nav" :aria-label="l({lo:'ລູກຄ້າ',th:'ลูกค้า',en:'Customers'})"><NuxtLink v-for="item in items" :key="item.to" :to="item.to" :aria-current="route.path===item.to?'page':undefined">{{item.label}}</NuxtLink></nav>
</template>
<style scoped>
.customer-nav{display:grid;grid-auto-flow:column;grid-auto-columns:minmax(0,1fr);padding:3px;gap:3px;border:1px solid var(--color-border-subtle);border-radius:10px;background:var(--color-surface)}
.customer-nav a{display:grid;place-items:center;min-height:44px;padding:8px 6px;border-radius:7px;font-size:13px;font-weight:600;color:var(--color-text-secondary);text-decoration:none;text-align:center;overflow-wrap:anywhere}
.customer-nav a[aria-current=page]{color:var(--color-primary);background:var(--color-primary-softer)}
.customer-nav a:hover{background:var(--color-surface-hover)}
</style>
