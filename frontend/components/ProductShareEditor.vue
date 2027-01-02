<script setup lang="ts">
import {validProductShareText} from "~/utils/product-share-text"
import {formatBusinessDateTime} from "~/utils/business-time"
import type {Product} from '~/types/automation'
import type {ProductShareState} from '~/types/product-share'
const props=defineProps<{product:Product}>()
const emit=defineEmits<{close:[]}>()
const {activeAccount}=useAuth()
const {l}=useLocale()
const workspace=activeAccount.value?.id
const path='/api/proxy/api/v1/products/'+encodeURIComponent(props.product.id)+'/share'
const state=shallowRef<ProductShareState>()
const busy=ref(false),failed=ref(false),copied=ref(false),approved=ref(false)
const form=reactive({title:props.product.name,priceText:'',description:'',imageUrl:''})
// Never guess a uniform price for variant products or use free-form legacy price.
if((!props.product.variants||props.product.variants==='[]') && typeof props.product.salePrice==='number' && Number.isFinite(props.product.salePrice) && props.product.salePrice>=0 && ['LAK','THB','USD'].includes(props.product.currency||'')){
  form.priceText=props.product.salePrice.toLocaleString('en-US')+' '+props.product.currency
}
const initialForm=JSON.stringify(form)
const mutationBusy=ref(false)
defineExpose({canLeave:()=>{
 if(mutationBusy.value)return false
 if(state.value?.token||(!approved.value&&JSON.stringify(form)===initialForm))return true
 return !import.meta.client||confirm(l({lo:'ອອກໂດຍບໍ່ສ້າງ Link?',th:'ออกโดยไม่สร้างลิงก์?',en:'Leave without creating the link?'}))
}})
const valid=computed(()=>validProductShareText(form.title,form.priceText,form.description))
const link=computed(()=>state.value?.active&&state.value.token&&import.meta.client?location.origin+'/product-info#'+state.value.token:'')
const options={headers:{'X-Packdee-Workspace':workspace||''},retry:0 as const}
let generation=0
async function reload(){
  if(!workspace||workspace!==activeAccount.value?.id)return
  const seq=++generation;busy.value=true;failed.value=false;state.value=undefined;approved.value=false
  try{const r=await $fetch<ProductShareState>(path,options);if(seq===generation&&workspace===activeAccount.value?.id)state.value=r}
  catch{if(seq===generation)failed.value=true}
  finally{if(seq===generation)busy.value=false}
}
async function publish(){
  if(busy.value||!approved.value||!valid.value||!state.value?.canPublish||state.value.token||workspace!==activeAccount.value?.id)return
  mutationBusy.value=true;busy.value=true;failed.value=false;const seq=++generation
  try{const r=await $fetch<ProductShareState>(path,{...options,method:'POST',body:{...form}});if(seq===generation&&workspace===activeAccount.value?.id)state.value=r}
  catch{if(seq===generation){await reload();failed.value=true}}
  finally{mutationBusy.value=false;if(seq===generation)busy.value=false}
}
async function revoke(){
  const token=state.value?.token;if(!token||busy.value||workspace!==activeAccount.value?.id)return
  mutationBusy.value=true;busy.value=true;failed.value=false;const seq=++generation;let uncertain=false
  try{await $fetch(path+'/revoke',{...options,method:'POST',body:{token}})}
  catch{uncertain=true}
  finally{if(seq===generation){await reload();if(uncertain&&state.value?.token)failed.value=true}mutationBusy.value=false}
}
async function copy(){if(!link.value)return;try{await navigator.clipboard.writeText(link.value);copied.value=true}catch{copied.value=false}}
watch(()=>activeAccount.value?.id,()=>{generation++;emit('close')})
onMounted(reload)
onBeforeUnmount(()=>{generation++})
</script>
<template>
  <section class="share-editor">
    <p v-if="busy&&!state" role="status">{{l({lo:'ກຳລັງໂຫຼດ…',th:'กำลังโหลด…',en:'Loading…'})}}</p>
    <v-alert v-if="failed" type="warning" variant="tonal" density="compact">{{l({lo:'ກວດສະຖານະບໍ່ສຳເລັດ. ໂຫຼດໃໝ່ກ່ອນ.',th:'ตรวจสอบสถานะไม่สำเร็จ โหลดใหม่ก่อน',en:'Could not verify the change. Refresh first.'})}} <v-btn variant="text" :disabled="busy" @click="reload">Refresh</v-btn></v-alert>
    <template v-if="state?.token&&state.details">
      <p role="status">{{state.active?l({lo:'Link ເປີດໃຊ້ແລ້ວ',th:'ลิงก์เปิดใช้งานแล้ว',en:'Link is active'}):l({lo:'ສິນຄ້າຖືກປິດໃຊ້',th:'สินค้าถูกปิดใช้งาน',en:'Product is inactive'})}}</p>
      <ProductShareCard :details="state.details"/>
      <p class="share-hint">{{l({lo:'ໝົດອາຍຸ',th:'หมดอายุ',en:'Expires'})}}: {{formatBusinessDateTime(state.details.expiresAt)}}</p>
      <template v-if="link">
        <v-text-field :model-value="link" readonly label="Link" hide-details/>
        <v-btn color="primary" block prepend-icon="mdi-content-copy" :disabled="busy||failed" @click="copy">{{copied?'Copied':l({lo:'ສຳເນົາ Link',th:'คัดลอกลิงก์',en:'Copy link'})}}</v-btn>
        <a :href="link" target="_blank" rel="noopener noreferrer" class="share-open">{{l({lo:'ເບິ່ງໜ້າລູກຄ້າ',th:'ดูหน้าลูกค้า',en:'Open customer page'})}}</a>
      </template>
      <v-btn variant="outlined" block color="error" :disabled="busy||failed" @click="revoke">{{l({lo:'ປິດ Link',th:'ปิดลิงก์',en:'Disable link'})}}</v-btn>
    </template>
    <template v-else-if="state?.canPublish">
      <p class="share-hint">{{l({lo:'ກວດແລະແກ້ຂໍ້ມູນກ່ອນແຊຣ໌. ມີພຽງຂໍ້ມູນດ້ານລຸ່ມເທົ່ານັ້ນທີ່ລູກຄ້າເຫັນ.',th:'ตรวจสอบและแก้ข้อมูลก่อนแชร์ ลูกค้าเห็นเฉพาะข้อมูลด้านล่าง',en:'Review the information before sharing. Customers see only these fields.'})}}</p>
      <v-text-field v-model="form.title" :label="l({lo:'ຊື່ສິນຄ້າ',th:'ชื่อสินค้า',en:'Product name'})" maxlength="240" :disabled="busy" hide-details/>
      <v-text-field v-model="form.priceText" :label="l({lo:'ລາຄາສຳລັບລູກຄ້າ',th:'ราคาสำหรับลูกค้า',en:'Customer price'})" maxlength="160" :disabled="busy" hide-details/>
      <v-textarea v-model="form.description" :label="l({lo:'ລາຍລະອຽດສຳລັບລູກຄ້າ (ສີ, ຂະໜາດ)',th:'รายละเอียดลูกค้า (สี, ขนาด)',en:'Customer details (colors, sizes)'})" rows="3" maxlength="2000" :disabled="busy" hide-details/>
      <small v-if="!valid" role="status">{{l({lo:'ຊື່ 1–120, ລາຄາສູງສຸດ 80, ລາຍລະອຽດສູງສຸດ 1,000 ໂຕອັກສອນ',th:'ชื่อ 1–120, ราคาไม่เกิน 80, รายละเอียดไม่เกิน 1,000 ตัวอักษร',en:'Name 1–120, price up to 80, details up to 1,000 characters'})}}</small>
      <v-checkbox v-if="state.candidateImage" :model-value="!!form.imageUrl" :label="l({lo:'ສະແດງຮູບສິນຄ້າ',th:'แสดงรูปสินค้า',en:'Include product image'})" hide-details :disabled="busy" @update:model-value="form.imageUrl=$event?state?.candidateImage||'':''"/>
      <h3>{{l({lo:'ຕົວຢ່າງທີ່ລູກຄ້າເຫັນ',th:'ตัวอย่างที่ลูกค้าเห็น',en:'Customer preview'})}}</h3>
      <ProductShareCard :details="form"/>
      <v-checkbox v-model="approved" :disabled="busy" :label="l({lo:'ອະນຸຍາດໃຫ້ຄົນມີ Link ເຫັນຂໍ້ມູນນີ້ 7 ມື້',th:'อนุญาตให้ผู้มีลิงก์เห็นข้อมูลนี้ 7 วัน',en:'Anyone with the link may view these details for 7 days'})" hide-details/>
      <v-btn color="primary" block :loading="busy" :disabled="!approved||!valid||failed" @click="publish">{{l({lo:'ສ້າງ Link',th:'สร้างลิงก์',en:'Create link'})}}</v-btn>
    </template>
    <p v-else-if="state&&!state.canPublish">{{l({lo:'ສິນຄ້າບໍ່ເປີດໃຊ້',th:'สินค้าไม่เปิดใช้งาน',en:'Product is not active.'})}}</p>
  </section>
</template>
<style scoped>
.share-editor{display:grid;gap:16px;padding:4px 0 12px}
.share-hint{font-size:14px;line-height:1.65;color:#53647b}
h3{font-size:16px;margin:4px 0 0}
.share-open{min-height:44px;display:flex;align-items:center;justify-content:center;color:#1858a6;font-weight:600}
</style>
