<script setup lang="ts">
definePageMeta({middleware:'auth'})
const {activeAccount,can}=useAuth()
const {l}=useLocale()
const endpoint='/api/proxy/api/v1/anousith'
type Connection={state:'disconnected'|'connected'|'reconnect';expires?:string}
const {data:saved}=await useApi<Connection>('/proxy/api/v1/anousith',{headers:{'X-Packdee-Workspace':activeAccount.value?.id || ''},retry:0})
const connection=ref<Connection|undefined>(saved.value || undefined)
const password=ref<HTMLInputElement>()
const username=ref('')
const verification=ref('')
const day=ref(new Intl.DateTimeFormat('sv-SE',{timeZone:'Asia/Vientiane',year:'numeric',month:'2-digit',day:'2-digit'}).format(new Date()))
const parcels=ref<{id:string;trackingId:string}[]>()
watch([day,()=>activeAccount.value?.id,connection],()=>{parcels.value=undefined})
async function requested(){
  const workspace=activeAccount.value?.id
  const date=day.value
  if(!workspace||busy.value||!date)return
  busy.value=true
  error.value=''
  parcels.value=undefined
  try{
    const rows=await $fetch<{id:string;trackingId:string}[]>(endpoint+'/requested',{query:{date},headers:{'X-Packdee-Workspace':workspace},retry:0})
    if(workspace===activeAccount.value?.id && date===day.value)parcels.value=rows
  }catch{error.value='Requested parcels unavailable. Try again later.'}
  finally{busy.value=false}
}
async function verify(){
  const workspace=activeAccount.value?.id
  if(!workspace||busy.value)return
  busy.value=true
  try{
    const data=await $fetch<{verified:boolean}>(endpoint+'/verification',{headers:{'X-Packdee-Workspace':workspace},retry:0})
    if(workspace===activeAccount.value?.id)verification.value=data.verified?'Verified':'Unverified'
  }catch{verification.value='Verification unavailable'}
  finally{busy.value=false}
}
const busy=ref(false)
const error=ref('')
const disconnecting=ref(false)
const expires=computed(()=>connection.value?.expires ? new Date(connection.value.expires).toLocaleString() : '')
let timer:ReturnType<typeof setTimeout>|undefined
async function request(method:'GET'|'POST'|'DELETE'){
  if(busy.value || !activeAccount.value) return
  busy.value=true
  error.value=''
  try {
    const workspace=activeAccount.value.id
    const body=method==='POST'?{workspace,username:username.value,password:password.value?.value}:undefined
    if(password.value)password.value.value=''
    const result=await $fetch<Connection>(endpoint,{method,body,headers:{'X-Packdee-Workspace':workspace},retry:0})
    if(workspace!==activeAccount.value?.id)return
    verification.value=''
    connection.value=result
    username.value=''
    scheduleExpiry()
  } catch(e:any){
    error.value=e.statusCode===429?'Anousith has paused requests. Please wait before trying again.':e.statusCode===422?'Login failed. Check your merchant details.':e.statusCode===409?'A different merchant is connected. Disconnect it first.':e.statusCode===403?'Workspace access denied.':'Could not reach Anousith. Try again later.'
  } finally { busy.value=false;disconnecting.value=false }
}
function scheduleExpiry(){
  clearTimeout(timer)
  if(connection.value?.expires)timer=setTimeout(()=>request('GET'),Math.min(2147483647,Math.max(1000,Date.parse(connection.value.expires)-Date.now()+500)))
}
onMounted(scheduleExpiry)
onBeforeUnmount(()=>clearTimeout(timer))
</script>
<template>
 <div class="merchant">
  <header><v-icon icon="mdi-truck-outline" size="24"/><div><h2>Anousith Express</h2><p>{{ activeAccount?.name }}</p></div></header>
  <div v-if="connection" class="state" :class="{ready:connection.state==='connected'}" role="status">
   <strong>{{ connection.state==='connected'?l({lo:'ເຊື່ອມຕໍ່ແລ້ວ',th:'เชื่อมต่อแล้ว',en:'Connected'}):connection.state==='reconnect'?'Reconnect required':l({lo:'ຍັງບໍ່ເຊື່ອມຕໍ່',th:'ยังไม่ได้เชื่อมต่อ',en:'Disconnected'}) }}</strong>
   <span v-if="expires">Provider session expires {{ expires }}</span>
  </div>
  <p role="alert" v-if="error">{{ error }}</p>
  <v-btn v-if="!connection && !busy" @click="request('GET')">Retry</v-btn>
  <p v-if="connection?.state==='connected'">This workspace shares one encrypted merchant session. Tracking uses the saved connection.</p>
  <template v-if="connection && can('settings:update')">
  <v-btn v-if="connection.state==='connected'" variant="tonal" :disabled="busy" @click="verify">Merchant verification · {{verification || 'Check'}}</v-btn>
  <section v-if="connection.state==='connected'" class="my-4">
    <v-text-field v-model="day" type="date" label="Requested parcels · Vientiane date" hide-details variant="outlined"/>
    <v-btn variant="text" color="primary" :disabled="busy||!day" @click="requested">Check requested parcels</v-btn>
    <p v-if="parcels?.length===0">No requested parcels for this date.</p>
    <p v-for="row in parcels" :key="row.id">#{{row.id}} · {{row.trackingId || 'Tracking pending'}}</p>
  </section>
  <form v-if="connection.state!=='connected'" method="post" @submit.prevent="request('POST')">
   <label>{{ l({lo:'ຊື່ຜູ້ໃຊ້ ຫຼື ເບີໂທ',th:'ชื่อผู้ใช้หรือเบอร์โทร',en:'Merchant username or phone'}) }}
    <input v-model.trim="username" autocomplete="username" maxlength="160" required>
   </label>
   <label>{{ l({lo:'ລະຫັດຜ່ານ',th:'รหัสผ่าน',en:'Password'}) }}
    <input ref="password" type="password" autocomplete="current-password" maxlength="512" required>
   </label>
   <p>{{ l({lo:'ເຂົ້າລະບົບຄັ້ງດຽວສຳລັບຮ້ານນີ້. ບໍ່ເກັບລະຫັດຜ່ານ.',th:'เข้าสู่ระบบครั้งเดียวสำหรับร้านนี้ ระบบไม่เก็บรหัสผ่าน',en:'Sign in once for this workspace. Your password is never stored.'}) }}</p>
   <v-btn color="primary" type="submit" :loading="busy">{{ connection.state==='disconnected'?l({lo:'ເຊື່ອມຕໍ່ Anousith',th:'เชื่อมต่อ Anousith',en:'Connect Anousith'}):'Reconnect Anousith' }}</v-btn>
  </form>
   <template v-if="connection.state!=='disconnected'">
    <v-btn v-if="!disconnecting" variant="text" :disabled="busy" @click="disconnecting=true">Disconnect</v-btn>
    <div v-else>
     <p>Remove this workspace’s saved token? Existing shipments will stay on their orders.</p>
     <v-btn color="error" :disabled="busy" @click="request('DELETE')">Remove token</v-btn>
     <v-btn variant="text" @click="disconnecting=false">Cancel</v-btn>
    </div>
   </template>
  </template>
  <p>{{ l({lo:'ຈອງຂົນສົ່ງກັບ Anousith ກ່ອນ ແລ້ວໃສ່ເລກພັດສະດຸໃນອໍເດີ.',th:'จองกับ Anousith แล้วเพิ่มเลขพัสดุในออเดอร์',en:'Book with Anousith first. Add the tracking number in Orders.'}) }}</p>
  <NuxtLink to="/orders">{{l({lo:'ເບິ່ງອໍເດີ',th:'เปิดออเดอร์',en:'Open orders'})}} <v-icon icon="mdi-chevron-right"/></NuxtLink>
 </div>
