<script setup lang="ts">
const props=defineProps<{from:string;through:string;currency?:string;savedSpend?:number|null;importDetails?:boolean;missingAccounts?:string[];refreshKey?:{from:string;through:string}}>()
const emit=defineEmits<{estimate:[number|null];saved:[]}>()
const {activeAccount,can}=useAuth(),{l}=useLocale()
const tr=(lo:string,th:string,en:string)=>l({lo,th,en})
type Row={adAccount:string;name:string;currency?:string;timezone?:string;country?:string;spend:number|null;status:string;included:boolean;primary:boolean;vatRate:number|null;vatSource:string;vatAmount:number|null;gross:number|null;fx:number|null;fxSource:string;grossLak:number|null}
type Preferences={selected:string[];primary:string;vat:Record<string,number>;fx:Record<string,number>;configured:boolean}
type Report={from:string;through:string;rows:Row[];totals:Record<string,number>;generatedAt:string;complete:boolean;costComplete:boolean;preferences:Preferences;fxDate?:string;grandLak:number|null;vatLak:number|null}
const data=shallowRef<Report>(),loading=ref(false),error=ref(false),saving=ref(false),saveError=ref(false)
const selected=ref<string[]>([]),primary=ref(''),vat=ref<Record<string,string>>({}),fx=ref<Record<string,string>>({})
const errorStatus=ref<number>()
const importing=ref(false),importNotice=ref(''),importFailed=ref(false)
let revision=0
let recovery:ReturnType<typeof setTimeout>|undefined
onBeforeUnmount(()=>{revision++;clearTimeout(recovery)})
function resetDraft(r:Report){
 selected.value=r.rows.filter(x=>x.included).map(x=>x.adAccount)
 primary.value=r.preferences?.primary||selected.value[0]||''
 vat.value=Object.fromEntries(Object.entries(r.preferences?.vat||{}).map(([k,v])=>[k,String(v)]))
 fx.value=Object.fromEntries(Object.entries(r.preferences?.fx||{}).map(([k,v])=>[k,String(v)]))
}
async function load(retryTransient=true){
 clearTimeout(recovery)
 const workspace=activeAccount.value?.id,from=props.from,through=props.through,key=++revision
 data.value=undefined;loading.value=false;error.value=false;errorStatus.value=undefined;importNotice.value='';importFailed.value=false;emit('estimate',null)
 if(!workspace||!from||!through||from>through)return
 loading.value=true
 try{
  const r=await $fetch<Report>('/api/proxy/api/v1/orders/finance-ad-spend',{query:{from,through},headers:{'X-Packdee-Workspace':workspace},retry:0})
  if(key!==revision||workspace!==activeAccount.value?.id)return
  if(r.from!==from||r.through!==through||!Array.isArray(r.rows)||!r.preferences||!r.totals)throw Error('Invalid report')
  data.value=r;resetDraft(r);emit('estimate',r.preferences.configured&&r.costComplete&&r.complete&&typeof r.grandLak==='number'?r.grandLak:null)
 }catch(e){if(key===revision){error.value=true;const x=e as {statusCode?:number;response?:{status?:number};data?:{statusCode?:number}};errorStatus.value=x.statusCode??x.response?.status??x.data?.statusCode;if(retryTransient&&[502,503,504].includes(errorStatus.value??0)){recovery=setTimeout(()=>{if(key===revision&&workspace===activeAccount.value?.id&&document.visibilityState==='visible')void load(false)},15000)}}}
 finally{if(key===revision)loading.value=false}
}
async function save(){
 const workspace=activeAccount.value?.id
 if(!workspace||saving.value||!validSelection.value||!can('settings:update'))return
 saving.value=true;saveError.value=false
 const keyed=(values:Record<string,string>)=>Object.fromEntries(Object.entries(values).filter(([id,v])=>selected.value.includes(id)&&v.trim()!=='').map(([k,v])=>[k,Number(v)]))
 try{
  await $fetch('/api/proxy/api/v1/orders/finance-ad-preferences',{method:'PUT',headers:{'X-Packdee-Workspace':workspace},body:{selected:selected.value,primary:primary.value,vat:keyed(vat.value),fx:keyed(fx.value)},retry:0})
  if(workspace===activeAccount.value?.id){await load();emit('saved')}
 }catch{if(workspace===activeAccount.value?.id)saveError.value=true}
 finally{saving.value=false}
}
function canImport(row:Row){
 return props.importDetails&&data.value?.preferences.configured&&row.included&&props.missingAccounts?.includes(row.adAccount)&&can('pages:connect')&&can('settings:update')&&can('analytics:read')&&typeof row.spend==='number'&&Number.isFinite(row.spend)&&row.spend>=0&&!!row.currency&&typeof row.fx==='number'&&Number.isFinite(row.fx)&&row.fx>0
}
async function importAccount(row:Row){
 const workspace=activeAccount.value?.id,key=revision,from=props.from,through=props.through
 if(!workspace||importing.value||saving.value||!canImport(row))return
 importing.value=true;importNotice.value='';importFailed.value=false
 const same=()=>key===revision&&workspace===activeAccount.value?.id&&from===props.from&&through===props.through
 try{
  await $fetch('/api/proxy/api/v1/orders/import-spend',{method:'POST',headers:{'X-Packdee-Workspace':workspace},body:{adAccount:row.adAccount,since:from,until:through,currency:row.currency,fx:row.fx},retry:0})
  if(same()){importNotice.value=tr('ບັນທຶກລາຍງານແລ້ວ; ກວດຜົນຕາມຊ່ວງວັນແລະເຂດເວລາ.','บันทึกรายงานแล้ว ตรวจผลตามช่วงวันและเขตเวลา','Report saved; check period and timezone coverage.');emit('saved')}
 }catch{if(same()){importFailed.value=true;importNotice.value=tr('ບັນທຶກລາຍງານລາຍໂຄສະນາບໍ່ໄດ້; ກວດ Meta, FX ແລະຊ່ວງວັນ.','บันทึกรายงานรายโฆษณาไม่ได้ ตรวจ Meta, FX และช่วงวัน','Unable to save ad-level report; check Meta, FX and dates.')}}
 finally{importing.value=false}
}
watch(selected,ids=>{if(!ids.includes(primary.value))primary.value=ids[0]||''})
onMounted(()=>void load())
watch([()=>props.from,()=>props.through,()=>activeAccount.value?.id,()=>props.refreshKey],()=>void load())
const validSelection=computed(()=>selected.value.length>0&&selected.value.includes(primary.value)&&Object.entries(vat.value).every(([k,v])=>!selected.value.includes(k)||v.trim()===''||Number.isFinite(Number(v))&&Number(v)>=0&&Number(v)<=100)&&Object.entries(fx.value).every(([k,v])=>!selected.value.includes(k)||v.trim()===''||Number.isFinite(Number(v))&&Number(v)>0&&Number(v)<=1000000))
const native=(amount:number,currency:string)=>amount.toLocaleString('en-US',{minimumFractionDigits:0,maximumFractionDigits:['LAK','VND','JPY','KRW'].includes(currency)?0:2})+' '+currency
const totals=computed(()=>Object.entries(data.value?.totals||{}).filter(([,v])=>Number.isFinite(v)).sort(([a],[b])=>a.localeCompare(b)))
const included=computed(()=>data.value?.rows.filter(r=>r.included)||[])
const covered=computed(()=>included.value.filter(r=>r.spend!==null).length)
const status=(row:Row)=>row.status==='no_activity'?tr('ບໍ່ມີກິດຈະກຳ','ไม่มีกิจกรรม','No reported activity'):row.spend===null?tr('ດຶງບໍ່ໄດ້','ดึงไม่ได้','Unavailable'):''
const accountCurrency=computed(()=>props.currency||'LAK')
const saved=computed(()=>typeof props.savedSpend==='number'&&Number.isFinite(props.savedSpend)?native(props.savedSpend/(accountCurrency.value==='LAK'?1:100),accountCurrency.value):null)
const primaryName=computed(()=>data.value?.rows.find(r=>r.primary)?.name||'')
</script>
<template>
 <div class="ads-evidence" aria-label="Meta Ads spend" :aria-busy="loading">
  <span v-if="loading">{{tr('ກຳລັງດຶງ Meta…','กำลังดึง Meta…','Loading Meta…')}}</span>
  <div v-else-if="error" role="status">{{errorStatus===428||errorStatus===401?tr('ເຊື່ອມ Meta ໃໝ່ເພື່ອດຶງຄ່າ Ads','เชื่อม Meta ใหม่เพื่อดึงค่า Ads','Reconnect Meta to load ad spend'):errorStatus===429?tr('Meta ຈຳກັດການດຶງຂໍ້ມູນ','Meta จำกัดการดึงข้อมูล','Meta rate limit'):tr('ດຶງ Meta ບໍ່ໄດ້','ดึง Meta ไม่ได้','Meta unavailable')}} <NuxtLink v-if="errorStatus===428||errorStatus===401" to="/meta-pages" class="ads-refresh">{{tr('ກວດຊ່ອງທາງ','ตรวจช่องทาง','Check connection')}}</NuxtLink> <button class="ads-refresh" type="button" @click="load()">{{tr('ລອງໃໝ່','ลองใหม่','Retry')}}</button></div>
  <template v-else-if="data">
   <div v-if="data.grandLak!==null" class="ads-total ads-gross">{{native(data.grandLak,'LAK')}}</div>
   <small v-if="data.grandLak!==null">{{tr('ລວມ VAT ຄາດຄະເນ','รวม VAT ประมาณการ','Including estimated VAT')}} {{data.vatLak!==null?native(data.vatLak,'LAK'):''}}</small>
   <div v-else-if="data.complete" class="ads-warning">{{tr('ລໍກວດ VAT / FX','รอตรวจ VAT / FX','VAT / FX incomplete')}}</div>
   <div v-for="[c,value] in totals" :key="c" class="ads-native">{{native(value,c)}} <small>{{tr('ກ່ອນ VAT','ก่อน VAT','Before VAT')}}</small></div>
   <span v-if="!totals.length">—</span>
   <div v-if="!data.preferences.configured" class="ads-warning">{{tr('ຍັງບໍ່ເລືອກບັນຊີຮ້ານ; ສະແດງທັງໝົດກ່ອນ','ยังไม่เลือกบัญชีร้าน; แสดงทุกบัญชีก่อน','No shop selection; previewing all accounts')}}</div>
   <div v-if="!data.complete" class="ads-warning">{{tr('ຍອດຍັງບໍ່ຄົບ','ยอดยังไม่ครบ','Partial coverage')}} · {{covered}}/{{included.length}} {{tr('ບັນຊີ','บัญชี','accounts')}}</div>
   <div v-if="props.importDetails&&props.missingAccounts&&included.some(canImport)" class="ads-note">
    <span>{{tr('ຄ່າແອັດລວມມີແລ້ວ; ດຶງລາຍລະອຽດແຍກໂຄສະນາເພື່ອທຽບອໍເດີ.','มียอดค่าแอดรวมแล้ว ดึงรายงานรายโฆษณาเพื่อเทียบออเดอร์','Account spend is available. Import ad-level detail for order attribution.')}}</span>
    <div v-for="row in included.filter(canImport)" :key="'import-'+row.adAccount"><v-btn variant="outlined" size="small" :disabled="importing||saving" @click="importAccount(row)">{{tr('ດຶງລາຍງານ Ads','ดึงรายงาน Ads','Import ad report')}} · {{row.name||row.adAccount}}</v-btn></div>
   </div>
   <div v-if="importNotice" :role="importFailed?'alert':'status'" class="ads-note" :class="{'ads-warning':importFailed}">{{importNotice}}</div>
   <details>
    <summary>{{tr('ບັນຊີທີ່ເລືອກ','บัญชีที่เลือก','Selected accounts')}} {{included.length}}/{{data.rows.length}}<span v-if="primaryName"> · {{primaryName}}</span></summary>
    <div class="ads-note">{{tr('VAT ຕາມບັນຊີ; FX ອ້າງອີງອັດຕາຂາຍ BCEL ວັນສິ້ນງວດ. ບໍ່ແມ່ນຍອດຕັດບັນຊີທະນາຄານ.','VAT ตามบัญชี; FX อ้างอิงอัตราขาย BCEL วันสิ้นงวด ไม่ใช่ยอดตัดบัญชีธนาคาร','VAT per account; period-end BCEL reference sell rate, not actual bank debit.')}} <a v-if="data.fxDate" href="https://www.bcel.com.la/bcel/exchange-rate.html?lang=en" target="_blank" rel="noreferrer">BCEL {{data.fxDate}}</a></div>
    <div v-for="row in data.rows" :key="row.adAccount" class="ads-account">
     <div class="ads-account-head">
      <label class="ads-check"><input v-model="selected" type="checkbox" :value="row.adAccount" :disabled="!can('settings:update')||saving"/> <strong>{{row.name||row.adAccount}}</strong></label>
      <div class="ads-amount">{{row.grossLak===null?'—':native(row.grossLak,'LAK')}}<small>{{row.spend===null?'—':native(row.spend,row.currency||'')}} · VAT {{row.vatRate===null?'—':row.vatRate+'%'}}</small></div>
     </div>
     <div class="ads-account-actions"><button type="button" :disabled="!selected.includes(row.adAccount)||saving||!can('settings:update')" class="ads-main" :class="{active:primary===row.adAccount}" @click="primary=row.adAccount">{{primary===row.adAccount?tr('ບັນຊີຫຼັກ','บัญชีหลัก','Primary'):tr('ຕັ້ງເປັນບັນຊີຫຼັກ','ตั้งเป็นบัญชีหลัก','Set primary')}}</button><small>ID {{row.adAccount}}<template v-if="row.country||row.timezone"> · {{row.country||row.timezone}}</template><template v-if="status(row)"> · {{status(row)}}</template></small></div>
     <details v-if="selected.includes(row.adAccount)&&can('settings:update')"><summary>{{tr('ປັບ VAT / FX','ปรับ VAT / FX','VAT / FX override')}}</summary><div class="ads-overrides"><label>VAT %<input v-model="vat[row.adAccount]" inputmode="decimal" type="number" min="0" max="100" step="any" :placeholder="row.vatRate===null?'—':String(row.vatRate)"/></label><label>LAK / {{row.currency||'unit'}}<input v-model="fx[row.adAccount]" inputmode="decimal" type="number" min="0" max="1000000" step="any" :placeholder="row.fx===null?'—':String(row.fx)" :disabled="row.currency==='LAK'"/></label></div></details>
    </div>
    <p v-if="saveError" role="alert" class="ads-warning">{{tr('ບັນທຶກບໍ່ໄດ້','บันทึกไม่ได้','Unable to save')}}</p>
    <v-btn v-if="can('settings:update')" block color="primary" size="small" :disabled="!validSelection||saving" :loading="saving" @click="save">{{tr('ບັນທຶກບັນຊີ','บันทึกบัญชี','Save accounts')}}</v-btn>
    <small>{{new Date(data.generatedAt).toLocaleString('en-GB',{timeZone:'Asia/Vientiane',dateStyle:'short',timeStyle:'short'})}} ICT</small><button v-if="!props.refreshKey" type="button" class="ads-refresh" @click="load()">{{tr('ດຶງໃໝ່','ดึงใหม่','Refresh')}}</button>
    <div v-if="saved" class="ads-note">{{tr('ຍອດ Ads ທີ່ບັນທຶກກ່ອນ VAT','ยอด Ads ที่บันทึกก่อน VAT','Previously saved net spend')}}: {{saved}}</div>
   </details>
  </template>
  <span v-else>—</span>
 </div>
