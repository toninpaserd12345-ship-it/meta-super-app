<script setup lang="ts">
defineProps<{ primary?: boolean; to?: string; submit?: boolean; disabled?: boolean }>()
</script>
<template>
  <NuxtLink v-if="to && !disabled" class="button" :class="{ primary }" :to="to"><slot /></NuxtLink>
  <button v-else class="button" :class="{ primary }" :type="submit ? 'submit' : 'button'" :disabled="disabled"><slot /></button>
</template>
