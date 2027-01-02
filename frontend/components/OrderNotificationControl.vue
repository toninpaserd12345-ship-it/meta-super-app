<script setup lang="ts">
import {chatSoundEnabled,setChatSound,unlockChatSound} from '~/utils/chat-sound'
import {carrierFollowupTotal,validCarrierFollowupCounts,type FollowupCounts} from '~/utils/carrier-followup'
const {activeAccount,user,can}=useAuth();const {l}=useLocale()
const open=ref(false),supported=ref(false),configured=ref<boolean|null>(null),publicKey=ref(''),subscribed=ref(false),busy=ref(false),sound=ref(true),notice=ref(''),loaded=ref(false)
const api='/api/proxy/api/v1/order-notifications',binding='packdee:push-binding'
const workspace=()=>activeAccount.value?.id||''
const followups=ref<FollowupCounts>(),followupError=ref(false)
const followupTotal=computed(()=>carrierFollowupTotal(followups.value))
let followupRevision=0, followupTimer:ReturnType<typeof setInterval>|undefined
const currentBinding=()=>`${user.value?.id||''}:${workspace()}`
function keyBytes(value:string){const base=value.replace(/-/g,'+').replace(/_/g,'/');return Uint8Array.from(atob(base.padEnd(Math.ceil(base.length/4)*4,'=')),x=>x.charCodeAt(0))}
async function refresh(){const id=workspace();loaded.value=false;configured.value=null;subscribed.value=false;notice.value='';if(!id||!can('orders:read'))return
 supported.value='serviceWorker' in navigator&&'PushManager' in window&&'Notification' in window
 sound.value=chatSoundEnabled()
 if(!supported.value){loaded.value=true;return}
 try{const data=await $fetch<{configured:boolean;publicKey:string}>(api,{headers:{'X-Packdee-Workspace':id},retry:0});if(id!==workspace())return;configured.value=data.configured;publicKey.value=data.publicKey
 const reg=await navigator.serviceWorker.getRegistration('/');const sub=await reg?.pushManager.getSubscription();if(id!==workspace())return;subscribed.value=!!sub&&localStorage.getItem(binding)===currentBinding()&&Notification.permission==='granted'}catch{notice.value=l({lo:'ກວດສະຖານະ Notification ບໍ່ສຳເລັດ',th:'ตรวจสถานะแจ้งเตือนไม่สำเร็จ',en:'Could not check notification status.'})}finally{if(id===workspace())loaded.value=true}
}
async function refreshFollowups(){
 const owner=currentBinding(), id=workspace(), revision=++followupRevision
 if(!id||!user.value?.id||!can('orders:read')){followups.value=undefined;return}
 try{
  const data=await $fetch<FollowupCounts>(api+'/followups',{headers:{'X-Packdee-Workspace':id},retry:0})
  if(revision!==followupRevision||owner!==currentBinding())return
  if(!validCarrierFollowupCounts(data))throw new Error('invalid counts')
  followups.value=data;followupError.value=false
 }catch{if(revision===followupRevision&&owner===currentBinding()){followups.value=undefined;followupError.value=true}}
}
function visibleFollowups(){if(document.visibilityState==='visible')void refreshFollowups()}
onMounted(()=>{void refresh();void refreshFollowups();followupTimer=setInterval(visibleFollowups,60000);document.addEventListener('visibilitychange',visibleFollowups)})
onBeforeUnmount(()=>{++followupRevision;if(followupTimer)clearInterval(followupTimer);document.removeEventListener('visibilitychange',visibleFollowups)})
watch(currentBinding,()=>{++followupRevision;followups.value=undefined;followupError.value=false;void refresh();void refreshFollowups()})
watch(open,value=>{if(value){sound.value=chatSoundEnabled();void refreshFollowups()}})
async function togglePush(){const id=workspace(),owner=currentBinding();if(busy.value||!supported.value||!configured.value||!id)return;busy.value=true;notice.value='';try{
 if(subscribed.value){const reg=await navigator.serviceWorker.getRegistration('/');const sub=await reg?.pushManager.getSubscription();if(sub){await $fetch(api,{method:'DELETE',headers:{'X-Packdee-Workspace':id},body:{endpoint:sub.endpoint},retry:0});await sub.unsubscribe()}localStorage.removeItem(binding);subscribed.value=false;return}
 // Must be a direct user gesture, not an automatic permission prompt.
 if(await Notification.requestPermission()!=='granted'){notice.value=l({lo:'ເປີດສິດ Notification ໃນ Browser ກ່ອນ',th:'อนุญาตแจ้งเตือนในเบราว์เซอร์ก่อน',en:'Allow notifications in your browser settings.'});return}
 const reg=await navigator.serviceWorker.register('/order-push-sw.js',{scope:'/'});await Promise.race([navigator.serviceWorker.ready,new Promise((_,reject)=>setTimeout(()=>reject(new Error('Worker not ready')),10000))]);let sub=await reg.pushManager.getSubscription()
 if(!sub)sub=await reg.pushManager.subscribe({userVisibleOnly:true,applicationServerKey:keyBytes(publicKey.value)})
 if(id!==workspace()||owner!==currentBinding())return
 await $fetch(api,{method:'PUT',headers:{'X-Packdee-Workspace':id},body:sub.toJSON(),retry:0});if(id===workspace()&&owner===currentBinding()){localStorage.setItem(binding,owner);subscribed.value=true}
 }catch{notice.value=l({lo:'ບໍ່ສາມາດປ່ຽນ Notification. ກວດ Browser ແລະລອງໃໝ່.',th:'เปลี่ยนการแจ้งเตือนไม่สำเร็จ ลองใหม่',en:'Could not change notifications. Check browser and retry.'})}finally{busy.value=false}}
