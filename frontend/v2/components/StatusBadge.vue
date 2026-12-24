<script setup lang="ts">
defineProps<{ active?: boolean }>()
</script>
<template><span class="badge" :class="{ active }"><slot>{{ active ? 'ເປີດໃຊ້' : 'ປິດໃຊ້' }}</slot></span></template>
