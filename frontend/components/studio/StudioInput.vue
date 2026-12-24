<script setup lang="ts">
defineProps<{ label: string }>()
const value = defineModel<string>({ required: true })
const { l } = useLocale()
</script>

<template>
  <div class="studio-search">
    <v-icon icon="mdi-magnify" size="20" aria-hidden="true"/>
    <input v-model="value" type="search" :placeholder="label" :aria-label="label"/>
    <StudioButton v-if="value" intent="quiet" icon="mdi-close" icon-only
      :aria-label="l({ lo: 'ລ້າງການຄົ້ນຫາ', th: 'ล้างการค้นหา', en: 'Clear search' })" @click="value = ''"/>
  </div>
</template>
