<script setup lang="ts">
import type { Product } from '~/types/automation'
const props=withDefaults(defineProps<{product?: Pick<Product,'imageUrl'|'name'>;size?:number}>(),{size:44})
const failed=ref('')
const src=computed(()=>{
 const url=props.product?.imageUrl?.trim()||''
 return /^(https:\/\/|\/(?!\/))/i.test(url)?url:''
})
watch(src,()=>{failed.value=''})
</script>
<template>
 <span class="chat-product-thumb" :style="{width:`${size}px`,height:`${size}px`}" aria-hidden="true">
  <img v-if="src&&failed!==src" :key="src" :src="src" alt="" loading="lazy" decoding="async" @error="failed=src"/>
  <v-icon v-else icon="mdi-package-variant-closed" :size="Math.min(22,size-8)"/>
 </span>
</template>
<style scoped>
.chat-product-thumb{display:inline-flex;align-items:center;justify-content:center;flex:none;overflow:hidden;border-radius:8px;background:#f1f5f9;color:#64748b;border:1px solid #e2e8f0;box-sizing:border-box}
.chat-product-thumb img{width:100%;height:100%;object-fit:cover;display:block}
</style>
