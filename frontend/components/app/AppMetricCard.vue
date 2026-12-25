<script setup lang="ts">
defineProps<{ label: string; value: number; icon: string; to: string; pending?: boolean; failed?: boolean }>()
</script>

<template>
  <NuxtLink :to="to" class="overview-metric" :aria-busy="pending">
    <span class="overview-metric-top">
      <v-icon :icon="icon" size="20" aria-hidden="true"/>
      <v-icon icon="mdi-arrow-top-right" size="16" aria-hidden="true"/>
    </span>
    <strong v-if="!pending">{{ failed ? '—' : value }}</strong>
    <span v-else class="overview-placeholder" aria-hidden="true"/>
    <span>{{ label }}</span>
  </NuxtLink>
</template>

<style scoped>
.overview-metric { display:grid; gap:6px; min-width:0; padding:14px; border:1px solid var(--color-border-subtle); border-radius:16px; background:var(--color-surface); color:var(--color-text); text-decoration:none; }
.overview-metric-top { display:flex; align-items:center; justify-content:space-between; gap:8px; color:var(--color-primary); }
.overview-metric strong { font-size:clamp(24px,6vw,32px); line-height:1.2; font-variant-numeric:tabular-nums; }
.overview-metric > span:last-child { font-size:13px; line-height:1.55; color:var(--color-text-secondary); overflow-wrap:anywhere; }
.overview-placeholder { width:36px; height:32px; border-radius:8px; background:var(--color-surface-soft); }
</style>
