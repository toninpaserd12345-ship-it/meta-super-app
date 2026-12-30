<script setup lang="ts">
import { anousithNationalPhone, anousithSubscriber } from "~/utils/order-phone"
import AnousithPicker from './AnousithPicker.vue'
import type {Order,ShipmentDraft} from '~/types/automation'
const props=defineProps<{order:Order}>()
const emit=defineEmits<{saved:[result?:{state:string;parcelId?:string;trackingId?:string}];close:[]}>()
const branch=ref(props.order.branchId||'')
const category=ref(props.order.carrierCategoryId||'')
const saved=computed(()=>[props.order.branchName,props.order.carrierCategoryTitle].filter(Boolean).join(' · '))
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
const rememberOrigin=ref(true)
const editingRecipient=ref(!order.customerName||!order.customerPhone)
const estimatedWeight=order.items?.length&&order.items.every(x=>typeof x.weightKg==='number'&&x.weightKg>0)?Math.round(order.items.reduce((sum,x)=>sum+Number(x.weightKg)*x.quantity,0)*100)/100:null
// Conservative stacking estimate: keep the largest footprint and add heights
// for every unit. Missing measurements are never guessed or submitted.
const estimatedSize=(()=>{
 const items=order.items||[]
 if(!items.length||!items.every(x=>[x.packageLengthCm,x.packageWidthCm,x.packageHeightCm].every(v=>typeof v==='number'&&Number.isFinite(v)&&v>0)))return null
 const dims={lengthCm:Math.max(...items.map(x=>Number(x.packageLengthCm))),widthCm:Math.max(...items.map(x=>Number(x.packageWidthCm))),heightCm:Math.round(items.reduce((sum,x)=>sum+Number(x.packageHeightCm)*x.quantity,0)*100)/100}
 return dims.lengthCm+dims.widthCm+dims.heightCm<=350?dims:null
})()
const parcelLabel=order.items?.map(i=>[i.productName,i.color,i.size,'× '+i.quantity].filter(Boolean).join(' · ')).join(', ')||''
const eligibleBillChat=!!order.pageId&&!!order.senderId&&['facebook','whatsapp'].includes(order.customerPlatform||'')
const draft=reactive<ShipmentDraft>(order.shipmentDraft ? {...order.shipmentDraft} : {
  originBranchId:order.shippingOriginBranchId||order.warehouse?.defaultAnousithOriginId||'',parcelName:parcelLabel,
  recipient:order.customerName,phone:order.customerPhone || '',feePaid:false,
  autoSendBill:eligibleBillChat,weightKg:estimatedWeight,lengthCm:estimatedSize?.lengthCm??null,widthCm:estimatedSize?.widthCm??null,heightCm:estimatedSize?.heightCm??null,cod:!!order.isCod,codAmount:order.codAmount ?? 0
})
draft.autoSendBill=eligibleBillChat&&!!draft.autoSendBill
draft.cod=!!order.isCod
draft.codAmount=order.isCod?order.codAmount??0:0
const phone=ref(anousithNationalPhone(draft.phone))
const measurements=['weightKg','lengthCm','widthCm','heightCm'] as const
const labels=computed(()=>[l({lo:'ນ້ຳໜັກ',th:'น้ำหนัก',en:'Weight'})+' · kg',l({lo:'ຍາວ',th:'ยาว',en:'Length'})+' · cm',l({lo:'ກວ້າງ',th:'กว้าง',en:'Width'})+' · cm',l({lo:'ສູງ',th:'สูง',en:'Height'})+' · cm'])
const from=computed(()=>origin.value?.selected?.name || (order.shipmentDraft?.originBranchId===draft.originBranchId?order.shipmentDraft?.originBranchName:'') || (order.shippingOriginBranchId===draft.originBranchId?order.shippingOriginBranchName:'') || (order.warehouse?.defaultAnousithOriginId===draft.originBranchId?order.warehouse?.defaultAnousithOriginName:'') || draft.originBranchId)
const to=computed(()=>destination.value?.selected?.name || (branch.value===order.branchId?order.branchName:'') || branch.value)
const item=computed(()=>destination.value?.parcel?.title || (category.value===order.carrierCategoryId?order.carrierCategoryTitle:'') || category.value)
const reference=computed(()=>{
 if(category.value!=='46')return destination.value?.parcel?.packagePrice ?? (category.value===order.carrierCategoryId?order.carrierReferencePrice:null)
 const size=Math.ceil(Number(draft.lengthCm||0)+Number(draft.widthCm||0)+Number(draft.heightCm||0)),weight=Math.ceil(Number(draft.weightKg||0))
 const a=origin.value?.selected?.provinceId || (draft.originBranchId===order.shipmentDraft?.originBranchId?order.shipmentDraft?.originProvinceId:'')
 const b=destination.value?.selected?.provinceId || (branch.value===order.branchId?order.branchProvinceId:'')
 if(!a||!b||size<40||size>350||weight<1||weight>80)return null
 const group=(id:string)=>['3','5','10','11','12','8','9'].includes(id)?1:['13','14','15','16','17','19','21','22','23','18'].includes(id)?2:0
 let cost=weight===1&&size<45?8000:(200*size+1900*weight)*115/100
 if(group(a)&&group(b)&&group(a)!==group(b))cost=cost*140/100
 return Math.floor(cost/1000)*1000-1000+([43,50,60,75,80,90,99,120,130,150,350].map((max,i)=>({max,fee:[1000,2000,4000,5000,7000,8000,10000,11000,12000,14000,15000][i]!})).find(x=>size<=x.max)?.fee||0)+(weight>=41?10000:weight>=16?2000:weight>=6?1000:0)
})
// The real Anousith bill adds unpaid freight on top of COD, not deducted from it.
const destinationDue=computed(()=>draft.feePaid?(draft.cod?draft.codAmount:0):reference.value==null?null:(draft.cod?draft.codAmount:0)+Number(reference.value))
const currencyAmount=(value:number)=>Number(value).toLocaleString('en-US',{maximumFractionDigits:2})+' '+order.currency
const feeLabel=computed(()=>draft.feePaid?l({lo:'ຈ່າຍຄ່າຝາກແລ້ວ',th:'ชำระค่าส่งแล้ว',en:'Fee paid'}):l({lo:'ຍັງບໍ່ຈ່າຍຄ່າຝາກ',th:'ยังไม่ได้ชำระค่าส่ง',en:'Fee unpaid'}))
const draftLabel=computed(()=>l({lo:'ຮ່າງໃບຝາກ',th:'ร่างใบส่ง',en:'Shipment draft'}))
const customSize=computed(()=>category.value==='46')
const effectiveParcelName=computed(()=>customSize.value?draft.parcelName:(destination.value?.parcel?.title || (category.value===order.carrierCategoryId?order.carrierCategoryTitle:'') || draft.parcelName))
const originPreference=workspace&&order.warehouseId?'packdee:shipping:anousith:origin:'+workspace+':'+order.warehouseId:''
const legacyOriginPreference=workspace?'packdee:shipping:anousith:origin:'+workspace:''
onMounted(()=>{
 if(originPreference&&!draft.originBranchId){
  try{draft.originBranchId=localStorage.getItem(originPreference)||localStorage.getItem(legacyOriginPreference)||''}catch{}
 }
})
const totalSize=computed(()=>Math.ceil(Number(draft.lengthCm||0)+Number(draft.widthCm||0)+Number(draft.heightCm||0)))
async function save(sync=false){
  if(pending.value || !workspace || workspace!==activeAccount.value?.id)return
  if(!branch.value||!category.value||!draft.originBranchId||!draft.recipient.trim()||!effectiveParcelName.value.trim()||
    !anousithSubscriber(phone.value)||(customSize.value && (measurements.some(k=>!(Number(draft[k])>0))||totalSize.value<40||totalSize.value>350||Number(draft.weightKg)>80))||
    (draft.cod && (order.currency!=='LAK'||!(draft.codAmount>0)))){
    error.value=l({lo:'ກວດທັງສອງສາຂາ, ປະເພດ, ຂະໜາດ, ຜູ້ຮັບ, ເບີໂທ ແລະ COD',th:'ตรวจสอบสาขา ประเภท ขนาด ผู้รับ เบอร์โทร และ COD',en:'Check both branches, category, measurements, recipient, Lao phone and COD.'})
    return
  }
  if(!reviewing.value){review(true);return}
  pending.value=true
  error.value=''
  try{
    await $fetch('/api/proxy/api/v1/orders/'+order.id+'/status',{method:'PUT',retry:0,headers:{'X-Packdee-Workspace':workspace},
      body:{deliveryCourier:'Anousith Express',branchId:branch.value,carrierCategoryId:category.value,rememberOrigin:rememberOrigin.value,
        shipmentDraft:{...draft,parcelName:effectiveParcelName.value,...(!customSize.value?{weightKg:0,lengthCm:0,widthCm:0,heightCm:0}:{}),phone:'+856'+phone.value,codAmount:draft.cod?draft.codAmount:0}}})
    if(originPreference&&rememberOrigin.value){try{localStorage.setItem(originPreference,draft.originBranchId)}catch{}}
    if(sync){
      if(workspace!==activeAccount.value?.id){emit('saved');return}
      const result=await $fetch<{state:string;parcelId?:string;trackingId?:string}>('/api/shipping/'+order.id,{method:'POST',retry:0,credentials:'same-origin',headers:{'X-Packdee-Workspace':workspace},body:{workspace,confirm:true}})
      emit('saved',result)
    }else emit('saved')
  }catch(e:any){
    const code=e?.data?.code
    error.value=code==='carrier_cod'?l({lo:'ກວດບັນຊີ COD ຂອງ Anousith ກ່ອນ.',th:'ตรวจสอบบัญชี COD ก่อน',en:'Verify the carrier COD account first.'}):code==='shipment_draft'?l({lo:'ກວດຂະໜາດ, ສາຂາ ແລະ COD ໃຫ້ກົງກັບ Order.',th:'ตรวจขนาด สาขา และ COD ให้ตรงกับออเดอร์',en:'Check size, branches and COD against the order.'}):l({lo:'ບໍ່ສຳເລັດ. ກວດສະຖານະ Order ກ່ອນສົ່ງຊ້ຳ.',th:'ไม่สำเร็จ ตรวจสถานะออเดอร์ก่อนส่งซ้ำ',en:'Could not complete. Check order status before sending again.'})
  }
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
     <AnousithPicker compact ref="origin" origin v-model:branch="draft.originBranchId" :saved="draft.originBranchId===order.shipmentDraft?.originBranchId?draft.originBranchName:order.shippingOriginBranchId===draft.originBranchId?order.shippingOriginBranchName:order.warehouse?.defaultAnousithOriginId===draft.originBranchId?order.warehouse?.defaultAnousithOriginName:''"/>
     <label v-if="draft.originBranchId" class="remember-origin"><input v-model="rememberOrigin" type="checkbox"> {{l({lo:'ຈື່ສາຂາຕົ້ນທາງຂອງສາງນີ້',th:'จำสาขาต้นทางของคลังนี้',en:'Remember origin for this warehouse'})}}</label>
     <h3>{{l({lo:'ຜູ້ຮັບ',th:'ผู้รับ',en:'Recipient'})}}</h3>
     <div v-if="!editingRecipient" class="recipient-line"><div><strong>{{draft.recipient}}</strong><small>+856{{phone}}</small></div><button type="button" @click="editingRecipient=true">{{l({lo:'ແກ້ໄຂ',th:'แก้ไข',en:'Edit'})}}</button></div>
     <div v-else class="pair">
      <label>{{l({lo:'ຊື່',th:'ชื่อ',en:'Name'})}}<input v-model="draft.recipient" autocomplete="off"></label>
      <label>{{l({lo:'ເບີໂທ',th:'เบอร์โทร',en:'Phone'})}} · +856<input v-model="phone" type="tel" maxlength="12"></label>
     </div>
     <AnousithPicker compact ref="destination" v-model:branch="branch" v-model:category="category" :saved="saved"/>
     <h3>{{l({lo:'ພັດສະດຸ',th:'พัสดุ',en:'Parcel'})}}</h3>
     <small v-if="estimatedSize || estimatedWeight">{{l({lo:"ຄ່າຈາກສິນຄ້າແມ່ນຄ່າປະມານ. ກວດຫໍ່ຈິງ ແລະແກ້ກ່ອນ Sync.",th:"ค่าจากสินค้าเป็นค่าประมาณ ตรวจกล่องจริงและปรับก่อน Sync",en:"Product defaults are estimates. Check the actual parcel and edit before sync."})}}</small>
     <label v-if="customSize">{{l({lo:'ຊື່ພັດສະດຸ',th:'ชื่อพัสดุ',en:'Contents'})}}<input v-model="draft.parcelName"></label>
     <div v-if="customSize" class="pair">
      <label v-for="(key,i) in measurements" :key="key">{{labels[i]}}<input type="number" min="0" inputmode="decimal" step="any" v-model.number="draft[key]"></label>
     </div>
     <small v-if="customSize&&estimatedWeight">{{l({lo:'ນ້ຳໜັກຈາກສິນຄ້າ, ກວດຊັ່ງຈິງກ່ອນຝາກ',th:'น้ำหนักจากสินค้า ตรวจชั่งจริงก่อนส่ง',en:'Weight estimated from products; verify packed weight'})}}</small>
     <small v-if="customSize">{{l({lo:'ຂະໜາດລວມ',th:'ขนาดรวม',en:'Total size'})}} {{totalSize}} cm (40–350 cm, 1–80 kg)</small>
     <small>{{l({lo:'ຄ່າຝາກຈິງຂຶ້ນກັບຂະໜາດ ແລະ ນ້ຳໜັກ',th:'ค่าจัดส่งจริงขึ้นกับขนาดและน้ำหนัก',en:'Final fee depends on measured size and weight.'})}}</small>
     <h3>{{l({lo:'ຄ່າຝາກ ແລະ COD',th:'ค่าจัดส่งและ COD',en:'Shipping fee and COD'})}}</h3>
     <v-switch v-model="draft.feePaid" color="primary" :label="feeLabel" hide-details/>
     <v-switch v-model="draft.cod" color="primary" disabled :label="l({lo:'ເກັບເງິນປາຍທາງ',th:'เก็บเงินปลายทาง',en:'Collect on delivery'})" hide-details/>
     <div v-if="draft.cod" class="cod-summary" data-testid="cod-breakdown">
       <div><span>{{l({lo:'ຄ່າສິນຄ້າ',th:'ค่าสินค้า',en:'Items'})}}</span><strong>{{currencyAmount(order.subtotal)}}</strong></div>
       <div v-if="order.discount>0"><span>{{l({lo:'ສ່ວນຫຼຸດ',th:'ส่วนลด',en:'Discount'})}}</span><strong>− {{currencyAmount(order.discount)}}</strong></div>
       <div><span>{{l({lo:'ຄ່າສົ່ງທີ່ເກັບຈາກລູກຄ້າ',th:'ค่าส่งที่เก็บจากลูกค้า',en:'Shipping charged to customer'})}}</span><strong>{{currencyAmount(order.shippingFee)}}</strong></div>
       <div class="cod-total"><span>{{l({lo:'ຍອດ COD ທີ່ເກັບ',th:'ยอด COD ที่เก็บ',en:'COD to collect'})}}</span><strong>{{currencyAmount(draft.codAmount)}}</strong></div>
       <small>{{l({lo:'ຄ່າຝາກຈິງຂອງຂົນສົ່ງແຍກຈາກຍອດ COD; ກວດວ່າໃຜຈ່າຍ ເພື່ອບໍ່ເກັບຄ່າສົ່ງຊ້ຳ.',th:'ค่าฝากจริงแยกจากยอด COD ตรวจสอบผู้จ่ายเพื่อไม่เก็บค่าส่งซ้ำ',en:'Carrier freight is separate from COD. Confirm who pays to avoid charging shipping twice.'})}}</small>
     </div>
     <label v-if="eligibleBillChat" class="remember-origin"><input v-model="draft.autoSendBill" type="checkbox"> {{l({lo:"ສົ່ງ Link ໃບຝາກໃນ Chat ຫຼັງ Sync ສຳເລັດ",th:"ส่งลิงก์ใบฝากในแชตหลัง Sync สำเร็จ",en:"Send carrier bill link to chat after successful sync"})}}</label>
     <div class="cod-summary" v-if="destinationDue!==null" data-testid="destination-total">
       <div><span>{{l({lo:"ຄ່າຝາກຈ່າຍປາຍທາງ (ປະມານ)",th:"ค่าส่งจ่ายปลายทาง (ประมาณ)",en:"Estimated freight due at destination"})}}</span><strong>{{currencyAmount(draft.feePaid?0:Number(reference||0))}}</strong></div>
       <div class="cod-total"><span>{{l({lo:"ລວມລູກຄ້າຈ່າຍປາຍທາງ (ປະມານ)",th:"รวมลูกค้าจ่ายปลายทาง (ประมาณ)",en:"Estimated total customer pays at destination"})}}</span><strong>{{currencyAmount(destinationDue)}}</strong></div>
       <small v-if="!draft.feePaid && order.shippingFee>0 && draft.cod">{{l({lo:"ຄ່າສົ່ງໃນ Order ລວມໃນ COD ແລ້ວ. ຖ້າບໍ່ຈ່າຍຄ່າຝາກຕົ້ນທາງ, Anousith ຈະເກັບຄ່າຝາກເພີ່ມ.",th:"ค่าส่งในออเดอร์รวมใน COD แล้ว หากยังไม่จ่ายค่าฝากต้นทาง Anousith จะเก็บเพิ่ม",en:"Order shipping is already included in COD. If carrier freight is unpaid, Anousith collects it separately."})}}</small>
     </div>
     <small v-if="draft.cod">{{l({lo:'COD ອ້າງອີງຈາກ Order. ກວດບັນຊີຮັບເງິນກັບ Anousith ກ່ອນຝາກ.',th:'COD จากออเดอร์ ตรวจสอบบัญชี Anousith ก่อนส่ง',en:'COD comes from the order. Verify carrier bank account before dispatch.'})}}</small>
    </div>
    <dl v-if="reviewing" data-testid="draft-review">
     <dt>{{l({lo:'ເສັ້ນທາງ',th:'เส้นทาง',en:'Route'})}}</dt><dd>{{from}} → {{to}}</dd>
     <dt>{{l({lo:'ຜູ້ຮັບ',th:'ผู้รับ',en:'Recipient'})}}</dt><dd>{{draft.recipient}} · +856{{phone}}</dd>
     <dt>{{item}}</dt><dd>{{effectiveParcelName}}<br><span v-if="customSize">{{Math.ceil(Number(draft.weightKg))}} kg · {{totalSize}} cm</span></dd>
     <dt>{{feeLabel}}</dt><dd>{{l({lo:'ລາຄາອ້າງອີງ',th:'ราคาอ้างอิง',en:'Reference fee'})}} · {{reference?.toLocaleString() ?? '—'}}</dd>
     <dt>{{l({lo:'ຄ່າສົ່ງໃນ Order',th:'ค่าส่งในออเดอร์',en:'Shipping charged on order'})}}</dt><dd>{{currencyAmount(order.shippingFee)}}</dd>
     <dt>{{l({lo:'ຍອດ COD ທີ່ເກັບ',th:'ยอด COD ที่เก็บ',en:'COD to collect'})}}</dt><dd>{{draft.cod?currencyAmount(draft.codAmount):'—'}}</dd>
     <template v-if="destinationDue!==null"><dt>{{l({lo:"ລວມລູກຄ້າຈ່າຍປາຍທາງ (ປະມານ)",th:"รวมลูกค้าจ่ายปลายทาง (ประมาณ)",en:"Estimated total customer pays at destination"})}}</dt><dd><strong>{{currencyAmount(destinationDue)}}</strong></dd></template>
    </dl>
   </v-card-text>
   <footer>
    <p v-if="error" role="alert">{{error}}</p>
    <small>{{l({lo:'ກວດຂໍ້ມູນກ່ອນ Sync. ກົດ Sync ຈະສ້າງພັດສະດຸຈິງ.',th:'ตรวจข้อมูลก่อน Sync การ Sync จะสร้างพัสดุจริง',en:'Review before Sync. Sync creates a real carrier parcel.'})}}</small>
    <v-btn v-if="reviewing" block height="48" variant="flat" color="primary" :loading="pending" @click="save(true)">{{l({lo:'ບັນທຶກ ແລະ Sync Anousith',th:'บันทึกและ Sync Anousith',en:'Save & sync Anousith'})}}</v-btn>
    <v-btn block height="48" :variant="reviewing?'outlined':'flat'" color="primary" :disabled="pending" @click="save(false)">{{reviewing?l({lo:'ບັນທຶກຮ່າງ',th:'บันทึกร่าง',en:'Save draft'}):l({lo:'ກວດຄືນ',th:'ตรวจสอบ',en:'Review shipment'})}}</v-btn>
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
.cod-summary{border:1px solid #dce5ef;border-radius:10px;padding:12px;display:grid;gap:8px}.cod-summary>div{display:flex;justify-content:space-between;gap:12px;flex-wrap:wrap}.cod-summary strong{font-variant-numeric:tabular-nums}.cod-total{border-top:1px solid #dce5ef;padding-top:10px;color:#165bb3}
footer{border-top:1px solid #dce5ef;padding-bottom:calc(12px + env(safe-area-inset-bottom))}
[role=alert]{color:#aa273b}
@media(max-width:390px){.pair:first-of-type{grid-template-columns:1fr}}
@media(max-height:480px){footer small{font-size:12px}header,footer{padding-block:4px}}
@media(prefers-reduced-motion:reduce){.prepare *{transition:none!important}}

.recipient-line{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:8px 0;border-bottom:1px solid #dce5ef}.recipient-line small{display:block}.recipient-line button{min-width:44px;min-height:44px;color:#165bb3}.remember-origin{display:flex;align-items:center;gap:8px;min-height:44px;font-weight:500}.remember-origin input{width:18px;height:18px;min-height:18px;margin:0;accent-color:#165bb3}
</style>
