<script setup lang="ts">
import { describeAnousithError } from "~/utils/anousith-error"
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
  error.value='';diagnostic.value=''
  parcels.value=undefined
  try{
    const rows=await $fetch<{id:string;trackingId:string}[]>('/api/anousith/requested',{query:{date},headers:{'X-Packdee-Workspace':workspace},retry:0})
    if(workspace===activeAccount.value?.id && date===day.value)parcels.value=rows
  }catch(e){if(workspace===activeAccount.value?.id){const problem=describeAnousithError(e);error.value=l(problem.text);diagnostic.value=problem.diagnostic}}
  finally{finishBusy()}
}
async function verify(){
  const workspace=activeAccount.value?.id
  if(!workspace||busy.value)return
  busy.value=true
  error.value='';diagnostic.value=''
  try{
    const data=await $fetch<{verified:boolean}>('/api/anousith/verification',{headers:{'X-Packdee-Workspace':workspace},retry:0})
    if(workspace===activeAccount.value?.id)verification.value=data.verified?'Verified':'Unverified'
  }catch(e){if(workspace===activeAccount.value?.id){const problem=describeAnousithError(e);verification.value='';error.value=l(problem.text);diagnostic.value=problem.diagnostic}}
  finally{finishBusy()}
}
const busy=ref(false)
let pendingWorkspaceCheck=false
function finishBusy(){
 busy.value=false
 if(pendingWorkspaceCheck){
  pendingWorkspaceCheck=false
  if(activeAccount.value?.id)void request('GET')
 }
}
const connected=computed(()=>connection.value?.state==='connected')
const diagnostic=ref('')
const shippingLabel=computed(()=>l({lo:'ຂົນສົ່ງ',th:'ขนส่ง',en:'Shipping'}))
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
    error.value=e.statusCode===429?l({lo:'Anousith ຈຳກັດ Request. ກະລຸນາລໍຖ້າ.',th:'Anousith จำกัดคำขอ กรุณารอ',en:'Anousith is limiting requests. Please wait.'}):code===422?l({lo:'ເບີໂທ ຫຼື ລະຫັດຜ່ານ Anousith ບໍ່ຖືກຕ້ອງ. ກະລຸນາກວດສອບກ່ອນລອງໃໝ່.',th:'เบอร์โทรหรือรหัสผ่าน Anousith ไม่ถูกต้อง กรุณาตรวจสอบอีกครั้ง',en:'Check your Anousith phone number and password before trying again.'}):e.statusCode===409?l({lo:'ມີບັນຊີອື່ນເຊື່ອມຢູ່. ກວດໃນ Manage connection.',th:'มีบัญชีอื่นเชื่อมอยู่ ตรวจในจัดการบัญชี',en:'A different account is connected. Check Manage connection.'}):l(describeAnousithError(e).text)
  } finally { disconnecting.value=false;finishBusy() }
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
  if(busy.value)pendingWorkspaceCheck=true
  else void request('GET')
})
</script>
<template>
 <main class="shipping" :aria-busy="busy">
  <nav class="shipping-nav">
   <NuxtLink :to="{path:'/settings/shipping',query:$route.query.from==='orders'?{from:'orders'}:{}}" aria-label="Shipping"><v-icon icon="mdi-arrow-left" size="22"/> {{shippingLabel}}</NuxtLink>
   <span class="shop-label">{{activeAccount?.name}}</span>
  </nav>
  <header class="identity">
   <div class="carrier-icon"><v-icon icon="mdi-truck-fast-outline" size="30"/></div>
   <div class="identity-copy">
    <h1>Anousith Express</h1>
    <span v-if="connection" class="connection-pill" :class="{online:connected}" role="status"><span class="dot"/>{{connected?l({lo:'ເຊື່ອມຕໍ່ແລ້ວ',th:'เชื่อมต่อแล้ว',en:'Connected'}):connection.state==='reconnect'?l({lo:'ຕ້ອງເຂົ້າໃໝ່',th:'ต้องเข้าสู่ระบบใหม่',en:'Reconnect required'}):l({lo:'ຍັງບໍ່ເຊື່ອມຕໍ່',th:'ยังไม่เชื่อมต่อ',en:'Not connected'})}}</span>
    <span v-else class="connection-pill">{{l({lo:'ບໍ່ຮູ້ສະຖານະ',th:'ไม่ทราบสถานะ',en:'Status unknown'})}}</span>
   </div>
  </header>
  <progress v-if="busy" aria-label="Loading"/>
  <div v-if="error" class="feedback" role="alert"><v-icon icon="mdi-alert-circle-outline" size="20"/><div>{{error}}<small v-if="diagnostic">{{diagnostic}}</small></div></div>

  <section v-if="!connection" class="panel status-panel" :data-status="failure===401?'signed-out':failure===403?'forbidden':'unavailable'">
   <a v-if="failure===401" href="/login" class="primary">{{l({lo:'ເຂົ້າ Packdee ໃໝ່',th:'เข้าสู่ระบบ Packdee ใหม่',en:'Sign in to Packdee again'})}}</a>
   <p v-else-if="failure===403">{{l({lo:'ບໍ່ມີສິດຈັດການຂົນສົ່ງ',th:'ไม่มีสิทธิ์จัดการขนส่ง',en:'Shipping access denied.'})}}</p>
   <template v-else>
    <h2>{{l({lo:'ກວດສະຖານະບໍ່ໄດ້',th:'ตรวจสอบสถานะไม่ได้',en:'Connection status unavailable'})}}</h2>
    <p>{{l({lo:'ບັນຊີເດີມອາດຍັງເຊື່ອມຕໍ່ຢູ່. ລອງກວດກ່ອນ Login ໃໝ່.',th:'บัญชีเดิมอาจยังเชื่อมต่ออยู่ ตรวจสอบก่อนเข้าสู่ระบบใหม่',en:'Your account may still be connected. Check before signing in again.'})}}</p>
    <button class="secondary" :disabled="busy" @click="request('GET')"><v-icon icon="mdi-refresh" size="20"/> {{l({lo:'ກວດສອບອີກຄັ້ງ',th:'ลองอีกครั้ง',en:'Check connection'})}}</button>
   </template>
  </section>

  <section v-if="manager&&!connected" class="panel login-panel">
   <component :is="connection?'div':'details'" class="login-content">
    <summary v-if="!connection" data-testid="open-anousith-login">{{loginLabel}} <v-icon icon="mdi-chevron-down" size="20"/></summary>
    <template v-else><h2>{{connection.state==='reconnect'?l({lo:'ເຂົ້າລະບົບໃໝ່',th:'เข้าสู่ระบบใหม่',en:'Reconnect account'}):l({lo:'ເຊື່ອມບັນຊີຂົນສົ່ງ',th:'เชื่อมบัญชีขนส่ง',en:'Connect your shipping account'})}}</h2>
      <p>{{l({lo:'ໃຊ້ເບີໂທ ແລະ ລະຫັດຜ່ານ Anousith ທີ່ໃຊ້ປົກກະຕິ.',th:'ใช้เบอร์โทรและรหัสผ่าน Anousith ที่ใช้อยู่',en:'Use your existing Anousith phone and password.'})}}</p></template>
    <form method="post" @submit.prevent="request('POST')">
     <div class="field"><label for="merchant-phone">{{l({lo:'ເບີໂທ',th:'เบอร์โทร',en:'Phone number'})}}</label>
     <div class="input-wrap"><v-icon icon="mdi-phone-outline" size="20"/><input id="merchant-phone" type="tel" inputmode="tel" v-model.trim="username" placeholder="20XXXXXXXX" maxlength="24" autocomplete="username" :disabled="busy" required></div></div>
     <div class="field"><label for="merchant-password">{{l({lo:'ລະຫັດຜ່ານ',th:'รหัสผ่าน',en:'Password'})}}</label>
     <div class="input-wrap secret"><v-icon icon="mdi-lock-outline" size="20"/><input ref="password" id="merchant-password" :type="reveal?'text':'password'" :placeholder="l({lo:'ປ້ອນລະຫັດຜ່ານ',th:'กรอกรหัสผ่าน',en:'Enter password'})" maxlength="512" autocomplete="current-password" :disabled="busy" required>
      <button type="button" :aria-label="toggleLabel" :aria-pressed="reveal" @click="reveal=!reveal"><v-icon :icon="reveal?'mdi-eye-off-outline':'mdi-eye-outline'" size="20"/></button>
     </div></div>
     <button class="primary" type="submit" :disabled="busy">{{busy?l({lo:'ກຳລັງເຊື່ອມ...',th:'กำลังเชื่อมต่อ...',en:'Connecting…'}):loginLabel}} <v-icon icon="mdi-arrow-right" size="20"/></button>
     <div class="privacy"><v-icon icon="mdi-shield-check-outline" size="18"/><span>{{l({lo:'ເຂົ້າຄັ້ງດຽວສຳລັບຮ້ານນີ້. ບໍ່ເກັບລະຫັດຜ່ານ.',th:'เข้าสู่ระบบครั้งเดียวต่อร้าน ไม่เก็บรหัสผ่าน',en:'Connect once per shop. Passwords are not stored.'})}}</span></div>
    </form>
   </component>
  </section>

  <section v-if="connected" class="panel connected-panel">
   <div class="account-row"><div class="account-icon"><v-icon icon="mdi-account-check-outline" size="24"/></div><div><h2>{{l({lo:'ບັນຊີຂົນສົ່ງ',th:'บัญชีขนส่ง',en:'Shipping account'})}}</h2><span>{{connection?.maskedAccount}}</span></div><v-icon icon="mdi-check-circle" size="23" color="success"/></div>
   <NuxtLink class="primary" to="/orders"><v-icon icon="mdi-package-variant-closed" size="22"/> {{l({lo:'ໄປສ້າງພັດສະດຸ',th:'ไปสร้างพัสดุ',en:'Create shipment'})}} <v-icon icon="mdi-chevron-right" size="20"/></NuxtLink>
   <div class="simple-flow"><span>{{l({lo:'Order',th:'ออเดอร์',en:'Order'})}}</span><v-icon icon="mdi-chevron-right"/><span>{{l({lo:'ກວດຂໍ້ມູນ',th:'ตรวจสอบ',en:'Review'})}}</span><v-icon icon="mdi-chevron-right"/><span>Sync</span></div>
  </section>

  <AnousithOriginSettings v-if="connected&&manager"/>
  <section v-if="connected&&manager" class="panel parcel-panel">
   <div class="section-heading"><div><h2>{{l({lo:'ຕິດຕາມພັດສະດຸ',th:'ติดตามพัสดุ',en:'Find parcels'})}}</h2><p>{{l({lo:'ລາຍການທີ່ສ້າງຕາມວັນທີ',th:'รายการสร้างตามวันที่',en:'Requested parcels by date'})}}</p></div><span v-if="parcels" class="count">{{parcels.length}}</span></div>
   <form class="lookup" @submit.prevent="requested">
    <label for="date" class="sr-only">{{l({lo:'ວັນທີ',th:'วันที่',en:'Date'})}}</label>
    <input id="date" type="date" v-model="day" :disabled="busy" required>
    <button class="secondary" :disabled="busy||!day"><v-icon icon="mdi-magnify" size="20"/> {{l({lo:'ຄົ້ນຫາ',th:'ค้นหา',en:'Search'})}}</button>
   </form>
   <p v-if="parcels?.length===0" class="empty" role="status">{{l({lo:'ບໍ່ພົບພັດສະດຸ',th:'ไม่มีพัสดุ',en:'No parcels for this date.'})}}</p>
   <ul v-if="parcels?.length"><li v-for="row in parcels" :key="row.id"><span>#{{row.id}}</span><b>{{row.trackingId||'—'}}</b></li></ul>
  </section>

  <section v-if="manager&&(connected||connection?.state==='reconnect')" class="panel manage-panel">
   <details><summary>{{l({lo:'ຈັດການບັນຊີ',th:'จัดการบัญชี',en:'Manage connection'})}} <v-icon icon="mdi-chevron-down" size="20"/></summary>
    <div class="manage-body">
     <p v-if="expires">{{l({lo:'Session ໝົດອາຍຸ',th:'เซสชันหมดอายุ',en:'Session expires'})}} · {{expires}}</p>
     <button v-if="connected" class="row-button" :disabled="busy" @click="verify"><v-icon icon="mdi-bank-check-outline" size="22"/>{{l({lo:'ກວດສອບບັນຊີ COD',th:'ตรวจสอบบัญชี COD',en:'Verify merchant account'})}}<span aria-live="polite">{{verification}}</span></button>
     <button v-if="!disconnecting" data-testid="disconnect-anousith" class="row-button danger" :disabled="busy" @click="disconnecting=true"><v-icon icon="mdi-link-off" size="22"/> {{l({lo:'ຕັດການເຊື່ອມຕໍ່',th:'ตัดการเชื่อมต่อ',en:'Disconnect account'})}}</button>
     <div v-else class="confirmation" role="alert">
      <p>{{l({lo:'ຕັດສະເພາະຮ້ານນີ້ບໍ? Order ແລະ Packdee ຍັງຢູ່.',th:'ตัดเฉพาะร้านนี้หรือไม่? ออเดอร์และบัญชี Packdee ยังคงอยู่',en:'Disconnect this shop only? Orders and Packdee stay intact.'})}}</p>
      <div class="confirm-actions"><button class="secondary" :disabled="busy" @click="disconnecting=false">{{l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'})}}</button><button class="danger-fill" :disabled="busy" @click="request('DELETE')">{{l({lo:'ຢືນຢັນ',th:'ยืนยัน',en:'Disconnect'})}}</button></div>
     </div>
    </div>
   </details>
  </section>
 </main>
</template>
<style scoped>
.shipping{display:grid;gap:12px;width:100%;max-width:540px;margin:auto;color:var(--color-text,#1b2e46);font:15px/1.6 "Noto Sans Lao","Noto Sans Thai",system-ui,sans-serif;padding-bottom:calc(12px + env(safe-area-inset-bottom));overflow-wrap:anywhere}
.shipping-nav{display:flex;align-items:center;justify-content:space-between;gap:12px;min-width:0}
.shipping-nav a{display:inline-flex;align-items:center;gap:8px;font-weight:650;color:#285da8;text-decoration:none;min-height:44px}
.shop-label{min-width:0;max-width:56%;white-space:nowrap;text-overflow:ellipsis;overflow:hidden;color:#5b6b7b;font-size:13px}
.identity{display:flex;align-items:center;gap:14px;padding:10px 2px 6px;min-width:0}
.identity-copy{min-width:0}
.carrier-icon,.account-icon{display:grid;place-items:center;flex:none;color:#2465c0;background:#e9f2ff;border-radius:14px;width:56px;height:56px}
.account-icon{width:42px;height:42px;border-radius:12px}
h1{margin:0;font-size:22px;font-weight:750;line-height:1.35}
h2{margin:0;font-size:17px;font-weight:700;line-height:1.45}
p{margin:0;color:#53677f;font-size:14px;line-height:1.65}
.connection-pill{display:inline-flex;align-items:center;gap:6px;margin-top:6px;font-size:12px;font-weight:650;color:#64748b;background:#edf1f5;padding:3px 8px;border-radius:7px}
.connection-pill.online{color:#176946;background:#e6f6eb}.dot{width:8px;height:8px;border-radius:50%;background:currentColor}
.panel{border:1px solid #dce4ec;border-radius:14px;background:white;min-width:0;padding:16px;display:grid;gap:14px}
.login-panel{padding:20px 16px}.login-content{display:grid;gap:8px}
.login-content>p{margin-bottom:12px}
form{display:grid;gap:16px;min-width:0;margin-top:8px}.field{display:grid;gap:6px;min-width:0}label{font-weight:650;font-size:14px}
button,a.primary,input{font:inherit;min-height:48px;border-radius:10px}
button,a.primary{display:inline-flex;align-items:center;justify-content:center;gap:8px;font-weight:650;text-decoration:none;cursor:pointer}
input{width:100%;min-width:0;padding:10px 12px;border:1px solid #aab9cb;color:#192e46;font-size:16px;background:#fff;outline:0}
input::placeholder{color:#677b93}
.input-wrap{display:flex;align-items:center;gap:0;padding-left:12px;border:1px solid #aab9cb;border-radius:10px;color:#647b94;background:#fff;min-width:0}
.input-wrap input{border:0;background:transparent;min-width:0;padding-inline:10px}
.input-wrap:focus-within{border-color:#2368c8;box-shadow:0 0 0 2px #ddebff}.input-wrap input:focus-visible{outline:0}
.secret button{width:48px;flex:none;color:#53677f}
.primary{width:100%;background:#2465bf;color:#fff;border:1px solid #2465bf;padding:11px 14px}
.primary .v-icon:last-child{margin-left:auto}.primary .v-icon:first-child:not(:last-child){margin-right:0}
.secondary{border:1px solid #bbd1ec;background:#f7faff;color:#20599e;padding:9px 12px}.privacy{display:flex;align-items:flex-start;gap:8px;color:#62748a;font-size:12px}.privacy .v-icon{flex:none}
.feedback{display:flex;gap:8px;color:#9b2030;background:#fff1f2;border:1px solid #f4c7cf;border-radius:12px;padding:12px;font-size:14px}.feedback small{display:block;font-size:12px;line-height:1.5;color:#80515a}
.account-row{display:grid;grid-template-columns:42px minmax(0,1fr) auto;align-items:center;gap:12px}.account-row span{color:#596b80;font-size:14px}
.simple-flow{display:flex;align-items:center;justify-content:center;flex-wrap:wrap;gap:6px;color:#576c82;font-size:12px}
.simple-flow .v-icon{font-size:16px;color:#8194ab}
.section-heading{display:flex;align-items:center;justify-content:space-between;gap:12px}.section-heading p{font-size:13px}.count{min-width:26px;padding:4px 6px;text-align:center;background:#f0f5fb;border-radius:7px;color:#335b91;font-weight:700}
.lookup{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:8px;margin:0}.lookup input{min-width:0}
ul{list-style:none;padding:0;margin:0;max-height:42dvh;overflow:auto}
li{display:flex;justify-content:space-between;gap:12px;padding:10px 0;border-top:1px solid #e6ebf1;font-size:13px}
.empty{padding:10px 0;text-align:center}
.manage-panel{padding:4px 16px}.manage-panel summary,.login-content summary{min-height:48px;display:flex;align-items:center;justify-content:space-between;gap:8px;cursor:pointer;list-style:none;color:#2c4b72;font-weight:650}
.manage-panel summary::-webkit-details-marker,.login-content summary::-webkit-details-marker{display:none}
.manage-body{display:grid;gap:6px;padding-bottom:12px}.row-button{justify-content:flex-start;gap:10px;padding:10px 0;color:#28588f;width:100%;border-top:1px solid #e8edf3;font-weight:600}
.row-button span{margin-left:auto;font-size:12px;color:#526981}.danger{color:#a92c38}.danger-fill{background:#b33240;color:white;padding:10px 14px}
.confirmation{display:grid;gap:10px;padding:12px;background:#fff3f4;border-radius:10px}.confirm-actions{display:flex;gap:8px}.confirm-actions button{flex:1}
.sr-only{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0,0,0,0)}
progress{width:100%;height:4px;accent-color:#2465bf}
:focus-visible{outline:2px solid #2368c8;outline-offset:2px}
button:disabled{opacity:.55;cursor:wait}button:active,a:active{filter:brightness(.96)}
@media(min-width:650px){.shipping{max-width:560px;gap:16px}.panel{padding:22px}.manage-panel{padding:4px 22px}.identity{padding:12px 0}}
@media(max-width:360px){.panel{padding:12px}.manage-panel{padding:4px 12px}.lookup{grid-template-columns:1fr}.shop-label{max-width:48%}}
</style>
