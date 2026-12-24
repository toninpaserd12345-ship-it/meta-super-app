<script setup lang="ts">
defineOptions({ inheritAttrs: false })
const open = defineModel<boolean>()
</script>

<template>
  <v-bottom-sheet v-bind="$attrs" v-model="open" class="studio-sheet"><slot/></v-bottom-sheet>
</template>
