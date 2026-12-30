<script setup lang="ts">
import AnousithPicker from './AnousithPicker.vue'
import type {Order,ShipmentDraft} from '~/types/automation'
const props=defineProps<{order:Order;saved:string}>()
const emit=defineEmits<{saved:[];close:[]}>()
const branch=defineModel<string>('branch',{required:true})
const category=defineModel<string>('category',{required:true})
const {l}=useLocale()
const {activeAccount}=useAuth()
const workspace=activeAccount.value?.id
const order=props.order
const emitClose=()=>emit('close')
const reviewing=ref(false)
const origin=ref<InstanceType<typeof AnousithPicker>>()
const destination=ref<InstanceType<typeof AnousithPicker>>()
const title=ref<HTMLElement>()
function review(value:boolean){
  reviewing.value=value
  error.value=''
  nextTick(()=>title.value?.focus())
}
const pending=ref(false)
const error=ref('')
const draft=reactive<ShipmentDraft>(order.shipmentDraft ? {...order.shipmentDraft} : {
  originBranchId:'',parcelName:order.items?.map(i=>i.productName).join(', ') || '',
  recipient:order.customerName,phone:order.customerPhone || '',feePaid:false,
  weightKg:null,lengthCm:null,widthCm:null,heightCm:null,cod:!!order.isCod,codAmount:order.codAmount ?? 0
})
const phone=ref(draft.phone.replace(/[\s()-]/g,'').replace(/^(\+856|00856|856|0)/,''))
const measurements=['weightKg','lengthCm','widthCm','heightCm'] as const
const labels=computed(()=>[l({lo:'ນ້ຳໜັກ',th:'น้ำหนัก',en:'Weight'})+' · kg',l({lo:'ຍາວ',th:'ยาว',en:'Length'})+' · cm',l({lo:'ກວ້າງ',th:'กว้าง',en:'Width'})+' · cm',l({lo:'ສູງ',th:'สูง',en:'Height'})+' · cm'])
const from=computed(()=>origin.value?.selected?.name || (order.shipmentDraft?.originBranchId===draft.originBranchId?order.shipmentDraft?.originBranchName:'') || draft.originBranchId)
const to=computed(()=>destination.value?.selected?.name || (branch.value===order.branchId?order.branchName:'') || branch.value)
const item=computed(()=>destination.value?.parcel?.title || (category.value===order.carrierCategoryId?order.carrierCategoryTitle:'') || category.value)
const reference=computed(()=>destination.value?.parcel?.packagePrice ?? (category.value===order.carrierCategoryId?order.carrierReferencePrice:null))
const feeLabel=computed(()=>draft.feePaid?l({lo:'ຈ່າຍຄ່າຝາກແລ້ວ',th:'ชำระค่าส่งแล้ว',en:'Fee paid'}):l({lo:'ຍັງບໍ່ຈ່າຍຄ່າຝາກ',th:'ยังไม่ได้ชำระค่าส่ง',en:'Fee unpaid'}))
const draftLabel=computed(()=>l({lo:'ຮ່າງໃບຝາກ',th:'ร่างใบส่ง',en:'Shipment draft'}))
async function save(){
  if(pending.value || !workspace || workspace!==activeAccount.value?.id)return
  if(!branch.value||!category.value||!draft.originBranchId||!draft.recipient.trim()||!draft.parcelName.trim()||
    !/^\d{7,12}$/.test(phone.value)||measurements.some(k=>!(Number(draft[k])>0))||
    (draft.cod && (order.currency!=='LAK'||!(draft.codAmount>0)))){
    error.value=l({lo:'ກວດທັງສອງສາຂາ, ປະເພດ, ຂະໜາດ, ຜູ້ຮັບ, ເບີໂທ ແລະ COD',th:'ตรวจสอบสาขา ประเภท ขนาด ผู้รับ เบอร์โทร และ COD',en:'Check both branches, category, measurements, recipient, Lao phone and COD.'})
    return
  }
  if(!reviewing.value){review(true);return}
  pending.value=true
  error.value=''
  try{
    await $fetch('/api/proxy/api/v1/orders/'+order.id+'/status',{method:'PUT',retry:0,headers:{'X-Packdee-Workspace':workspace},
      body:{deliveryCourier:'Anousith Express',branchId:branch.value,carrierCategoryId:category.value,
        shipmentDraft:{...draft,phone:'+856'+phone.value,codAmount:draft.cod?draft.codAmount:0}}})
    emit('saved')
  }catch{error.value='Draft could not be saved. Refresh the branch directory and check the fields.'}
  finally{pending.value=false}
}
</script>
<template>
 <AppEditorDialog :model-value="true" :persistent="pending" max-width="640" @update:model-value="!$event && emitClose()">
  <v-card class="prepare" data-testid="shipment-flow">
   <header>
    <button type="button" :disabled="pending" aria-label="Back" @click="reviewing?review(false):emitClose()"><v-icon icon="mdi-arrow-left"/></button>
    <div><h2 ref="title" tabindex="-1">{{reviewing?l({lo:'ກວດຄືນໃບຝາກ',th:'ตรวจสอบใบส่ง',en:'Review shipment'}):draftLabel}}</h2>
    <small>{{order.orderNumber}} · Anousith Express</small></div>
   </header>
   <v-card-text class="draft-body">
    <p class="mode">{{l({lo:'ພາຍໃນປະເທດ · ຮັບຢູ່ສາຂາ',th:'ในประเทศ · รับที่สาขา',en:'Domestic · Branch pickup'})}}</p>
    <div v-show="!reviewing" class="edit">
     <AnousithPicker ref="origin" origin v-model:branch="draft.originBranchId" :saved="draft.originBranchId===order.shipmentDraft?.originBranchId?draft.originBranchName:''"/>
     <h3>{{l({lo:'ຜູ້ຮັບ',th:'ผู้รับ',en:'Recipient'})}}</h3>
     <div class="pair">
      <label>{{l({lo:'ຊື່',th:'ชื่อ',en:'Name'})}}<input v-model="draft.recipient" autocomplete="off"></label>
      <label>{{l({lo:'ເບີໂທ',th:'เบอร์โทร',en:'Phone'})}} · +856<input v-model="phone" type="tel" maxlength="12"></label>
     </div>
     <small>{{order.customerAddress}}</small>
     <AnousithPicker ref="destination" v-model:branch="branch" v-model:category="category" :saved="saved"/>
     <h3>{{l({lo:'ພັດສະດຸ',th:'พัสดุ',en:'Parcel'})}}</h3>
     <label>{{l({lo:'ຊື່ພັດສະດຸ',th:'ชื่อพัสดุ',en:'Contents'})}}<input v-model="draft.parcelName"></label>
     <div class="pair">
      <label v-for="(key,i) in measurements" :key="key">{{labels[i]}}<input type="number" min="0" inputmode="decimal" step="any" v-model.number="draft[key]"></label>
     </div>
     <small>{{l({lo:'ຄ່າຝາກຈິງຂຶ້ນກັບຂະໜາດ ແລະ ນ້ຳໜັກ',th:'ค่าจัดส่งจริงขึ้นกับขนาดและน้ำหนัก',en:'Final fee depends on measured size and weight.'})}}</small>
     <h3>{{l({lo:'ຄ່າຝາກ ແລະ COD',th:'ค่าจัดส่งและ COD',en:'Shipping fee and COD'})}}</h3>
     <v-switch v-model="draft.feePaid" color="primary" :label="feeLabel" hide-details/>
     <v-switch v-model="draft.cod" color="primary" :disabled="order.currency!=='LAK' && !draft.cod" :label="l({lo:'ເກັບເງິນປາຍທາງ',th:'เก็บเงินปลายทาง',en:'Collect on delivery'})" hide-details/>
     <label v-if="draft.cod">COD · LAK<input v-model.number="draft.codAmount" type="number" min="1" inputmode="numeric"></label>
     <small v-if="draft.cod">{{l({lo:'ກວດບັນຊີຮັບເງິນກັບ Anousith ກ່ອນຝາກ. ຮ່າງນີ້ບໍ່ປ່ຽນຍອດອໍເດີ.',th:'ตรวจสอบบัญชีกับ Anousith ก่อนส่ง ร่างนี้ไม่เปลี่ยนยอดออเดอร์',en:'Verify bank details with Anousith before dispatch. Draft COD leaves order payments unchanged.'})}}</small>
    </div>
    <dl v-if="reviewing" data-testid="draft-review">
     <dt>{{l({lo:'ເສັ້ນທາງ',th:'เส้นทาง',en:'Route'})}}</dt><dd>{{from}} → {{to}}</dd>
     <dt>{{l({lo:'ຜູ້ຮັບ',th:'ผู้รับ',en:'Recipient'})}}</dt><dd>{{draft.recipient}} · +856{{phone}}</dd>
     <dt>{{item}}</dt><dd>{{draft.parcelName}}<br>{{draft.weightKg}} kg · {{draft.lengthCm}} × {{draft.widthCm}} × {{draft.heightCm}} cm</dd>
     <dt>{{feeLabel}}</dt><dd>{{l({lo:'ລາຄາອ້າງອີງ',th:'ราคาอ้างอิง',en:'Reference fee'})}} · {{reference?.toLocaleString() ?? '—'}}</dd>
     <dt>COD</dt><dd>{{draft.cod?draft.codAmount.toLocaleString()+' LAK':'—'}}</dd>
    </dl>
   </v-card-text>
   <footer>
    <p v-if="error" role="alert">{{error}}</p>
    <small>{{l({lo:'ບັນທຶກໃນ Packdee ເທົ່ານັ້ນ. ຕ້ອງຈອງກັບ Anousith ເອງ.',th:'บันทึกร่างใน Packdee เท่านั้น จองกับ Anousith แยกต่างหาก',en:'Draft only. Book separately with Anousith.'})}}</small>
    <v-btn block height="48" variant="flat" color="primary" :loading="pending" @click="save">{{reviewing?l({lo:'ບັນທຶກຮ່າງ',th:'บันทึกร่าง',en:'Save draft'}):l({lo:'ກວດຄືນ',th:'ตรวจสอบ',en:'Review shipment'})}}</v-btn>
   </footer>
  </v-card>
 </AppEditorDialog>
