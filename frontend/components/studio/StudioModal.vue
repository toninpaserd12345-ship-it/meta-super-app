<script setup lang="ts">
defineOptions({ inheritAttrs: false })
const open = defineModel<boolean>()
</script>

<template>
  <v-dialog v-bind="$attrs" v-model="open" class="studio-overlay"><slot/></v-dialog>
</template>
