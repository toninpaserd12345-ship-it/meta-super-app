<script setup lang="ts" generic="T extends string">
defineProps<{label:string;items:readonly {value:T;label:string}[];disabled?:boolean}>()
const selected=defineModel<T>({required:true})
</script>
<template>
  <nav class="workflow-tabs" :aria-label="label">
    <button v-for="item in items" :key="item.value" type="button" :aria-pressed="selected===item.value" :disabled="disabled" @click="selected=item.value">{{item.label}}</button>
  </nav>
</template>
<style scoped>
.workflow-tabs{display:grid;grid-auto-flow:column;grid-auto-columns:minmax(0,1fr);padding:3px;gap:3px;border:1px solid var(--color-border-subtle);border-radius:10px;background:var(--color-surface);min-width:0}
.workflow-tabs button{display:grid;place-items:center;min-height:44px;padding:8px;border:0;background:transparent;color:var(--color-text-secondary);border-radius:7px;font-size:14px;line-height:1.5;font-weight:600;text-align:center;cursor:pointer;overflow-wrap:anywhere}
.workflow-tabs button[aria-pressed=true]{background:var(--color-primary-soft);color:var(--color-primary)}
.workflow-tabs button:disabled{opacity:.6;cursor:default}
</style>
