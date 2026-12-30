<script setup lang="ts" generic="T extends string">
const props = defineProps<{
  searchLabel: string
  options?: readonly { value: T; label: string }[]
  filterLabel?: string
  filterFirst?: boolean
}>()
const search = defineModel<string>('search', { required: true })
const selected = defineModel<T>('filter')
const { l } = useLocale()
const controls = computed(() => props.filterFirst ? ['filter', 'search'] : ['search', 'filter'])
</script>

<template>
  <div class="packdee-list-controls" :class="{ 'packdee-list-controls-filter-first': filterFirst }">
    <template v-for="control in controls" :key="control">
      <label v-if="control === 'filter' && options?.length" class="packdee-list-filter"
        :class="{ 'packdee-filter-selected': selected && selected !== options[0]?.value }">
        <span class="packdee-sr-only">{{ filterLabel || l({lo:'ຕົວກອງ',th:'ตัวกรอง',en:'Filter'}) }}</span>
        <select v-model="selected">
          <option v-for="option in options" :key="option.value" :value="option.value">{{ option.label }}</option>
        </select>
        <v-icon icon="mdi-chevron-down" size="18" aria-hidden="true"/>
      </label>
      <v-text-field v-else-if="control === 'search'" :model-value="search" :label="searchLabel" variant="outlined" density="compact"
        prepend-inner-icon="mdi-magnify" hide-details clearable @update:model-value="search = $event ?? ''"/>
    </template>
    <slot/>
  </div>
</template>
