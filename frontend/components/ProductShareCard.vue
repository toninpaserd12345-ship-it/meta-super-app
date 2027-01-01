<script setup lang="ts">
import type {PublicProductDetails} from '~/types/product-share'
defineProps<{details:PublicProductDetails}>()
</script>
<template>
  <article class="public-product-card">
    <img v-if="details.imageUrl" :src="details.imageUrl" :alt="details.title" referrerpolicy="no-referrer" class="public-product-image">
    <div class="public-product-body">
      <h1>{{details.title}}</h1>
      <p v-if="details.priceText" class="public-product-price">{{details.priceText}}</p>
      <p v-if="details.description" class="public-product-description">{{details.description}}</p>
    </div>
  </article>
</template>
<style scoped>
.public-product-card{background:#fff;color:#18243a;border:1px solid #e1e7ee;border-radius:14px;overflow:hidden;width:100%;box-sizing:border-box}
.public-product-image{display:block;width:100%;max-height:380px;object-fit:contain;background:#f4f6f8}
.public-product-body{padding:20px;overflow-wrap:anywhere}
h1{font-size:22px;font-weight:700;line-height:1.4;margin:0 0 8px}
.public-product-price{font-size:20px;color:#1858a6;font-weight:700;margin:0 0 12px;font-variant-numeric:tabular-nums}
.public-product-description{font-size:15px;line-height:1.75;white-space:pre-wrap;margin:0}
</style>
