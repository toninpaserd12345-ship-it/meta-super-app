<script setup lang="ts">
import { coalesceDirectoryRequest } from "~/utils/directory-request"
import { chooseDraftBranch, rankDraftBranches, resolveDraftRegion,branchVillage,filterDraftVillage,matchesDraftProvince } from "~/utils/chat-order-suggestion"
import { describeAnousithError } from "~/utils/anousith-error"
interface Area {id:string;name:string;code?:string;address?:string;provinceId?:string;province?:string;district?:string}
interface Directory {
  fetchedAt:string
  branches:Area[]
  provinces:Area[]
  categories:{id:string;title:string;packagePrice:number|null}[]
  village?:{description:string;price:number|null}
}
const branch=defineModel<string>('branch',{required:true})
const category=defineModel<string>('category',{default:''})
const props=defineProps<{saved?:string;origin?:boolean;compact?:boolean;suggested?:string;suggestedDistrict?:string;suggestedProvince?:string;suggestedVillage?:string;suggestedVillageUncertain?:boolean;suggestedRegionUncertain?:boolean;districtFirst?:boolean}>()
const {activeAccount}=useAuth()
const {l}=useLocale()
const directory=shallowRef<Directory>()
const province=ref('')
const district=ref('')
const village=ref('')
const pending=ref(false)
const error=ref('')
const diagnostic=ref('')
const open=ref(!!props.compact&&!branch.value)
const requireDistrict=computed(()=>!!props.districtFirst&&!props.origin)
const showFilters=ref(!!props.districtFirst&&!props.origin)
const autoBranch=ref('')
const attemptedHint=ref('')
const directoryCache=useState<Record<string,{value:Directory;at:number}>>('packdee-anousith-directory',()=>({}))
const nearBranches=computed(()=>{
 if(props.origin||branch.value||props.suggestedRegionUncertain||props.suggestedVillageUncertain||!props.suggested||!directory.value)return []
 if(requireDistrict.value){
  if(!districtReady.value||props.suggestedVillage&&!village.value&&!filterDraftVillage(districtBranches.value,props.suggestedVillage).length)return []
  return rankDraftBranches(villageBranches.value,props.suggested,district.value).filter(b=>!!b.district&&!!b.province)
 }
 return rankDraftBranches(directory.value.branches,props.suggested,props.suggestedDistrict,props.suggestedProvince)
})

