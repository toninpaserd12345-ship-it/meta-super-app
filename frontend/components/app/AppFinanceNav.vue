<script setup lang="ts">
const props=defineProps<{from?:string;through?:string;currency?:string}>()
const {l}=useLocale()
const route=useRoute()
const items=computed(()=>[
 {to:'/orders/finance',label:l({lo:'ເງິນຮັບ-ຈ່າຍ',th:'รับ-จ่าย',en:'Cash flow'})},
 {to:'/orders/cod-remittances',label:'COD'},
 {to:'/orders/profit-statement',label:l({lo:'ກຳໄລ',th:'กำไร',en:'Profit'})},
 {to:'/orders/ad-profit',label:l({lo:'ກຳໄລ Ads',th:'กำไร Ads',en:'Ad contribution'})},
])
</script>
<template>
  <nav class="finance-nav" :aria-label="l({lo:'ການເງິນ',th:'การเงิน',en:'Finance'})">
    <NuxtLink v-for="item in items" :key="item.to" :to="{path:item.to,query:{from:props.from||route.query.from,through:props.through||route.query.through,currency:props.currency||route.query.currency}}" :class="{active:route.path===item.to}" :aria-current="route.path===item.to?'page':undefined">{{item.label}}</NuxtLink>
  </nav>
</template>
<style scoped>
.finance-nav{display:grid;grid-auto-flow:column;grid-auto-columns:minmax(0,1fr);background:var(--color-surface);padding:3px;gap:3px;border:1px solid var(--color-border-subtle);border-radius:10px;min-width:0}
.finance-nav a{display:grid;place-items:center;min-height:44px;padding:8px 6px;border-radius:7px;font-size:13px;line-height:1.5;font-weight:600;color:var(--color-text-secondary);text-decoration:none;text-align:center;overflow-wrap:anywhere}
.finance-nav a.active{color:var(--color-primary);background:var(--color-primary-softer)}
.finance-nav a:hover{background:var(--color-surface-hover)}
</style>