async function toggleSound(){sound.value=!sound.value;setChatSound(sound.value);if(sound.value)await unlockChatSound()}
</script>
<template>
 <v-menu v-if="can('orders:read')||(can('pages:read')||can('chat:read'))" v-model="open" :close-on-content-click="false" location="bottom end" max-width="320">
  <template #activator="{props}"><button v-bind="props" type="button" class="notification-button" :aria-label="l({lo:'ການແຈ້ງເຕືອນ',th:'การแจ้งเตือน',en:'Notifications'})"><v-icon :icon="subscribed?'mdi-bell-ring-outline':'mdi-bell-outline'" size="22"/><span v-if="followupTotal>0" class="attention-count" aria-label="COD follow-ups">{{followupTotal>99?'99+':followupTotal}}</span></button></template>
  <v-card class="notification-menu" flat>
   <h3>{{l({lo:'ການແຈ້ງເຕືອນ',th:'การแจ้งเตือน',en:'Notifications'})}}</h3>
   <button v-if="(can('pages:read')||can('chat:read'))" type="button" class="notification-row" @click="toggleSound"><v-icon :icon="sound?'mdi-volume-high':'mdi-volume-off'" size="20"/><span>{{l({lo:'ສຽງ Chat ໃໝ່',th:'เสียงข้อความใหม่',en:'New chat sound'})}}</span><strong>{{sound?l({lo:'ເປີດ',th:'เปิด',en:'On'}):l({lo:'ປິດ',th:'ปิด',en:'Off'})}}</strong></button>
   <template v-if="can('orders:read')">
    <NuxtLink to="/orders?followup=1" class="notification-row followup-link" @click="open=false"><v-icon icon="mdi-clock-alert-outline" size="20"/><span>{{l({lo:'ຕິດຕາມ COD',th:'ติดตาม COD',en:'COD follow-up'})}}</span><strong>{{followups?followupTotal: '–'}}</strong></NuxtLink>
    <p v-if="followupError" role="status">{{l({lo:'ກວດ COD ບໍ່ສຳເລັດ',th:'ตรวจ COD ไม่สำเร็จ',en:'Could not check COD follow-ups'})}}</p>
    <p v-else-if="followups&&followupTotal">{{l({lo:'ຄ້າງ 3/5/7 ມື້',th:'ค้าง 3/5/7 วัน',en:'Overdue 3/5/7 days'})}}: {{followups.days3}}/{{followups.days5}}/{{followups.days7}} · {{l({lo:'ຕີກັບ',th:'ตีกลับ',en:'Returning'})}}: {{followups.returning}} · {{l({lo:'ກວດສອບ',th:'ตรวจสอบ',en:'Review'})}}: {{followups.awaitingBranch+followups.needsReview}}</p>
    <p v-if="followups&&followups.transitOverdue!=null&&followups.pickupOverdue!=null&&followupTotal">{{l({lo:"ຂົນສົ່ງຄ້າງ",th:"ขนส่งค้าง",en:"Transit pending"})}}: {{followups.transitOverdue}} · {{l({lo:"ລໍລູກຮັບ",th:"รอลูกค้ารับ",en:"Pickup pending"})}}: {{followups.pickupOverdue}}</p>
    <button class="notification-row" type="button" :disabled="!loaded||!configured||!supported||busy" @click="togglePush"><v-icon icon="mdi-bell-outline" size="20"/><span>{{l({lo:'Order ໃໝ່ · ເຄື່ອງນີ້',th:'ออเดอร์ใหม่ · เครื่องนี้',en:'New orders · this device'})}}</span><strong>{{subscribed?l({lo:'ເປີດ',th:'เปิด',en:'On'}):l({lo:'ເປີດໃຊ້',th:'เปิดใช้',en:'Enable'})}}</strong></button>
    <p v-if="loaded&&!supported">{{l({lo:'iPhone/iPad: ເພີ່ມ Packdee ໄວ້ Home Screen ແລ້ວເປີດໃໝ່.',th:'iPhone/iPad: เพิ่ม Packdee ไปหน้าจอโฮม แล้วเปิดแอป',en:'On iPhone/iPad, add Packdee to the Home Screen and reopen.'})}}</p>
    <p v-else-if="loaded&&configured===false">{{l({lo:'Web Push ຍັງບໍ່ພ້ອມໃນ Server',th:'Web Push ยังไม่ได้ตั้งค่าที่เซิร์ฟเวอร์',en:'Web Push is not configured on the server.'})}}</p>
   </template>
   <p v-if="notice" role="status">{{notice}}</p>
  </v-card>
 </v-menu>
