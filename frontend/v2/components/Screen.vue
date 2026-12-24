<script setup lang="ts">
defineProps<{ title: string; back?: string; standalone?: boolean }>()
</script>
<template>
  <AppBar :title="title" :back="back"><slot name="header" /></AppBar>
  <main class="shell content"><slot /></main>
  <BottomNav v-if="!back && !standalone" />
</template>
