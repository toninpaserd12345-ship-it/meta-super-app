<script setup lang="ts">
import type { Product } from '~/types/automation'
const props=defineProps<{modelValue:string;products:Product[];label:string;placeholder:string;disabled?:boolean}>()
const emit=defineEmits<{ 'update:modelValue':[value:string]; change:[] }>()
const selected=computed(()=>props.products.find(p=>p.id===props.modelValue))
const title=(p:Product)=>[p.name,p.code].filter(Boolean).join(' · ')
function select(value:string|null){
 const next=value||''
 if(next===props.modelValue)return
 emit('update:modelValue',next)
 emit('change')
}
</script>
<template>
 <div class="chat-product-picker" data-testid="chat-product-picker">
  <div v-if="selected" class="product-photo" data-testid="chat-product-selected-photo"><ChatProductThumb :product="selected" :size="48"/></div>
  <v-autocomplete :model-value="modelValue||null" :items="products" :item-title="title" item-value="id" :label="label" :placeholder="placeholder" :disabled="disabled" variant="outlined" density="comfortable" hide-details clearable :menu-props="{maxHeight:320}" @update:model-value="select">
   <template #item="{props:itemProps,item}">
    <v-list-item v-bind="itemProps" :title="(item as any).raw?.name ?? (item as any).name" :subtitle="(item as any).raw?.code ?? (item as any).code">
     <template #prepend><ChatProductThumb :product="(item as any).raw ?? item" :size="44"/></template>
    </v-list-item>
   </template>
  </v-autocomplete>
 </div>
</template>
<style scoped>
.chat-product-picker{display:flex;align-items:center;gap:10px;min-width:0;margin:6px 0}
.chat-product-picker :deep(.v-autocomplete){flex:1;min-width:0}
.product-photo{flex:none;display:flex;align-items:center}
</style>