</template>
<style scoped>
.notification-button{position:relative;width:44px;height:44px;display:grid;place-items:center;color:var(--color-text);border-radius:8px;flex:none;border:0;background:transparent;cursor:pointer}.notification-button:hover{background:var(--color-surface-hover)}.notification-button:focus-visible,.notification-row:focus-visible{outline:2px solid #1958ac;outline-offset:2px}.notification-menu{padding:12px 14px;width:min(320px,calc(100vw - 24px));background:white}.notification-menu h3{font-size:16px;padding-bottom:8px}.notification-row{display:flex;align-items:center;gap:10px;width:100%;min-height:48px;text-align:left;border-top:1px solid #e2e8f0;font-size:14px;background:transparent;border-left:0;border-right:0;border-bottom:0;cursor:pointer}.notification-row span{flex:1;min-width:0}.notification-row strong{color:#1958ac}.notification-row:disabled{opacity:.55}.notification-menu p{font-size:13px;color:#53657b;margin:8px 0 0}
.attention-count{position:absolute;top:2px;right:0;min-width:18px;height:18px;padding:0 4px;border:2px solid white;background:#b45309;color:white;border-radius:12px;font-size:10px;font-weight:700;line-height:14px;pointer-events:none}.followup-link{text-decoration:none;color:inherit}
</style>
