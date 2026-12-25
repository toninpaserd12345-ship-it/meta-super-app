<script setup lang="ts" generic="T extends string">
defineProps<{
  searchLabel: string
  options?: readonly { value: T; label: string }[]
  filterLabel?: string
}>()
const search = defineModel<string>('search', { required: true })
const selected = defineModel<T>('filter')
const { l } = useLocale()
</script>

<template>
  <div class="packdee-list-controls">
    <v-text-field :model-value="search" :label="searchLabel" variant="outlined" density="compact"
      prepend-inner-icon="mdi-magnify" hide-details clearable @update:model-value="search = $event ?? ''"/>
    <label v-if="options?.length" class="packdee-list-filter">
      <span class="packdee-sr-only">{{ filterLabel || l({lo:'ຕົວກອງ',th:'ตัวกรอง',en:'Filter'}) }}</span>
      <select v-model="selected">
        <option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option>
      </select>
      <v-icon icon="mdi-chevron-down" size="18" aria-hidden="true"/>
    </label>
    <slot/>
  </div>
</template>
