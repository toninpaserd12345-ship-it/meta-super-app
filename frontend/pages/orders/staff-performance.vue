<script setup lang="ts">
import { reportDateRange, businessDateKey, formatBusinessDateTime } from "~/utils/business-time"
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth(),{l}=useLocale()
if(!can('analytics:read')||!can('users:read'))throw createError({statusCode:403})
type StaffRow={staffId:string;name:string;role:string;currency:string;orders:number;delivered:number;returns:number;sales:number;estimatedCommission:number;recordedEarnedCommission:number;missingRate:number;paymentReview?:number;deliveryReview?:number}
type Rate={staffId:string;bps:number;effectiveAt:string}
type Audit={id:string;actorId:string;action:string;targetId:string;detail:string;createdAt:string}
type Result={from:string;through:string;complete:boolean;rows:StaffRow[];rates:Rate[];audit:Audit[]}
type Member={user:{id:string;name:string};role:string}
const today=businessDateKey()
const initialPeriod=reportDateRange(useRoute().query,today)
const from=ref(initialPeriod.from),through=ref(initialPeriod.through),data=shallowRef<Result>(),members=shallowRef<Member[]>([]),staff=ref(''),percent=ref<number|string>(''),confirm=ref(false),busy=ref(false),saving=ref(false),error=ref('')
let request=0
const base='/api/proxy/api/v1/orders'
const editable=computed(()=>can('settings:update')&&can('users:update'))
const validPercent=computed(()=>percent.value!==''&&Number.isFinite(Number(percent.value))&&Number(percent.value)>=0&&Number(percent.value)<=100)
const name=(id:string)=>members.value.find(m=>m.user.id===id)?.user.name||id
const rates=computed(()=>new Map((data.value?.rates||[]).slice().reverse().map(r=>[r.staffId,r])))
watch([staff,percent],()=>{confirm.value=false})
async function load(){
 const workspace=activeAccount.value?.id;if(!workspace)return
 const key=++request;busy.value=true;error.value='';data.value=undefined;members.value=[];confirm.value=false
 const period={from:from.value,through:through.value}
 try{const headers={'X-Packdee-Workspace':workspace};const [r,m]=await Promise.all([$fetch<Result>(base+'/staff-performance',{query:period,headers,retry:0}),$fetch<Member[]>('/api/proxy/api/v1/team',{headers,retry:0})]);if(key===request&&workspace===activeAccount.value?.id){if(r.from!==period.from||r.through!==period.through)throw new Error("Range mismatch");data.value=r;members.value=m}}catch{if(key===request)error.value=l({lo:'ໂຫຼດຜົນງານບໍ່ສຳເລັດ.',th:'โหลดผลงานไม่สำเร็จ',en:'Unable to load staff report.'})}finally{if(key===request)busy.value=false}
}
async function save(){
 const workspace=activeAccount.value?.id;if(!workspace||!editable.value||!staff.value||!members.value.some(m=>m.user.id===staff.value)||!validPercent.value||!confirm.value||saving.value||busy.value||!data.value?.complete)return
 saving.value=true
 try{await $fetch(base+'/staff-commission',{method:'POST',headers:{'X-Packdee-Workspace':workspace},body:{staffId:staff.value,bps:Math.round(Number(percent.value)*100)},retry:0});if(workspace===activeAccount.value?.id){confirm.value=false;percent.value='';await load()}}
 catch{error.value=l({lo:'ບັນທຶກອັດຕາບໍ່ສຳເລັດ',th:'บันทึกอัตราไม่สำเร็จ',en:'Unable to save rate.'})}finally{saving.value=false}
}
watch(()=>activeAccount.value?.id,()=>{request++;data.value=undefined;members.value=[];staff.value='';percent.value='';confirm.value=false;void load()})
onMounted(()=>void load())
</script>
<template>
 <section class="staff">
  <AppPageHeader :title="l({lo:'ຜົນງານທີມງານ',th:'ผลงานทีม',en:'Staff performance'})"><AppBackButton/></AppPageHeader>
  <div class="sheet"><h2>{{l({lo:'ຜົນງານຕາມ Order',th:'ผลงานตามออเดอร์',en:'Order performance'})}}</h2><AppReportPeriod v-model:from="from" v-model:through="through" :today="today" :busy="busy" @apply="load"/><v-skeleton-loader v-if="busy&&!data" type="article" aria-busy="true"/><p class="muted">{{l({lo:'ຄ່າຄອມຄິດຈາກຍອດສິນຄ້າຫຼັງຫັກສ່ວນຫຼຸດ ບໍ່ລວມຄ່າສົ່ງ. ຮັບສິດຄ່າຄອມເມື່ອສົ່ງສຳເລັດ ແລະມີຫຼັກຖານເງິນຮັບຄົບ.',th:'คอมมิชชันจากยอดสินค้าหลังส่วนลดไม่รวมค่าส่ง ได้สิทธิ์เมื่อส่งสำเร็จและมีหลักฐานรับเงินครบ',en:'Commission is based on discounted item sales excluding shipping; recorded earned only after delivered and fully recorded receipt evidence.'})}}</p>
   <p v-if="data&&!data.complete" role="alert" class="muted">{{l({lo:'ເລືອກຊ່ວງວັນທີສັ້ນລົງ',th:'เลือกช่วงวันที่สั้นลง',en:'Choose a shorter report period'})}}</p><div v-for="r in data?.rows||[]" :key="r.staffId+r.currency" class="row"><div><strong>{{r.name||name(r.staffId)}} · {{r.role||'—'}}</strong><small>{{r.orders}} Order · {{r.delivered}} Delivered · {{r.returns}} Returns</small></div><div><small>{{l({lo:'ມູນຄ່າ Order',th:'มูลค่าออเดอร์',en:'Order value'})}} {{r.sales.toLocaleString('en-US')}} {{r.currency}}</small><small>{{l({lo:'ຄາດຄະເນຄ່າຄອມ',th:'คอมประมาณ',en:'Estimated'})}} {{r.estimatedCommission.toLocaleString('en-US')}} {{r.currency}}</small><strong>{{l({lo:'ມີສິດຮັບ',th:'มีสิทธิ์รับ',en:'Earned evidence'})}} {{r.recordedEarnedCommission.toLocaleString('en-US')}} {{r.currency}}</strong><small v-if="r.deliveryReview">{{l({lo:'ລໍກວດສະຖານະຂົນສົ່ງ',th:'รอตรวจสถานะขนส่ง',en:'Carrier status review'})}} · {{r.deliveryReview}}</small><small v-if="r.paymentReview">{{l({lo:'ລໍກວດຫຼັກຖານເງິນ',th:'รอตรวจหลักฐานเงิน',en:'Payment evidence review'})}} · {{r.paymentReview}}</small><small v-if="r.missingRate">{{r.missingRate}} {{l({lo:'Order ບໍ່ມີອັດຕາ',th:'ออเดอร์ไม่มีอัตรา',en:'orders without rate snapshot'})}}</small></div></div>
  </div>
  <details v-if="editable" class="sheet"><summary>{{l({lo:'ກຳນົດຄ່າຄອມສຳລັບ Order ໃໝ່',th:'ตั้งคอมสำหรับออเดอร์ใหม่',en:'Commission rate for new orders'})}}</summary><form @submit.prevent="save"><div class="fields"><label>{{l({lo:'ພະນັກງານ',th:'พนักงาน',en:'Staff'})}}<select v-model="staff"><option value="">—</option><option v-for="m in members" :key="m.user.id" :value="m.user.id">{{m.user.name}} · {{rates.get(m.user.id)?rates.get(m.user.id)!.bps/100+'%':'—'}}</option></select></label><label>{{l({lo:'ຄ່າຄອມ %',th:'คอมมิชชัน %',en:'Commission %'})}}<NumericInput v-model="percent"  min="0" max="100" step="0.01" required/></label></div><label class="confirm"><input v-model="confirm" type="checkbox">{{l({lo:'ໃຊ້ອັດຕາໃໝ່ສະເພາະ Order ຕໍ່ໄປ ບໍ່ແກ້ອັດຕາເກົ່າ.',th:'ใช้อัตราใหม่เฉพาะออเดอร์ถัดไป ไม่แก้ประวัติ',en:'New rate applies only to future orders, not historical payouts.'})}}</label><v-btn color="primary" type="submit" :disabled="!staff||!validPercent||!confirm||saving||busy||!data?.complete" :loading="saving">{{l({lo:'ບັນທຶກອັດຕາ',th:'บันทึกอัตรา',en:'Save rate'})}}</v-btn></form></details>
  <div v-if="error" class="sheet" role="alert">{{error}}</div>
  <div class="sheet"><h2>Audit Log</h2><div class="row" v-for="a in data?.audit||[]" :key="a.id"><div><strong>{{a.action}}</strong><small>{{name(a.actorId)}} · {{formatBusinessDateTime(a.createdAt)}}</small></div><small>{{a.detail}} · {{a.targetId}}</small></div><p class="muted" v-if="!data?.audit.length">{{l({lo:'ບໍ່ມີ Audit Log ໃນຊ່ວງນີ້.',th:'ไม่มี Audit Log ในช่วงนี้',en:'No audit events for this period.'})}}</p></div>
 </section>
