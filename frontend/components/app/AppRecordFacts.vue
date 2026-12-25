<script setup lang="ts">
defineProps<{ items: readonly { label: string; value: string | number }[] }>()
</script>

<template>
  <dl class="packdee-facts">
    <div v-for="item in items" :key="item.label">
      <dt>{{ item.label }}</dt>
      <dd>{{ item.value }}</dd>
    </div>
  </dl>
</template>
