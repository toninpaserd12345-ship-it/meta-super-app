<script setup lang="ts">
import type {Product,ProductVariant,Warehouse,ItemsResponse} from '~/types/automation'
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale()
if(!can('pages:connect'))throw createError({statusCode:403})
const base='/api/proxy/api/v1'
const products=shallowRef<Product[]>([]),warehouses=shallowRef<Warehouse[]>([])
const productId=ref(''),sourceId=ref(''),destinationId=ref(''),sku=ref(''),quantity=ref(1),note=ref(''),confirmed=ref(false),busy=ref(false),problem=ref(''),done=ref('')
let key='',revision=0
const product=computed(()=>products.value.find(x=>x.id===productId.value))
const variants=computed<ProductVariant[]>(()=>{try{return JSON.parse(product.value?.variants||'[]')}catch{return []}})
const variant=computed(()=>variants.value.find(x=>JSON.stringify([x.color,x.size])===sku.value))
type Stock={productId:string;warehouseId:string;quantity:number;skuStock?:string}
const stock=shallowRef<Stock>();const available=computed(()=>{if(!stock.value)return null;if(!variants.value.length)return stock.value.quantity;if(!variant.value||!stock.value.skuStock)return null;try{return (JSON.parse(stock.value.skuStock) as Record<string,number>)[JSON.stringify([variant.value.color,variant.value.size])]??null}catch{return null}})
const valid=computed(()=>!!productId.value&&!!sourceId.value&&!!destinationId.value&&sourceId.value!==destinationId.value&&(!variants.value.length||!!variant.value)&&Number.isSafeInteger(quantity.value)&&quantity.value>0&&(available.value==null||quantity.value<=available.value)&&!!note.value.trim()&&confirmed.value)
watch([productId,sourceId,destinationId,sku,quantity,note],()=>{key='';confirmed.value=false})
watch(productId,()=>{sku.value=''})
async function load(){
 const workspace=activeAccount.value?.id;if(!workspace)return
 const headers={'X-Packdee-Workspace':workspace}
 try{const [p,w]=await Promise.all([$fetch<ItemsResponse<Product>>(base+'/products',{headers,retry:0}),$fetch<ItemsResponse<Warehouse>>(base+'/warehouses',{headers,retry:0})]);if(workspace===activeAccount.value?.id){products.value=p.items||[];warehouses.value=w.items||[]}}catch{problem.value='Unable to load stock.'}
}
async function loadStock(){
 const workspace=activeAccount.value?.id,source=sourceId.value,p=productId.value
 const seq=++revision;stock.value=undefined;if(!workspace||!source||!p)return
 try{const response=await $fetch<ItemsResponse<Stock>|Stock[]>(base+'/warehouses/'+source+'/stock',{headers:{'X-Packdee-Workspace':workspace},retry:0});if(seq===revision&&workspace===activeAccount.value?.id){const rows=Array.isArray(response)?response:response.items;stock.value=rows?.find(x=>x.productId===p)}}catch{if(seq===revision)problem.value='Unable to load source quantity.'}
}
watch([sourceId,productId],()=>void loadStock())
async function transfer(){
 const workspace=activeAccount.value?.id;if(!workspace||!valid.value||busy.value)return
 busy.value=true;problem.value='';done.value='';if(!key)key=crypto.randomUUID()
 try{await $fetch(base+'/stock-transfers',{method:'POST',headers:{'X-Packdee-Workspace':workspace},body:{requestKey:key,productId:productId.value,sourceId:sourceId.value,destinationId:destinationId.value,color:variant.value?.color||'',size:variant.value?.size||'',quantity:quantity.value,note:note.value.trim(),confirmed:true},retry:0});if(workspace!==activeAccount.value?.id)return;done.value=l({lo:'ໂອນ Stock ສຳເລັດ.',th:'โอนสต็อกสำเร็จ',en:'Stock transfer recorded.'});quantity.value=1;note.value='';confirmed.value=false;key='';await loadStock()}
 catch{problem.value=l({lo:'ໂອນ Stock ບໍ່ສຳເລັດ. ກວດສາງແລະ SKU.',th:'โอนสต็อกไม่สำเร็จ ตรวจคลังและ SKU',en:'Transfer not recorded. Check source warehouse and SKU.'})}
 finally{busy.value=false}
}
watch(()=>activeAccount.value?.id,()=>{revision++;products.value=[];warehouses.value=[];productId.value='';sourceId.value='';destinationId.value='';sku.value='';key='';confirmed.value=false;stock.value=undefined;void load()})
onMounted(()=>void load())
</script>
<template>
 <section class="transfer">
 <AppPageHeader :title="l({lo:'ໂອນ Stock ລະຫວ່າງສາງ',th:'โอนสต็อกระหว่างคลัง',en:'Warehouse stock transfer'})"><v-btn variant="text" prepend-icon="mdi-arrow-left" to="/warehouses">{{l({lo:'ສາງ',th:'คลัง',en:'Warehouses'})}}</v-btn></AppPageHeader>
 <div class="sheet"><p class="muted">{{l({lo:'ໂອນສະເພາະສິນຄ້າທີ່ຍ້າຍແທ້. ຈຳນວນລວມຂອງຮ້ານບໍ່ປ່ຽນ.',th:'บันทึกเฉพาะสินค้าที่ย้ายจริง จำนวนรวมร้านไม่เปลี่ยน',en:'Record only actual physical movement. Total shop stock does not change.'})}}</p><form @submit.prevent="transfer"><div class="fields"><label>{{l({lo:'ສິນຄ້າ',th:'สินค้า',en:'Product'})}}<select v-model="productId"><option value="">—</option><option v-for="p in products" :key="p.id" :value="p.id">{{p.name}} · {{p.code}}</option></select></label><label v-if="variants.length">SKU<select v-model="sku"><option value="">—</option><option v-for="v in variants" :key="JSON.stringify([v.color,v.size])" :value="JSON.stringify([v.color,v.size])">{{v.color}} / {{v.size}}</option></select></label><label>{{l({lo:'ສາງຕົ້ນທາງ',th:'คลังต้นทาง',en:'Source warehouse'})}}<select v-model="sourceId"><option value="">—</option><option v-for="w in warehouses" :key="w.id" :value="w.id">{{w.name}}</option></select></label><label>{{l({lo:'ສາງປາຍທາງ',th:'คลังปลายทาง',en:'Destination warehouse'})}}<select v-model="destinationId"><option value="">—</option><option v-for="w in warehouses.filter(w=>w.id!==sourceId)" :key="w.id" :value="w.id">{{w.name}}</option></select></label><label>{{l({lo:'ຈຳນວນ',th:'จำนวน',en:'Quantity'})}}<input v-model.number="quantity" type="number" min="1" :max="available??undefined" step="1"></label></div><p class="muted">{{l({lo:'Stock ຕົ້ນທາງທີ່ຮູ້',th:'สต็อกต้นทางที่ทราบ',en:'Known source stock'})}}: {{available??'—'}}</p><label>{{l({lo:'ໝາຍເຫດ',th:'หมายเหตุ',en:'Reason'})}}<textarea v-model="note" maxlength="500" required></textarea></label><label class="confirm"><input type="checkbox" v-model="confirmed">{{l({lo:'ຢືນຢັນການຍ້າຍແທ້.',th:'ยืนยันการย้ายจริง',en:'Confirm physical transfer.'})}}</label><v-btn type="submit" color="primary" :disabled="!valid||busy" :loading="busy">{{l({lo:'ບັນທຶກການໂອນ Stock',th:'บันทึกโอนสต็อก',en:'Record transfer'})}}</v-btn></form></div><p v-if="problem||done" role="status" class="sheet">{{problem||done}}</p>
 </section>
</template>
<style scoped>
.transfer{max-width:900px;margin:auto;display:grid;gap:16px;padding-bottom:24px}.sheet{padding:16px;background:white;border:1px solid #dce2ea;border-radius:12px;min-width:0}.muted{color:#5c6878;font-size:13px;line-height:1.6;margin:12px 0}.fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,200px),1fr));gap:12px}label{display:grid;gap:5px;font-size:13px;min-width:0}input:not([type=checkbox]),select,textarea{border:1px solid #cbd5e1;border-radius:8px;min-height:44px;padding:8px;width:100%;min-width:0;background:white;font:inherit}.confirm{display:flex;min-height:44px;align-items:center;gap:10px;margin:12px 0}.confirm input{height:20px;width:20px;flex-shrink:0}
</style>