</template>
<style scoped>
.prepare{display:flex;flex-direction:column;max-height:100dvh;background:#fff;color:#1e3653;font:15px/1.6 "Noto Sans Lao","Noto Sans Thai",system-ui,sans-serif;overflow-wrap:anywhere}
header,footer{flex:none;padding:12px 16px;border-bottom:1px solid #dce5ef}
header{display:flex;align-items:center;gap:8px}header button{width:44px;height:44px;color:#165bb3}
h2{font-size:18px}h3{font-size:16px;margin-top:8px}
.draft-body{overflow:auto;min-height:0;padding:16px!important;scroll-padding-block:16px}
.mode{color:#175399;font-weight:600}
.edit,footer{display:grid;gap:8px;grid-template-columns:minmax(0,1fr)}
.pair{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}
label{font-size:14px;font-weight:600}
input{display:block;width:100%;min-height:46px;padding:8px 10px;font-size:16px;font-weight:400;border:1px solid #aebed1;border-radius:8px;margin-top:4px}
:focus-visible{outline:2px solid #1462bd;outline-offset:2px}
small,dt{color:#536880;font-size:14px}dt{margin-top:16px}dd{padding-block:4px 12px;border-bottom:1px solid #e1e8f0;font-weight:600}
footer{border-top:1px solid #dce5ef;padding-bottom:calc(12px + env(safe-area-inset-bottom))}
[role=alert]{color:#aa273b}
@media(max-width:390px){.pair:first-of-type{grid-template-columns:1fr}}
@media(max-height:480px){footer small{font-size:12px}header,footer{padding-block:4px}}
@media(prefers-reduced-motion:reduce){.prepare *{transition:none!important}}
</style>