</template>
<style scoped>
.staff{max-width:1050px;margin:auto;display:grid;gap:16px;padding-bottom:24px}.sheet{background:#fff;border:1px solid #dce2ea;border-radius:12px;padding:16px;min-width:0}.sheet h2{font-size:17px;margin-bottom:12px}.fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,190px),1fr));gap:12px;align-items:end}label{display:grid;gap:5px;font-size:13px;min-width:0}input:not([type=checkbox]),select{min-height:44px;border:1px solid #cbd5e1;border-radius:8px;padding:8px;font:inherit;width:100%;min-width:0;background:white}.muted{font-size:13px;line-height:1.6;color:#5c6878;margin:12px 0}.row{display:grid;grid-template-columns:1fr 1fr;gap:12px;padding:14px 0;border-bottom:1px solid #e4e8ed;overflow-wrap:anywhere;font-size:14px}.row>div{display:grid;gap:5px}.row small{font-size:12px;color:#5c6878}.confirm{display:flex;gap:10px;min-height:44px;align-items:center;margin:12px 0}.confirm input{width:20px;height:20px;flex-shrink:0}@media(max-width:639px){.sheet{padding:12px}.row{grid-template-columns:1fr}}
details summary{min-height:44px;padding:9px 0;cursor:pointer;font-weight:600}
</style>