</template>
<style scoped>
.ads-evidence{min-width:0;text-align:right;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}.ads-total{font-weight:700}.ads-gross{font-size:18px;color:rgb(var(--v-theme-primary))}.ads-evidence small{font-weight:400;font-size:11px}.ads-native{font-size:12px;color:var(--color-text-secondary,#64748b)}.ads-evidence details{font-size:12px;font-weight:400}.ads-evidence summary{cursor:pointer;min-height:44px;display:list-item;padding-top:8px;color:rgb(var(--v-theme-primary));text-align:right}.ads-note,.ads-warning{padding:5px 0;text-align:start;color:var(--color-text-secondary,#64748b)}.ads-warning{color:#9a5a04}.ads-account{display:grid;gap:4px;text-align:start;padding:8px 0;border-top:1px solid var(--color-border-subtle,#dce2ea);min-width:0}.ads-account-head,.ads-account-actions{display:flex;justify-content:space-between;align-items:center;gap:6px;flex-wrap:wrap}.ads-check{display:flex;gap:6px;align-items:center;min-height:44px}.ads-check input{width:18px;height:18px;flex-shrink:0;accent-color:rgb(var(--v-theme-primary))}.ads-amount{text-align:right;font-weight:650}.ads-amount small{display:block}.ads-main{padding:5px 8px;min-height:44px;border:1px solid var(--color-border-subtle,#dce2ea);border-radius:8px;font:inherit}.ads-main.active{background:#eaf2fd;color:#173a67}.ads-main:disabled{opacity:.5}.ads-overrides{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:6px}.ads-overrides label{display:grid;gap:4px;min-width:0}.ads-overrides input{width:100%;min-height:48px;padding:6px;border:1px solid #cbd5e1;border-radius:8px;font:inherit}.ads-refresh{min-height:44px;color:rgb(var(--v-theme-primary));font:inherit;padding:0 5px;text-decoration:underline}
</style>
