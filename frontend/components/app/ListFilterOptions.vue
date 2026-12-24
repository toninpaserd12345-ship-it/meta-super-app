<script setup lang="ts">
defineProps<{ title: string; options: readonly { value: string; label: string }[] }>()
defineEmits<{ apply: []; reset: [] }>()
const selected = defineModel<string>()
const { l } = useLocale()
</script>

<template>
  <v-card>
    <v-card-title>{{ title }}</v-card-title>
    <v-card-text>
      <v-radio-group v-model="selected" :aria-label="title" hide-details>
        <v-radio v-for="option in options" :key="option.value" :value="option.value" :label="option.label" color="primary"/>
      </v-radio-group>
    </v-card-text>
    <v-card-actions class="filter-sheet-actions">
      <v-btn variant="text" @click="$emit('reset')">{{ l({ lo: 'ລ້າງຕົວກອງ', th: 'ล้างตัวกรอง', en: 'Reset' }) }}</v-btn>
      <v-btn variant="flat" color="primary" @click="$emit('apply')">{{ l({ lo: 'ນຳໃຊ້', th: 'นำไปใช้', en: 'Apply' }) }}</v-btn>
    </v-card-actions>
  </v-card>
</template>

<style scoped>
.filter-sheet-actions { justify-content: flex-end; gap: var(--app-space); padding: var(--app-space) var(--app-page-padding) max(var(--app-space), env(safe-area-inset-bottom)); }
:deep(.v-selection-control) { min-height: var(--app-touch); }
</style>
