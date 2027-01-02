<script setup lang="ts">
import { validOrderPhone } from "~/utils/order-phone"
definePageMeta({layout:false})
useHead({title:'ຢືນຢັນອໍເດີ | Packdee',meta:[{name:'referrer',content:'no-referrer'},{name:'robots',content:'noindex'}]})
interface Offer {name:string; currency:string; options:{Color:string;Size:string;Quantity:number;Price:number}[]}
const offer = ref<Offer>()
const index = ref(0)
const selected = computed(()=>offer.value?.options[index.value])
const form = reactive({name:'',phone:'',address:'',quantity:1})
const busy = ref(false)
const message = ref('ກຳລັງໂຫຼດ…')
const valid = computed(()=>!!selected.value && Number.isInteger(form.quantity) && form.quantity>=1 && form.quantity<=Math.min(100,selected.value.Quantity) && !!form.name.trim() && validOrderPhone(form.phone,undefined) && !!form.address.trim())
watch(index,()=>{if(selected.value && form.quantity>selected.value.Quantity)form.quantity=selected.value.Quantity})
const statusLink = ref('')
const statusMode=ref(false)
const trackingToken=ref('')
const trackingStatus=ref('')
let generation=0, statusGeneration=0
const statusLabels:Record<string,string>={pending:'ລໍຢືນຢັນ',confirmed:'ຢືນຢັນແລ້ວ',shipping:'ກຳລັງຈັດສົ່ງ',delivered:'ສົ່ງສຳເລັດ',returned:'ຕີກັບ',cancelled:'ຍົກເລີກ'}
async function refreshStatus(){
 const seq=++statusGeneration, token=trackingToken.value
 trackingStatus.value='ກຳລັງກວດສະຖານະ…'
 try {const state=await $fetch<string>('/api/status/'+token,{retry:0});if(seq===statusGeneration&&statusMode.value&&token===trackingToken.value)trackingStatus.value=statusLabels[state]||'ສະຖານະຍັງບໍ່ທັນຊັດເຈນ'}
 catch {if(seq===statusGeneration&&statusMode.value&&token===trackingToken.value)trackingStatus.value='ກວດສະຖານະບໍ່ສຳເລັດ. ລອງໃໝ່.'}
}
function completed(token:string){statusLink.value='/checkout#status='+token;message.value='ຢືນຢັນອໍເດີສຳເລັດ'}
let endpoint = ''
async function load(){
  const seq=++generation;statusGeneration++;busy.value=false
  const token = location.hash.slice(1)
  if(token.startsWith('status=')&&/^[a-f0-9-]{36}$/.test(token.slice(7))){statusMode.value=true;trackingToken.value=token.slice(7);offer.value=undefined;statusLink.value='';message.value='';await refreshStatus();return}
  statusMode.value=false;statusLink.value='';offer.value=undefined;index.value=0;form.quantity=1;form.name='';form.phone='';form.address='';message.value='ກຳລັງໂຫຼດ…'
  if (!/^[a-f0-9-]{36}$/.test(token)) { message.value='ລິ້ງບໍ່ຖືກຕ້ອງ. ຂໍລິ້ງໃໝ່ຈາກຮ້ານ.'; return }
  endpoint='/api/checkout/'+token
  try {
    const result=await $fetch<Offer|{status:string}>(endpoint,{retry:0})
    if(seq!==generation)return
    if('status' in result){completed(result.status);return}
    offer.value=result
    message.value=selected.value?'':'ສິນຄ້າໝົດແລ້ວ. ກະລຸນາຕິດຕໍ່ຮ້ານ.'
  } catch { if(seq===generation)message.value='ລິ້ງນີ້ໃຊ້ບໍ່ໄດ້. ກະລຸນາຂໍລິ້ງໃໝ່ຈາກຮ້ານ.' }
}
onMounted(()=>{void load();window.addEventListener('hashchange',load)})
onBeforeUnmount(()=>{generation++;statusGeneration++;window.removeEventListener('hashchange',load)})
async function confirm(){
  if (busy.value || !valid.value || !selected.value || !offer.value) return
  busy.value=true
  const seq=generation
  const {Color,Size,Price}=selected.value
  try {
    const result=await $fetch<{status:string}>(endpoint,{method:'POST',retry:0,body:{...form,Color,Size,Price,currency:offer.value.currency,confirmed:true}})
    if(seq===generation)completed(result.status)
  } catch { if(seq===generation)message.value='ຍັງຢືນຢັນອໍເດີບໍ່ໄດ້. ລອງຄືນດ້ວຍຂໍ້ມູນເດີມ ຫຼື ຕິດຕໍ່ຮ້ານ.' }
  finally {if(seq===generation)busy.value=false}
}
</script>
<template>
 <main class="checkout">
  <header><strong>Packdee</strong><span>ຢືນຢັນອໍເດີ</span></header>
  <h1>{{ statusMode?'ຕິດຕາມອໍເດີ':offer?.name || 'ສັ່ງຊື້ສິນຄ້າ' }}</h1>
  <p v-if="message" role="status">{{ message }}</p>
  <div v-if="statusMode" class="order-total"><span>ສະຖານະອໍເດີ</span><strong role="status">{{trackingStatus}}</strong><button @click="refreshStatus">ອັບເດດສະຖານະ</button></div>
  <a v-else-if="statusLink" :href="statusLink">ຕິດຕາມອໍເດີ</a>
  <form v-else-if="offer && selected" @submit.prevent="confirm">
   <label>ແບບສິນຄ້າ<select v-model="index"><option v-for="(o,i) in offer.options" :key="i" :value="i">{{ [o.Color,o.Size].filter(x=>x && x!=='-').join(' · ') || 'ມາດຕະຖານ' }}</option></select></label>
   <label>ຈຳນວນ <small>ມີ {{Math.min(100,selected.Quantity)}} ອັນ</small><NumericInput required  min="1" :max="Math.min(100,selected.Quantity)" v-model.number="form.quantity"/></label>
   <label>ຊື່ຜູ້ຮັບ<input required maxlength="255" autocomplete="name" v-model.trim="form.name"></label>
   <label>ເບີໂທ<input required type="tel" maxlength="50" autocomplete="tel" v-model.trim="form.phone"></label>
   <label>ທີ່ຢູ່ຈັດສົ່ງ<textarea required maxlength="1000" autocomplete="street-address" v-model.trim="form.address"></textarea></label>
   <div class="order-total"><span>ຍອດສິນຄ້າ · COD</span><strong>{{ Number.isInteger(form.quantity)&&form.quantity>=1&&form.quantity<=Math.min(100,selected.Quantity)?(selected.Price*form.quantity).toLocaleString():'—' }} {{ offer.currency }}</strong><small>ຍັງບໍ່ລວມຄ່າຂົນສົ່ງຈາກຂົນສົ່ງ. ຮ້ານຈະແຈ້ງລາຍລະອຽດ.</small></div>
   <button :disabled="busy || !valid" type="submit">{{busy?'ກຳລັງຢືນຢັນ…':'ຢືນຢັນອໍເດີ'}}</button>
  </form>
 </main>
</template>
<style scoped>
.checkout{margin:16px auto;padding:20px;width:min(100%,440px);box-sizing:border-box;background:var(--color-surface);color:var(--color-text);font-family:var(--font-family);overflow-wrap:anywhere}
header{display:flex;justify-content:space-between;align-items:center;gap:12px;margin-bottom:20px;color:var(--color-text-secondary);font-size:14px}
header strong{font-size:22px;color:var(--color-primary)}
h1{font-size:22px;line-height:1.5;margin-bottom:12px}
label{display:grid;gap:6px;font-size:16px}
.order-total{display:grid;gap:4px;border-top:1px solid var(--color-border-subtle);padding-top:16px}
.order-total strong{font-size:24px;font-variant-numeric:tabular-nums}
.order-total small{font-size:14px;line-height:1.65;color:var(--color-text-secondary)}
button:disabled{opacity:.5;cursor:not-allowed}
form{display:grid;gap:14px;margin-top:18px}
input,textarea,select,button,a{display:block;width:100%;padding:12px;box-sizing:border-box;min-height:48px;border:1px solid var(--color-border-subtle);border-radius:10px;font-size:16px}
button,a{background:var(--color-primary);color:var(--color-text-on-primary);text-align:center}
</style>
