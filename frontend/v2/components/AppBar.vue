<script setup lang="ts">
defineProps<{ title: string; back?: string }>()
</script>
<template>
  <header class="bar">
    <div class="shell row">
      <NuxtLink v-if="back" :to="back" class="button" aria-label="ກັບຄືນ">‹</NuxtLink>
      <h1 class="grow">{{ title }}</h1>
      <slot />
    </div>
  </header>
</template>
