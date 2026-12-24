<script setup lang="ts">
defineProps<{ label: string; type?: string; required?: boolean; multiline?: boolean; autocomplete?: string }>()
const model = defineModel<string | number>({ required: true })
</script>
<template>
  <label class="field">
    <span>{{ label }}</span>
    <textarea v-if="multiline" v-model="model" :required="required" rows="3" />
    <input v-else v-model="model" :type="type || 'text'" :required="required" :autocomplete="autocomplete" />
  </label>
</template>
