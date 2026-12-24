<script setup lang="ts">
withDefaults(defineProps<{ tone?: 'neutral' | 'positive' | 'critical' }>(), { tone: 'neutral' })
</script>

<template>
  <span class="studio-badge" :data-tone="tone"><slot/></span>
</template>
