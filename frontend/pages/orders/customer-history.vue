<script setup lang="ts">
import { formatBusinessDate, formatBusinessDateTime } from "~/utils/business-time"
import {carrierStatusLabels} from "~/utils/carrier-status"
import {carrierParcelStatusKey} from "~/utils/unified-bills"
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale()
if(!can('orders:read'))throw createError({statusCode:403})
type OrderHistory={isCod:boolean;id:string;orderNumber:string;customerName:string;customerPhone:string;platform:string;origin:string;pageId:string;fulfillmentStatus:string;paymentStatus:string;codTransferStatus:string;tracking:string;totalAmount:number;currency:string;createdAt:string;missingReceiptMinor?:number}
type CarrierRow={trackingId:string;itemName:string;itemStatus:string;isBackward?:number|null;receiverName:string;receiverPhone:string;linkedOrderId?:string;isCod?:string|number;itemValueKIP?:number|null}
type History={summary?:{currency:string;orders:number;delivered:number;returned:number;active:number;review?:number;recordedNetMinor?:number;missingReceiptMinor?:number}[];orders:OrderHistory[];total:number;carrier?:{rows:CarrierRow[];partial?:boolean;from:string;through:string;fetchedAt?:string}}
const route=useRoute()
const phone=ref(typeof route.query.phone==='string'?route.query.phone:'') ,searched=ref(''),offset=ref(0),result=shallowRef<History>(),pending=ref(false),error=ref('')
let sequence=0
const valid=computed(()=>/^\+?[0-9\s()-]{7,22}$/.test(phone.value.trim())&&phone.value.replace(/\D/g,'').length>=7)
async function lookup(nextOffset=0){
 const workspace=activeAccount.value?.id
 if(!workspace||!valid.value||pending.value)return
 const token=++sequence;pending.value=true;error.value='';result.value=undefined
 try{
  const value=await $fetch<History>('/api/proxy/api/v1/orders/customer-history',{query:{phone:phone.value.trim(),offset:nextOffset},headers:{'X-Packdee-Workspace':workspace},retry:0})
  if(token!==sequence||workspace!==activeAccount.value?.id)return
  searched.value=phone.value.trim();offset.value=nextOffset;result.value=value
 }catch{if(token===sequence)error.value=l({lo:'ຄົ້ນຫາບໍ່ສຳເລັດ ກວດເບີໂທ ຫຼືສິດຂອງທ່ານ.',th:'ค้นหาไม่สำเร็จ ตรวจเบอร์โทรหรือสิทธิ์ของคุณ',en:'Search unavailable. Check the phone number and your access.'})}
 finally{if(token===sequence)pending.value=false}
}
watch([phone,()=>activeAccount.value?.id],()=>{sequence++;result.value=undefined;searched.value='';offset.value=0;error.value='';pending.value=false})
// A customer-list history link already specifies the exact phone. Load once
// when the authorized workspace is ready; never auto-query on typed digits.
watch([()=>route.query.phone,()=>activeAccount.value?.id],async ([value,workspace],previous)=>{
 if(!workspace||typeof value!=='string')return
 if(previous?.[1]&&previous[1]!==workspace&&previous[0]===value)return
 phone.value=value
 await nextTick()
 if(valid.value)await lookup()
},{immediate:true,flush:'post'})
const carrierLabel=(p:CarrierRow)=>l(carrierStatusLabels[carrierParcelStatusKey(p)]??carrierStatusLabels.COMPLETION_REVIEW!)
const orderStatus=(s:string)=>({review:l({lo:'ລໍກວດສະຖານະ',th:'รอตรวจสถานะ',en:'Status review'}),pending:l({lo:'ລໍຖ້າ',th:'รอ',en:'Pending'}),confirmed:l({lo:'ຢືນຢັນ',th:'ยืนยัน',en:'Confirmed'}),shipping:l({lo:'ກຳລັງສົ່ງ',th:'กำลังส่ง',en:'Shipping'}),delivered:l({lo:'ສົ່ງສຳເລັດ',th:'ส่งสำเร็จ',en:'Delivered'}),returned:l({lo:'ຕີກັບ',th:'ตีกลับ',en:'Returned'}),cancelled:l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancelled'})}[s]||s)
</script>
<template>
 <section class="history">
  <AppPageHeader :title="l({lo:'ປະຫວັດລູກຄ້າ',th:'ประวัติลูกค้า',en:'Customer history'})"><AppBackButton/></AppPageHeader>
  <AppCustomerNav/>
  <div class="sheet">
   <form class="search" @submit.prevent="lookup()">
    <label>{{l({lo:'ເບີໂທລູກຄ້າ',th:'เบอร์โทรลูกค้า',en:'Customer phone'})}}<input v-model="phone" type="tel" autocomplete="off" inputmode="tel" placeholder="020 …"></label>
    <v-btn type="submit" color="primary" prepend-icon="mdi-magnify" :disabled="!valid||pending||!activeAccount?.id" :loading="pending">{{l({lo:'ຄົ້ນຫາ',th:'ค้นหา',en:'Search'})}}</v-btn>
   </form>
   <p class="muted">{{l({lo:'ຄົ້ນຫາເລກເຕັມ ຈາກ Order ຂອງຮ້ານນີ້. ເບີດຽວກັນອາດເປັນຫຼາຍຄົນ.',th:'ค้นหาเบอร์เต็มจากออเดอร์ร้านนี้ เบอร์เดียวอาจใช้หลายคน',en:'Search exact phone variants within this workspace. A shared phone is not a verified identity.'})}}</p>
   <p v-if="error" role="alert">{{error}}</p>
  </div>
  <div v-if="result" class="sheet"><h2>{{l({lo:'Order ໃນ Packdee',th:'ออเดอร์ใน Packdee',en:'Packdee orders'})}} · {{result.total}}</h2>
   <div v-for="row in result.summary||[]" :key="row.currency" class="summary-row"><strong>{{row.currency}}</strong><span>{{l({lo:'ປະຫວັດທັງໝົດຕາມເບີໂທ',th:'ประวัติทั้งหมดตามเบอร์',en:'All recorded history by phone'})}}: {{row.orders}} · {{row.delivered}} {{l({lo:'ສົ່ງແລ້ວ',th:'ส่งแล้ว',en:'Delivered'})}} · {{row.returned}} {{l({lo:'ຕີກັບ',th:'ตีกลับ',en:'Returns'})}} · {{row.active}} {{l({lo:'ຄ້າງ',th:'ค้าง',en:'Open'})}}<template v-if="row.review"> · {{row.review}} {{l({lo:'ລໍກວດ',th:'รอตรวจ',en:'Review'})}}</template></span><span v-if="row.recordedNetMinor!=null">{{l({lo:'ຍອດຮັບສຸດທິທີ່ບັນທຶກ',th:'ยอดเงินรับสุทธิที่บันทึก',en:'Recorded net receipts'})}}: {{(row.recordedNetMinor/(row.currency==='LAK'?1:100)).toLocaleString('en-US')}} {{row.currency}}</span><span v-if="row.missingReceiptMinor">{{l({lo:'ແຈ້ງວ່າຈ່າຍແລ້ວ · ຂາດຫຼັກຖານເງິນ',th:'ระบุว่าจ่ายแล้ว · ขาดหลักฐานเงิน',en:'Marked paid · receipt evidence missing'})}}: {{(row.missingReceiptMinor/(row.currency==='LAK'?1:100)).toLocaleString('en-US')}} {{row.currency}}</span></div><div v-for="o in result.orders" :key="o.id" class="row"><div><strong>{{o.orderNumber}}</strong><small>{{o.customerName}} · {{o.customerPhone}}</small><small>{{formatBusinessDate(o.createdAt)}} · {{o.platform||o.origin||'—'}}</small></div><div><strong>{{orderStatus(o.fulfillmentStatus)}}</strong><small v-if="o.isCod">COD · {{o.codTransferStatus||'pending'}}</small><small v-else>{{o.missingReceiptMinor?l({lo:'ຈ່າຍແລ້ວ · ລໍກວດເງິນ',th:'จ่ายแล้ว · รอตรวจเงิน',en:'Paid flag · receipt review'}):o.paymentStatus}}</small><small>{{o.tracking||'—'}}</small></div><div class="amount"><strong>{{o.totalAmount.toLocaleString('en-US')}} {{o.currency}}</strong><NuxtLink v-if="o.missingReceiptMinor&&can('analytics:read')&&can('settings:update')" :to="{path:'/orders/finance',query:{recordOrder:o.id}}">{{l({lo:'ກວດບັນທຶກເງິນ',th:'ตรวจและบันทึกเงิน',en:'Review receipt evidence'})}}</NuxtLink></div></div>
   <p v-if="result.total===0" class="muted">{{l({lo:'ບໍ່ພົບ Order ຕາມເບີນີ້.',th:'ไม่พบออเดอร์จากเบอร์นี้',en:'No matching orders.'})}}</p>
   <div v-if="result.total>50" class="paging"><v-btn variant="text" :disabled="offset===0||pending" @click="lookup(offset-50)">Back</v-btn>{{offset+1}}–{{Math.min(offset+50,result.total)}} / {{result.total}}<v-btn variant="text" :disabled="offset+50>=result.total||pending" @click="lookup(offset+50)">Next</v-btn></div>
  </div>
  <div v-if="result&&can('settings:update')" class="sheet">
   <h2>{{l({lo:'ປະຫວັດພັດສະດຸ Anousith',th:'ประวัติพัสดุ Anousith',en:'Anousith parcel history'})}}</h2>
   <p v-if="result.carrier?.fetchedAt" class="muted">Sync {{formatBusinessDateTime(result.carrier.fetchedAt)}}. {{l({lo:'ສະແດງສະເພາະບິນປະຫວັດທີ່ເຄີຍ Sync ແລ້ວ; ບໍ່ນັບບິນຂົນສົ່ງຊ້ຳເປັນຍອດຂາຍ.',th:'เฉพาะบิลประวัติที่เคยซิงค์แล้ว ไม่นับพัสดุซ้ำเป็นยอดขาย',en:'Only previously synced bills, not all carrier history. Bills are not counted again as sales.'})}}</p>
   <p v-else class="muted">{{l({lo:'ຍັງບໍ່ມີຊຸດຂໍ້ມູນຂົນສົ່ງທີ່ Sync ຄົບ.',th:'ยังไม่มีชุดข้อมูลขนส่งที่ซิงค์ครบ',en:'No complete synced carrier snapshot.'})}} <NuxtLink to="/orders/carrier-inbox">Sync Anousith</NuxtLink></p>
   <p v-if="result.carrier?.partial" class="muted">{{l({lo:'ປະຫວັດບາງສ່ວນ · ມີບິນທີ່ລໍກວດ',th:'ประวัติบางส่วน · มีบิลรอตรวจสอบ',en:'Partial history · evidence requires review'})}}</p>
   <div v-for="p in result.carrier?.rows||[]" :key="p.trackingId" class="row"><div><strong>{{p.itemName}}</strong><small>{{p.trackingId}}</small></div><div><strong>{{carrierLabel(p)}}</strong><small>{{p.linkedOrderId?l({lo:'ເຊື່ອມ Order ແລ້ວ',th:'เชื่อมแล้ว',en:'Linked'}):l({lo:'ຍັງບໍ່ເຊື່ອມ',th:'ยังไม่เชื่อม',en:'Unlinked'})}}</small></div><div class="amount" v-if="p.itemValueKIP!=null&&String(p.isCod)==='1'">COD {{p.itemValueKIP.toLocaleString('en-US')}} LAK</div></div>
  </div>
 </section>
</template>
<style scoped>
.history{max-width:1080px;margin:auto;display:grid;gap:16px;padding-bottom:24px}.sheet{background:#fff;padding:16px;border:1px solid #dce2ea;border-radius:12px;min-width:0}.search{display:flex;gap:12px;align-items:end}.search label{flex:1;min-width:0;display:grid;gap:6px;font-size:14px}.search input{border:1px solid #cbd5e1;border-radius:8px;min-height:44px;padding:8px;font:inherit;width:100%;background:#fff}.search input:focus{outline:2px solid #0064e0;outline-offset:1px}.summary-row{display:grid;gap:4px;padding:12px;background:#f5f7fa;border-radius:8px;font-size:13px;margin-bottom:10px}.muted{color:#5c6878;font-size:13px;margin:12px 0;line-height:1.6}.sheet h2{font-size:16px;margin:0 0 12px}.row{display:grid;grid-template-columns:minmax(0,1.4fr) minmax(0,1fr) minmax(0,0.8fr);gap:12px;padding:14px 0;border-bottom:1px solid #e4e8ed;overflow-wrap:anywhere}.row:last-child{border:0}.row>div{display:grid;align-content:start;gap:4px;font-size:14px}.row small{font-size:12px;color:#5c6878}.amount{font-variant-numeric:tabular-nums;text-align:right}.paging{display:flex;align-items:center;justify-content:center;gap:8px}@media(max-width:639px){.sheet{padding:12px}.search{flex-direction:column;align-items:stretch}.row{grid-template-columns:1fr 1fr}.row>div:first-child{grid-column:1/-1}.amount{text-align:left}}
</style>
