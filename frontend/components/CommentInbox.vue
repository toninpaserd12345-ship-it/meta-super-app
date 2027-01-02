<script setup lang="ts">
import {commentIssue,commentWorkLane,commentDisplayState,privateCommentWindow,type CommentDiagnostic} from '~/utils/comment-diagnostic'
import type { ReplySet } from '~/types/automation'
type CommentRow={pageId:string;pageName:string;postId:string;commentId:string;senderId:string;senderName:string;message:string;commentAt:string|null;receivedAt:string;publicState:string;privateState:string;publicDiagnostic?:CommentDiagnostic|null;privateDiagnostic?:CommentDiagnostic|null}
const props=defineProps<{replySets:ReplySet[]}>()
const emit=defineEmits<{messages:[]}>()
const {l}=useLocale()
const {activeAccount,can}=useAuth()
const rows=ref<CommentRow[]>([]),selectedKey=ref(''),query=ref(''),page=ref(''),loading=ref(false),hasMore=ref(false),error=ref(''),sending=ref(false),draft=ref(''),kind=ref<'public'|'private'>('public'),template=ref(''),filter=ref<'all'|'review'|'pending'|'sent'|'closed'>('all')
const clock=ref(Date.now())
const key=(x:CommentRow)=>x.pageId+':'+x.commentId
const selected=computed(()=>rows.value.find(x=>key(x)===selectedKey.value))
const pages=computed(()=>[...new Map(rows.value.map(x=>[x.pageId,x.pageName||x.pageId]))])
const selectedState=computed(()=>selected.value?commentDisplayState(kind.value==='public'?selected.value.publicState:selected.value.privateState,kind.value,selected.value.commentAt,clock.value):undefined)
const selectedDiagnostic=computed(()=>kind.value==='public'?selected.value?.publicDiagnostic:selected.value?.privateDiagnostic)
const selectedIssue=computed(()=>commentIssue(selectedState.value||'',selectedDiagnostic.value))
const shown=computed(()=>rows.value.filter(x=>(filter.value==='all'||commentWorkLane(x,clock.value)===filter.value)&&(!page.value||page.value===x.pageId)&&(!query.value||[x.message,x.senderName,x.senderId,x.commentId].some(s=>s?.toLowerCase().includes(query.value.toLowerCase())))))
const stateLabel=(state:string)=>state==='expired'?l({lo:'ໝົດເວລາ',th:'หมดเวลา',en:'Expired'}):state==='unverified'?l({lo:'ເວລາບໍ່ຖືກຕ້ອງ',th:'เวลาไม่ถูกต้อง',en:'Unverified time'}):state==='sent'?l({lo:'ຕອບແລ້ວ',th:'ตอบแล้ว',en:'Sent'}):state==='pending'?l({lo:'ລໍຖ້າ',th:'รอตอบ',en:'Pending'}):state==='sending'?l({lo:'ກຳລັງສົ່ງ',th:'กำลังส่ง',en:'Sending'}):l({lo:'ລໍຖ້າກວດສອບ',th:'รอตรวจสอบ',en:'Verify outcome'})
const eligiblePrivate=computed(()=>privateCommentWindow(selected.value?.commentAt,clock.value)==='open')
const permitted=computed(()=>!!selected.value&&!loading.value&&(can('pages:connect')||can('chat:send'))&&((kind.value==='public'&&selected.value.publicState==='pending')||(kind.value==='private'&&selected.value.privateState==='pending'&&eligiblePrivate.value)))
const templates=computed(()=>props.replySets.filter(s=>s.items?.some(x=>x.isEnabled&&x.type==='text')&&s.items.every(x=>!x.isEnabled||(x.type==='text'&&!x.content.includes('{{')))))
function chooseTemplate(){const set=templates.value.find(x=>x.id===template.value);if(set)draft.value=[...set.items].filter(x=>x.isEnabled&&x.type==='text').sort((a,b)=>a.orderIndex-b.orderIndex).map(x=>x.content.trim()).filter(Boolean).join('\n\n')}
async function load(more=false){
 const workspace=activeAccount.value?.id;if(!workspace||loading.value)return
 loading.value=true;error.value=''
 try{
  const data=await $fetch<{items:CommentRow[];hasMore:boolean}>('/api/proxy/api/v1/chat/comments',{query:{offset:more?rows.value.length:0,limit:50},headers:{'X-Packdee-Workspace':workspace},retry:0})
  if(activeAccount.value?.id!==workspace)return
  rows.value=more?[...new Map([...rows.value,...data.items].map(x=>[key(x),x])).values()]:data.items
  hasMore.value=data.hasMore
 }catch{error.value=l({lo:'ໂຫຼດ Comment ບໍ່ໄດ້ ລອງອີກຄັ້ງ.',th:'โหลดความคิดเห็นไม่ได้ ลองอีกครั้ง',en:'Could not load comments. Try again.'})}
 finally{loading.value=false}
}
async function refreshSelected(x=selected.value, preserveUnconfirmed=false){
 const workspace=activeAccount.value?.id
 if(!x||!workspace||loading.value)return
 loading.value=true
 try{
  const data=await $fetch<{items:CommentRow[]}>('/api/proxy/api/v1/chat/comments',{query:{pageId:x.pageId,commentId:x.commentId},headers:{'X-Packdee-Workspace':workspace},retry:0})
  if(activeAccount.value?.id!==workspace)return
  const current=data.items?.find(row=>key(row)===key(x))
  if(!current)throw Error('missing record')
  // A disconnect before the backend claim is still uncertain. Do not re-arm
  // a submit in this catch path based on a pending snapshot without evidence.
  if(preserveUnconfirmed){
   for(const channel of ['public','private'] as const){
    const stateKey=channel==='public'?'publicState':'privateState'
    const diagKey=channel==='public'?'publicDiagnostic':'privateDiagnostic'
    if(x[stateKey]==='unknown'&&current[stateKey]==='pending'&&!['page_disconnected','token_invalid','window_closed'].includes(current[diagKey]?.issue||'')){
     current[stateKey]='unknown';current[diagKey]={issue:'transport_unknown'}
    }
   }
  }
  rows.value=rows.value.map(row=>key(row)===key(x)?current:row)
 }catch{error.value=l({lo:'ໂຫຼດສະຖານະ Comment ບໍ່ໄດ້.',th:'โหลดสถานะคอมเมนต์ไม่ได้',en:'Could not refresh this comment.'})}
 finally{loading.value=false}
}
async function refresh(){if(selected.value){error.value='';await refreshSelected(selected.value,true)}else await load()}
function select(x:CommentRow){clock.value=Date.now();selectedKey.value=key(x);kind.value=x.publicState==='pending'||x.privateState==='sent'?'public':'private';draft.value='';template.value='';error.value=''}
async function send(){
 const x=selected.value,workspace=activeAccount.value?.id
 if(!x||!workspace||!permitted.value||(kind.value==='private'&&privateCommentWindow(x.commentAt)!=='open')||!draft.value.trim()||[...draft.value.trim()].length>2000||sending.value)return
 const mode=kind.value
 sending.value=true;error.value=''
 try{
  const result=await $fetch<{status:string}>('/api/proxy/api/v1/chat/comments/reply',{method:'POST',headers:{'X-Packdee-Workspace':workspace},body:{pageId:x.pageId,commentId:x.commentId,kind:mode,text:draft.value.trim()},retry:0})
  if(result.status!=='sent')throw Error('unconfirmed')
  if(activeAccount.value?.id!==workspace)return
  if(mode==='public'){x.publicState='sent';x.publicDiagnostic=undefined}else{x.privateState='sent';x.privateDiagnostic=undefined}
  draft.value='';template.value=''
 }catch(e:any){
  if(activeAccount.value?.id!==workspace)return
  if(mode==='public'){x.publicState='unknown';x.publicDiagnostic={issue:'transport_unknown'}}else{x.privateState='unknown';x.privateDiagnostic={issue:'transport_unknown'}}
  error.value=l({lo:'ບໍ່ສາມາດຢືນຢັນການຕອບ. ກວດ Facebook Page ກ່ອນສົ່ງອີກ.',th:'ยืนยันการตอบไม่ได้ ตรวจสอบเพจก่อนส่งอีกครั้ง',en:'Reply not confirmed. Check the Page before sending again.'})
  await refreshSelected(x,true)
 }finally{sending.value=false}
}
let refreshTimer:ReturnType<typeof setInterval>|undefined
onMounted(()=>{void load();refreshTimer=setInterval(()=>{clock.value=Date.now();if(!selected.value&&!sending.value&&rows.value.length<=50&&document.visibilityState==='visible')void load()},20000)})
onBeforeUnmount(()=>{if(refreshTimer)clearInterval(refreshTimer)})
</script>
<template>
 <section class="comment-inbox">
  <header class="comment-head"><button class="back" @click="emit('messages')"><v-icon icon="mdi-arrow-left" size="22"/>{{l({lo:'ຂໍ້ຄວາມ',th:'ข้อความ',en:'Messages'})}}</button><h1>{{l({lo:'ຄວາມຄິດເຫັນ',th:'ความคิดเห็น',en:'Comments'})}}</h1><button class="refresh" :disabled="loading||sending" aria-label="Refresh comments" @click="refresh()"><v-icon icon="mdi-refresh" size="21"/></button></header>
  <p class="comment-hint">{{l({lo:'Comment ໃໝ່ຈາກ Facebook Page ທີ່ເຊື່ອມຕໍ່. ຕອບສາທາລະນະ ຫຼື ສົ່ງຂໍ້ມູນເຂົ້າ Inbox.',th:'ความคิดเห็นใหม่จากเพจที่เชื่อมต่อ ตอบสาธารณะหรือส่งข้อมูลเข้าอินบ็อกซ์',en:'New comments from connected Facebook Pages. Reply publicly or send information privately.'})}}</p>
  <NuxtLink v-if="can('pages:connect')" class="auto-comment-link" to="/auto-replies"><v-icon icon="mdi-lightning-bolt-outline" size="21"/><span>{{l({lo:'ຕັ້ງຄ່າຕອບ Comment ອັດຕະໂນມັດ',th:'ตั้งค่าตอบคอมเมนต์อัตโนมัติ',en:'Set up automatic comment replies'})}}</span><v-icon icon="mdi-chevron-right" size="20"/></NuxtLink>
  <div class="comment-columns">
   <div v-if="!selected" class="comment-list">
    <div class="comment-filters"><label><span>{{l({lo:'ຄົ້ນຫາ',th:'ค้นหา',en:'Search'})}}</span><input v-model="query" type="search" /></label><label><span>Page</span><select v-model="page"><option value="">{{l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'})}}</option><option v-for="[id,name] in pages" :key="id" :value="id">{{name}}</option></select></label></div>
    <div class="comment-status-filter" role="group" :aria-label="l({lo:'ສະຖານະ Comment',th:'สถานะคอมเมนต์',en:'Comment status'})">
    <button type="button" v-for="opt in [{value:'all',label:l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'})},{value:'review',label:l({lo:'ຕ້ອງກວດ',th:'ต้องตรวจ',en:'Review'})},{value:'pending',label:l({lo:'ລໍຖ້າ',th:'รอตอบ',en:'Pending'})},{value:'sent',label:l({lo:'ຕອບແລ້ວ',th:'ตอบแล้ว',en:'Sent'})},{value:'closed',label:l({lo:'ສິ້ນສຸດ',th:'สิ้นสุด',en:'Closed'})}] as const" :key="opt.value" :aria-pressed="filter===opt.value" @click="filter=opt.value">{{opt.label}} · {{rows.filter(row=>opt.value==='all'||commentWorkLane(row,clock)===opt.value).length}}</button>
    </div>
    <p v-if="error" role="alert">{{error}}</p><p v-if="loading&&!rows.length">{{l({lo:'ກຳລັງໂຫຼດ…',th:'กำลังโหลด…',en:'Loading…'})}}</p>
    <p v-else-if="!shown.length&&!error">{{l({lo:'ບໍ່ພົບ Comment ໃນລາຍການທີ່ໂຫຼດ',th:'ไม่พบความคิดเห็นในรายการที่โหลด',en:'No loaded comments match this view'})}}</p>
    <button v-for="x in shown" :key="key(x)" class="comment-row" @click="select(x)"><span class="comment-person"><v-icon icon="mdi-account-circle-outline" size="30"/></span><span class="row-body"><strong>{{x.senderName||x.senderId}}</strong><small>{{x.pageName||x.pageId}} · {{new Date(x.commentAt||x.receivedAt).toLocaleDateString('lo-LA')}}</small><span>{{x.message||'—'}}</span><small>{{l({lo:'ສາທາລະນະ',th:'สาธารณะ',en:'Public'})}}: {{stateLabel(x.publicState)}} · Inbox: {{stateLabel(commentDisplayState(x.privateState,'private',x.commentAt,clock))}}</small></span><v-icon icon="mdi-chevron-right" size="20"/></button>
    <p v-if="hasMore" class="comment-hint">{{l({lo:'ຜົນການກອງສະເພາະ Comment ທີ່ໂຫຼດແລ້ວ',th:'ตัวกรองเฉพาะความคิดเห็นที่โหลดแล้ว',en:'Filters apply to loaded comments only'})}}</p><button v-if="hasMore" class="more" :disabled="loading" @click="load(true)">{{l({lo:'ເບິ່ງເພີ່ມ',th:'ดูเพิ่มเติม',en:'Show more'})}}</button>
   </div>
   <div v-else class="comment-detail">
    <button class="back" :disabled="sending" @click="selectedKey='';error=''"><v-icon icon="mdi-arrow-left" />{{l({lo:'ກັບໄປ Comment',th:'กลับไปความคิดเห็น',en:'Back to comments'})}}</button>
    <article><strong>{{selected.senderName||selected.senderId}}</strong><small>{{selected.pageName||selected.pageId}}</small><p>{{selected.message}}</p></article>
    <div class="reply-modes"><button :aria-pressed="kind==='public'" :disabled="sending" @click="kind='public';draft='';template=''">{{l({lo:'ຕອບ Comment',th:'ตอบความคิดเห็น',en:'Public reply'})}}</button><button :aria-pressed="kind==='private'" :disabled="sending" @click="kind='private';draft='';template=''">{{l({lo:'ສົ່ງເຂົ້າ Inbox',th:'ส่งเข้าอินบ็อกซ์',en:'Private reply'})}}</button></div>
    <p class="reply-state">{{stateLabel(selectedState||'')}}</p>
    <div v-if="selectedIssue" class="comment-diagnostic" role="status" data-testid="comment-diagnostic"><v-icon icon="mdi-information-outline" size="20"/><div><strong>{{l(selectedIssue)}}</strong><small v-if="selectedDiagnostic?.metaCode">Meta {{selectedDiagnostic.metaCode}}<template v-if="selectedDiagnostic.metaSubcode"> / {{selectedDiagnostic.metaSubcode}}</template></small><small v-if="selectedState==='unknown'||selectedState==='sending'">{{l({lo:'ຢ່າສົ່ງຊ້ຳ. ກວດ Facebook ກ່ອນ.',th:'อย่าส่งซ้ำ ตรวจสอบ Facebook ก่อน',en:'Do not resend. Verify Facebook first.'})}}</small></div></div>
    <template v-if="permitted"><label v-if="kind==='private'"><span>{{l({lo:'ຊຸດຂໍ້ຄວາມ (1 ຂໍ້ຄວາມ)',th:'ชุดข้อความ (1 ข้อความ)',en:'Reply set (one text message)'})}}</span><select v-model="template" :disabled="sending" @change="chooseTemplate"><option value="">{{l({lo:'ຂຽນເອງ',th:'เขียนเอง',en:'Write message'})}}</option><option v-for="s in templates" :key="s.id" :value="s.id">{{s.name}}</option></select></label><textarea v-model="draft" rows="4" maxlength="2000" :disabled="sending" :aria-label="l({lo:'ຂໍ້ຄວາມຕອບ',th:'ข้อความตอบกลับ',en:'Reply text'})"/><p v-if="kind==='private'" class="comment-hint">{{l({lo:'Meta ອະນຸຍາດ 1 ຂໍ້ຄວາມຕໍ່ Comment ພາຍໃນ 7 ວັນ. ສະແດງສະເພາະຂໍ້ຄວາມ.',th:'Meta อนุญาต 1 ข้อความต่อคอมเมนต์ภายใน 7 วัน แสดงเฉพาะข้อความ',en:'Meta allows one private message per comment within 7 days. Text only.'})}} · {{[...draft.trim()].length}}/2000</p><p v-if="kind==='public'" class="comment-hint">{{l({lo:'ຂໍ້ຄວາມນີ້ທຸກຄົນເຫັນໄດ້. ຢ່າສົ່ງຂໍ້ມູນສ່ວນຕົວ.',th:'ทุกคนเห็นข้อความนี้ได้ ไม่ส่งข้อมูลส่วนตัว',en:'Everyone can see this reply. Do not include personal information.'})}}</p><button class="send" :disabled="sending||!draft.trim()||[...draft.trim()].length>2000" @click="send">{{sending?l({lo:'ກຳລັງສົ່ງ…',th:'กำลังส่ง…',en:'Sending…'}):l({lo:'ສົ່ງຄຳຕອບ',th:'ส่งคำตอบ',en:'Send reply'})}}</button></template>
    <p v-else-if="kind==='private'&&!eligiblePrivate">{{l({lo:'ເວລາຕອບສ່ວນຕົວໝົດ ຫຼື ບໍ່ມີເວລາ Comment ທີ່ຢືນຢັນໄດ້.',th:'หมดเวลาตอบส่วนตัวหรือไม่ทราบเวลาความคิดเห็น',en:'Private reply window expired or comment time is unverified.'})}}</p>
    <p v-if="error" role="alert">{{error}}</p>
   </div>
  </div>
 </section>
</template>
<style scoped>
.comment-inbox{background:var(--color-surface,#fff);color:var(--color-text,#182433);border-radius:12px;padding:16px;max-width:900px;margin:auto;min-width:0}
.comment-head{display:flex;align-items:center;gap:12px}.comment-head h1{font-size:21px;flex:1;margin:0}.comment-hint{color:var(--color-text-secondary,#627083);font-size:13px;line-height:1.6;margin:10px 0}.back,.refresh,.more{display:inline-flex;align-items:center;gap:6px;min-height:44px;padding:8px 10px;color:var(--color-primary,#0866ff);font-weight:600}.comment-filters{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:8px;margin-bottom:10px}.comment-inbox label{display:grid;gap:4px;font-size:13px}.comment-inbox input,.comment-inbox select,.comment-inbox textarea{width:100%;min-height:44px;border:1px solid var(--color-border,#dce3ea);background:white;color:#182433;border-radius:8px;padding:10px;font-size:16px}.comment-row{display:flex;align-items:center;gap:10px;width:100%;text-align:left;padding:14px 4px;border-bottom:1px solid var(--color-border,#dce3ea);min-height:76px}.comment-person{color:#677589}.row-body{flex:1;min-width:0;display:grid;gap:4px;overflow-wrap:anywhere}.row-body small,article small{color:#677589;font-size:12px}.row-body span{display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden}.comment-detail{display:grid;gap:12px}.comment-detail article{display:grid;gap:4px;background:#f5f6f8;border-radius:10px;padding:12px;overflow-wrap:anywhere}.reply-modes{display:flex;gap:8px}.reply-modes button{flex:1;min-height:44px;background:#f5f6f8;border-radius:8px;padding:8px}.reply-modes button[aria-pressed=true]{background:#e8f1ff;color:#1257ad;font-weight:600}.reply-state{font-size:13px;color:#677589}.send{background:#0866ff;color:white;min-height:48px;border-radius:9px;font-weight:700}.send:disabled,.more:disabled{opacity:.5}
@media(max-width:640px){.comment-inbox{padding:12px;border-radius:0}.comment-head h1{font-size:18px}.comment-head{gap:4px}}
.auto-comment-link{display:flex;align-items:center;gap:8px;min-height:48px;padding:8px 12px;margin:0 0 14px;border:1px solid var(--color-border);border-radius:8px;text-decoration:none;color:var(--color-primary);font-size:14px;font-weight:650}.auto-comment-link span{flex:1;min-width:0}
.comment-status-filter{display:flex;gap:4px;margin:0 0 8px;overflow-x:auto}.comment-status-filter button{flex:1 0 auto;border:1px solid var(--color-border);border-radius:8px;min-height:44px;padding:6px 10px;font-size:13px;color:var(--color-text)}.comment-status-filter button[aria-pressed=true]{background:var(--color-primary-soft);border-color:var(--color-primary);color:var(--color-primary);font-weight:650}.comment-diagnostic{display:flex;gap:8px;background:#fff4e5;color:#78410e;border:1px solid #ecd8b7;border-radius:8px;padding:10px;line-height:1.55;overflow-wrap:anywhere}.comment-diagnostic div{min-width:0}.comment-diagnostic strong{font-size:14px;display:block}.comment-diagnostic small{display:block;font-size:13px;margin-top:4px}
</style>
