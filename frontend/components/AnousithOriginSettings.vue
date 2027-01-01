<script setup lang="ts">
import type {Warehouse,ItemsResponse} from '~/types/automation'
import AnousithPicker from './AnousithPicker.vue'
import {clearApiCache} from '~/composables/useApi'
const {activeAccount,can}=useAuth(),{l}=useLocale()
const t=(lo:string,th:string,en:string)=>l({lo,th,en})
const rows=shallowRef<Warehouse[]>([]),selectedId=ref(''),branch=ref(''),picker=ref<InstanceType<typeof AnousithPicker>>()
const loading=ref(false),saving=ref(false),error=ref(''),done=ref(false)
const current=computed(()=>rows.value.find(w=>w.id===selectedId.value))
const changed=computed(()=>!!current.value&&branch.value!==(current.value.defaultAnousithOriginId||''))
const ready=computed(()=>changed.value&&!saving.value&&!loading.value&&(!branch.value||picker.value?.selected?.id===branch.value))
let revision=0
async function load(){
 const w=activeAccount.value?.id,n=++revision;if(!w)return
 loading.value=true;error.value='';done.value=false;rows.value=[];selectedId.value='';branch.value=''
 try{const result=await $fetch<ItemsResponse<Warehouse>>('/api/proxy/api/v1/warehouses',{headers:{'X-Packdee-Workspace':w},retry:0,cache:'no-store'})
  if(n!==revision||w!==activeAccount.value?.id)return
  rows.value=(result.items||[]).filter(x=>x.isActive)
  selectedId.value=(rows.value.find(x=>x.isDefault)||rows.value[0])?.id||''
 }catch{if(n===revision)error.value=t('ໂຫຼດສາງບໍ່ໄດ້','โหลดคลังไม่ได้','Unable to load warehouses')}
 finally{if(n===revision)loading.value=false}
}
watch(selectedId,()=>{branch.value=current.value?.defaultAnousithOriginId||'';done.value=false;error.value=''})
watch(branch,()=>{done.value=false})
watch(()=>activeAccount.value?.id,load)
onMounted(load)
onBeforeUnmount(()=>{revision++})
async function save(){
 const w=activeAccount.value?.id,n=revision,id=selectedId.value,chosen=branch.value
 if(!w||!ready.value||!can('settings:update'))return
 saving.value=true;error.value='';done.value=false
 try{
  const saved=await $fetch<Warehouse>('/api/proxy/api/v1/warehouses/'+encodeURIComponent(id)+'/anousith-origin',{method:'PUT',headers:{'X-Packdee-Workspace':w},body:{branchId:chosen},retry:0})
  if(n!==revision||w!==activeAccount.value?.id||id!==selectedId.value)return
  if(saved.id!==id||(saved.defaultAnousithOriginId||'')!==chosen)throw new Error('Unconfirmed origin')
  rows.value=rows.value.map(x=>x.id===id?saved:x)
  clearApiCache('/proxy/api/v1/warehouses')
  done.value=true
 }catch{if(n===revision)error.value=t('ບັນທຶກບໍ່ໄດ້. ກວດສາຂາ ຫຼື ໂຫຼດໃໝ່.','บันทึกไม่ได้ กรุณาตรวจสอบสาขาหรือโหลดใหม่','Could not save. Check branch or reload.')}
 finally{saving.value=false}
}
</script>
<template>
 <section class="origin-settings" data-testid="shipping-origin-settings">
  <div><h2>{{t('ສາຂາຕົ້ນທາງ','สาขาต้นทาง','Default origin branch')}}</h2><p>{{t('ເລືອກສາຂາຝາກເລີ່ມຕົ້ນຂອງສາງ. ປ່ຽນໄດ້ໃນແຕ່ລະອໍເດີ.','เลือกสาขาฝากเริ่มต้นของคลัง เปลี่ยนได้ในแต่ละออเดอร์','Set the warehouse origin. You can change it for each order.')}}</p></div>
  <p v-if="loading" role="status">{{t('ກຳລັງໂຫຼດ…','กำลังโหลด…','Loading…')}}</p>
  <label v-if="rows.length">{{t('ສາງ / ຮ້ານ','คลัง / ร้าน','Warehouse / shop')}}<select v-model="selectedId" :disabled="saving" data-testid="origin-warehouse"><option v-for="w in rows" :key="w.id" :value="w.id">{{w.name}}</option></select></label>
  <template v-if="current">
   <fieldset :disabled="saving" :inert="saving"><AnousithPicker :key="selectedId" ref="picker" origin compact v-model:branch="branch" :saved="branch===current.defaultAnousithOriginId?current.defaultAnousithOriginName:''"/></fieldset>
   <button type="button" class="save" :disabled="!ready" data-testid="save-origin" @click="save">{{saving?t('ກຳລັງບັນທຶກ…','กำลังบันทึก…','Saving…'):t('ບັນທຶກສາຂາຕົ້ນທາງ','บันทึกสาขาต้นทาง','Save origin branch')}}</button>
  </template>
  <p v-else-if="!loading&&!error">{{t('ບໍ່ມີສາງໃຊ້ງານ','ไม่มีคลังที่ใช้งาน','No active warehouse')}}</p>
  <p v-if="done" class="success" role="status">{{t('ບັນທຶກແລ້ວ · ໃຊ້ກັບອໍເດີໃໝ່','บันทึกแล้ว · ใช้กับออเดอร์ใหม่','Saved for new orders')}}</p>
  <p v-if="error" class="error" role="alert">{{error}} <button type="button" @click="load">{{t('ໂຫຼດໃໝ່','โหลดใหม่','Reload')}}</button></p>
 </section>
</template>
<style scoped>
.origin-settings{background:white;border:1px solid #dce4ec;border-radius:14px;padding:16px;display:grid;gap:12px;min-width:0}.origin-settings h2{font-size:17px;margin:0;font-weight:700}.origin-settings p{font-size:14px;color:#53677f;margin:4px 0;line-height:1.6}.origin-settings label{display:grid;gap:6px;font-size:14px;font-weight:600}.origin-settings select{min-height:48px;width:100%;border:1px solid #aab9cb;border-radius:8px;padding:8px 12px;font:inherit;background:white}.origin-settings fieldset{border:0;padding:0;min-width:0;margin:0}.save{min-height:48px;background:#2465bf;color:#fff;border-radius:10px;font-weight:650;padding:10px}.save:disabled{opacity:.45}.success{color:#176946!important}.error{color:#9b2030!important}
</style>
