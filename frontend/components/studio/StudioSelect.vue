<script setup lang="ts" generic="T extends string">
defineProps<{ label: string; options: readonly { value: T; label: string }[] }>()
const model = defineModel<T>()
</script>

<template>
  <label class="studio-select">
    <span>{{ label }}</span>
    <select v-model="model">
      <option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option>
    </select>
    <v-icon icon="mdi-chevron-down" size="20" aria-hidden="true"/>
  </label>
</template>
