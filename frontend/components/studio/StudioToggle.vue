<script setup lang="ts">
defineOptions({ inheritAttrs: false })
defineProps<{ label: string; disabled?: boolean }>()
const model = defineModel<boolean>({ required: true })
</script>

<template>
  <button v-bind="$attrs" type="button" role="switch" class="studio-toggle" :aria-label="label"
    :aria-checked="model" :disabled="disabled" @click="model = !model"><span aria-hidden="true"/></button>
</template>
