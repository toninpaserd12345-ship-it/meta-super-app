<script setup lang="ts">
import type {Order,ShipmentDraft} from '~/types/automation'
const props=defineProps<{order:Order;saved:string}>()
const emit=defineEmits<{saved:[]}>()
const branch=defineModel<string>('branch',{required:true})
const category=defineModel<string>('category',{required:true})
const {l}=useLocale()
const {activeAccount}=useAuth()
const workspace=activeAccount.value?.id
const order=props.order
const open=ref(false)
const pending=ref(false)
const error=ref('')
const draft=reactive<ShipmentDraft>(order.shipmentDraft ? {...order.shipmentDraft} : {
  originBranchId:'',parcelName:order.items?.map(i=>i.productName).join(', ') || '',
  recipient:order.customerName,phone:order.customerPhone || '',feePaid:false,
  weightKg:null,lengthCm:null,widthCm:null,heightCm:null,cod:!!order.isCod,codAmount:order.codAmount ?? 0
})
const phone=ref(draft.phone.replace(/[\s()-]/g,'').replace(/^(\+856|00856|856|0)/,''))
const measurements=['weightKg','lengthCm','widthCm','heightCm'] as const
const labels=['Weight · kg','Length · cm','Width · cm','Height · cm']
async function save(){
  if(pending.value || !workspace || workspace!==activeAccount.value?.id)return
  if(!branch.value||!category.value||!draft.originBranchId||!draft.recipient.trim()||!draft.parcelName.trim()||
    !/^\d{7,12}$/.test(phone.value)||measurements.some(k=>!(Number(draft[k])>0))||
    (draft.cod && (order.currency!=='LAK'||!(draft.codAmount>0)))){
    error.value='Check both branches, category, parcel measurements, recipient, Lao phone number and COD.'
    return
  }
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
 <section class="prepare">
  <button v-if="!order.deliveryTracking && ['pending','confirmed'].includes(order.fulfillmentStatus)" class="toggle"  type="button" :aria-expanded="open" @click="open=!open">
   {{order.shipmentDraft?'Edit local draft':l({lo:'ກະກຽມຝາກພັດສະດຸ',th:'เตรียมจัดส่ง',en:'Prepare domestic shipment'})}}
   <v-icon :icon="open?'mdi-chevron-up':'mdi-chevron-down'"/>
  </button>
  <template v-if="open">
   <strong>Domestic · Branch pickup</strong>
   <small>Origin</small>
   <AnousithPicker origin v-model:branch="draft.originBranchId" :saved="draft.originBranchName"/>
   <v-text-field v-model="draft.parcelName" label="Parcel name" hide-details/>
   <div class="pair">
    <v-text-field v-for="(field,i) in measurements" :key="field" v-model.number="draft[field]" type="number" min="0" step="any" :label="labels[i]" hide-details/>
   </div>
   <v-switch v-model="draft.feePaid" color="primary" :label="draft.feePaid?'Shipping fee paid':'Shipping fee unpaid'" hide-details/>
   <v-switch v-model="draft.cod" color="primary" :disabled="order.currency!=='LAK' && !draft.cod" :label="draft.cod?'Collect on delivery':'No COD'" hide-details/>
   <template v-if="draft.cod">
    <v-text-field v-model.number="draft.codAmount" type="number" min="1" label="Draft COD · LAK" hide-details/>
    <small>Confirm merchant verification and bank details with Anousith before dispatch. Draft COD does not change order payments.</small>
   </template>
   <v-text-field v-model="draft.recipient" label="Recipient" hide-details/>
   <v-text-field v-model="phone" prefix="+856" type="tel" label="Phone" hide-details/>
   <small>Destination · Branch pickup</small>
  </template>
  <AnousithPicker v-model:branch="branch" v-model:category="category" :saved="saved"/>
  <template v-if="open">
   <small>Final fees depend on measured size and weight. Saves shipment details only. No carrier booking or other status edits.</small>
   <p v-if="error" role="alert">{{error}}</p>
   <v-btn type="button" variant="tonal" color="primary" height="44" :loading="pending" @click="save">Save local draft</v-btn>
  </template>
 </section>
</template>
<style scoped>
.prepare{display:grid;grid-template-columns:minmax(0,1fr);gap:8px;margin-bottom:16px}
.toggle{display:flex;justify-content:space-between;align-items:center;min-height:44px;color:#195da8;font-weight:600}
.toggle:active{background:#edf5ff}.pair{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}
small{color:#50617a;line-height:1.5}p{color:#ad2525}
</style>
