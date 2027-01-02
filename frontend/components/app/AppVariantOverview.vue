<script setup lang="ts">
const props=defineProps<{items:{color:string;size:string;quantity?:number|null;disabled?:boolean}[];label:string;max?:number}>()
const {l}=useLocale()
const visible=computed(()=>props.items.slice(0,props.max??4))
const format=(v:number|null|undefined)=>typeof v==='number'&&Number.isFinite(v)&&v>=0?v.toLocaleString('en-US'):'—'
const text=(v:{color:string;size:string})=>[v.color,v.size].filter(x=>x&&x!=='-').join(' · ')||l({lo:'ມາດຕະຖານ',th:'มาตรฐาน',en:'Standard'})
</script>
<template>
 <span v-if="items.length" class="variant-overview" :aria-label="label">
  <span class="variant-caption">{{label}}</span>
  <span class="variant-rows">
   <span v-for="(v,i) in visible" :key="i" class="variant-count" :class="{'variant-empty':v.quantity===0,'variant-unknown':v.quantity==null,'variant-closed':v.disabled}"><span>{{text(v)}} <small v-if="v.disabled">{{l({lo:"ປິດຂາຍ",th:"ปิดขาย",en:"Closed"})}}</small></span><b>{{format(v.quantity)}}</b></span>
   <span v-if="items.length>visible.length" class="variant-more">+{{items.length-visible.length}} {{l({lo:'ຕົວເລືອກ',th:'ตัวเลือก',en:'variants'})}}</span>
  </span>
 </span>
</template>
<style scoped>
.variant-overview{display:block;min-width:0;margin-top:7px;line-height:1.45}.variant-caption{display:block;font-size:12px;color:var(--color-text-muted);margin-bottom:5px}.variant-rows{display:flex;gap:5px;flex-wrap:wrap;align-items:center}.variant-count{display:inline-flex;align-items:center;gap:7px;max-width:100%;border:1px solid var(--color-border-subtle,#dce2ea);border-radius:6px;padding:3px 7px;color:var(--color-text);font-size:12px;background:var(--color-surface,#fff)}.variant-count>span{overflow-wrap:anywhere}.variant-count>b{font-weight:650;font-variant-numeric:tabular-nums}.variant-empty,.variant-unknown{color:var(--color-text-muted);background:var(--color-background,#f5f6f8)}.variant-closed{color:var(--color-text-muted);background:var(--color-background,#f5f6f8)}.variant-closed small{font-size:11px}.variant-more{font-size:12px;color:var(--color-text-muted)}
</style>
