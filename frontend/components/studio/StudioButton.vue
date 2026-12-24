<script setup lang="ts">
withDefaults(defineProps<{
  intent?: 'primary' | 'neutral' | 'quiet'
  icon?: string
  iconOnly?: boolean
}>(), { intent: 'neutral' })
</script>

<template>
  <button type="button" class="studio-button" :data-intent="intent" :class="{ 'studio-icon-button': iconOnly }">
    <v-icon v-if="icon" :icon="icon" size="20" aria-hidden="true"/>
    <slot/>
  </button>
</template>
