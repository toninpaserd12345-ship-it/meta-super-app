<script setup lang="ts" generic="T extends string">
import { useDisplay } from 'vuetify'

const props = defineProps<{
  searchLabel: string
  options?: readonly { value: T; label: string }[]
  defaultFilter?: T
}>()
const search = defineModel<string>('search', { required: true })
const filter = defineModel<T>('filter')
const { l } = useLocale()
const { mobile } = useDisplay({ mobileBreakpoint: 641 })
const open = ref(false)
const draft = ref<string>()
const filtered = computed(() => filter.value !== undefined && filter.value !== props.defaultFilter)
const title = computed(() => l({ lo: 'ຕົວກອງ', th: 'ตัวกรอง', en: 'Filters' }))

function openFilters() {
  draft.value = filter.value ?? props.defaultFilter
  open.value = true
}

function apply() {
  const selected = props.options?.find(option => option.value === draft.value)
  if (selected) filter.value = selected.value
  open.value = false
}

function reset() {
  filter.value = props.defaultFilter
  open.value = false
}
</script>

<template>
  <div class="list-filter-bar">
    <v-text-field :model-value="search" :label="searchLabel" prepend-inner-icon="mdi-magnify" hide-details clearable variant="outlined" @update:model-value="search = $event ?? ''"/>
    <v-badge v-if="options?.length" :model-value="filtered" color="primary" content="1" location="top end">
      <v-btn icon="mdi-filter-variant" variant="outlined" :color="filtered ? 'primary' : undefined" :aria-label="filtered ? title + ' · 1' : title" aria-haspopup="dialog" :aria-expanded="open" @click="openFilters"/>
    </v-badge>
    <v-bottom-sheet v-if="mobile && options?.length" v-model="open" :aria-label="title">
      <AppListFilterOptions v-model="draft" :title="title" :options="options" @apply="apply" @reset="reset"/>
    </v-bottom-sheet>
    <v-dialog v-else-if="options?.length" v-model="open" max-width="400" :aria-label="title">
      <AppListFilterOptions v-model="draft" :title="title" :options="options" @apply="apply" @reset="reset"/>
    </v-dialog>
  </div>
</template>

<style scoped>
.list-filter-bar { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: var(--app-space); }
.list-filter-bar :deep(.v-field) { background: var(--color-surface); }
.list-filter-bar .v-btn { width: var(--app-control); height: var(--app-control); background: var(--color-surface); border-color: var(--color-border); }
</style>