const selected=computed(()=>directory.value?.branches.find(x=>x.id===branch.value))
const parcel=computed(()=>directory.value?.categories.find(x=>x.id===category.value))
const matching=computed(()=>directory.value?.branches.filter(b=>!province.value || b.provinceId===province.value) || [])
const districts=computed(()=>[...new Set(matching.value.map(b=>b.district).filter((x):x is string=>!!x))].sort())
const districtReady=computed(()=>!!province.value&&!!district.value&&new Set(matching.value.filter(b=>b.district===district.value&&!!b.provinceId).map(b=>b.provinceId)).size===1)
const districtBranches=computed(()=>matching.value.filter(b=>!district.value||b.district===district.value))
const villages=computed(()=>districtReady.value?[...new Set(districtBranches.value.map(branchVillage).filter(Boolean))].sort():[])
const villageBranches=computed(()=>districtBranches.value.filter(b=>!village.value||branchVillage(b)===village.value))
const options=computed(()=>villageBranches.value.filter(b=>!requireDistrict.value||districtReady.value&&!!b.district&&!!b.province).map(b=>({
  title:[b.name,b.code,b.district,b.province,b.address].filter(Boolean).join(' · '),value:b.id
})))
const summary=computed(()=>[selected.value?.name,parcel.value?.title].filter(Boolean).join(' · ') || ((branch.value||category.value) && props.saved) || (props.origin ? l({lo:'ສາຂາຕົ້ນທາງ',th:'สาขาต้นทาง',en:'Origin branch'}) : l({lo:'ສາຂາປາຍທາງ ແລະ ປະເພດພັດສະດຸ',th:'สาขาปลายทางและประเภทพัสดุ',en:'Destination branch & parcel category'})))
defineExpose({selected,parcel})
const routeLabel=computed(()=>props.origin?l({lo:'ຕົ້ນທາງ',th:'ต้นทาง',en:'From'}):l({lo:'ປາຍທາງ',th:'ปลายทาง',en:'To'}))
function setProvince(id:string|null){
  if(requireDistrict.value&&province.value!==(id||''))selectBranch('')
  province.value=id || ''
  district.value='';village.value=''
}
function setDistrict(name:string|null){
  if(requireDistrict.value&&district.value!==(name||''))selectBranch('')
  district.value=name || '';village.value=''
}
function setVillage(name:string|null){if(requireDistrict.value&&village.value!==(name||''))selectBranch('');village.value=name||''}
async function load(refresh=false){
  const workspace=activeAccount.value?.id
  if(!workspace||pending.value)return
  const cached=directoryCache.value[workspace]
  if(!refresh&&cached&&Date.now()-cached.at<30*60_000&&Date.now()<Date.parse(cached.value.fetchedAt)+24*60*60_000-60_000){directory.value=cached.value;if(!props.origin&&!category.value&&cached.value.categories.some(c=>c.id==='46'))category.value='46';return}
  pending.value=true;error.value='';diagnostic.value=''
  try{
    const data=await coalesceDirectoryRequest(workspace,()=>$fetch<Directory>('/api/anousith/branches',{headers:{'X-Packdee-Workspace':workspace},query:{refresh:refresh?1:0},credentials:'same-origin',cache:'no-store',retry:0}))
    if(workspace!==activeAccount.value?.id)return
    if(!Array.isArray(data?.branches)||!Array.isArray(data?.provinces)||!Array.isArray(data?.categories))throw {statusCode:502,data:{code:'packdee_response'}}
    const provinces=data.provinces.filter(p=>p.id&&p.id!=='35'&&!p.name.trim().startsWith('จังหวัด'))
    const allowed=new Set(provinces.map(p=>p.id))
    directory.value={...data,provinces,branches:data.branches.filter(b=>!!b.provinceId&&allowed.has(b.provinceId))}
    directoryCache.value[workspace]={value:directory.value,at:Date.now()}
    if(!props.origin&&!category.value&&data.categories.some(c=>c.id==='46'))category.value='46'
    // The current branch is a selection, not a hidden province filter.
    if(!showFilters.value){province.value='';district.value=''}
    if((branch.value&&!selected.value)||(category.value&&!parcel.value))error.value=l({lo:'ທາງເລືອກເດີມບໍ່ຮອງຮັບ. ເລືອກໃໝ່.',th:'ตัวเลือกเดิมไม่รองรับ กรุณาเลือกใหม่',en:'Saved option unavailable. Choose another.'})
  }catch(e:any){
    if(workspace!==activeAccount.value?.id)return
    const problem=describeAnousithError(e)
    error.value=l(problem.text)
    diagnostic.value=problem.diagnostic
  }finally{pending.value=false}
}
watch([directory,()=>props.suggested,()=>props.suggestedDistrict,()=>props.suggestedProvince,()=>props.suggestedVillage,()=>props.suggestedVillageUncertain,()=>props.suggestedRegionUncertain],()=>{
  if(props.origin||!directory.value)return
  if(branch.value){
   const current=selected.value
   if(requireDistrict.value&&current?.district&&current.provinceId){province.value=current.provinceId;district.value=current.district;village.value=branchVillage(current);showFilters.value=true}
   return
  }
  if(props.suggestedRegionUncertain)return
  const hint=props.suggested||'',dist=props.suggestedDistrict||'',prov=props.suggestedProvince||'',villageHint=props.suggestedVillage||''
  if(!hint&&!dist&&!prov&&!villageHint)return
  const key=JSON.stringify([hint,dist,prov,villageHint])
  if(attemptedHint.value===key)return
  const region=resolveDraftRegion(directory.value.branches,props.suggestedVillageUncertain?'':hint||villageHint,dist,prov)
  if(requireDistrict.value){
   showFilters.value=true
   if(region?.provinceId){province.value=region.provinceId;district.value=region.district;const vs=filterDraftVillage(districtBranches.value,villageHint);village.value=!props.suggestedVillageUncertain&&villageHint&&vs.length?branchVillage(vs[0]!):''}
   else {
    const provinces=directory.value.provinces.filter(p=>matchesDraftProvince(p.name,prov));const exactProvince=provinces.length===1?provinces[0]:undefined
    if(prov&&exactProvince){province.value=exactProvince.id;district.value='';village.value=''}
   }
  }
  const match=props.suggestedVillageUncertain?undefined:chooseDraftBranch(directory.value.branches,hint||villageHint,dist,prov,villageHint)
  attemptedHint.value=key
  if(match){if(requireDistrict.value){province.value=match.provinceId||province.value;district.value=match.district||district.value;village.value=branchVillage(match)}autoBranch.value=match.id;branch.value=match.id;open.value=false}
},{immediate:true})
function selectBranch(id:string){autoBranch.value='';branch.value=id}

