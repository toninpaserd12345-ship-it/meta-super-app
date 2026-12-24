<script setup lang="ts">
defineProps<{ label: string; options: { value: string; label: string }[]; required?: boolean; disabled?: boolean }>()
const model = defineModel<string>({ required: true })
</script>
<template>
  <label class="field">
    <span>{{ label }}</span>
    <select v-model="model" :required="required" :disabled="disabled">
      <option v-for="item in options" :key="item.value" :value="item.value">{{ item.label }}</option>
    </select>
  </label>
</template>
