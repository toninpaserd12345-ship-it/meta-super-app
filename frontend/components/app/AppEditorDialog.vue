<script setup lang="ts">
import { useDisplay } from 'vuetify'

defineOptions({ inheritAttrs: false })
const open = defineModel<boolean>({ required: true })
const { mobile } = useDisplay({ mobileBreakpoint: 641 })
</script>

<template>
  <v-dialog v-bind="$attrs" v-model="open" :fullscreen="mobile" class="packdee-editor-dialog" scrollable>
    <slot/>
  </v-dialog>
</template>
