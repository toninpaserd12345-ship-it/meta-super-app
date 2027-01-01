<script setup lang="ts">
const props=defineProps<{today:string;busy?:boolean}>()
const from=defineModel<string>('from',{required:true})
const through=defineModel<string>('through',{required:true})
const currency=defineModel<string>('currency')
const emit=defineEmits<{apply:[]}>()
const {l}=useLocale()
const route=useRoute(),router=useRouter()
function commitPeriod(start:string,end:string,selectedCurrency?:string){
  const query={...route.query,from:start,through:end,...(selectedCurrency?{currency:selectedCurrency}:{})}
  void router.replace({path:route.path,query,hash:route.hash})
  emit('apply')
}
const customOpen=ref(false)
const draftFrom=ref(from.value),draftThrough=ref(through.value),draftCurrency=ref(currency.value)
function startOfSevenDays(){const date=new Date(props.today+'T00:00:00Z');date.setUTCDate(date.getUTCDate()-6);return date.toISOString().slice(0,10)}
const presets=computed(()=>[
 {label:l({lo:'ມື້ນີ້',th:'วันนี้',en:'Today'}),start:props.today},
 {label:l({lo:'7 ມື້',th:'7 วัน',en:'7 days'}),start:startOfSevenDays()},
 {label:l({lo:'ເດືອນນີ້',th:'เดือนนี้',en:'This month'}),start:props.today.slice(0,8)+'01'},
])
const activePreset=computed(()=>through.value===props.today?presets.value.find(p=>p.start===from.value)?.label:undefined)
function pick(start:string){if(props.busy)return;from.value=start;through.value=props.today;customOpen.value=false;commitPeriod(start,props.today,currency.value)}
function toggle(){if(!customOpen.value){draftFrom.value=from.value;draftThrough.value=through.value;draftCurrency.value=currency.value}customOpen.value=!customOpen.value}
function apply(){if(props.busy||!draftFrom.value||!draftThrough.value||draftFrom.value>draftThrough.value||draftThrough.value>props.today)return;from.value=draftFrom.value;through.value=draftThrough.value;if(currency.value!==undefined&&draftCurrency.value)currency.value=draftCurrency.value;customOpen.value=false;commitPeriod(draftFrom.value,draftThrough.value,draftCurrency.value)}
</script>
<template>
  <div class="report-period">
    <div class="report-period-controls">
      <div class="report-preset" role="group" :aria-label="l({lo:'ຊ່ວງລາຍງານ',th:'ช่วงรายงาน',en:'Report period'})">
        <button v-for="preset in presets" :key="preset.label" type="button" :aria-pressed="activePreset===preset.label" :disabled="busy" @click="pick(preset.start)">{{preset.label}}</button>
      </div>
      <button type="button" class="report-custom-toggle" :aria-expanded="customOpen" @click="toggle"><v-icon icon="mdi-calendar-filter-outline" size="20"/>{{l({lo:'ກຳນົດເອງ',th:'กำหนดเอง',en:'Custom'})}}</button>
    </div>
    <p class="period-label">{{from}} – {{through}} · ICT<template v-if="currency"> · {{currency}}</template></p>
    <form v-show="customOpen" class="report-period-fields" @submit.prevent="apply">
      <label>{{l({lo:'ແຕ່ວັນທີ',th:'ตั้งแต่',en:'From'})}}<input v-model="draftFrom" type="date" :max="draftThrough" :disabled="busy" required/></label>
      <label>{{l({lo:'ຮອດວັນທີ',th:'ถึง',en:'Through'})}}<input v-model="draftThrough" type="date" :min="draftFrom" :max="today" :disabled="busy" required/></label>
      <label v-if="currency!==undefined">{{l({lo:'ສະກຸນເງິນ',th:'สกุลเงิน',en:'Currency'})}}<select v-model="draftCurrency" :disabled="busy"><option>LAK</option><option>THB</option><option>USD</option></select></label>
      <slot/>
      <v-btn color="primary" type="submit" :loading="busy">{{l({lo:'ເບິ່ງລາຍງານ',th:'ดูรายงาน',en:'Apply'})}}</v-btn>
    </form>
  </div>
</template>
<style scoped>
.report-period{min-width:0;display:grid;gap:8px}
.report-period-controls{display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:8px}
.report-preset{display:flex;padding:3px;gap:3px;border:1px solid var(--color-border-subtle);border-radius:10px;background:var(--color-surface);max-width:100%}
.report-preset button,.report-custom-toggle{min-height:44px;border:0;border-radius:7px;background:transparent;color:var(--color-text-secondary);font-size:13px;font-weight:600;padding:8px 12px;cursor:pointer;white-space:nowrap}
.report-preset button[aria-pressed=true]{background:var(--color-primary-soft);color:var(--color-primary)}
.report-preset button:disabled{opacity:.6}
.report-custom-toggle{display:flex;align-items:center;gap:6px;border:1px solid var(--color-border);background:var(--color-surface)}
.period-label{margin:0;font-size:12px;color:var(--color-text-secondary)}
.report-period-fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(135px,1fr));align-items:end;gap:8px;padding:12px;background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:12px}
.report-period-fields label{display:grid;gap:5px;min-width:0;font-size:13px}
.report-period-fields :is(input,select){width:100%;min-width:0;min-height:44px;padding:8px}
@media(max-width:480px){.report-period-controls{gap:6px}.report-preset{flex:1}.report-preset button{flex:1;padding-inline:8px}.report-custom-toggle{padding-inline:8px}.report-period-fields{grid-template-columns:repeat(2,minmax(0,1fr))}}
</style>