watch(()=>activeAccount.value?.id,()=>{
  directory.value=undefined
  autoBranch.value=attemptedHint.value=''
  open.value=false
  branch.value=category.value=province.value=district.value=village.value=error.value=diagnostic.value=''
})
onMounted(()=>{if(props.compact||branch.value)void load()})
function toggleFilters(){showFilters.value=!showFilters.value;if(!showFilters.value){province.value='';district.value=''}}
function toggle(){
  open.value=!open.value
  if(open.value&&!directory.value)load()
}
</script>
<template>
 <section class="directory" :aria-busy="pending">
  <button type="button" class="summary" :aria-expanded="open" @click="toggle">
   <v-icon :icon="origin?'mdi-store-outline':'mdi-map-marker-outline'" size="20"/>
   <span><small>{{routeLabel}}</small>{{summary}}<small v-if="selected&&(requireDistrict||autoBranch===branch&&autoBranch)" class="auto-branch" :data-testid="autoBranch===branch&&autoBranch?'auto-branch-selected':'selected-branch-region'">{{[selected.province,selected.district,branchVillage(selected),selected.code].filter(Boolean).join(' · ')}} · {{autoBranch===branch&&autoBranch?l({lo:'ເລືອກຈາກແຊັດ · ກວດກ່ອນຢືນຢັນ',th:'เลือกจากแชต · ตรวจสอบก่อนยืนยัน',en:'Selected from chat · review before confirming'}):l({lo:'ກວດເມືອງກ່ອນຢືນຢັນ',th:'ตรวจเมืองก่อนยืนยัน',en:'Review district before confirming'})}}</small></span><small v-if="origin&&branch&&!open" class="edit-cue">{{l({lo:'ປ່ຽນ',th:'เปลี่ยน',en:'Change'})}}</small><v-icon :icon="open?'mdi-chevron-up':'mdi-chevron-down'" size="18"/>
  </button>
  <div v-if="open" class="fields">
   <div role="status" v-if="pending">{{l({lo:'ກຳລັງໂຫຼດສາຂາ…',th:'กำลังโหลดสาขา…',en:'Loading directory…'})}}</div>
   <div class="actions">
    <button type="button" :disabled="pending" @click="load(!!directory)"><v-icon icon="mdi-refresh" size="18"/> {{pending?'…':l({lo:'ໂຫຼດໃໝ່',th:'รีเฟรช',en:'Refresh'})}}</button>
    <button v-if="branch || category || province || district" type="button" @click="province='';district='';village='';selectBranch('');category='';error=''">{{l({lo:'ລ້າງ',th:'ล้าง',en:'Clear'})}}</button>
   </div>
   <small v-if="requireDistrict&&districtReady&&suggestedVillage&&!village&&!filterDraftVillage(districtBranches,suggestedVillage).length" role="status" data-testid="village-review-required">{{l({lo:'ບໍ່ພົບບ້ານໃນທີ່ຢູ່ສາຂາ · ກວດເມືອງ ແລ້ວເລືອກເອງ',th:'ไม่พบบ้านในที่ตั้งสาขา · ตรวจเมืองแล้วเลือกเอง',en:'Village not found in branch addresses · review district and select manually'})}}</small>
   <small v-if="suggestedVillage&&!branch">{{l({lo:'ບ້ານຈາກແຊັດ',th:'บ้านจากแชต',en:'Village from chat'})}}: {{suggestedVillage}}</small>
   <small v-if="suggested&&!branch">{{l({lo:"ສາຂາຈາກແຊັດ",th:"สาขาจากแชต",en:"Branch from chat"})}}: {{suggested}}</small>
   <div v-if="nearBranches.length" class="branch-suggestions" data-testid="near-branch-options"><small>{{l({lo:"ສາຂາທີ່ອາດຈະແມ່ນ · ກວດກ່ອນເລືອກ",th:"สาขาที่อาจตรงกัน · ตรวจสอบก่อนเลือก",en:"Possible matches · verify before selecting"})}}</small><button v-for="b in nearBranches" :key="b.id" type="button" :data-testid="'near-branch-'+b.id" @click="selectBranch(b.id);open=false"><span><strong>{{b.name}}</strong><small>{{[b.code,b.district,b.province].filter(Boolean).join(' · ')}}</small></span><v-icon icon="mdi-chevron-right" size="18"/></button></div>
   <small v-if="error" role="alert">{{error}} <code v-if="diagnostic">{{diagnostic}}</code></small>
   <template v-if="directory">
    <small v-if="requireDistrict&&!districtReady" role="status" data-testid="district-required">{{l({lo:'ເລືອກແຂວງ/ເມືອງກ່ອນເລືອກສາຂາ',th:'เลือกจังหวัด/เมืองก่อนเลือกสาขา',en:'Select province and district before branch'})}}</small>
    <small v-else-if="!options.length" role="status">{{l({lo:'ບໍ່ພົບສາຂາ ກະລຸນາປ່ຽນແຂວງ ຫຼື ເມືອງ',th:'ไม่พบสาขา ลองเปลี่ยนจังหวัดหรืออำเภอ',en:'No branches here. Change province or district.'})}}</small>
    <small v-if="directory.fetchedAt">Directory · {{new Date(directory.fetchedAt).toLocaleString()}}</small>
    <button v-if="!requireDistrict" type="button" class="filter-link" @click="toggleFilters">{{showFilters?l({lo:'ເຊື່ອງຕົວກອງ',th:'ซ่อนตัวกรอง',en:'Hide filters'}):l({lo:'ກອງແຂວງ/ເມືອງ',th:'กรองจังหวัด/อำเภอ',en:'Filter province/district'})}}</button>
    <div v-if="requireDistrict||showFilters" class="area">
    <v-autocomplete :model-value="province" :items="directory.provinces" item-title="name" item-value="id" :label="l({lo:'ແຂວງ',th:'จังหวัด',en:'Province'})" @update:model-value="setProvince" clearable hide-details variant="outlined" density="comfortable"/>
    <v-autocomplete v-if="districts.length" :model-value="district" :items="districts" :disabled="requireDistrict&&!province" :label="l({lo:'ເມືອງ',th:'อำเภอ',en:'District'})" @update:model-value="setDistrict" clearable hide-details variant="outlined" density="comfortable"/>
    <v-autocomplete v-if="requireDistrict&&districtReady" :model-value="village" :items="villages" :label="l({lo:'ບ້ານ (ທີ່ຢູ່ສາຂາ)',th:'บ้าน (ที่ตั้งสาขา)',en:'Village (branch location)'})" @update:model-value="setVillage" clearable hide-details variant="outlined" density="comfortable" data-testid="village-filter"/>
    </div>
    <v-autocomplete :model-value="branch" :items="options" :disabled="requireDistrict&&!districtReady" :label="origin?l({lo:'ຄົ້ນຫາສາຂາຕົ້ນທາງ',th:'ค้นหาสาขาต้นทาง',en:'Search origin branch'}):l({lo:'ສາຂາ / ລະຫັດ',th:'สาขา / รหัส',en:'Branch / code'})" @update:model-value="selectBranch($event || '')" clearable hide-details variant="outlined" density="comfortable">
      <template #item="{props:item}"><v-list-item v-bind="item" lines="three"/></template>
    </v-autocomplete>
    <small v-if="selected">{{[selected.code,selected.province,selected.district,selected.address].filter(Boolean).join(' · ')}}</small>
    <v-autocomplete v-if="!origin" :model-value="category" :items="directory.categories" item-title="title" item-value="id" :label="l({lo:'ປະເພດພັດສະດຸ',th:'ประเภทพัสดุ',en:'Parcel category'})" @update:model-value="category=$event || ''" clearable hide-details variant="outlined" density="comfortable"/>
    <small v-if="!origin && (parcel || directory.village)">
     {{l({lo:'ລາຄາອ້າງອີງ ບໍ່ລວມໃນຍອດອໍເດີ',th:'ราคาอ้างอิง ไม่รวมในยอดออเดอร์',en:'Carrier references only · excluded from totals'})}}
     <span v-if="parcel">{{parcel.title}} · {{parcel.packagePrice?.toLocaleString() ?? '—'}}</span>
     <span v-if="directory.village">{{directory.village.description || 'Destination route'}} · {{directory.village.price?.toLocaleString() ?? '—'}}</span>
    </small>
   </template>
  </div>
 </section>
