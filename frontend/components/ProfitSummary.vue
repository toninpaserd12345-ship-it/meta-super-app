<script setup lang="ts">
const base='/api/proxy/api/v1/orders/'
const {can,activeAccount}=useAuth()
const mayEdit=computed(()=>can('pages:connect'))
const saving=ref(false)
const rows=ref<Record<string,string|number>[]>([])
const error=ref('')
const spend=reactive({adAccount:'',campaign:'',adSet:'',adId:'',currency:'LAK',fx:1,spend:''})
const period=reactive({since:'',until:'',adAccount:'',currency:'',fx:''})
const current=ref<{since:string,until:string}>()
const importing=ref(false)
let revision=0
async function showPeriod(){
  current.value={since:period.since,until:period.until}
  await load()
}
async function importReport(){
  if(!mayEdit.value||importing.value)return
  const workspace=activeAccount.value?.id
  if(!workspace)return
  importing.value=true
  try {
    await $fetch(base+'import-spend',{method:'POST',retry:0,headers:{'X-Packdee-Workspace':workspace},body:{...period,fx:Number(period.fx)}})
    if(workspace===activeAccount.value?.id)await showPeriod()
  } catch { error.value='No replacement saved. Check Ads access, matching timezones, spend coverage, currency and FX.' }
  finally { importing.value=false }
}
async function load(){
  const key=++revision
  const workspace=activeAccount.value?.id
  rows.value=[];if(!workspace)return

  try { const result=await $fetch<Record<string,string|number>[]>(base+'profit',{query:current.value,headers:{'X-Packdee-Workspace':workspace}}); if(key===revision&&workspace===activeAccount.value?.id){ rows.value=result;error.value='' } }
  catch { if(key===revision) error.value='No report available for this period' }
}
async function save(){
  if(!mayEdit.value||saving.value)return
  const workspace=activeAccount.value?.id
  if(!workspace)return
  saving.value=true
  try {
    await $fetch(base+'spend',{method:'PUT',retry:0,headers:{'X-Packdee-Workspace':workspace},body:{...spend, spend:Number(spend.spend)}})
    if(workspace!==activeAccount.value?.id)return
    current.value=undefined
    await load()
  } catch { error.value='Check spend and Ad identity' } finally {saving.value=false}
}
watch(()=>activeAccount.value?.id,()=>{revision++;rows.value=[];current.value=undefined;error.value=''})
</script>
<template>
 <details class="profit" @toggle="($event.target as HTMLDetailsElement).open && load()">
  <summary>Profit analytics · {{ current ? current.since + " – " + current.until : "All time · manual" }}</summary>
  <p>Spend per Ad converted to LAK. Other currencies stay separate. Settled includes delivered payments and reversals, less all spend. Refunds retain costs. Incomplete totals are provisional.</p>
  <details>
   <summary>Meta Ads · saved period or new import</summary>
   <p>Import each account for the same dates and timezone. Only imported spend is included. Ads without spend evidence remain unattributed. Reimport replaces that account’s period.</p>
   <form class="grid" @submit.prevent="importReport">
    <label>From<input type="date" v-model="period.since" required></label>
    <label>Through<input type="date" v-model="period.until" required></label>
    <button type="button" :disabled="!period.since || !period.until" @click="showPeriod">View saved period</button>
    <button type="button" @click="current=undefined;load()">All time · manual</button>
    <label v-if="mayEdit">Ad account ID<input required v-model.trim="period.adAccount"></label>
    <label v-if="mayEdit">Account currency<input required pattern="[A-Z]{3}" v-model.trim="period.currency"></label>
    <label v-if="mayEdit">LAK per unit<NumericInput required  min="0" step="any" v-model="period.fx"/></label>
    <button v-if="mayEdit" :disabled="importing">Read Meta Insights and save</button>
   </form>
  </details>
  <p role="alert">{{ error }}</p>
  <div class="grid">
   <article v-for="r in rows" :key="String(r.Account)+r.Currency">
    <strong>{{ r.Account || 'Unattributed' }} · {{ r.Currency }}</strong>
    <div v-for="k in ['Orders','Sales','COGS','Packaging','Shipping','Fees','Returns','Spend','Estimated','Delivered','Settled','Unsettled','Incomplete']" :key="k">{{ k }} <b>{{ Number(r[k]).toLocaleString() }}</b></div>
   </article>
  </div>
  <details v-if="mayEdit"><summary>Replace lifetime Ad spend from a verified report</summary>
   <form class="grid" @submit.prevent="save">
    <label v-for="k in (['adAccount','campaign','adSet','adId','currency'] as const)" :key="k">{{ k }}<input v-model.trim="spend[k]" :required="!['campaign','adSet'].includes(k)" /></label>
    <label>Spend · {{spend.currency}}<NumericInput required  step="any" min="0" v-model="spend.spend" /></label>
    <label v-if="mayEdit">LAK per unit<NumericInput required  step="any" min="0" v-model.number="spend.fx" /></label>
    <button>Save snapshot</button>
   </form>
  </details>
 </details>
</template>
<style scoped>
.profit,article,input{padding:12px;border:1px solid #dce3ee;border-radius:12px;background:white;color:#18243a}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,220px),1fr));gap:12px;margin:12px 0}
summary,button{cursor:pointer;font-weight:600;color:#2459a5;padding:8px}
input{display:block;width:100%}article div{display:flex;justify-content:space-between}article{overflow-wrap:anywhere}
details.profit{padding:0 12px;border-radius:8px}summary,button{min-height:44px;display:flex;align-items:center;gap:8px}
summary::after{content:'+';margin-left:auto}details[open]>summary::after{content:'−'}summary:active{background:#edf4ff}
</style>
