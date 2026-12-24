<script setup lang="ts">
defineProps<{ title: string; subtitle?: string; to: string; image?: string }>()
</script>
<template>
  <NuxtLink class="listrow" :to="to">
    <img v-if="image" class="thumb" :src="image" alt="" loading="lazy" />
    <div class="grow"><strong>{{ title }}</strong><small v-if="subtitle">{{ subtitle }}</small></div>
    <slot /><span aria-hidden="true">›</span>
  </NuxtLink>
</template>
