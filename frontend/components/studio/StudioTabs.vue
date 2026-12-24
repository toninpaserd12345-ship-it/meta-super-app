<script setup lang="ts" generic="T extends string">
defineProps<{ label: string; value: T; options: readonly { value: T; label: string }[] }>()
defineEmits<{ select: [value: T] }>()
</script>

<template>
  <div class="studio-tabs" role="group" :aria-label="label">
    <StudioButton v-for="option in options" :key="option.value" intent="quiet" :aria-pressed="option.value === value" @click="$emit('select', option.value)">
      {{ option.label }}
    </StudioButton>
  </div>
</template>
