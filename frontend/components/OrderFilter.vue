<script setup lang="ts">
const model=defineModel<string>({required:true})
const props=defineProps<{label:string;icon:string;items:{value:string;title:string}[]}>()
const current=computed(()=>props.items.find(item=>item.value===model.value)?.title || props.label)
</script>
<template>
  <v-menu location="bottom start" :offset="4" max-height="320" max-width="304" :transition="false">
    <template #activator="{props:trigger}">
      <button v-bind="trigger" type="button" class="filter-trigger" :class="{selected:model!=='all'}" :aria-label="label+' · '+current">
        <v-icon :icon="icon" size="18"/><span>{{current}}</span><v-icon icon="mdi-chevron-down" size="18"/>
      </button>
    </template>
    <v-list rounded="lg" density="compact" :aria-label="label">
      <v-list-item v-for="item in items" :key="item.value" min-height="44" :active="item.value===model" color="primary" :title="item.title" @click="model=item.value">
        <template #append><v-icon v-if="item.value===model" icon="mdi-check" size="18"/></template>
      </v-list-item>
    </v-list>
  </v-menu>
</template>
<style scoped>
.filter-trigger{display:flex;align-items:center;gap:8px;min-height:44px;min-width:0;padding:8px 12px;background:white;border:1px solid #dce3ee;border-radius:8px;color:#384960;font-size:14px}
.filter-trigger span{flex:1;text-align:left;white-space:nowrap;text-overflow:ellipsis;overflow:hidden}
.filter-trigger.selected,.filter-trigger[aria-expanded=true],.filter-trigger:active{background:#edf4ff;border-color:#8eafe0;color:#174d9b}
@media(prefers-reduced-motion:no-preference){.filter-trigger{transition:background-color .14s,border-color .14s}}
</style>
