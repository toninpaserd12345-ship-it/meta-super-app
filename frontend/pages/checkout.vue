<script setup lang="ts">
definePageMeta({layout:false})
useHead({title:'Confirm order',meta:[{name:'referrer',content:'no-referrer'},{name:'robots',content:'noindex'}]})
interface Offer {name:string; currency:string; options:{Color:string;Size:string;Quantity:number;Price:number}[]}
const offer = ref<Offer>()
const index = ref(0)
const selected = computed(()=>offer.value?.options[index.value])
const form = reactive({name:'',phone:'',address:'',quantity:1})
const busy = ref(false)
const message = ref('Loading…')
const statusLink = ref('')
let endpoint = ''
onMounted(async()=>{
  const token = location.hash.slice(1)
  if (!/^[a-f0-9-]{36}$/.test(token)) { message.value='Invalid link'; return }
  endpoint='/api/checkout/'+token
  try {
    offer.value=await $fetch<Offer>(endpoint,{retry:0})
    message.value=selected.value?'':'Out of stock'
  } catch { message.value='This offer is unavailable. Please ask the shop for a new link.' }
})
async function confirm(){
  if (busy.value || !selected.value || !offer.value) return
  busy.value=true
  const {Color,Size,Price}=selected.value
  try {
    const result=await $fetch<{status:string}>(endpoint,{method:'POST',retry:0,body:{...form,Color,Size,Price,currency:offer.value.currency,confirmed:true}})
    statusLink.value='/api/status/'+result.status
    message.value='Order confirmed'
  } catch { message.value='Could not verify your order. Retry with the same details or contact the shop.' }
  finally {busy.value=false}
}
</script>
<template>
 <main class="checkout">
  <h1>{{ offer?.name || 'Order' }}</h1>
  <p role="status">{{ message }}</p>
  <a v-if="statusLink" :href="statusLink">Track order</a>
  <form v-else-if="offer && selected" @submit.prevent="confirm">
   <label>Option<select v-model="index"><option v-for="(o,i) in offer.options" :key="i" :value="i">{{ [o.Color,o.Size].filter(x=>x && x!=='-').join(' · ') || 'Standard' }}</option></select></label>
   <label>Quantity<input required type="number" min="1" :max="Math.min(100,selected.Quantity)" v-model.number="form.quantity"></label>
   <label>Recipient<input required maxlength="255" autocomplete="name" v-model.trim="form.name"></label>
   <label>Phone<input required type="tel" maxlength="50" autocomplete="tel" v-model.trim="form.phone"></label>
   <label>Delivery address<textarea required maxlength="1000" autocomplete="street-address" v-model.trim="form.address"></textarea></label>
   <strong>Cash on delivery · {{ (selected.Price*form.quantity).toLocaleString() }} {{ offer.currency }}</strong>
   <button :disabled="busy" type="submit">Confirm order</button>
  </form>
 </main>
</template>
<style scoped>
.checkout{margin:24px auto;padding:20px;width:min(100%,440px);background:#fff;color:#18243a;border-radius:16px;overflow-wrap:anywhere}
form{display:grid;gap:14px;margin-top:18px}
input,textarea,select,button,a{display:block;width:100%;padding:12px;border:1px solid #dce3ee;border-radius:10px;font-size:16px}
button,a{background:#2459a5;color:white;text-align:center}
</style>
