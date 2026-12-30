<script setup lang="ts">
definePageMeta({middleware:'auth'})
const {activeAccount,can}=useAuth()
const {l}=useLocale()
const endpoint='/api/anousith/session'
type Connection={maskedAccount?:string;state:'disconnected'|'connected'|'reconnect';expires?:string}
const {data:saved,error:statusError}=await useApi<Connection>('/anousith/session',{headers:{'X-Packdee-Workspace':activeAccount.value?.id || ''},retry:0})
function valid(value?:Connection|null){
  return value && ['connected','disconnected','reconnect'].includes(value.state) ? value : undefined
}
const connection=ref<Connection|undefined>(valid(saved.value))
const failure=ref(Number(statusError.value?.statusCode || statusError.value?.status || 0))
const manager=computed(()=>can('settings:update') && ![401,403].includes(failure.value))
const loginLabel=computed(()=>l({lo:'ເຂົ້າລະບົບ Anousith',th:'เข้าสู่ระบบ Anousith',en:'Login to Anousith'}))
const password=ref<HTMLInputElement>()
const username=ref('')
const reveal=ref(false)
const toggleLabel=computed(()=>reveal.value?l({lo:'ເຊື່ອງລະຫັດຜ່ານ',th:'ซ่อนรหัสผ่าน',en:'Hide password'}):l({lo:'ສະແດງລະຫັດຜ່ານ',th:'แสดงรหัสผ่าน',en:'Show password'}))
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
    const rows=await $fetch<{id:string;trackingId:string}[]>('/api/anousith/requested',{query:{date},headers:{'X-Packdee-Workspace':workspace},retry:0})
    if(workspace===activeAccount.value?.id && date===day.value)parcels.value=rows
  }catch{error.value='Requested parcels unavailable. Try again later.'}
  finally{busy.value=false}
}
async function verify(){
  const workspace=activeAccount.value?.id
  if(!workspace||busy.value)return
  busy.value=true
  try{
    const data=await $fetch<{verified:boolean}>('/api/anousith/verification',{headers:{'X-Packdee-Workspace':workspace},retry:0})
    if(workspace===activeAccount.value?.id)verification.value=data.verified?'Verified':'Unverified'
  }catch{verification.value='Verification unavailable'}
  finally{busy.value=false}
}
const busy=ref(false)
const connected=computed(()=>connection.value?.state==='connected')
const diagnostic=ref('')
const ordersLabel=computed(()=>l({lo:'ອໍເດີ',th:'ออเดอร์',en:'Orders'}))
const error=ref('')
const disconnecting=ref(false)
const expires=computed(()=>connection.value?.expires ? new Date(connection.value.expires).toLocaleString() : '')
let timer:ReturnType<typeof setTimeout>|undefined
async function request(method:'GET'|'POST'|'DELETE'){
  if(busy.value || !activeAccount.value || (method!=='GET' && !manager.value)) return
  const phone=username.value.replace(/[ ()-]/g,'')
  if(method==='POST' && (!/^\+?[0-9]{7,15}$/.test(phone) || !password.value?.value.trim())){
    error.value=l({lo:'ກະລຸນາກວດເບີໂທ ແລະ ລະຫັດຜ່ານ',th:'กรุณาตรวจสอบเบอร์โทรและรหัสผ่าน',en:'Enter a phone number with 7–15 digits and your password.'})
    return
  }
  diagnostic.value=''
  reveal.value=false
  busy.value=true
  error.value=''
  const workspace=activeAccount.value.id
  try {
    const body=method==='POST'?{workspace,username:phone,password:password.value?.value}:undefined
    if(password.value)password.value.value=''
    const result=await $fetch<Connection>(endpoint,{method,body,headers:{'X-Packdee-Workspace':workspace},retry:0})
    if(workspace!==activeAccount.value?.id)return
    verification.value=''
    connection.value=valid(result)
    failure.value=0
    username.value=''
    scheduleExpiry()
  } catch(e:any){
    if(workspace!==activeAccount.value?.id)return
    const code=Number(e.statusCode || e.response?.status || 0)
    if(method==='GET' || code===401 || code===403){
      failure.value=code
      connection.value=undefined
      return
    }
    if(method==='POST' && (!code || code>=500)){
      if(/^(login|packdee)_[a-z_]{1,24}$/.test(e.data?.code||''))diagnostic.value=e.data.code
      connection.value=undefined
      failure.value=code
      error.value=code===504
        ? l({lo:'ໝົດເວລາລໍຖ້າ. ກວດສະຖານະກ່ອນເຂົ້າລະບົບອີກຄັ້ງ.',th:'หมดเวลา กรุณาตรวจสอบสถานะก่อนเข้าสู่ระบบอีกครั้ง',en:'Login timed out. Check status before signing in again.'})
        : l({lo:'ບໍ່ສາມາດຢືນຢັນຜົນການເຂົ້າລະບົບ. ກະລຸນາກວດສະຖານະອີກຄັ້ງ.',th:'ยืนยันผลการเข้าสู่ระบบไม่ได้ กรุณาตรวจสอบสถานะอีกครั้ง',en:'Could not confirm login. Retry the status check first.'})
      return
    }
    error.value=e.statusCode===429?'Anousith has paused requests. Please wait before trying again.':code===422?l({lo:'ເບີໂທ ຫຼື ລະຫັດຜ່ານ Anousith ບໍ່ຖືກຕ້ອງ. ກະລຸນາກວດສອບກ່ອນລອງໃໝ່.',th:'เบอร์โทรหรือรหัสผ่าน Anousith ไม่ถูกต้อง กรุณาตรวจสอบอีกครั้ง',en:'Check your Anousith phone number and password before trying again.'}):e.statusCode===409?'A different merchant is connected. Disconnect it first.':e.statusCode===403?'Workspace access denied.':'Could not reach Anousith. Try again later.'
  } finally { busy.value=false;disconnecting.value=false }
}
function scheduleExpiry(){
  clearTimeout(timer)
  if(connection.value?.expires)timer=setTimeout(()=>request('GET'),Math.min(2147483647,Math.max(1000,Date.parse(connection.value.expires)-Date.now()+500)))
}
onMounted(scheduleExpiry)
onBeforeUnmount(()=>clearTimeout(timer))
watch(()=>activeAccount.value?.id,()=>{
  clearTimeout(timer)
  connection.value=undefined
  failure.value=0
  username.value=verification.value=error.value=diagnostic.value=''
  reveal.value=disconnecting.value=false
  if(password.value)password.value.value=''
  if(!busy.value)request('GET')
})
</script>
<template>
 <main class="shipping" :aria-busy="busy" :class="{wide:connected&&manager}">
  <nav><NuxtLink to="/orders"><v-icon icon="mdi-arrow-left" size="20"/> {{ordersLabel}}</NuxtLink><span>{{activeAccount?.name}}</span></nav>
  <header>
   <h1>Anousith Express</h1>
   <strong v-if="connection" :class="{online:connected}" role="status">{{connected?l({lo:'ເຊື່ອມຕໍ່ແລ້ວ',th:'เชื่อมต่อแล้ว',en:'Connected'}):connection.state==='reconnect'?l({lo:'ເຂົ້າລະບົບໃໝ່',th:'เข้าสู่ระบบใหม่',en:'Reconnect'}):l({lo:'ຍັງບໍ່ເຊື່ອມຕໍ່',th:'ยังไม่เชื่อมต่อ',en:'Disconnected'})}}</strong>
  </header>
  <progress v-if="busy" aria-label="Loading"/>
  <div v-if="error" role="alert">{{error}} <code>{{diagnostic}}</code></div>
  <section v-if="!connection" :data-status="failure===401?'signed-out':failure===403?'forbidden':'unavailable'">
   <a v-if="failure===401" href="/login">{{l({lo:'ເຂົ້າລະບົບ Packdee ໃໝ່',th:'เข้าสู่ระบบ Packdee ใหม่',en:'Sign in to Packdee again'})}}</a>
   <p v-else-if="failure===403">{{l({lo:'ບໍ່ມີສິດຈັດການຂົນສົ່ງ',th:'ไม่มีสิทธิ์จัดการขนส่ง',en:'Shipping access denied.'})}}</p>
   <template v-else>
    <p v-if="!error">{{l({lo:'ກວດສະຖານະບໍ່ໄດ້ ບັນຊີເດີມອາດຍັງເຊື່ອມຕໍ່ຢູ່',th:'ตรวจสอบไม่ได้ บัญชีเดิมอาจยังเชื่อมต่ออยู่',en:'Status unavailable. Your account may still be connected.'})}}</p>
    <button :disabled="busy" @click="request('GET')"><v-icon icon="mdi-refresh"/> {{l({lo:'ກວດສອບອີກຄັ້ງ',th:'ลองอีกครั้ง',en:'Retry status check'})}}</button>
   </template>
  </section>
  <section v-if="manager&&!connected">
   <component :is="connection?'div':'details'">
    <summary v-if="!connection" data-testid="open-anousith-login">{{loginLabel}}</summary>
    <form method="post" @submit.prevent="request('POST')">
     <label for="merchant-phone">{{l({lo:'ເບີໂທ Anousith',th:'เบอร์โทร Anousith',en:'Merchant phone'})}}</label>
     <input id="merchant-phone" type="tel" inputmode="tel" v-model.trim="username" maxlength="24" autocomplete="username" :disabled="busy" required>
     <label for="merchant-password">{{l({lo:'ລະຫັດຜ່ານ',th:'รหัสผ่าน',en:'Password'})}}</label>
     <div class="secret"><input ref="password" id="merchant-password" :type="reveal?'text':'password'" maxlength="512" autocomplete="current-password" :disabled="busy" required>
      <button type="button" :aria-label="toggleLabel" :aria-pressed="reveal" @click="reveal=!reveal"><v-icon :icon="reveal?'mdi-eye-off-outline':'mdi-eye-outline'"/></button>
     </div>
     <p>{{l({lo:'ເຊື່ອມຕໍ່ຄັ້ງດຽວສຳລັບຮ້ານນີ້. ບໍ່ເກັບລະຫັດຜ່ານ.',th:'เชื่อมต่อครั้งเดียวสำหรับร้านนี้ ไม่เก็บรหัสผ่าน',en:'Connect once for this shop. Packdee does not save your password.'})}}</p>
     <button class="primary" type="submit" :disabled="busy">{{loginLabel}}</button>
    </form>
   </component>
  </section>
  <section v-if="connected||connection?.state==='reconnect'">
   <h2><v-icon icon="mdi-store-outline"/> {{connection?.maskedAccount}}</h2>
   <p v-if="expires">{{l({lo:'ໝົດອາຍຸ',th:'หมดอายุ',en:'Expires'})}} · {{expires}}</p>
   <template v-if="connected">
    <button v-if="manager" :disabled="busy" @click="verify">{{l({lo:'ກວດສອບບັນຊີ',th:'ตรวจสอบบัญชี',en:'Verify merchant'})}} <span aria-live="polite">{{verification}}</span></button>
    <NuxtLink class="primary" to="/orders">{{l({lo:'ກຽມຝາກພັດສະດຸ',th:'เตรียมพัสดุ',en:'Prepare shipments'})}} <v-icon icon="mdi-arrow-right"/></NuxtLink>
    <p>{{l({lo:'ບັນທຶກຮ່າງໃນ Packdee ແລ້ວຈອງກັບ Anousith ເອງ',th:'บันทึกร่างใน Packdee แล้วจองกับ Anousith แยกต่างหาก',en:'Save a draft in Orders. Book separately with Anousith.'})}}</p>
   </template>
   <template v-if="manager">
    <button v-if="!disconnecting" data-testid="disconnect-anousith" class="danger" :disabled="busy" @click="disconnecting=true">{{l({lo:'ອອກຈາກລະບົບ Anousith',th:'ออกจากระบบ Anousith',en:'Disconnect Anousith'})}}</button>
    <div v-else role="alert">
     {{l({lo:'ຕັດການເຊື່ອມຕໍ່ສະເພາະຮ້ານນີ້ບໍ? ອໍເດີ ແລະ ບັນຊີ Packdee ຍັງຢູ່.',th:'ตัดการเชื่อมต่อร้านนี้เท่านั้น? ออเดอร์และบัญชี Packdee ยังคงอยู่',en:'Disconnect this shop only? Orders and your Packdee session stay intact.'})}}
     <button :disabled="busy" @click="disconnecting=false">{{l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'})}}</button>
     <button class="danger" :disabled="busy" @click="request('DELETE')">{{l({lo:'ຢືນຢັນການອອກ',th:'ยืนยัน',en:'Confirm disconnect'})}}</button>
    </div>
   </template>
  </section>
  <section v-if="connected&&manager">
   <h2>{{l({lo:'ພັດສະດຸທີ່ຮ້ອງຂໍ',th:'รายการที่ร้องขอ',en:'Requested parcels'})}} <span v-if="parcels">({{parcels.length}})</span></h2>
   <form class="lookup" @submit.prevent="requested">
    <label for="date">{{l({lo:'ວັນທີ · ວຽງຈັນ',th:'วันที่ · เวียงจันทน์',en:'Date · Vientiane'})}}</label>
    <input id="date" type="date" v-model="day" :disabled="busy" required>
    <button class="primary" :disabled="busy||!day">{{l({lo:'ຄົ້ນຫາ',th:'ค้นหา',en:'Search'})}}</button>
   </form>
   <p v-if="parcels?.length===0" role="status">{{l({lo:'ບໍ່ພົບພັດສະດຸ',th:'ไม่มีพัสดุ',en:'No parcels for this date.'})}}</p>
   <ul v-if="parcels?.length"><li v-for="row in parcels" :key="row.id">#{{row.id}} <b>{{row.trackingId||'—'}}</b></li></ul>
  </section>
 </main>
</template>
<style scoped>
.shipping{display:grid;gap:12px;max-width:480px;margin:auto;align-items:start;font:15px/1.65 "Noto Sans Lao","Noto Sans Thai",system-ui,sans-serif;color:#233952;overflow-wrap:anywhere;grid-template-columns:minmax(0,1fr);padding-bottom:calc(16px + env(safe-area-inset-bottom))}
nav,header,li{display:flex;justify-content:space-between;align-items:center;flex-wrap:wrap;gap:8px}
nav,header,progress,[role=alert]{grid-column:1/-1}
progress{width:100%;height:4px;accent-color:#1762c4}
h1{font-size:21px}h2{font-size:17px}p,nav span,strong{color:#52647a;font-size:14px}.online{color:#137152}
section,form{display:grid;gap:12px;min-width:0;grid-template-columns:minmax(0,1fr)}
section{background:white;padding:18px;border-block:1px solid #dbe5ed}
label{font-weight:600}
input,button,a,summary{min-height:46px;border-radius:8px}
input{width:100%;min-width:0;padding:8px 12px;border:1px solid #9baec3;font-size:16px}
button,a,summary{color:#145baa;font-weight:600;cursor:pointer;text-decoration:none}
button,a{display:inline-flex;align-items:center;justify-content:center;gap:8px;padding:6px}
.primary{background:#1762c4;color:white;padding-inline:16px}
.secret{position:relative}.secret button{position:absolute;right:0;width:48px}.secret input{padding-right:52px}
.lookup{grid-template-columns:minmax(0,1fr) auto}.lookup label{grid-column:1/-1}
.danger,[role=alert]{color:#ae2735}[role=alert]{padding:12px;background:#fff4f3}
li,.danger{border-top:1px solid #e0e9ef;padding-block:12px}ul{max-height:48dvh;overflow:auto}
:focus-visible{outline:3px solid #2874ca;outline-offset:2px}
button:disabled{opacity:.6;cursor:wait}button:active,a:active{filter:brightness(.93)}
@media(min-width:880px){.wide{max-width:850px;grid-template-columns:repeat(2,minmax(0,1fr))}section{padding:24px;border:1px solid #dbe5ed;border-radius:12px}}
@media(prefers-reduced-motion:no-preference){button,a{transition:filter .12s}}
</style>