</template>
<style scoped>
.merchant,form{display:grid;gap:16px;min-width:0}
.merchant{max-width:480px;margin:0 auto;padding:8px;color:#18243a;font:15px/1.6 "Noto Sans Lao","Noto Sans Thai",system-ui,sans-serif}
header,.state,a{display:flex;align-items:center;gap:12px}
header :deep(.v-icon),a{color:#2459a5}
h2{font-size:20px;line-height:1.4}
.state{border-block:1px solid #e1e7ef;min-height:48px;color:#52627b;flex-wrap:wrap}
.state::before{content:"";height:8px;width:8px;border-radius:50%;background:currentColor}
.state.ready{color:#107250}
label{font-weight:600}
input{display:block;margin-top:8px;width:100%;font-size:16px;font-weight:400;border:1px solid #cbd5e2;border-radius:8px;padding:10px 12px}
input:focus-visible{outline:2px solid #2459a5;outline-offset:1px}
p{font-size:14px;color:#52627b}
[role=alert]{color:#a32536}
a,.merchant :deep(.v-btn){min-height:44px;text-transform:none;letter-spacing:normal;font-weight:600}
a{justify-content:space-between;text-decoration:none;border-top:1px solid #e1e7ef}
a:active{background:#edf4ff}
@media(prefers-reduced-motion:no-preference){a,input{transition:background-color .14s,border-color .14s}}
@media(prefers-reduced-motion:reduce){.merchant *{transition:none!important}}
</style>
