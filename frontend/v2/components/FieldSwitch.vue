<script setup lang="ts">
defineProps<{ label: string; disabled?: boolean }>()
const model = defineModel<boolean>({ required: true })
</script>
<template><label class="check"><input v-model="model" type="checkbox" role="switch" :disabled="disabled" />{{ label }}</label></template>
