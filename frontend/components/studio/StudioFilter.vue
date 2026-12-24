<script setup lang="ts" generic="T extends string">
import StudioButton from './StudioButton.vue'

defineProps<{
  searchLabel: string
  filterLabel?: string
  options?: readonly { value: T; label: string }[]
  defaultFilter?: T
}>()
const search = defineModel<string>('search', { required: true })
const filter = defineModel<T>('filter')
const { l } = useLocale()
const open = ref(false)
const filterButton = ref<InstanceType<typeof StudioButton> | null>(null)

function select(value: T) {
  filter.value = value
  open.value = false
}

function restoreFocus() {
  filterButton.value?.$el.focus()
}
</script>

<template>
  <div class="studio-filter">
    <StudioInput v-model="search" :label="searchLabel"/>
    <template v-if="options?.length">
      <StudioButton ref="filterButton" class="studio-filter-trigger" icon="mdi-filter-variant" icon-only
        :class="{ 'studio-filter-active': filter !== defaultFilter }"
        :aria-label="(filterLabel || l({lo:'ຕົວກອງ',th:'ตัวกรอง',en:'Filters'})) + (filter !== defaultFilter ? ' · ' + (options.find(option => option.value === filter)?.label || '') : '')"
        aria-haspopup="dialog" :aria-expanded="open" @click="open = true"/>
      <StudioBottomSheet v-model="open" max-width="480" scrollable
        :aria-label="filterLabel || l({lo:'ຕົວກອງ',th:'ตัวกรอง',en:'Filters'})" @after-leave="restoreFocus">
        <v-card class="studio-filter-sheet">
          <v-card-title class="studio-filter-title">
            {{ filterLabel || l({lo:'ຕົວກອງ',th:'ตัวกรอง',en:'Filters'}) }}
            <StudioButton icon="mdi-close" icon-only intent="quiet" :aria-label="l({lo:'ປິດ',th:'ปิด',en:'Close'})" @click="open = false"/>
          </v-card-title>
          <v-card-text class="studio-filter-options">
            <button v-for="option in options" :key="option.value" type="button" class="studio-filter-option"
              :aria-pressed="option.value === filter" @click="select(option.value)">
              <span>{{ option.label }}</span>
              <v-icon v-if="option.value === filter" icon="mdi-check" size="20" aria-hidden="true"/>
            </button>
          </v-card-text>
        </v-card>
      </StudioBottomSheet>
    </template>
  </div>
</template>
