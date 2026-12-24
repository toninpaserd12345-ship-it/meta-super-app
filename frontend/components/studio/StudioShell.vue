<script setup lang="ts">
const route = useRoute()
const focused = computed(() => /^\/replies\/[^/]+/.test(route.path))
</script>

<template>
  <div class="studio-shell" :class="{ 'studio-focused': focused }">
    <StudioAppBar/>
    <main class="studio-main"><slot/></main>
    <StudioBottomNav/>
  </div>
</template>
