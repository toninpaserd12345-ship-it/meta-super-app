<script setup lang="ts">
defineProps<{ options: { value: string; label: string }[] }>()
const model = defineModel<string>({ required: true })
</script>
<template>
  <div class="row" role="group">
    <button v-for="item in options" :key="item.value" class="button" :class="{ primary: model === item.value }" :aria-pressed="model === item.value" type="button" @click="model = item.value">{{ item.label }}</button>
  </div>
</template>