</template>
<style scoped>
.directory{min-width:0;margin-block:8px;border-block:1px solid #e1e7ef;color:#184f93}
.directory button{min-height:44px;text-align:left;display:flex;gap:8px;align-items:center;font-size:14px;font-weight:600}
.summary{width:100%}.summary span{flex:1;overflow-wrap:anywhere}
.actions{display:flex;justify-content:space-between}
.fields{display:grid;gap:12px;grid-template-columns:minmax(0,1fr);padding-bottom:16px}
small{color:#52627b;line-height:1.6}small span{display:block}button:active{background:#edf4ff}
.summary{padding:8px 4px;min-height:64px!important}.summary small{display:block;font-size:12px;font-weight:500}
.area{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(180px,100%),1fr));gap:12px}
.fields :deep(.v-field){min-height:46px}
.directory button:focus-visible{outline:2px solid #1962bb;outline-offset:2px}
.directory [role=alert]{color:#9f302a}
@media(prefers-reduced-motion:no-preference){.summary{transition:background .15s}}

.auto-branch{color:#176b50}.edit-cue{font-weight:700;color:var(--color-primary,#2563eb)}
.filter-link{min-height:36px;justify-self:start;color:var(--color-primary,#2563eb);font-size:13px;text-align:left}
.branch-suggestions{display:grid;gap:4px}.branch-suggestions button{width:100%;border:1px solid #dce3eb;border-radius:8px;padding:8px 10px;justify-content:space-between;min-height:48px}.branch-suggestions strong,.branch-suggestions small{display:block;overflow-wrap:anywhere}
</style>
