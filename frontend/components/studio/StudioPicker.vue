<script setup lang="ts">
import { useDisplay } from 'vuetify'

defineOptions({ inheritAttrs: false })
defineProps<{ sheet?: boolean }>()
const open = defineModel<boolean>()
const { mobile } = useDisplay({ mobileBreakpoint: 641 })
</script>

<template>
  <StudioBottomSheet v-if="sheet && mobile" v-bind="$attrs" v-model="open" class="studio-picker" scrollable><slot/></StudioBottomSheet>
  <StudioModal v-else v-bind="$attrs" v-model="open" class="studio-picker" scrollable><slot/></StudioModal>
</template>
