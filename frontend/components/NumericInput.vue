<script setup lang="ts">
defineOptions({inheritAttrs:false})
// Interoperates with existing number and number|string draft models.
const props=defineProps<{modelValue?: any; min?: string|number; max?: string|number; step?: string|number; required?: boolean; asString?: boolean; scale?:number; modelModifiers?: Record<string,boolean>}>()
const emit=defineEmits<{ 'update:modelValue':[value:any]; input:[event:Event] }>()
const {display,decimal,invalid,focus,change,blur}=useNumericEntry(props,v=>emit('update:modelValue',v))
</script>
<template>
  <input v-bind="$attrs" type="text" :inputmode="decimal?'decimal':'numeric'" :value="display" :required="required" :aria-invalid="invalid?true:undefined" :title="invalid||undefined" class="packdee-number-entry" @focus="focus" @blur="blur" @input="event=>{change(event);emit('input',event)}" @compositionend="change">
</template>
