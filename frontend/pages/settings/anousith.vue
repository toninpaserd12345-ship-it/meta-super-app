<script setup lang="ts">
definePageMeta({middleware:'auth'})
const {activeAccount,can}=useAuth()
const {l}=useLocale()
const endpoint='/api/proxy/api/v1/anousith'
type Connection={maskedAccount?:string;state:'disconnected'|'connected'|'reconnect';expires?:string}
const {data:saved,error:statusError}=await useApi<Connection>('/proxy/api/v1/anousith',{headers:{'X-Packdee-Workspace':activeAccount.value?.id || ''},retry:0})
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
  if(busy.value || !activeAccount.value || (method!=='GET' && !manager.value)) return
  const phone=username.value.replace(/[ ()-]/g,'')
  if(method==='POST' && (!/^\+?[0-9]{7,15}$/.test(phone) || !password.value?.value.trim())){
    error.value=l({lo:'ກະລຸນາກວດເບີໂທ ແລະ ລະຫັດຜ່ານ',th:'กรุณาตรวจสอบเบอร์โทรและรหัสผ่าน',en:'Enter a phone number with 7–15 digits and your password.'})
    return
  }
  reveal.value=false
  busy.value=true
  error.value=''
  try {
    const workspace=activeAccount.value.id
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
    const code=Number(e.statusCode || e.response?.status || 0)
    if(method==='GET' || code===401 || code===403){
      failure.value=code
      connection.value=undefined
      return
    }
    if(method==='POST' && (!code || code>=500)){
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
</script>
<template>
 <div class="merchant" :class="{online:connection?.state==='connected'}">
  <NuxtLink to="/orders" class="back"><v-icon icon="mdi-arrow-left" size="20"/>{{l({lo:'ອໍເດີ',th:'ออเดอร์',en:'Orders'})}}</NuxtLink>
  <section class="account">
  <header><v-icon icon="mdi-truck-outline" size="24"/><div><h2>Anousith Express</h2><p>{{ activeAccount?.name }}</p></div></header>
  <div v-if="connection" class="state" :class="{ready:connection.state==='connected'}" role="status">
   <strong>{{ connection.state==='connected'?l({lo:'ເຊື່ອມຕໍ່ແລ້ວ',th:'เชื่อมต่อแล้ว',en:'Connected'}):connection.state==='reconnect'?l({lo:'ເຊື່ອມຕໍ່ໃໝ່',th:'เชื่อมต่อใหม่',en:'Reconnect required'}):l({lo:'ຍັງບໍ່ເຊື່ອມຕໍ່',th:'ยังไม่ได้เชื่อมต่อ',en:'Disconnected'}) }}</strong>
   <span v-if="connection.maskedAccount">Anousith · {{connection.maskedAccount}}</span>
   <span v-if="expires">{{l({lo:'ໝົດອາຍຸ',th:'หมดอายุ',en:'Session expires'})}} {{ expires }}</span>
  </div>
  <p role="alert" v-if="error">{{ error }}</p>
  <div v-if="!connection" role="alert" :data-status="failure===401?'signed-out':failure===403?'forbidden':'unavailable'">
   <p v-if="failure===401">{{l({lo:'ເຊດຊັນ Packdee ໝົດອາຍຸ. ກະລຸນາເຂົ້າລະບົບໃໝ່',th:'กรุณาเข้าสู่ระบบ Packdee อีกครั้ง',en:'Your Packdee session expired. Sign in again.'})}}</p>
   <p v-else-if="failure===403">{{l({lo:'ທ່ານບໍ່ມີສິດຈັດການຂົນສົ່ງ',th:'ไม่มีสิทธิ์จัดการขนส่ง',en:'Shipping access denied for this workspace.'})}}</p>
   <p v-else>{{l({lo:'ບໍ່ສາມາດກວດສະຖານະ Anousith ໄດ້ໃນຕອນນີ້. ການເຊື່ອມຕໍ່ເດີມອາດຍັງໃຊ້ໄດ້.',th:'ตรวจสอบสถานะ Anousith ไม่ได้ การเชื่อมต่อเดิมอาจยังใช้งานได้',en:'Connection status unavailable. Your existing Anousith session may still be active.'})}}</p>
   <a v-if="failure===401" href="/login">Packdee Login</a>
   <v-btn v-else-if="failure!==403" variant="text" :loading="busy" @click="request('GET')">{{l({lo:'ກວດສອບອີກຄັ້ງ',th:'ลองอีกครั้ง',en:'Retry'})}}</v-btn>
  </div>
  <p v-if="connection?.state==='connected'">{{l({lo:'ຮ້ານນີ້ໃຊ້ບັນຊີນີ້ເພື່ອກວດສາຂາ ແລະ ຕິດຕາມພັດສະດຸ.',th:'ร้านนี้ใช้บัญชีนี้ค้นหาสาขาและติดตามพัสดุ',en:'This shop uses this account for branch search and tracking.'})}}</p>
  <template v-if="manager">
  <v-btn v-if="connection?.state==='connected'" variant="tonal" :disabled="busy" @click="verify">{{l({lo:'ກວດສອບບັນຊີ',th:'ตรวจสอบบัญชี',en:'Check merchant'})}} <span aria-live="polite">{{verification?' · '+verification:''}}</span></v-btn>
  <component :is="connection?'div':'details'" v-if="connection?.state!=='connected'">
   <summary v-if="!connection" data-testid="open-anousith-login">{{loginLabel}}</summary>
   <form method="post" @submit.prevent="request('POST')">
   <label for="merchant-phone">{{ l({lo:'ເບີໂທ Anousith',th:'เบอร์โทร Anousith',en:'Anousith phone number'}) }}
    <input id="merchant-phone" v-model.trim="username" type="tel" inputmode="tel" autocomplete="username" maxlength="24" :disabled="busy" required>
   </label>
   <div>
    <label for="merchant-password">{{ l({lo:'ລະຫັດຜ່ານ',th:'รหัสผ่าน',en:'Password'}) }}</label>
    <div class="secret">
     <input id="merchant-password" ref="password" :type="reveal?'text':'password'" autocomplete="current-password" maxlength="512" :disabled="busy" required>
     <button type="button" :aria-label="toggleLabel" aria-controls="merchant-password" :disabled="busy" @click="reveal=!reveal"><v-icon :icon="reveal?'mdi-eye-off-outline':'mdi-eye-outline'" aria-hidden="true"/></button>
    </div>
   </div>
   <p>{{ l({lo:'ເຂົ້າລະບົບຄັ້ງດຽວສຳລັບຮ້ານນີ້. ບໍ່ເກັບລະຫັດຜ່ານ.',th:'เข้าสู่ระบบครั้งเดียวสำหรับร้านนี้ ระบบไม่เก็บรหัสผ่าน',en:'Sign in once for this workspace. Your password is never stored.'}) }}</p>
   <v-btn color="primary" type="submit" :disabled="busy" :loading="busy">{{ connection?.state==='reconnect'?l({lo:'ເຊື່ອມຕໍ່ໃໝ່',th:'เชื่อมต่อใหม่',en:'Reconnect Anousith'}):loginLabel }}</v-btn>
  </form>
  </component>
   <template v-if="connection && connection.state!=='disconnected'">
    <v-btn v-if="!disconnecting" color="error" data-testid="disconnect-anousith" variant="text" :disabled="busy" @click="disconnecting=true">{{l({lo:'ອອກຈາກລະບົບ Anousith',th:'ออกจากระบบ Anousith',en:'Disconnect Anousith'})}}</v-btn>
    <div v-else class="confirm" role="alert">
     <p>{{l({lo:'ລຶບການເຊື່ອມຕໍ່ Anousith ສະເພາະຮ້ານນີ້ບໍ? ທ່ານຈະຍັງໃຊ້ Packdee ໄດ້ ແລະ ຂໍ້ມູນການຈັດສົ່ງຍັງຢູ່.',th:'ลบการเชื่อมต่อ Anousith เฉพาะร้านนี้หรือไม่? ยังคงเข้าใช้งาน Packdee และดูข้อมูลจัดส่งได้',en:'Remove only this workspace’s saved Anousith connection? Packdee stays signed in and shipments are kept.'})}}</p>
     <v-btn color="error" :disabled="busy" @click="request('DELETE')">{{l({lo:'ຢືນຢັນການອອກ',th:'ยืนยันการออก',en:'Confirm disconnect'})}}</v-btn>
     <v-btn variant="text" :disabled="busy" @click="disconnecting=false">{{l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'})}}</v-btn>
    </div>
   </template>
  </template>
  </section>
  <section v-if="connection?.state==='connected' && manager" class="requests">
   <h3>{{l({lo:'ພັດສະດຸທີ່ຮ້ອງຂໍ',th:'รายการที่ร้องขอ',en:'Requested parcels'})}} <span v-if="parcels">· {{parcels.length}}</span></h3>
   <form class="lookup" @submit.prevent="requested">
    <label>{{l({lo:'ວັນທີ · ວຽງຈັນ',th:'วันที่ · เวียงจันทน์',en:'Date · Vientiane'})}}<input v-model="day" type="date" :disabled="busy" required></label>
    <v-btn type="submit" color="primary" :disabled="busy||!day">{{l({lo:'ຄົ້ນຫາ',th:'ค้นหา',en:'Find'})}}</v-btn>
   </form>
   <div aria-live="polite">
    <p v-if="parcels?.length===0">{{l({lo:'ບໍ່ມີພັດສະດຸໃນວັນນີ້',th:'ไม่มีรายการในวันนี้',en:'No requests for this date.'})}}</p>
    <ul v-else-if="parcels"><li v-for="row in parcels" :key="row.id"><span>#{{row.id}}</span><strong>{{row.trackingId || l({lo:'ລໍຖ້າເລກພັດສະດຸ',th:'รอเลขพัสดุ',en:'Tracking pending'})}}</strong></li></ul>
   </div>
  </section>
  <aside v-if="connection">
  <p>{{ l({lo:'ຈອງຂົນສົ່ງກັບ Anousith ກ່ອນ ແລ້ວໃສ່ເລກພັດສະດຸໃນອໍເດີ.',th:'จองกับ Anousith แล้วเพิ่มเลขพัสดุในออเดอร์',en:'Book with Anousith first. Add the tracking number in Orders.'}) }}</p>
  <NuxtLink to="/orders">{{l({lo:'ເບິ່ງອໍເດີ',th:'เปิดออเดอร์',en:'Open orders'})}} <v-icon icon="mdi-chevron-right"/></NuxtLink>
  </aside>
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
summary{cursor:pointer;color:#1659a6;background:#eef5ff;border-radius:8px;min-height:48px;padding:12px 16px;font-weight:600}
details[open] form{margin-top:16px}
[role=alert] p{color:inherit}
label{font-weight:600}
.secret{position:relative}
.secret input{padding-right:52px}
.secret button{position:absolute;inset:0 0 0 auto;width:48px;min-height:44px;color:#2459a5}
.secret button:focus-visible{outline:2px solid currentColor;border-radius:8px}
input{display:block;margin-top:8px;width:100%;font-size:16px;font-weight:400;border:1px solid #cbd5e2;border-radius:8px;padding:10px 12px}
input:focus-visible{outline:2px solid #2459a5;outline-offset:1px}
p{font-size:14px;color:#52627b}
[role=alert]{color:#a32536}
a,.merchant :deep(.v-btn){min-height:44px;text-transform:none;letter-spacing:normal;font-weight:600}
a{justify-content:space-between;text-decoration:none;border-top:1px solid #e1e7ef}
a:active{background:#edf4ff}
@media(prefers-reduced-motion:no-preference){a,input{transition:background-color .14s,border-color .14s}}
@media(prefers-reduced-motion:reduce){.merchant *{transition:none!important}}

.merchant{align-items:start;overflow-wrap:anywhere}
.account,.requests,aside{display:grid;gap:16px;background:white;padding:16px;min-width:0;border-radius:12px;border:1px solid #dee6ef}
.back{justify-content:start;border:0;width:fit-content}
.back,aside{grid-column:1/-1}
aside{gap:8px}
.state{gap:8px;padding:10px 0}
.state span:last-child{margin-inline-start:auto}
.lookup{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:end;gap:8px}
.lookup label,.lookup input,form{min-width:0}
ul{max-height:48dvh;overflow:auto}
li{display:flex;justify-content:space-between;gap:8px;padding:12px 0;border-bottom:1px solid #e4ebf1;user-select:all}
.confirm,[role=alert]{background:#fff5f3;padding:12px;border-radius:8px}
.confirm p{margin-bottom:12px}
.merchant :is(summary,button,a):focus-visible{outline:2px solid #1659a6;outline-offset:2px}
@media(min-width:900px){.merchant.online:has(.requests){max-width:900px;grid-template-columns:1fr 1fr}.account,.requests{padding:24px}}
</style>
