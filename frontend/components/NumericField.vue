<script setup lang="ts">
defineOptions({inheritAttrs:false})
const props=defineProps<{modelValue?: any; min?: string|number; max?: string|number; step?: string|number; required?: boolean; asString?:boolean; scale?:number; modelModifiers?: Record<string,boolean>}>()
const emit=defineEmits<{ 'update:modelValue':[value:any] }>()
const {display,decimal,invalid,focus,change,blur}=useNumericEntry(props,v=>emit('update:modelValue',v))
</script>
<template>
  <v-text-field v-bind="$attrs" type="text" :inputmode="decimal?'decimal':'numeric'" :model-value="display" :required="required" :error="!!invalid" :error-messages="invalid||undefined" class="packdee-number-field" @focusin="focus" @focusout="blur" @input="change" @compositionend="change" @update:model-value="v=>{if(v===null)emit('update:modelValue','')}" />
</template>
