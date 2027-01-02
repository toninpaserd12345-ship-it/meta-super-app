<script setup lang="ts">
import {isInbound,isOutgoing,normalizeChatTime,mergeChatSeq,unreadCount,latestInboundSeq,type ReadCursor} from '~/utils/chat-unread'
import {splitChatLinks,singleNativeChatLink} from '~/utils/chat-links'
import {formatPlainProductPrice} from '~/utils/product-price-text'
import {displayOrderNotice} from '~/utils/chat-order-notice'
import {canSubmitComposer,createConversationSendQueue} from '~/utils/chat-composer'
import {verifiedChatCatalog,explicitChatCode,chatTeamUserId} from '~/utils/chat-catalog'
import {businessDateKey,formatBusinessTime} from '~/utils/business-time'
import {suggestChatOrder,suggestDraftContactUpdate,normalizeLaoDraftPhone} from '~/utils/chat-order-suggestion'
import {extractChatCart,type CartDraft} from '~/utils/chat-cart-draft'
import {classifyChatIntent,type ChatIntentKind} from '~/utils/chat-intent'
import {createScopedComposerDrafts} from '~/utils/chat-draft-scope'
import {snapshotChatOrderReview,newChatOrderMessages,reviewedInboundSequence,type ChatOrderReview} from '~/utils/chat-order-review'
import {initialCheckoutVariant} from '~/utils/checkout-variant'
import {checkoutErrorCode} from '~/utils/pos-recovery'
import {clearRejectedManual} from '~/utils/manual-order-recovery'
import {chatOrderRejectionReason,chatOrderRejectionLabels,chatOrderKey,restoreChatOrder,type PendingChatOrder} from '~/utils/chat-order-recovery'
import { alertIncomingMessage } from '~/utils/chat-sound'
import { conversationKey, platformLabel } from "~/utils/chat-channel"
import { supportsAutomaticShipping, shippingChoices } from "~/utils/shipping-providers"
import { ref, reactive, computed, onMounted, onUnmounted, nextTick, watch } from 'vue'
import { useDisplay } from 'vuetify'
import type { ItemsResponse, Order, Product, ReplySet, Warehouse } from '~/types/automation'

definePageMeta({ middleware: 'auth' })

interface Lead {
  id: string
  accountId: string
  pageId: string
  senderId: string
  sourceType: string
  sourceId: string
  productId?: string
  name?: string
  phone?: string
  address?: string
  defaultAnousithBranchId?:string
  defaultAnousithBranchName?:string
  notes?: string
  tags?: string
  status: string
  assignedUserId?: string
  alertRead?: boolean
  followUpConsent?: boolean
  followUpConsentAt?: string
  followUpState?: string
  createdAt?: string
  updatedAt?: string
}
interface ChatMessage {
  id: string
  inbound?:boolean
  seq_id?:number
  review_seq?:number
  mid?:string
  provider_mid?:string
  sender_id: string
  sender_name?: string
  sender_pic?: string
  message: string
  type: string
  timestamp: string
  platform: 'facebook' | 'whatsapp' | 'instagram' | 'system' | 'unknown'
  page_id: string
  localState?:'pending'|'unknown'|'failed'
}

function waAttachment(message:string):{kind:string;caption?:string;filename?:string}{
  try { const data=JSON.parse(message);return {kind:String(data.kind||''),caption:typeof data.caption==='string'?data.caption:undefined,filename:typeof data.filename==='string'?data.filename:undefined} }
  catch {return {kind:''}}
}
function waAttachmentLabel(message:string){
 const types:Record<string,string>={image:l({lo:'ຮູບພາບ',th:'รูปภาพ',en:'Photo'}),video:l({lo:'ວິດີໂອ',th:'วิดีโอ',en:'Video'}),audio:l({lo:'ຂໍ້ຄວາມສຽງ',th:'ข้อความเสียง',en:'Voice message'}),document:l({lo:'ໄຟລ໌',th:'ไฟล์',en:'File'}),sticker:l({lo:'ສະຕິກເກີ',th:'สติกเกอร์',en:'Sticker'})}
 return types[waAttachment(message).kind]||l({lo:'ໄຟລ໌ແນບ',th:'ไฟล์แนบ',en:'Attachment'})
}
function whatsappPhone(platform:string|undefined,sender:string|undefined){
  return platform==='whatsapp'&&sender&&/^[1-9][0-9]{7,14}$/.test(sender)?'+'+sender:''
}
const waOpened=ref<Record<string,{url:string;mime:string;name:string}>>({})
const waLoading=ref('')
const waMediaError=ref('')
function resetWaMedia(){for(const file of Object.values(waOpened.value))URL.revokeObjectURL(file.url);waOpened.value={};waMediaError.value=''}
async function openWaMedia(msg:ChatMessage){
  if(!msg.mid||!msg.page_id||waLoading.value)return
  const workspace=activeAccount.value?.id,actor=user.value?.id,key=activeSender.value,mid=msg.mid
  if(!workspace||!key)return
  waLoading.value=mid;waMediaError.value=''
  try{
    const response=await $fetch.raw<Blob>('/api/proxy/api/v1/chat/whatsapp-attachment',{query:{pageId:msg.page_id,mid},headers:{'X-Packdee-Workspace':workspace},responseType:'blob',retry:0})
    if(workspace!==activeAccount.value?.id||actor!==user.value?.id||key!==activeSender.value)return
    const blob=response._data
    if(!blob)throw Error('Missing attachment')
    const ext:Record<string,string>={'image/jpeg':'.jpg','image/png':'.png','image/webp':'.webp','video/mp4':'.mp4','video/3gpp':'.3gp','audio/ogg':'.ogg','audio/mpeg':'.mp3','audio/mp4':'.m4a','audio/aac':'.aac','audio/amr':'.amr','application/pdf':'.pdf','application/msword':'.doc','application/vnd.openxmlformats-officedocument.wordprocessingml.document':'.docx','application/vnd.ms-excel':'.xls','application/vnd.openxmlformats-officedocument.spreadsheetml.sheet':'.xlsx','text/plain':'.txt'}
    const suffix=ext[blob.type.split(';')[0]||'']||'.bin'
    const proposed=waAttachment(msg.message).filename||''
    // A webhook-supplied filename must not override the verified file type.
    const safeName=proposed.length<=180&&/^[^\\/\x00-\x1f]+$/.test(proposed)&&proposed.toLowerCase().endsWith(suffix)?proposed:'whatsapp-attachment'+suffix
    const objectUrl=URL.createObjectURL(blob)
    waOpened.value={...waOpened.value,[mid]:{url:objectUrl,mime:blob.type,name:safeName}}
  }catch{if(workspace===activeAccount.value?.id&&actor===user.value?.id&&key===activeSender.value)waMediaError.value=mid}
  finally{waLoading.value=''}
}
const leads = ref<Record<string, Lead>>({})
const conversations = ref<Record<string, ChatMessage[]>>({})
const activeSender = ref<string | null>(null)
watch(activeSender,()=>{if(import.meta.client)resetWaMedia()})
onBeforeUnmount(()=>{if(import.meta.client)resetWaMedia()})
const inboxTab = ref<'messages'|'comments'>('messages')
const inputMessage = ref('')
const composerInput = ref<HTMLTextAreaElement|null>(null)
// Keep a native multiline composer: one row when empty, growing only as needed.
// The browser owns selection, IME, dictation and keyboard; no simulated keyboard.
function fitComposer(){
  const input=composerInput.value
  if(!input||!import.meta.client)return
  input.style.height='44px'
  const border=input.offsetHeight-input.clientHeight
  input.style.height=Math.max(44,input.scrollHeight+border)+'px'
}
watch([composerInput,inputMessage],fitComposer,{flush:'post'})
const conversationList=ref<HTMLElement|null>(null)
let savedConversationScroll=0
type PendingChat = ChatMessage & {workspace:string;actor:string;conversation:string;localState:'pending'|'unknown'|'failed'}
const pendingOutbox=ref<PendingChat[]>([])
const queueConversationSend=createConversationSendQueue()
const replyAttempts=ref<Record<string,number>>({})
const replyStatus=ref<Record<string,'pending'|'sent'|'unknown'>>({})
const replyChatPrefix=computed(()=>JSON.stringify([activeAccount.value?.id,activeSender.value]).slice(0,-1)+',')
const currentReplyStatuses=computed(()=>Object.entries(replyStatus.value).filter(([key])=>key.startsWith(replyChatPrefix.value)).map(([,state])=>state))
const replySending=computed(()=>currentReplyStatuses.value.includes('pending'))
const replyUnconfirmed=computed(()=>currentReplyStatuses.value.includes('unknown'))
const replyScope=(item:ReplyCodeItem)=>JSON.stringify([activeAccount.value?.id,activeSender.value,item.replySetId||item.code.toLowerCase()])
const replyBlocked=(item:ReplyCodeItem)=>!!replyAttempts.value[replyScope(item)]
const findExactReplyCode=(value:string)=>{
  const clean=(x:string)=>x.trim().toLowerCase().replace(/^[/#!:]+/,'').trim()
  const q=clean(value)
  return q?availableCodes.value.find(x=>clean(x.code)===q||clean(x.name)===q):undefined
}
function submitComposer(){
  const text=inputMessage.value.trim()
  if(!canReply.value||!text)return
  const code=findExactReplyCode(text)
  if(code){selectCode(code,true);return}
  // Do not send an explicit quick code as literal text when its catalog
  // could not be verified. Ordinary conversation remains available.
  if(codeCatalogUnavailable.value&&explicitChatCode(text)){loadError.value=l({lo:'ໂຫຼດໂຄ້ດບໍ່ສຳເລັດ · ລອງໃໝ່ກ່ອນສົ່ງ',th:'โหลดโค้ดไม่ได้ ลองใหม่ก่อนส่ง',en:'Quick codes unavailable. Retry before sending.'});return}
  queuePlainMessage(text)
}
function queuePlainMessage(text:string,clearDraft=true){
  const channel=activeSenderSummary.value,workspace=activeAccount.value?.id, actor=String(user.value?.id||''), conversation=activeSender.value
  if(!canReply.value||!workspace||!actor||!conversation||!channel?.pageId||!channel.senderId||channel.platform==='unknown'||!text.trim()||!import.meta.client)return
  if(pendingOutbox.value.filter(x=>x.workspace===workspace&&x.actor===actor&&x.localState==='pending').length>=50){
    loadError.value=l({lo:'ມີຂໍ້ຄວາມລໍສົ່ງຫຼາຍ ກະລຸນາລໍຖ້າ.',th:'มีข้อความรอส่งหลายรายการ กรุณารอสักครู่',en:'Too many queued messages. Please wait.'});return
  }
  const clientID=crypto.randomUUID(),mid='packdee-outbox:'+clientID
  const pending:PendingChat={id:mid,mid,inbound:false,workspace,actor,conversation,page_id:channel.pageId,sender_id:channel.senderId,platform:'system',type:'text',timestamp:String(Date.now()),message:text,localState:'pending'}
  pendingOutbox.value=[...pendingOutbox.value,pending]
  if(clearDraft)inputMessage.value='';loadError.value='';sendSuccessNotice.value=''
  scrollToBottom()
  const setState=(state:'unknown'|'failed')=>{pendingOutbox.value=pendingOutbox.value.map(x=>x.mid===mid?{...x,localState:state}:x)}
  queueConversationSend(JSON.stringify([workspace,conversation]),async()=>{
    // Never cross a workspace or actor boundary if the operator switches before dispatch.
    if(!canReply.value||workspace!==activeAccount.value?.id||actor!==String(user.value?.id||'') ){setState('failed');return}
    try{
      const result=await $fetch<{status:string;message_event?:ChatMessage}>('/api/proxy/api/v1/chat/send',{
        method:'POST',retry:0,headers:{'X-Packdee-Workspace':workspace},
        body:{page_id:pending.page_id,recipient_id:pending.sender_id,message:text,client_message_id:clientID}
      })
      if(workspace!==activeAccount.value?.id||actor!==String(user.value?.id||'') ){setState('unknown');return}
      const ack=result.message_event
      if(result.status!=='success'||!ack||ack.mid!==mid||ack.page_id!==pending.page_id||ack.sender_id!==pending.sender_id){setState('unknown');return}
      mergeMessages([ack])
      pendingOutbox.value=pendingOutbox.value.filter(x=>x.mid!==mid)
    }catch(error:any){
      // Network/5xx/duplicate claim is ambiguous: never auto-resend a message.
      const status=Number(error?.statusCode||error?.response?.status||0)
      setState(status>=400&&status<500&&status!==409?'failed':'unknown')
    }
  })
}
// Call focus synchronously from the actual tap event. Deferring to nextTick
// or an async send can lose iOS Safari's user-activation for the keyboard.
function focusComposer() {
  const input=composerInput.value
  if(!input||!import.meta.client||document.activeElement===input)return
  try{input.focus({preventScroll:true})}catch{input.focus()}
}
function sendComposerMessage(){
  if(import.meta.client&&window.innerWidth<=640&&inputMessage.value.trim())focusComposer()
  submitComposer()
}
function onComposerEnter(event:KeyboardEvent){
  if(!canSubmitComposer(event))return
  event.preventDefault()
  submitComposer()
}

const evtSource = ref<EventSource | null>(null)
const loadError = ref('')
const { locale, l } = useLocale()
const {mobile:mobileInbox}=useDisplay({mobileBreakpoint:641})
const { user, can, activeAccount } = useAuth()
const canReply=computed(()=>can('pages:connect')||can('chat:send'))
const composerDrafts=createScopedComposerDrafts()
watch(()=>[activeAccount.value?.id||'',String(user.value?.id||''),activeSender.value||''] as const,([workspace,actor,conversation])=>{
  inputMessage.value=composerDrafts.switchConversation({workspace,actor,conversation},inputMessage.value)
},{immediate:true,flush:'sync'})
onBeforeUnmount(()=>composerDrafts.clear())
if(!can('pages:read')&&!can('chat:read'))throw createError({statusCode:403})
watch(()=>[activeAccount.value?.id,user.value?.id],()=>{if(import.meta.client)resetWaMedia()})
const liveConnected = ref(false)
const inboxPhase=ref<'loading'|'ready'|'error'>('loading')
const inboxProblem=ref(false)
const conversationLimit=ref(60)
const readCursors=ref<Record<string,number>>({})
const readEvidenceReady=ref(false)
const readWriteError=ref(false)
const readFilter=ref<'all'|'unread'>('all')
const readTarget=ref<string|null>(null)
const reading=new Set<string>()
const unreadByConversation=computed(()=>readEvidenceReady.value?Object.fromEntries(Object.entries(conversations.value).map(([key,list])=>[key,unreadCount(list,readCursors.value[key]||0)])):{})
const unreadChats=computed(()=>Object.values(unreadByConversation.value).filter(n=>n>0).length)
const unreadFor=(key:string)=>unreadByConversation.value[key]||0
function applyReadCursors(rows:ReadCursor[]|null|undefined){
 if(!Array.isArray(rows)){readEvidenceReady.value=false;return}
 const next={...readCursors.value}
 for(const r of rows){if(r.pageId&&r.senderId&&Number.isSafeInteger(r.seqId)&&r.seqId>0){const key=conversationKey(r.pageId,r.senderId);next[key]=Math.max(next[key]||0,r.seqId)}}
 readCursors.value=next;readEvidenceReady.value=true
}
async function markVisibleRead(){
 if(!import.meta.client||!readEvidenceReady.value||document.visibilityState!=='visible'||!document.hasFocus())return
 const key=activeSender.value,workspace=activeAccount.value?.id,actor=user.value?.id
 if(!key||key!==readTarget.value||!workspace||actor==null||!(can('pages:read')||can('chat:read')))return
 const viewport=messagesContainer.value
 if(!viewport||viewport.scrollHeight-viewport.scrollTop-viewport.clientHeight>120)return
 const messages=conversations.value[key]||[]
 const seqId=latestInboundSeq(messages)
 const msg=messages.find(m=>m.seq_id===seqId&&isInbound(m))
 if(!msg||!seqId||seqId<=(readCursors.value[key]||0))return
 const ticket=JSON.stringify([workspace,actor,key])
 if(reading.has(ticket))return
 reading.add(ticket)
 try{
  const r=await $fetch<ReadCursor>('/api/proxy/api/v1/chat/read',{method:'POST',retry:0,headers:{'X-Packdee-Workspace':workspace},body:{pageId:msg.page_id,senderId:msg.sender_id,seqId}})
  if(workspace!==activeAccount.value?.id||actor!==user.value?.id)return
  if(r.pageId!==msg.page_id||r.senderId!==msg.sender_id||!Number.isSafeInteger(r.seqId)||r.seqId<seqId)throw Error('Unconfirmed read marker')
  readCursors.value={...readCursors.value,[key]:Math.max(readCursors.value[key]||0,r.seqId)}
  readWriteError.value=false
 }catch{if(workspace===activeAccount.value?.id&&actor===user.value?.id)readWriteError.value=true}
 finally{reading.delete(ticket)}
}
const scheduleRead=()=>nextTick(()=>{void markVisibleRead()})
watch(()=>[activeAccount.value?.id,user.value?.id],()=>{readCursors.value={};readEvidenceReady.value=false;readWriteError.value=false;readTarget.value=null;readFilter.value='all'})

let historyTask:{workspace:string;promise:Promise<void>}|undefined
let historyRefreshAt=0
let pollTimer: ReturnType<typeof setInterval> | null = null
const messagesContainer = ref<HTMLElement | null>(null)
// Preserve the reading position when the keyboard or composer changes size.
let messageViewportObserver: ResizeObserver | undefined
let messageViewportHeight = 0
let pinLatest = true
let resizeFrame = 0
const syncMessageViewport = () => {
  const el = messagesContainer.value
  if (!el) return
  const height = el.clientHeight
  if (height !== messageViewportHeight && pinLatest && el.scrollHeight>height && Math.abs(el.scrollHeight-height-el.scrollTop)>1) el.scrollTop = el.scrollHeight-height
  messageViewportHeight = height
}
const onMessageScroll = () => {
  const el = messagesContainer.value
  if (el && el.clientHeight === messageViewportHeight) pinLatest = el.scrollHeight - el.scrollTop - el.clientHeight <= 100
  scheduleRead()
}
const onMessageViewportResize = () => {
  if (!import.meta.client) return
  cancelAnimationFrame(resizeFrame)
  resizeFrame = requestAnimationFrame(()=>{fitComposer();syncMessageViewport()})
}
watch(messagesContainer, (el) => {
  messageViewportObserver?.disconnect()
  messageViewportHeight = el?.clientHeight || 0
  pinLatest = true
  if (!el || !import.meta.client || typeof ResizeObserver === 'undefined') return
  messageViewportObserver = new ResizeObserver(syncMessageViewport)
  messageViewportObserver.observe(el)
}, { flush: 'post' })

// Reply Sets and Product Codes for Quick Auto-reply by Admin
const [
  replyCatalog,productCatalog,warehouseCatalog,teamCatalog,channelCatalog,
] = await Promise.all([
  useApi<ReplySet[]>('/proxy/api/v1/replies'),
  useApi<ItemsResponse<Product>>('/proxy/api/v1/products'),
  useApi<ItemsResponse<Warehouse>>('/proxy/api/v1/warehouses',{clientCacheTtl:0}),
  useApi<any[]>('/proxy/api/v1/team',{immediate:can('users:read')}),
  useApi<ItemsResponse<{id:string;name:string;category?:string;phoneNumber?:string}>>('/proxy/api/v1/meta/pages?source=saved'),
])
const verifiedReplies=computed(()=>verifiedChatCatalog<ReplySet>(replyCatalog.data.value,'replies'))
const verifiedProducts=computed(()=>verifiedChatCatalog<Product>(productCatalog.data.value,'products'))
const verifiedWarehouses=computed(()=>verifiedChatCatalog<Warehouse>(warehouseCatalog.data.value,'warehouses'))
const verifiedTeam=computed(()=>verifiedChatCatalog<any>(teamCatalog.data.value,'team'))
const verifiedChannels=computed(()=>verifiedChatCatalog<{id:string;name:string;category?:string;phoneNumber?:string}>(channelCatalog.data.value,'channels'))
const replySets=computed(()=>verifiedReplies.value||[])
const products=computed(()=>verifiedProducts.value||[])
const warehouses=computed(()=>verifiedWarehouses.value||[])
const catalogChecks=computed(()=>[
 {label:l({lo:'ຊຸດຂໍ້ຄວາມ',th:'ชุดข้อความ',en:'Reply sets'}),result:verifiedReplies.value,request:replyCatalog,needed:canReply.value},
 {label:l({lo:'ສິນຄ້າ',th:'สินค้า',en:'Products'}),result:verifiedProducts.value,request:productCatalog,needed:can('orders:create')||canReply.value},
 {label:l({lo:'ສາງ',th:'คลังสินค้า',en:'Warehouses'}),result:verifiedWarehouses.value,request:warehouseCatalog,needed:can('orders:create')},
 {label:l({lo:'ທີມງານ',th:'ทีมงาน',en:'Team'}),result:verifiedTeam.value,request:teamCatalog,needed:can('users:read')},
 {label:l({lo:'ຊ່ອງທາງ',th:'ช่องทาง',en:'Channels'}),result:verifiedChannels.value,request:channelCatalog,needed:true},
])
const catalogProblems=computed(()=>catalogChecks.value.filter(x=>x.needed&&(x.request.status.value==='error'||x.request.status.value==='success'&&x.result===null)))
const catalogRetrying=ref(false)
const codeCatalogUnavailable=computed(()=>!verifiedReplies.value||!verifiedProducts.value||!!replyCatalog.error.value||!!productCatalog.error.value)
async function retryChatCatalog(){
 if(catalogRetrying.value)return
 catalogRetrying.value=true
 try{await Promise.allSettled(catalogProblems.value.map(x=>x.request.refresh()))}finally{catalogRetrying.value=false}
}
const channelNames=computed(()=>new Map((verifiedChannels.value||[]).map(p=>[p.id,p.name||p.phoneNumber||p.id])))
const channelLabel=(id:string)=>channelNames.value.get(id)||id||l({lo:'ບໍ່ຮູ້ຊ່ອງທາງ',th:'ไม่ทราบช่องทาง',en:'Unknown channel'})
const savedPlatform=(id:string)=>{
 const page=(verifiedChannels.value||[]).find(p=>p.id===id)
 if(page?.phoneNumber||/whatsapp/i.test(page?.category||''))return 'whatsapp' as const
 if(page)return 'facebook' as const
 return 'unknown' as const
}
const canInviteCustomer=computed(()=>canReply.value&&can('orders:create')&&verifiedProducts.value!==null&&productCatalog.data.value?.warehouseRestricted===false)
const teamMembers=computed(()=>(verifiedTeam.value||[]).map((m:any)=>({
 id:chatTeamUserId(m),name:m.user?.name||m.name||m.user?.email||m.email||'Staff',email:m.user?.email||m.email||'',role:m.role||'member'
})))

const replySetsDialog = ref(false)
const dialogSearch = ref('')
const sendSuccessNotice = ref('')

// Pancake CRM States
const pancakeDrawerOpen = ref(false)
const selectedStaffFilter = ref<'all' | 'mine' | 'unassigned'>('all')
const cannedPhrasesDialog = ref(false)
const quickOrderDialog = ref(false)
const linkedOrder=ref<Order>()
const shippingOrder=ref<Order>()
async function shippingSaved(result?:{state:string;parcelId?:string;trackingId?:string}){
 const order=shippingOrder.value,workspace=activeAccount.value?.id
 shippingOrder.value=undefined
 if(!order||!workspace||order.accountId!==workspace)return
 if(result&&linkedOrder.value?.id===order.id)linkedOrder.value={...linkedOrder.value,carrierSyncState:result.state as Order['carrierSyncState'],carrierParcelId:result.parcelId,deliveryTracking:result.trackingId||''}
 try{const current=await $fetch<Order>('/api/proxy/api/v1/orders/'+order.id,{retry:0,headers:{'X-Packdee-Workspace':workspace}})
 if(activeAccount.value?.id===workspace&&activeSender.value===conversationKey(order.pageId||'',order.senderId||''))linkedOrder.value=current}catch{}
}
const orderError=ref('')
const canOrder=computed(()=>canReply.value&&can('orders:create'))
const resumeRejectedQuick=ref(false)
const quickOrderForm = reactive({
  reservationId:'',reservationExpiresAt:'',
  branchId:'',carrierCategoryId:'',
  shippingOriginBranchId:'',rememberOrigin:false,
  warehouseId: '',
  productId: '',
  color: '',
  size: '',
  quantity: 1,
  shippingFee: 0,
  deliveryCourier: '',
  deliveryTracking: '',
  notes: '',
})
type CartLine={key:string;productId:string;color:string;size:string;quantity:number}
const extraItems=ref<CartLine[]>([])
const userVariantKeys=new Set<string>()
function useInitialVariant(line:{productId:string;color:string;size:string;quantity:number},key:string,warehouse=false){
 const p=products.value.find(p=>p.id===line.productId)
 if(userVariantKeys.has(key)||!p||(key==='primary'&&appliedChatSuggestion.value))return
 const result=initialCheckoutVariant(p,line.quantity,warehouse?(v)=>quickStock.available({...v,productId:line.productId}):undefined)
 line.color=result.color;line.size=result.size
}
function addCartLine(){
 if(extraItems.value.length>=29)return
 extraItems.value.push({key:crypto.randomUUID(),productId:'',color:'',size:'',quantity:1})
}
function setCartProduct(line:CartLine){
 userVariantKeys.delete(line.key)
 useInitialVariant(line,line.key,true)
}
const cartColors=(id:string)=>(products.value.find(p=>p.id===id)?.colors||'').split(',').map(s=>s.trim()).filter(Boolean)
const cartSizes=(id:string)=>(products.value.find(p=>p.id===id)?.sizes||'').split(',').map(s=>s.trim()).filter(Boolean)
const copiedField = ref('')

interface CannedPhrase {
  id: string
  title: { lo: string; th: string; en: string }
  text: { lo: string; th: string; en: string }
  category: 'greeting' | 'product' | 'payment' | 'shipping' | 'closing'
  icon: string
}

const CANNED_PHRASES: CannedPhrase[] = [
  {
    id: 'greet_1',
    title: { lo: 'ທັກທາຍສຸພາບ', th: 'ทักทายสุภาพ', en: 'Polite Greeting' },
    text: {
      lo: 'ສະບາຍດີເຈົ້າ  ຍິນດີຕ້ອນຮັບສູ່ຮ້ານເຮົາເຈົ້າ! ສົນໃຈສິນຄ້າຕົວໃດສາມາດສອບຖາມໄດ້ເລີຍເດີເຈົ້າ ',
      th: 'สวัสดีค่ะ/ครับ  ยินดีต้อนรับนะคะ สนใจสินค้าตัวไหนสอบถามได้เลยนะคะ ',
      en: 'Hello! Welcome to our store. How may I assist you today?'
    },
    category: 'greeting',
    icon: 'mdi-hand-wave',
  },
  {
    id: 'stock_1',
    title: {lo:'ກວດສາງສິນຄ້າ',th:'สอบถามเพื่อเช็กสต็อก',en:'Check stock'},
    text: {
      lo:'ລູກຄ້າສົນໃຈສິນຄ້າ, ສີ ແລະໄຊສ໌ໃດເຈົ້າ? ທາງຮ້ານຈະກວດຈຳນວນໃຫ້.',
      th:'ลูกค้าสนใจสินค้า สี และไซซ์ไหนคะ ทางร้านจะตรวจสอบสต็อกให้ค่ะ',
      en:'Which product, color and size would you like? We will check availability for you.'
    },
    category: 'product',
    icon: 'mdi-package-variant-closed-check',
  },
  {
    id: 'pay_1',
    title: {lo:'ຂໍຫຼັກຖານໂອນເງິນ',th:'ขอหลักฐานการโอน',en:'Request payment evidence'},
    text: {
      lo:'ຫາກລູກຄ້າຊຳລະເງິນແລ້ວ ລົບກວນສົ່ງຫຼັກຖານການໂອນໃຫ້ຮ້ານກວດສອບນຳເດີເຈົ້າ.',
      th:'หากชำระเงินแล้ว รบกวนส่งหลักฐานการโอนให้ทางร้านตรวจสอบด้วยนะคะ',
      en:'If you have paid, please send your payment receipt so we can verify it. Thank you.'
    },
    category: 'payment',
    icon: 'mdi-credit-card-outline',
  },
  {
    id: 'ship_1',
    title: { lo: 'ຂໍທີ່ຢູ່ຈັດສົ່ງ', th: 'ขอที่อยู่จัดส่ง', en: 'Request Address' },
    text: {
      lo: 'ລົບກວນລູກຄ້າແຈ້ງ: ຊື່, ເບີໂທລະສັບຕິດຕໍ່ ແລະ ທີ່ຢູ່ຈັດສົ່ງທີ່ສະດວກໃຫ້ທາງເຮົານຳເດີເຈົ້າ ',
      th: 'รบกวนลูกค้าแจ้งชื่อ, เบอร์โทร และที่อยู่จัดส่งให้ทางเราด้วยนะคะ ',
      en: 'Please provide your full name, phone number, and delivery address. '
    },
    category: 'shipping',
    icon: 'mdi-map-marker-outline',
  },
  {
    id: 'close_1',
    title: {lo:'ຂອບໃຈລູກຄ້າ',th:'ขอบคุณลูกค้า',en:'Thank the customer'},
    text: {
      lo:'ຂອບໃຈຫຼາຍໆທີ່ໄວ້ວາງໃຈຮ້ານເຮົາ. ສອບຖາມເພີ່ມເຕີມໄດ້ເລີຍເຈົ້າ.',
      th:'ขอบคุณที่ไว้วางใจร้านเรานะคะ หากต้องการสอบถามเพิ่มเติม แจ้งได้เลยค่ะ',
      en:'Thank you for choosing our store. Please let us know if you have any further questions.'
    },
    category: 'closing',
    icon: 'mdi-heart-outline',
  },
]

const PRESET_TAGS = [
  { key: 'VIP', label: 'VIP', color: 'var(--color-warning)', bg: 'var(--color-warning-soft)', border: 'var(--color-warning-border)' },
  { key: 'ລູກຄ້າເກົ່າ', label: 'ລູກຄ້າເກົ່າ', color: 'var(--color-primary-hover)', bg: 'var(--color-primary-soft)', border: 'var(--color-info-border)' },
  { key: 'ລໍຖ້າຈັດສົ່ງ', label: 'ລໍຖ້າຈັດສົ່ງ', color: 'var(--color-warning)', bg: 'var(--color-warning-soft)', border: 'var(--color-warning-border)' },
  { key: 'ໂອນແລ້ວ', label: 'ໂອນແລ້ວ', color: 'var(--color-success)', bg: 'var(--color-success-soft)', border: 'var(--color-success-border)' },
  { key: 'ສອບຖາມລາຄາ', label: 'ສອບຖາມລາຄາ', color: 'var(--color-purple)', bg: 'var(--color-purple-soft)', border: 'var(--color-purple-border)' },
  { key: 'ສົ່ງດ່ວນ', label: 'ສົ່ງດ່ວນ', color: 'var(--color-error)', bg: 'var(--color-error-soft)', border: 'var(--color-error-border)' },
]

interface ReplyCodeItem {
  code: string
  name: string
  type: 'set' | 'product'
  details: string
  replySetId?: string
}

const availableCodes = computed<ReplyCodeItem[]>(() => {
  const list: ReplyCodeItem[] = []
  for (const s of replySets.value) {
    if (s.name) {
      list.push({
        code: s.code || s.name,
        name: s.name,
        type: 'set',
        details: `${s.items?.length || 0} ${l({lo:'ຂໍ້ຄວາມ',th:'ข้อความ',en:'messages'})}`,
        replySetId: s.id,
      })
    }
  }
  for (const p of products.value) {
    if (p.code || p.name) {
      list.push({
        code: p.code || p.name,
        name: p.name,
        type: 'product',
        details: [p.salePrice!=null&&Number.isFinite(p.salePrice)?`${p.salePrice.toLocaleString('en-US')} ${p.currency||'LAK'}`:formatPlainProductPrice(p.price||''),p.code||''].filter(Boolean).join(' · '),
      })
    }
  }
  return list
})

const filteredDialogCodes = computed(() => {
  const q = dialogSearch.value.trim().toLowerCase()
  if (!q) return availableCodes.value
  return availableCodes.value.filter(c => c.code.toLowerCase().includes(q) || c.name.toLowerCase().includes(q) || c.details.toLowerCase().includes(q))
})

const matchingCodes = computed(() => {
  const query = inputMessage.value.trim().toLowerCase()
  if (!query) return []
  const clean = query.replace(/^[/#!:]+/, '').trim()
  if (!clean && (query.startsWith('/') || query.startsWith('#'))) {
    return availableCodes.value.slice(0, 6)
  }
  if (!clean) return []
  return availableCodes.value.filter(c =>
    c.code.toLowerCase().includes(clean) || c.name.toLowerCase().includes(clean)
  ).slice(0, 6)
})

const route = useRoute()
const router = useRouter()
const {memory:navMemory,scope:navScope}=useAppNavigation()
const isMounted = ref(false)

const selectConversation = (senderId: string) => {
  if(mobileInbox.value&&conversationList.value)savedConversationScroll=conversationList.value.scrollTop
  activeSender.value = senderId
  readTarget.value=senderId;scrollToBottom();scheduleRead()
  if (typeof window !== 'undefined' && window.innerWidth <= 640) {
    // Only a user-initiated conversation selection requests the OS keyboard.
    // Focus during the Vue DOM flush, before async navigation or network work.
    nextTick(()=>{if(activeSender.value===senderId)focusComposer()})
    const target={query:{...route.query,c:senderId}}
    if(route.query.c)void router.replace(target);else void router.push(target)
  }else if(route.query.c!==senderId){void router.replace({query:{...route.query,c:senderId}})}
}

function openComments(){
 composerInput.value?.blur()
 inboxTab.value='comments'
 activeSender.value=null
 if(route.query.c){const q={...route.query};delete q.c;void router.replace({query:q})}
}
const goBackToList = () => {
  composerInput.value?.blur()
  activeSender.value = null
  if (route.query.c) {
    const q = { ...route.query }
    delete q.c
    const state=router.options.history.state,prior=state.back
    const verified=typeof state.position==='number'&&navMemory.value.scope===navScope()&&navMemory.value.entries[state.position-1]===prior
    if(verified&&typeof prior==='string'&&prior.split('?')[0]==='/live-chat'&&!new URL(prior,location.origin).searchParams.has('c'))router.back()
    else void router.replace({ query: q })
  }
}

watch(() => route.query.c, (newC) => {
  if (newC && typeof newC === 'string') {
    inboxTab.value='messages'
    if (activeSender.value !== newC) {
      activeSender.value = newC
    }
  } else if (!newC && typeof window !== 'undefined' && window.innerWidth <= 640) {
    activeSender.value = null
  }
}, { immediate: true })

const selectCode = (item: ReplyCodeItem, clearTypedCode=false) => {
  if(queueReplySet(item,clearTypedCode))replySetsDialog.value=false
}

const scrollToBottom = () => {
  nextTick(() => {
    if (messagesContainer.value) {
      pinLatest = true
      messageViewportHeight = messagesContainer.value.clientHeight
      messagesContainer.value.scrollTop = messagesContainer.value.scrollHeight
      void markVisibleRead()
    }
  })
}

watch(activeSender, () => {
  if(!activeSender.value&&mobileInbox.value)void nextTick(()=>{if(conversationList.value)conversationList.value.scrollTop=savedConversationScroll})
  scrollToBottom()
})

const activeChatMessages = computed(() => {
  if (!activeSender.value) return []
  const confirmed=conversations.value[activeSender.value]||[]
  const mids=new Set(confirmed.map(x=>x.mid).filter(Boolean))
  const pending=pendingOutbox.value.filter(x=>x.workspace===activeAccount.value?.id&&x.actor===String(user.value?.id||'')&&x.conversation===activeSender.value&&!mids.has(x.mid))
  return [...confirmed,...pending].sort((a,b)=>normalizeChatTime(a.timestamp)-normalizeChatTime(b.timestamp))
})
const joinsMessage = (a?:ChatMessage,b?:ChatMessage) => {
  if(!a||!b||a.localState||b.localState||isOutgoing(a)!==isOutgoing(b))return false
  const at=normalizeChatTime(a.timestamp),bt=normalizeChatTime(b.timestamp)
  return !!at&&!!bt&&bt>=at&&bt-at<=300000
}
const draftConsumed=ref<Record<string,number>>({})
const chatOrderSuggestion=computed(()=>activeSender.value&&verifiedProducts.value?suggestChatOrder(activeChatMessages.value,verifiedProducts.value,Date.now(),draftConsumed.value[activeSender.value]||0,leads.value[activeSender.value]?.sourceType==="ad"?leads.value[activeSender.value]?.productId||"":""):null)
const draftContactSummary=computed(()=>{
 const d=chatOrderSuggestion.value;if(!d)return ''
 return [d.phone||l({lo:'ກວດເບີໂທ',th:'ตรวจเบอร์โทร',en:'Check phone'}),[d.province,d.district,d.village].filter(Boolean).join(' · ')||d.branch||d.address||l({lo:'ກວດທີ່ຢູ່',th:'ตรวจที่อยู่',en:'Check address'})].join(' · ')
})
const chatCartSuggestion=computed(()=>activeSender.value&&verifiedProducts.value&&chatOrderSuggestion.value?extractChatCart(activeChatMessages.value,verifiedProducts.value,Date.now(),draftConsumed.value[activeSender.value]||0):null)
const chatIntent=computed(()=>activeSender.value?classifyChatIntent(activeChatMessages.value,verifiedProducts.value||[],leads.value[activeSender.value]?.sourceType==='ad'?leads.value[activeSender.value]?.productId||'':''):null)
const intentLabels:Record<ChatIntentKind,{lo:string;th:string;en:string}>={
 price:{lo:'ຖາມລາຄາ',th:'ถามราคา',en:'Price inquiry'},
 stock:{lo:'ກວດ Stock',th:'ตรวจสต็อก',en:'Stock inquiry'},
 purchase:{lo:'ສົນໃຈສັ່ງ',th:'สนใจสั่งซื้อ',en:'Purchase intent'},
 change:{lo:'ຂໍແກ້ໄຂອໍເດີ',th:'ขอแก้ไขออเดอร์',en:'Order change'},
 cancel:{lo:'ຂໍຍົກເລີກ',th:'ขอยกเลิก',en:'Cancellation request'},
 tracking:{lo:'ກວດ Tracking',th:'ตรวจ Tracking',en:'Tracking inquiry'},
 shipping_fee:{lo:'ຖາມຄ່າສົ່ງ',th:'ถามค่าส่ง',en:'Shipping fee inquiry'},
 payment:{lo:'ກວດຫຼັກຖານເງິນກ່ອນ',th:'ตรวจหลักฐานการชำระเงิน',en:'Verify payment evidence'},
 complaint:{lo:'ລູກຄ້າແຈ້ງບັນຫາ',th:'ลูกค้าแจ้งปัญหา',en:'Customer issue'},
 attachment:{lo:'ກວດຮູບ ຫຼື ໄຟລ໌',th:'ตรวจรูปหรือไฟล์',en:'Review attachment'}
}
const intentQuote=computed(()=>{
 const info=chatIntent.value
 if(info?.kind!=='price'||info.price===undefined||!info.currency||!info.productName)return ''
 return info.productName+' · '+l({lo:'ລາຄາ',th:'ราคา',en:'Price'})+' '+info.price.toLocaleString('en-US',{maximumFractionDigits:2})+' '+info.currency
})
function insertIntentQuote(){
 if(!canReply.value||!activeSender.value||inputMessage.value.trim()||!intentQuote.value)return
 inputMessage.value=intentQuote.value;focusComposer()
}
const appliedChatCart=ref<CartDraft|null>(null)
const appliedChatSuggestion=ref<ReturnType<typeof suggestChatOrder>>(null)
const chatDraftBranch=ref('')
const messageGroups = computed(()=>activeChatMessages.value.map((msg,i,list)=>({msg,joinsPrevious:joinsMessage(list[i-1],msg),joinsNext:joinsMessage(msg,list[i+1])})))


const getSenderName = (msgs?: ChatMessage[]) => {
  if (!msgs || msgs.length === 0) return 'Unknown'
  const msg = msgs.find(m => m.sender_name)
  if (msg?.sender_name) return msg.sender_name
  const id = msgs[0]?.sender_id || ''
  return `${l({lo:'ລູກຄ້າ',th:'ลูกค้า',en:'Customer'})} · ${id.slice(-4)}`
}

const getSenderPic = (msgs?: ChatMessage[]) => {
  if (!msgs || msgs.length === 0) return undefined
  const msg = msgs.find(m => m.sender_pic)
  return msg?.sender_pic
}

interface StatusOption {
  key: string
  label: { lo: string; th: string; en: string }
  color: string
  bg: string
  border: string
  icon: string
}

const STATUS_OPTIONS: StatusOption[] = [
  {
    key: 'new',
    label: { lo: 'ໃໝ່', th: 'ลูกค้าใหม่', en: 'New' },
    color: 'var(--color-primary)',
    bg: 'var(--color-primary-soft)',
    border: 'var(--color-info-border)',
    icon: 'mdi-account-plus',
  },
  {
    key: 'in_progress',
    label: { lo: 'ກຳລັງລົມ', th: 'กำลังคุย', en: 'Chatting' },
    color: 'var(--color-purple)',
    bg: 'var(--color-purple-soft)',
    border: 'var(--color-purple-border)',
    icon: 'mdi-chat-processing-outline',
  },
  {
    key: 'pending_payment',
    label: { lo: 'ລໍຖ້າໂອນ', th: 'รอโอนเงิน', en: 'Pending Payment' },
    color: 'var(--color-warning)',
    bg: 'var(--color-warning-soft)',
    border: 'var(--color-warning-border)',
    icon: 'mdi-clock-outline',
  },
  {
    key: 'purchased',
    label: { lo: 'ປິດການຂາຍ', th: 'ซื้อแล้ว / ปิดการขาย', en: 'Purchased' },
    color: 'var(--color-success)',
    bg: 'var(--color-success-soft)',
    border: 'var(--color-success-border)',
    icon: 'mdi-check-circle',
  },
  {
    key: 'follow_up',
    label: { lo: 'ຕິດຕາມຕໍ່', th: 'ติดตามต่อ', en: 'Follow-up' },
    color: 'var(--color-info)',
    bg: 'var(--color-info-soft)',
    border: 'var(--color-info-border)',
    icon: 'mdi-calendar-clock',
  },
  {
    key: 'cancelled',
    label: { lo: 'ຍົກເລີກ / ບໍ່ຊື້', th: 'ยกเลิก / ไม่ซื้อ', en: 'Cancelled' },
    color: 'var(--color-text-muted)',
    bg: 'var(--color-background)',
    border: 'var(--color-border)',
    icon: 'mdi-close-circle-outline',
  },
]

const getStatusInfo = (status?: string): StatusOption => {
  const norm = (status || 'new').toLowerCase()
  return STATUS_OPTIONS.find(s => s.key === norm) || {
    key: norm,
    label: { lo: norm, th: norm, en: norm },
    color: 'var(--color-text-muted)',
    bg: 'var(--color-surface-soft)',
    border: 'var(--color-border-strong)',
    icon: 'mdi-tag-outline',
  }
}

const statusNotice = ref('')
const updatingStatus = ref(false)

const changeLeadStatus = async (senderId: string, newStatus: string) => {
  if (!senderId || updatingStatus.value) return
  updatingStatus.value = true
  try {
    const channel=allConversationsList.value.find(c=>c.key===senderId)
    if(!channel?.pageId)throw new Error('channel unavailable')
    const updated=await $fetch<{lead:Lead}>(`/api/proxy/api/v1/leads/${encodeURIComponent(channel.senderId)}/details`,{method:'PUT',query:{pageId:channel.pageId},body:{status:newStatus}})
    if(updated.lead)leads.value[senderId]=updated.lead
    const info = getStatusInfo(newStatus)
    statusNotice.value = l({
      lo: `ປ່ຽນສະຖານະເປັນ “${l(info.label)}” ສຳເລັດ`,
      th: `เปลี่ยนสถานะเป็น “${l(info.label)}” สำเร็จ`,
      en: `Status updated to “${l(info.label)}”`
    })
    setTimeout(() => { statusNotice.value = '' }, 4000)
  } catch (e: any) {
    loadError.value = l({ lo: 'ອັບເດດສະຖານະບໍ່ສຳເລັດ', th: 'อัปเดตสถานะไม่สำเร็จ', en: 'Failed to update lead status' })
  } finally {
    updatingStatus.value = false
  }
}

const updateLeadField = async (senderId: string, fields: Partial<Lead>) => {
  if (!senderId) return
  try {
    const channel=allConversationsList.value.find(c=>c.key===senderId)
    if(!channel?.pageId)throw new Error('channel unavailable')
    const res = await $fetch<{ status: string; lead: Lead }>(`/api/proxy/api/v1/leads/${encodeURIComponent(channel.senderId)}/details`, {
      method: 'PUT',query:{pageId:channel.pageId},
      body: fields
    })
    if (res.lead) {
      leads.value[senderId] = { ...leads.value[senderId], ...res.lead, updatedAt: new Date().toISOString() }
    } else if (leads.value[senderId]) {
      leads.value[senderId] = { ...leads.value[senderId], ...fields, updatedAt: new Date().toISOString() }
    }
    statusNotice.value = l({ lo: 'ບັນທຶກຂໍ້ມູນສຳເລັດ', th: 'บันทึกข้อมูลเรียบร้อย', en: 'Saved successfully' })
    setTimeout(() => { statusNotice.value = '' }, 3000)
  } catch (err: any) {
    loadError.value = l({ lo: 'ບັນທຶກຂໍ້ມູນບໍ່ສຳເລັດ', th: 'บันทึกข้อมูลไม่สำเร็จ', en: 'Failed to save details' })
  }
}

const toggleCustomerTag = async (senderId: string, tagKey: string) => {
  const lead = leads.value[senderId]
  const currentTags = (lead?.tags || '').split(',').map(t => t.trim()).filter(Boolean)
  let nextTags: string[]
  if (currentTags.includes(tagKey)) {
    nextTags = currentTags.filter(t => t !== tagKey)
  } else {
    nextTags = [...currentTags, tagKey]
  }
  const tagStr = nextTags.join(',')
  if (leads.value[senderId]) {
    leads.value[senderId].tags = tagStr
  }
  await updateLeadField(senderId, { tags: tagStr })
}

const insertPhrase = (phrase: CannedPhrase, autoSend = false) => {
  const text = l(phrase.text)
  if (autoSend) {
    queuePlainMessage(text,false)
  } else {
    inputMessage.value = inputMessage.value ? `${inputMessage.value}\n${text}` : text
  }
  cannedPhrasesDialog.value = false
}

const copyToClipboard = async (text: string, label: string) => {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    copiedField.value = label
    setTimeout(() => { copiedField.value = '' }, 2500)
  } catch {}
}

const markAsPurchased = (senderId: string) => changeLeadStatus(senderId, 'purchased')

const leadForm = reactive({
  name: '',
  phone: '',
  address: '',
  notes: '',
  assignedUserId: '',
})

const saveLeadInfo = async () => {
  if (!activeSender.value) return
  await updateLeadField(activeSender.value, {
    name: leadForm.name,
    phone: leadForm.phone,
    address: leadForm.address,
    notes: leadForm.notes,
    assignedUserId: leadForm.assignedUserId,
  })
}

const onAssignStaff = async (userId: string) => {
  leadForm.assignedUserId = userId
  if (activeSender.value) {
    await updateLeadField(activeSender.value, { assignedUserId: userId })
  }
}

const currentCustomerTags = computed(() => {
  if (!activeSender.value) return []
  return (leads.value[activeSender.value]?.tags || '').split(',').map(t => t.trim()).filter(Boolean)
})

const hasTag = (tagKey: string) => currentCustomerTags.value.includes(tagKey)

const CANNED_CATEGORIES = [
  { key: 'all', label: { lo: 'ທັງໝົດ', th: 'ทั้งหมด', en: 'All' }, icon: 'mdi-apps' },
  { key: 'greeting', label: { lo: 'ທັກທາຍ', th: 'ทักทาย', en: 'Greetings' }, icon: 'mdi-hand-wave' },
  { key: 'product', label: { lo: 'ສິນຄ້າ', th: 'สินค้า', en: 'Products' }, icon: 'mdi-package-variant-closed' },
  { key: 'payment', label: { lo: 'ການຊຳລະ', th: 'การชำระเงิน', en: 'Payment' }, icon: 'mdi-credit-card-outline' },
  { key: 'shipping', label: { lo: 'ຈັດສົ່ງ', th: 'จัดส่ง', en: 'Shipping' }, icon: 'mdi-truck-fast-outline' },
  { key: 'closing', label: { lo: 'ປິດການຂາຍ', th: 'ปิดการขาย', en: 'Closing' }, icon: 'mdi-check-decagram-outline' },
]

const selectedCannedCategory = ref<string>('all')
const filteredCannedPhrases = computed(() => {
  if (selectedCannedCategory.value === 'all') return CANNED_PHRASES
  return CANNED_PHRASES.filter(p => p.category === selectedCannedCategory.value)
})

const selectedOrderProduct = computed(() => products.value.find(p => p.id === quickOrderForm.productId))
const recipient = reactive({ name:'', phone:'', address:'', method:'cod' })
watch(()=>quickOrderForm.deliveryCourier,courier=>{
 if(courier==='Store Pickup'){quickOrderForm.shippingFee=0;quickOrderForm.deliveryTracking='';if(recipient.method==='cod')recipient.method='cash'}
 else if(recipient.method==='cash')recipient.method='cod'
})
const boundId = ref('')
let requestKey = ''
const pendingQuickOrder=ref<PendingChatOrder>()
const quickRecoveryReady=ref(false)
const quickRecoveryError=ref(false)
const quickRecoveryNotice=ref('')
const recoveredOrder=ref<Order>()
const quickScope=computed(()=>({workspace:activeAccount.value?.id||'',actor:user.value?.id==null?'':String(user.value.id)}))
function restorePendingQuick(){
 quickRecoveryReady.value=false;quickRecoveryError.value=false;pendingQuickOrder.value=undefined;recoveredOrder.value=undefined;quickRecoveryNotice.value=''
 const {workspace,actor}=quickScope.value
 if(!workspace||!actor||!canOrder.value||!import.meta.client)return
 try{pendingQuickOrder.value=restoreChatOrder(sessionStorage.getItem(chatOrderKey(workspace,actor)),workspace,actor)??undefined;quickRecoveryReady.value=true}catch{quickRecoveryError.value=true}
}
function persistQuick(p:PendingChatOrder){
 try{sessionStorage.setItem(chatOrderKey(p.workspace,p.actor),JSON.stringify(p));pendingQuickOrder.value=p;return true}catch{return false}
}
function clearQuick(p:PendingChatOrder){
 try{sessionStorage.removeItem(chatOrderKey(p.workspace,p.actor))}catch{}
 if(quickScope.value.workspace===p.workspace&&quickScope.value.actor===p.actor)pendingQuickOrder.value=undefined
}
watch(()=>[quickScope.value.workspace,quickScope.value.actor,canOrder.value],restorePendingQuick)
async function closeQuickReservation(){
 const p=pendingQuickOrder.value
 if(!p||submittingOrder.value||!p.payload.reservationId||!canOrder.value||p.workspace!==quickScope.value.workspace||p.actor!==quickScope.value.actor)return
 submittingOrder.value=true
 try{
  if(!p.reservationClosed){
   await $fetch('/api/proxy/api/v1/stock-reservations/'+encodeURIComponent(String(p.payload.reservationId)),{method:'DELETE',retry:0,headers:{'X-Packdee-Workspace':p.workspace}})
   if(p.workspace!==quickScope.value.workspace||p.actor!==quickScope.value.actor)return
   if(!persistQuick({...p,reservationClosed:true}))throw Error('Unable to save reservation closure')
  }
 }catch{quickRecoveryNotice.value=l({lo:'ປິດການຈອງຍັງບໍ່ແນ່ນອນ. ຢ່າຂຶ້ນບິນຊ້ຳ.',th:'ยังไม่ยืนยันการปิดจอง อย่าสร้างบิลซ้ำ',en:'Reservation closure unconfirmed. Do not create a duplicate.'});return}
 finally{submittingOrder.value=false}
 await submitQuickOrder()
}
const orderReviewScope=computed(()=>JSON.stringify([activeAccount.value?.id,user.value?.id,activeSender.value]))
const orderReview=ref<ChatOrderReview|null>(null)
const unreadDraftMessages=computed(()=>quickOrderDialog.value?newChatOrderMessages(orderReview.value,orderReviewScope.value,activeChatMessages.value):[])
const reviewedChatSeq=computed(()=>reviewedInboundSequence(orderReview.value,orderReviewScope.value,activeChatMessages.value))
const needsDraftHistoryRefresh=computed(()=>activeChatMessages.value.some(m=>isInbound(m)&&!m.seq_id))
const newDraftMessageLabel=computed(()=>l({lo:'ມີຂໍ້ຄວາມໃໝ່ · ກວດກ່ອນຢືນຢັນ',th:'มีข้อความใหม่ · ตรวจสอบก่อนยืนยัน',en:'New customer messages · review before confirming'}))
const newDraftContact=computed(()=>suggestDraftContactUpdate(unreadDraftMessages.value))
function applyNewDraftContact(){
 if(!quickOrderDialog.value||!activeSender.value||pendingQuickOrder.value||submittingOrder.value||!newDraftContact.value)return
 const d=newDraftContact.value
 const destination=!!(d.address||d.addressUncertain||d.village||d.villageUncertain||d.branch||d.branchUncertain||d.district||d.province||d.regionUncertain)
 if(d.name||d.nameUncertain)recipient.name=d.name
 if(d.phone||d.phoneUncertain)recipient.phone=d.phone
 if(destination){
  recipient.address=d.address;quickOrderForm.branchId='';preferredDestinationName.value='';chatDraftBranch.value=d.branch
  if(d.branch||d.branchUncertain)quickOrderForm.deliveryCourier='Anousith Express'
 }
 const old=appliedChatSuggestion.value||d
 appliedChatSuggestion.value={...old,
  ...(d.name||d.nameUncertain?{name:d.name,nameUncertain:d.nameUncertain}:{}),
  ...(d.phone||d.phoneUncertain?{phone:d.phone,phoneUncertain:d.phoneUncertain}:{}),
  ...(destination?{address:d.address,addressUncertain:d.addressUncertain,village:d.village,villageUncertain:d.villageUncertain,branch:d.branch,branchUncertain:d.branchUncertain,district:d.district,province:d.province,regionUncertain:d.regionUncertain}:{})
 }
 // Keep the unread review gate until staff explicitly finishes checking all
 // messages, including possible changes to items or cancellation.
}
function acknowledgeDraftMessages(){if(!quickOrderDialog.value||!activeSender.value||pendingQuickOrder.value)return;orderReview.value=snapshotChatOrderReview(orderReviewScope.value,activeChatMessages.value);orderError.value=''}
const quickStep=ref<1|2>(1)
const sendConfirmation=ref(true)
const quickStepTitle=ref<HTMLElement>()
const quickDraft=useDraftStockReservation()
const {busy:quickHoldBusy}=quickDraft
async function changeQuickStep(step:1|2){
 if(submittingOrder.value||pendingQuickOrder.value||quickHoldBusy.value||step===quickStep.value)return
 orderError.value=""
 try{
  if(step===2){
   const workspace=activeAccount.value?.id,key=activeSender.value
   if(!workspace||!key||quickCartIssue.value)return
   const result=await quickDraft.acquire(workspace,quickWarehouse.value,cartItems.value.map(i=>i.line))
   if(!result)return
   if(workspace!==activeAccount.value?.id||key!==activeSender.value||!quickOrderDialog.value){await quickDraft.release();return}
   quickOrderForm.reservationId=result.id;quickOrderForm.reservationExpiresAt=result.expiresAt
  }else{
   if(!await quickDraft.release())throw new Error("Could not release draft; try again.")
   quickOrderForm.reservationId="";quickOrderForm.reservationExpiresAt=""
   await quickStock.refresh(quickIds.value,quickWarehouse.value)
  }
  quickStep.value=step;nextTick(()=>quickStepTitle.value?.focus())
 }catch(e:any){
  const status=Number(e?.statusCode||e?.response?.status||0)
  orderError.value=status===409?l({lo:'Stock ປ່ຽນແປງ · ກວດຈຳນວນໃໝ່',th:'สต็อกเปลี่ยนแปลง · ตรวจจำนวนใหม่',en:'Stock changed · check quantities again'}):l({lo:'ຈອງ Stock ບໍ່ສຳເລັດ · ລອງໃໝ່',th:'จองสต็อกไม่สำเร็จ · ลองใหม่',en:'Stock reservation failed · retry'})
 }
}
watch(quickOrderDialog,open=>{if(!open&&!pendingQuickOrder.value){void quickDraft.release();quickOrderForm.reservationId="";quickOrderForm.reservationExpiresAt=""}})

const invitation = ref('')
const preparing = ref(false)
async function inviteCustomer(send:boolean){
  const lead=leads.value[activeSender.value || '']
  const warehouse=quickOrderForm.warehouseId || warehouses.value.find((w: Warehouse)=>w.isDefault)?.id || warehouses.value[0]?.id
  if (!canInviteCustomer.value || !lead || !warehouse || preparing.value) return
  const key=requestKey
  preparing.value=true
  try {
    const result=await $fetch<{token:string}>('/api/proxy/api/v1/orders/invite',{method:'POST',retry:0,body:{lead:lead.id,warehouse,send}})
    if (requestKey===key) invitation.value=send?'Sent':location.origin+'/checkout#'+result.token
  } catch { if (requestKey===key) invitation.value='Unavailable. Check inbound message window, binding and send permissions.' }
  finally { preparing.value=false }
}
watch(()=>[quickOrderForm.warehouseId,quickOrderForm.productId,extraItems.value.length],()=>{invitation.value=''})
watch(activeSender, () => { shippingOrder.value=undefined; quickOrderDialog.value = false; pancakeDrawerOpen.value=false })
watch(()=>activeAccount.value?.id,()=>{draftConsumed.value={};appliedChatSuggestion.value=null;appliedChatCart.value=null;chatDraftBranch.value='';linkedOrder.value=undefined;shippingOrder.value=undefined;quickOrderDialog.value=false;leads.value={};conversations.value={};activeSender.value=null;inboxPhase.value='loading';inboxProblem.value=false;conversationLimit.value=60;historyRefreshAt=0;historyTask=undefined;evtSource.value?.close();if(import.meta.client){connectLiveChat();void fetchHistoryAndLeads()}})
watch(quickOrderDialog, async (open, _, cleanup) => {
  if (!open || !activeSender.value || pendingQuickOrder.value) return
  if(resumeRejectedQuick.value){if(!orderReview.value||orderReview.value.scope!==orderReviewScope.value)orderReview.value=snapshotChatOrderReview(orderReviewScope.value,activeChatMessages.value);quickStep.value=1;return}
  orderReview.value=snapshotChatOrderReview(orderReviewScope.value,activeChatMessages.value)
  let stale = false
  cleanup(() => { stale = true })
  const lead = leads.value[activeSender.value]
  const suggestion=chatOrderSuggestion.value;const suggestedCart=chatCartSuggestion.value;appliedChatCart.value=suggestedCart;appliedChatSuggestion.value=suggestion;chatDraftBranch.value=suggestion?.branch||''
  orderError.value=''
  quickStep.value=1
  sendConfirmation.value=true
  invitation.value=''
  requestKey = crypto.randomUUID()
  boundId.value = ''
  extraItems.value=[];userVariantKeys.clear()
  loadError.value = ''
  rememberDestination.value=true
  const newDestination=!!(suggestion?.branch||suggestion?.branchUncertain||suggestion?.district||suggestion?.province||suggestion?.regionUncertain||suggestion?.address||suggestion?.addressUncertain||suggestion?.village||suggestion?.villageUncertain)
  preferredDestinationName.value=newDestination?'':lead?.defaultAnousithBranchName||''
  Object.assign(quickOrderForm, { branchId:newDestination?'':lead?.defaultAnousithBranchId||'',carrierCategoryId:'46',productId:'', quantity:1, notes:'', warehouseId:'',deliveryCourier:warehouses.value.find((w:Warehouse)=>w.isDefault)?.defaultCourier|| (lead?.defaultAnousithBranchId?'Anousith Express':''),deliveryTracking:'', shippingFee:0 })
  Object.assign(recipient, { name:lead?.name || conversations.value[activeSender.value]?.find(m=>m.platform!=='system' && m.sender_name)?.sender_name || '', phone:normalizeLaoDraftPhone(lead?.phone || whatsappPhone(activeSenderSummary.value?.platform,activeSenderSummary.value?.senderId) || ''), address:lead?.address || '', method:'cod' })
  if(suggestion){
    if(suggestion.name||suggestion.nameUncertain)recipient.name=suggestion.name
    if(suggestion.phone||suggestion.phoneUncertain)recipient.phone=suggestion.phone
    if(suggestion.address||suggestion.addressUncertain)recipient.address=suggestion.address
    if(suggestion.branch||suggestion.branchUncertain)quickOrderForm.deliveryCourier='Anousith Express'
    const multi=suggestedCart?.reason==='review'?suggestedCart.items:undefined
    const first=multi?.[0]
    const ambiguous=suggestedCart?.reason==='ambiguous'
    quickOrderForm.productId=ambiguous?'':first?.productId||suggestion.productId
    quickOrderForm.quantity=ambiguous?0:first?.quantity??suggestion.quantity
    await nextTick();if(stale)return
    quickOrderForm.color=ambiguous?'':first?.color??suggestion.color;quickOrderForm.size=ambiguous?'':first?.size??suggestion.size
    userVariantKeys.add('primary')
    if(multi)extraItems.value=multi.slice(1).map(item=>{
      const key=crypto.randomUUID();userVariantKeys.add(key)
      return {key,productId:item.productId,color:item.color,size:item.size,quantity:item.quantity}
    })
  }
  if (lead?.id && lead.sourceType === 'ad') {
    const result = await $fetch<{productId:string}>('/api/proxy/api/v1/orders/bound/' + encodeURIComponent(lead.id)).catch(() => null)
    if (!stale && result) {
      boundId.value = result.productId
      if (!quickOrderForm.productId&&!suggestion?.productUncertain&&suggestedCart?.reason!=='ambiguous') quickOrderForm.productId = result.productId
    }
  }
})
const quotedPrice = computed(() => cartUnitPrice(selectedOrderProduct.value,quickOrderForm))
function cartUnitPrice(p:Product|undefined,line:{quantity:number;color:string;size:string}){
 if(!p)return 0
 try {
  const variants=JSON.parse(p.variants||'[]')||[]
  const variant=variants.find((v:{color:string,size:string})=>v.color===(line.color||'-')&&v.size===(line.size||'-'))
  if(variants.length&&(!variant||variant.disabled))return 0
  return Number(variant?.price??p.salePrice??0)
 }catch{return 0}
}
const extraQuote=(line:CartLine)=>cartUnitPrice(products.value.find(p=>p.id===line.productId),line)
const cartItems=computed(()=>[quickOrderForm,...extraItems.value].map(line=>{
 const product=products.value.find(p=>p.id===line.productId)
 return {line,product,price:cartUnitPrice(product,line)}
}))
const cartSubtotal=computed(()=>cartItems.value.reduce((sum,item)=>sum+item.price*Number(item.line.quantity||0),0))
const cartQuantity=computed(()=>cartItems.value.reduce((sum,item)=>sum+Number(item.line.quantity||0),0))
const rememberDestination=ref(true)
const preferredDestinationName=ref('')
const quickOrderPicker=ref<{selected?:{name:string;province?:string;district?:string;address?:string}}>()
const quickDeliveryAddress=computed(()=>{
 if(quickOrderForm.deliveryCourier==='Anousith Express'){
  const b=quickOrderPicker.value?.selected
  return b?[b.name,b.district,b.province,b.address].filter(Boolean).join(' · '):''
 }
 if(quickOrderForm.deliveryCourier==='Store Pickup')return l({lo:'ຮັບຢູ່ຮ້ານ',th:'รับที่ร้าน',en:'Store pickup'})
 return recipient.address.trim()
})
const quickCartIssue=computed(()=>{
  if(unreadDraftMessages.value.length)return newDraftMessageLabel.value
  if(!quickOrderForm.productId)return l({lo:'ເລືອກສິນຄ້າກ່ອນ',th:'เลือกสินค้าก่อน',en:'Choose a product.'})
  if(appliedChatSuggestion.value&&cartItems.value.some(i=>i.product&&((cartColors(i.line.productId).length&&!i.line.color)||(cartSizes(i.line.productId).length&&!i.line.size))))return l({lo:'ກວດສີ ແລະໄຊສ໌ຈາກແຊັດ',th:'ตรวจสีและไซซ์จากแชต',en:'Review color and size from chat'})
  if(cartItems.value.some(i=>!i.product||!Number.isFinite(i.price)||i.price<=0||!Number.isInteger(i.line.quantity)||i.line.quantity<1))return l({lo:'ກວດສິນຄ້າ, ລາຄາ ແລະ ຈຳນວນທຸກລາຍການ',th:'ตรวจสินค้า ราคา และจำนวนทุกรายการ',en:'Check each product, price and quantity.'})
  if(cartItems.value.some(i=>(i.product?.currency||'LAK')!==(selectedOrderProduct.value?.currency||'LAK')))return l({lo:'ສິນຄ້າຕ້ອງໃຊ້ສະກຸນເງິນດຽວກັນ',th:'สินค้าต้องใช้สกุลเงินเดียวกัน',en:'All items must use the same currency.'})
  if(!quickOrderForm.reservationId&&!quickStock.loading.value&&!quickStock.failed.value&&quickWarehouse.value&&cartItems.value.some(i=>i.line.productId&&!quickStock.configured.value.includes(i.line.productId)))return l({lo:'ສິນຄ້ານີ້ຍັງບໍ່ນັບ Stock ໃນສາງ. ກວດນັບກ່ອນຂາຍ.',th:'สินค้านี้ยังไม่ได้นับสต็อกในคลัง ตรวจนับก่อนขาย',en:'Stock not counted in this warehouse. Count before selling.'})
  if(!quickOrderForm.reservationId&&cartItems.value.some(i=>quickStock.available(i.line)===0))return l({lo:'ສີ/ຂະໜາດນີ້ໝົດ Stock. ເລືອກລາຍການອື່ນ.',th:'สี/ขนาดนี้หมดสต็อก เลือกตัวเลือกอื่น',en:'This variant is out of stock. Choose another.'})
  if(!quickWarehouse.value||(!quickOrderForm.reservationId&&!quickStock.check(cartItems.value.map(i=>i.line))))return l({lo:'ກວດ Stock ຂອງສາງທີ່ເລືອກ',th:'ตรวจสอบสต็อกคลังที่เลือก',en:'Check available stock in the selected warehouse.'})
  return ''
})
const quickOrderIssue=computed(()=>{
  if(quickCartIssue.value)return quickCartIssue.value
  if(!recipient.name.trim())return l({lo:'ປ້ອນຊື່ຜູ້ຮັບ',th:'กรอกชื่อผู้รับ',en:'Enter recipient name.'})
  if(!quickOrderForm.deliveryCourier)return l({lo:'ເລືອກຂົນສົ່ງ ຫຼື ຮັບເອງ',th:'เลือกขนส่งหรือรับเอง',en:'Choose delivery method.'})
  if(!normalizeLaoDraftPhone(recipient.phone))return l({lo:'ກວດເບີໂທລາວ (020 / 030 / +856)',th:'ตรวจสอบเบอร์ลาว (020 / 030 / +856)',en:'Enter a valid Lao recipient phone.'})
  if(quickOrderForm.deliveryCourier==='Anousith Express'&&(!quickOrderPicker.value?.selected?.district||!quickOrderPicker.value?.selected?.province))return l({lo:'ເລືອກແຂວງ ເມືອງ ແລະສາຂາປາຍທາງ',th:'เลือกจังหวัด เมือง และสาขาปลายทาง',en:'Select the verified destination province, district and branch.'})
  if(!quickDeliveryAddress.value)return l({lo:'ເລືອກສາຂາປາຍທາງ ຫຼື ໃສ່ທີ່ຢູ່',th:'เลือกสาขาปลายทางหรือใส่ที่อยู่',en:'Select a destination branch or enter an address.'})
  if(!Number.isFinite(Number(quickOrderForm.shippingFee||0))||Number(quickOrderForm.shippingFee||0)<0)return l({lo:'ກວດຄ່າສົ່ງ',th:'ตรวจค่าส่ง',en:'Check delivery fee.'})
  return ''
})
const selectedOrderTotal=computed(()=> (cartSubtotal.value+Number(quickOrderForm.shippingFee||0)).toLocaleString())
const quickStock=useCartStock()
const {loading:quickStockLoading,failed:quickStockFailed}=quickStock
const quickWarehouse=computed(()=>quickOrderForm.warehouseId||warehouses.value.find((w:Warehouse)=>w.isDefault)?.id||warehouses.value[0]?.id||'')
const quickOriginName=computed(()=>{const w=warehouses.value.find((w:Warehouse)=>w.id===quickWarehouse.value);return w?.defaultAnousithOriginId===quickOrderForm.shippingOriginBranchId?w?.defaultAnousithOriginName||'':''})
watch([quickWarehouse,quickOrderDialog],()=>{if(quickOrderDialog.value&&!resumeRejectedQuick.value){quickOrderForm.shippingOriginBranchId=warehouses.value.find((w:Warehouse)=>w.id===quickWarehouse.value)?.defaultAnousithOriginId||'';quickOrderForm.rememberOrigin=false}})
const quickIds=computed(()=>[...new Set(cartItems.value.map(i=>i.line.productId).filter(Boolean))].sort())
watch([()=>quickIds.value.join(','),quickWarehouse,quickOrderDialog],()=>{if(quickOrderDialog.value)void quickStock.refresh(quickIds.value,quickWarehouse.value)})
watch(quickStockLoading,loading=>{
 if(loading||quickStockFailed.value||!quickOrderDialog.value||quickStep.value!==1)return
 for(const [index,line] of [quickOrderForm,...extraItems.value].entries()){
  if((quickStock.available(line)??0)<line.quantity)useInitialVariant(line,index===0?'primary':extraItems.value[index-1]!.key,true)
 }
})

const availableColorsForQuickOrder = computed(() => {
  if (!selectedOrderProduct.value?.colors) return []
  return selectedOrderProduct.value.colors.split(',').map((s) => s.trim()).filter(Boolean)
})

const availableSizesForQuickOrder = computed(() => {
  if (!selectedOrderProduct.value?.sizes) return []
  return selectedOrderProduct.value.sizes.split(',').map((s) => s.trim()).filter(Boolean)
})

watch(() => quickOrderForm.productId, () => {
 userVariantKeys.delete('primary')
 quickOrderForm.color='';quickOrderForm.size=''
 useInitialVariant(quickOrderForm,'primary')
})



watch(() => leads.value[activeSender.value || ''], (l) => {
  if (l) {
    leadForm.phone = l.phone || ''
    leadForm.address = l.address || ''
    leadForm.notes = l.notes || ''
    leadForm.assignedUserId = l.assignedUserId || ''
    if (l.name) leadForm.name = l.name
  }
}, { deep: true })

const searchQuery = ref('')
const selectedStatusFilter = ref<string>('all')
const selectedChannelFilter=ref('all')
const selectedPageFilter=ref('all')
const chatFiltersOpen=ref(false)
const mobileSearchOpen=ref(false)
const adRepliesOnly=ref(false)
const chatFilterCount=computed(()=>[selectedStaffFilter.value,selectedChannelFilter.value,selectedPageFilter.value].filter(v=>v!=='all').length)

const parseTimestamp=normalizeChatTime

interface ConversationSummary {
  key:string
  senderId: string
  messages: ChatMessage[]
  lastMessage: ChatMessage | null
  lastTime: number
  lead?: Lead
  status: string
  senderName: string
  senderPic?: string
  platform: 'facebook' | 'whatsapp' | 'instagram' | 'system' | 'unknown'
  pageId: string
}

const allConversationsList = computed<ConversationSummary[]>(() => {
  const map = new Map<string, ConversationSummary>()

  for (const [key, msgs] of Object.entries(conversations.value)) {
    const senderId=msgs[0]?.sender_id||''
    if(!senderId)continue
    const lastMsg = (msgs && msgs.length > 0) ? msgs[msgs.length - 1] : null
    const lead = leads.value[key]
    const lastMsgTime = parseTimestamp(lastMsg?.timestamp)
    const leadUpdatedTime = parseTimestamp(lead?.updatedAt)
    const leadCreatedTime = parseTimestamp(lead?.createdAt)
    const lastTime = lastMsgTime||Math.max(leadUpdatedTime,leadCreatedTime,0)
    const status = (lead?.status || 'new').toLowerCase()
    const senderName = getSenderName(msgs) || lead?.name || `${l({lo:'ລູກຄ້າ',th:'ลูกค้า',en:'Customer'})} · ${senderId.slice(-4)}`
    const senderPic = getSenderPic(msgs)
    const pageId=msgs.find(m=>m.page_id)?.page_id||lead?.pageId||''
    const platforms=[...new Set(msgs.map(m=>m.platform).filter(p=>['facebook','instagram','whatsapp'].includes(p)))]
    const platform=platforms.length===1?platforms[0]!:platforms.length>1?'unknown':savedPlatform(pageId)

    map.set(key, {
      key,senderId,
      messages: msgs || [],
      lastMessage: lastMsg || null,
      lastTime,
      lead,
      status,
      senderName,
      senderPic,
      platform,
      pageId,
    })
  }

  for (const [key, lead] of Object.entries(leads.value)) {
    const senderId=lead.senderId
    if (!map.has(key) && lead.pageId) {
      const lastTime = Math.max(parseTimestamp(lead.updatedAt), parseTimestamp(lead.createdAt), 0)
      const senderName = lead.name || `${l({lo:'ລູກຄ້າ',th:'ลูกค้า',en:'Customer'})} · ${senderId.slice(-4)}`
      const platform = lead.sourceType === 'whatsapp' ? 'whatsapp' : savedPlatform(lead.pageId)

      map.set(key, {
        key,senderId,
        messages: [],
        lastMessage: null,
        lastTime,
        lead,
        status: (lead.status || 'new').toLowerCase(),
        senderName,
        senderPic: undefined,
        platform,
        pageId: lead.pageId || '',
      })
    }
  }

  const list = Array.from(map.values())
  // Sort descending: Recent activity at the very top!
  list.sort((a, b) => b.lastTime - a.lastTime)
  return list
})

const pageFilterOptions=computed(()=>[...new Set(allConversationsList.value.filter(c=>selectedChannelFilter.value==='all'||c.platform===selectedChannelFilter.value).map(c=>c.pageId).filter(Boolean))].map(id=>({id,name:channelLabel(id)})))
watch(selectedChannelFilter,()=>{selectedPageFilter.value='all'})
const filteredConversations = computed<ConversationSummary[]>(() => {
  let list = allConversationsList.value
  if(adRepliesOnly.value)list=list.filter(c=>c.lead?.sourceType==='ad')
  if(readFilter.value==='unread'&&readEvidenceReady.value)list=list.filter(c=>unreadFor(c.key)>0)
  if(selectedChannelFilter.value!=='all')list=list.filter(c=>c.platform===selectedChannelFilter.value)
  if(selectedPageFilter.value!=='all')list=list.filter(c=>c.pageId===selectedPageFilter.value)

  if (selectedStatusFilter.value !== 'all') {
    list = list.filter(c => c.status === selectedStatusFilter.value)
  }

  if (selectedStaffFilter.value === 'mine' && user.value?.id) {
    list = list.filter(c => c.lead?.assignedUserId === user.value?.id)
  } else if (selectedStaffFilter.value === 'unassigned') {
    list = list.filter(c => !c.lead?.assignedUserId)
  }

  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    list = list.filter(c => {
      const matchName = c.senderName.toLowerCase().includes(q)
      const matchId = c.senderId.toLowerCase().includes(q)
      const matchPage = (c.pageId+' '+channelLabel(c.pageId)).toLowerCase().includes(q)
      const matchAd = (c.lead?.sourceId || '').toLowerCase().includes(q)
      const matchPhone = (c.lead?.phone || '').toLowerCase().includes(q)
      const matchText = (c.lastMessage?.message || '').toLowerCase().includes(q)
      const matchTag = (c.lead?.tags || '').toLowerCase().includes(q)
      return matchName || matchId || matchPage || matchAd || matchPhone || matchText || matchTag
    })
  }

  return list
})

const shownConversations=computed(()=>filteredConversations.value.slice(0,conversationLimit.value))
watch([searchQuery,selectedStatusFilter,selectedStaffFilter,selectedChannelFilter,selectedPageFilter,readFilter,adRepliesOnly],()=>{conversationLimit.value=60})
// Keep only presentation state, never messages, drafts, tokens or pending sends.
// Conversation URLs still take precedence over the previous inbox mode.
let restoreListScroll:number|undefined
useListViewMemory('live-chat',()=>({
 search:searchQuery.value,status:selectedStatusFilter.value,staff:selectedStaffFilter.value,channel:selectedChannelFilter.value,page:selectedPageFilter.value,read:readFilter.value,ads:adRepliesOnly.value,filters:chatFiltersOpen.value,searchOpen:mobileSearchOpen.value,tab:inboxTab.value,limit:conversationLimit.value,scroll:conversationList.value?.scrollTop??savedConversationScroll
}),state=>{
 const requested=typeof route.query.c==='string'&&!!route.query.c
 if(!requested)inboxTab.value=state.tab
 searchQuery.value=state.search;selectedStatusFilter.value=state.status;selectedStaffFilter.value=state.staff;selectedChannelFilter.value=state.channel;readFilter.value=state.read;adRepliesOnly.value=state.ads;chatFiltersOpen.value=state.filters;mobileSearchOpen.value=state.searchOpen
 savedConversationScroll=state.scroll;restoreListScroll=state.scroll
 // Channel-change normally resets the page; restore the saved pair in order.
 void nextTick(()=>{selectedPageFilter.value=state.page;void nextTick(()=>{conversationLimit.value=state.limit})})
},['c'])
watch([conversationList,()=>shownConversations.value.length,inboxPhase,activeSender],()=>{
 if(restoreListScroll===undefined||!conversationList.value||inboxPhase.value!=='ready'||mobileInbox.value&&activeSender.value)return
 const top=restoreListScroll;restoreListScroll=undefined
 void nextTick(()=>{if(conversationList.value)conversationList.value.scrollTop=top})
},{flush:'post'})

const statusCounts = computed(() => {
  const counts: Record<string, number> = { all: allConversationsList.value.length }
  for (const opt of STATUS_OPTIONS) {
    counts[opt.key] = 0
  }
  for (const c of allConversationsList.value) {
    counts[c.status] = (counts[c.status] ?? 0) + 1
  }
  return counts
})

function inboxPreview(item:ConversationSummary){
 const m=item.lastMessage
 if(!m)return l({lo:'ຍັງບໍ່ມີຂໍ້ຄວາມ',th:'ยังไม่มีข้อความ',en:'No messages'})
 if(m.type==='order_created'&&m.platform==='system')return displayOrderNotice(m.message,m.type,m.platform)
 const media:Record<string,string>={image:l({lo:'ຮູບພາບ',th:'รูปภาพ',en:'Photo'}),video:l({lo:'ວິດີໂອ',th:'วิดีโอ',en:'Video'}),audio:l({lo:'ຂໍ້ຄວາມສຽງ',th:'ข้อความเสียง',en:'Voice message'}),file:l({lo:'ໄຟລ໌',th:'ไฟล์',en:'File'})}
 return (isOutgoing(m)?l({lo:'ຮ້ານ: ',th:'ร้าน: ',en:'You: '}):'')+(m.type==='wa_attachment'?waAttachmentLabel(m.message):media[m.type]||m.message||'…')
}
const activeSenderSummary = computed(() => {
  if (!activeSender.value) return null
  return allConversationsList.value.find(c => c.key === activeSender.value) || null
})

// The route watcher sets activeSender during SSR; initialize the summary first.
watch(() => activeSender.value, (id) => {
  if (id) {
    const l = leads.value[id]
    leadForm.name = l?.name || activeSenderSummary.value?.senderName || ''
    leadForm.phone = l?.phone || whatsappPhone(activeSenderSummary.value?.platform,activeSenderSummary.value?.senderId)
    leadForm.address = l?.address || ''
    leadForm.notes = l?.notes || ''
    leadForm.assignedUserId = l?.assignedUserId || ''
  } else {
    leadForm.name = ''
    leadForm.phone = ''
    leadForm.address = ''
    leadForm.notes = ''
    leadForm.assignedUserId = ''
  }
}, { immediate: true })

const activeLeadStatus = computed(() => {
  if (!activeSender.value) return 'new'
  return (leads.value[activeSender.value]?.status || 'new').toLowerCase()
})

const formatPancakeTime = (ts: string | number | undefined) => {
  if (!isMounted.value) return ''
  if (!ts) return ''
  if (ts === 'now') return l({ lo: 'ດຽວນີ້', th: 'ตอนนี้', en: 'Now' })
  const time = parseTimestamp(ts)
  if (!time) return ''
  const day=businessDateKey(time)
  if(day===businessDateKey())return formatBusinessTime(time)
  if(day===businessDateKey(Date.now()-86400000))return l({lo:'ມື້ວານ',th:'เมื่อวาน',en:'Yesterday'})
  return day?day.slice(8,10)+'/'+day.slice(5,7):''
}

const submittingOrder = ref(false)
const submitQuickOrder = async () => {
  if(submittingOrder.value||!quickRecoveryReady.value||!canOrder.value||(!activeSender.value&&!pendingQuickOrder.value))return
  const {workspace,actor}=quickScope.value
  let request=pendingQuickOrder.value
  const wasPending=!!request
  const key=request?.conversation||activeSender.value||''
  const sameScope=()=>workspace===quickScope.value.workspace&&actor===quickScope.value.actor
  if(!workspace||!actor||!key||request&&(request.workspace!==workspace||request.actor!==actor))return
  if(!request&&quickOrderIssue.value){orderError.value=quickOrderIssue.value;return}
  submittingOrder.value=true;quickRecoveryNotice.value='';recoveredOrder.value=undefined
  try {
    if(!request){
      if(quickOrderForm.reservationId){if(Date.parse(quickOrderForm.reservationExpiresAt)<=Date.now()){orderError.value=l({lo:"ການຈອງໝົດເວລາ. ກົດແກ້ສິນຄ້າເພື່ອຈອງໃໝ່.",th:"การจองหมดเวลา กลับไปแก้สินค้าเพื่อจองใหม่",en:"Draft expired. Edit items to reserve again."});return}}else await quickStock.refresh(quickIds.value,quickWarehouse.value)
      if(!sameScope()||key!==activeSender.value)return
      if(needsDraftHistoryRefresh.value)await fetchHistoryAndLeads(true)
      if(!sameScope()||key!==activeSender.value)return
      if(quickOrderIssue.value){orderError.value=quickOrderIssue.value;return}
      const prod=products.value.find(p=>p.id===quickOrderForm.productId)
      if(!prod)return
      const channel=activeSenderSummary.value
      const senderId=channel?.senderId
      const lead=leads.value[key]
      const pageId=channel?.pageId
      if(!workspace||!senderId||!pageId||channel?.platform==='unknown'||channel?.platform==='system'||lead&&lead.pageId!==pageId){orderError.value='Select a conversation with one verified channel.';return}
      const defaultWh=warehouses.value.find((w:Warehouse)=>w.isDefault)||warehouses.value[0]
      const whId=quickOrderForm.warehouseId||defaultWh?.id||''
      if(conversationKey(pageId,senderId)!==key){orderError.value='Conversation changed. Reopen the original chat.';return}
      const payload={
       senderId,leadId:lead?.id||undefined,pageId,warehouseId:whId,requestKey,confirmed:true,reservationId:quickOrderForm.reservationId||undefined,
       autoSendConfirmation:sendConfirmation.value && (channel.platform==='facebook'||channel.platform==='whatsapp'),
       chatReviewedSeq:reviewedChatSeq.value,
       customerName:recipient.name.trim(),customerPhone:normalizeLaoDraftPhone(recipient.phone),customerAddress:quickDeliveryAddress.value,
       shippingFee:Number(quickOrderForm.shippingFee||0),currency:prod.currency||'LAK',
       paymentStatus:recipient.method==='transfer'?'paid':'unpaid',paymentMethod:recipient.method,fulfillmentStatus:'confirmed',
       branchId:quickOrderForm.deliveryCourier==='Anousith Express'?quickOrderForm.branchId:'',
       shippingOriginBranchId:quickOrderForm.deliveryCourier==='Anousith Express'?quickOrderForm.shippingOriginBranchId||'':'',
       rememberOrigin:can('settings:update')&&quickOrderForm.deliveryCourier==='Anousith Express'&&!!quickOrderForm.shippingOriginBranchId&&quickOrderForm.rememberOrigin,
       rememberDestination:quickOrderForm.deliveryCourier==='Anousith Express'&&!!quickOrderForm.branchId&&rememberDestination.value,
       carrierCategoryId:quickOrderForm.deliveryCourier==='Anousith Express'?quickOrderForm.carrierCategoryId:'',
       deliveryCourier:quickOrderForm.deliveryCourier,deliveryTracking:supportsAutomaticShipping(quickOrderForm.deliveryCourier)?'':quickOrderForm.deliveryTracking||'',notes:quickOrderForm.notes,
       items:cartItems.value.map(({line,product,price})=>({productId:line.productId,productCode:product?.code,productName:product?.name,productImage:product?.imageUrl,color:line.color||'',size:line.size||'',quantity:line.quantity,unitPrice:price}))
      }
      request={workspace,actor,conversation:key,payload,reviewedThrough:orderReview.value?.through||0}
      if(!persistQuick(request)){orderError.value=l({lo:'ເກັບລະຫັດອໍເດີບໍ່ໄດ້. ຍັງບໍ່ສ້າງບິນ.',th:'เก็บรหัสออเดอร์ไม่ได้ ยังไม่ได้สร้างบิล',en:'Unable to retain request key. No order submitted.'});return}
      quickDraft.forget()
      quickOrderDialog.value=false
    }
    if(!request||!sameScope())return
    // A lost response may have committed and reduced stock. Replay the
    // identical request before checking stock again; backend idempotency wins.
    const createdOrder=await $fetch<Order>('/api/proxy/api/v1/orders',{method:'POST',retry:0,headers:{'X-Packdee-Workspace':workspace||''},body:request.payload})
    if(!createdOrder?.id||!createdOrder.orderNumber||createdOrder.pageId!==request.payload.pageId||createdOrder.senderId!==request.payload.senderId)throw Error('Order response does not match original conversation')
    clearQuick(request)
    if(!sameScope())return
    recoveredOrder.value=createdOrder;quickRecoveryNotice.value=l({lo:'ຢືນຢັນອໍເດີແລ້ວ',th:'ยืนยันออเดอร์แล้ว',en:'Order confirmed'})
    if(key!==activeSender.value)return
    if(createdOrder.warehouse){const wh=warehouses.value.find((w:Warehouse)=>w.id===createdOrder.warehouseId);if(wh)Object.assign(wh,createdOrder.warehouse)}
    const remembered=request.payload.rememberDestination
    if(remembered&&createdOrder.leadId&&createdOrder.branchId){
      const c=activeSenderSummary.value
      const existing=leads.value[key]
      if(c)leads.value[key]={...existing,id:createdOrder.leadId,accountId:workspace||'',pageId:c.pageId,senderId:c.senderId,sourceType:existing?.sourceType||'message',sourceId:existing?.sourceId||'',status:'purchased',name:createdOrder.customerName,phone:createdOrder.customerPhone,address:createdOrder.customerAddress,defaultAnousithBranchId:createdOrder.branchId,defaultAnousithBranchName:createdOrder.branchName}
    }
    orderError.value=''
    quickOrderForm.reservationId='';quickOrderForm.reservationExpiresAt=''
    if(request.payload.pageId&&key===activeSender.value&&request.reviewedThrough)draftConsumed.value={...draftConsumed.value,[key]:Math.max(draftConsumed.value[key]||0,request.reviewedThrough)}
    linkedOrder.value=createdOrder;quickOrderDialog.value=false
    if(can('orders:update')&&supportsAutomaticShipping(createdOrder.deliveryCourier)&&!createdOrder.deliveryTracking&&!createdOrder.carrierSyncState){
      await nextTick();if(sameScope()&&key===activeSender.value)shippingOrder.value=createdOrder
    }
  }catch(err:any){
    if(!sameScope())return
    const status=err?.statusCode||err?.response?.status
    if(request&&(clearRejectedManual(status,checkoutErrorCode(err),wasPending,!!request.reservationClosed)||status===409&&checkoutErrorCode(err)==='chat_changed'||!wasPending&&status===400&&checkoutErrorCode(err)==='reservation_unavailable')){
      clearQuick(request)
      if(!request.reservationClosed&&request.payload.reservationId){
        try{await $fetch('/api/proxy/api/v1/stock-reservations/'+encodeURIComponent(String(request.payload.reservationId)),{method:'DELETE',retry:0,headers:{'X-Packdee-Workspace':workspace}})}catch{}
      }
      if(!sameScope())return
      if(!wasPending&&activeSender.value===key){
        if(checkoutErrorCode(err)==='chat_changed')await fetchHistoryAndLeads(true)
        if(!sameScope()||activeSender.value!==key)return
        quickOrderForm.reservationId='';quickOrderForm.reservationExpiresAt=''
        requestKey=crypto.randomUUID()
        orderError.value=l(chatOrderRejectionLabels[chatOrderRejectionReason(err) as keyof typeof chatOrderRejectionLabels])
        resumeRejectedQuick.value=true
        quickOrderDialog.value=true
        await nextTick()
        resumeRejectedQuick.value=false
        await quickStock.refresh(quickIds.value,quickWarehouse.value)
        return
      }
      quickRecoveryNotice.value=request.reservationClosed?l({lo:'ກວດແລ້ວ: ຍັງບໍ່ມີບິນ. ສ້າງໃໝ່ໄດ້.',th:'ตรวจแล้ว ยังไม่มีบิล สร้างใหม่ได้',en:'Verified: no order was created. Start again.'}):l({lo:'ອໍເດີບໍ່ຜ່ານ. ກວດສິນຄ້າແລ້ວສ້າງໃໝ່.',th:'ออเดอร์ไม่ผ่าน ตรวจสินค้าแล้วสร้างใหม่',en:'Order rejected. Review and start again.'})
    }else quickRecoveryNotice.value=l({lo:'ຍັງບໍ່ຢືນຢັນຜົນ. ລອງອໍເດີເດີມຄືນ (ບໍ່ຊ້ຳບິນ).',th:'ยังไม่ยืนยันผล ลองออเดอร์เดิมอีกครั้ง (ไม่สร้างซ้ำ)',en:'Order result unconfirmed. Retry the same order without duplication.'})
  }finally{submittingOrder.value=false}
}

// One explicit native button, only for a single safe URL. A normal message
// remains available with the existing send action.
const nativeLink = computed(() => {
  const message=inputMessage.value.trim()
  if(Array.from(message).length>640)return undefined
  return singleNativeChatLink(message)
})
const actionAttempts=ref<Record<string,number>>({})
const actionGuardKey=(workspace:string|undefined,conversation:string|null,kind:string,signature:string)=>JSON.stringify([workspace,conversation,kind,signature])
const currentButtonKey=computed(()=>actionGuardKey(activeAccount.value?.id,activeSender.value,'button',inputMessage.value.trim()))
const chatActionBlocked=(key:string)=>!!actionAttempts.value[key]
type ChatActionBody={message?:string;button_url?:string;button_title?:string;platform?:string;media_id?:string}
type ChatActionScope={workspace:string;actor:string;conversation:string;pageId:string;recipientId:string}
function queueChatAction(scope:ChatActionScope,guard:string,body:ChatActionBody,kind:string,preview:string){
  const {workspace,actor,conversation,pageId,recipientId}=scope
  if(!canReply.value||!import.meta.client||!workspace||!actor||!conversation||!pageId||!recipientId||chatActionBlocked(guard))return false
  if(pendingOutbox.value.filter(x=>x.workspace===workspace&&x.actor===actor&&x.localState==='pending').length>=50)return false
  const clientID=crypto.randomUUID(),mid='packdee-action:'+clientID
  const pending:PendingChat={id:mid,mid,inbound:false,workspace,actor,conversation,page_id:pageId,sender_id:recipientId,platform:'system',type:kind,timestamp:String(Date.now()),message:preview,localState:'pending'}
  actionAttempts.value={...actionAttempts.value,[guard]:Infinity}
  pendingOutbox.value=[...pendingOutbox.value,pending]
  loadError.value='';sendSuccessNotice.value=''
  scrollToBottom()
  const sameAccount=()=>workspace===activeAccount.value?.id&&actor===String(user.value?.id||'')
  const setState=(state:'unknown'|'failed')=>{pendingOutbox.value=pendingOutbox.value.map(x=>x.mid===mid?{...x,localState:state}:x)}
  queueConversationSend(JSON.stringify([workspace,conversation]),async()=>{
    try{
      if(!sameAccount()||!canReply.value){setState('failed');return}
      const res=await $fetch<{status:string;button_sent?:boolean;message_event?:ChatMessage}>('/api/proxy/api/v1/chat/send',{
        method:'POST',retry:0,headers:{'X-Packdee-Workspace':workspace},
        body:{page_id:pageId,recipient_id:recipientId,...body,client_action_id:clientID}
      })
      if(!sameAccount()){setState('unknown');return}
      const ack=res.message_event
      if(res.status!=='success'||(body.button_url&&!res.button_sent)||!ack||ack.mid!==mid||ack.page_id!==pageId||ack.sender_id!==recipientId){setState('unknown');return}
      mergeMessages([ack])
      pendingOutbox.value=pendingOutbox.value.filter(x=>x.mid!==mid)
    }catch(error:any){
      const status=Number(error?.statusCode||error?.response?.status||0)
      setState(status>=400&&status<500&&status!==409?'failed':'unknown')
    }finally{
      // Keep identical taps blocked through the provider attempt and the
      // durable server guard window; never automatically resend ambiguity.
      const expiry=Date.now()+120000
      actionAttempts.value={...actionAttempts.value,[guard]:expiry}
      setTimeout(()=>{if(actionAttempts.value[guard]===expiry){const next={...actionAttempts.value};delete next[guard];actionAttempts.value=next}},120000)
    }
  })
  return true
}
function sendNativeButton(){
  const link=nativeLink.value,channel=activeSenderSummary.value,workspace=activeAccount.value?.id,conversation=activeSender.value,actor=String(user.value?.id||'')
  const message=inputMessage.value.trim(),guard=currentButtonKey.value
  if(!canReply.value||!link||!workspace||!actor||!conversation||!channel?.pageId||!channel.senderId||!['facebook','whatsapp'].includes(channel.platform)||chatActionBlocked(guard))return
  if(queueChatAction({workspace,actor,conversation,pageId:channel.pageId,recipientId:channel.senderId},guard,{platform:channel.platform,message,button_url:link.url,button_title:l({lo:'ເປີດ Link',th:'เปิด Link',en:'Open Link'})},'text',message)){
    // Clear only the draft that was enqueued. Another conversation is free
    // to type and send immediately, before this provider confirms.
    if(inputMessage.value.trim()===message)inputMessage.value=''
  }
}

function queueReplySet(item:ReplyCodeItem,clearTypedCode=false){
  const workspace=activeAccount.value?.id,actor=String(user.value?.id||''),conversation=activeSender.value,channel=activeSenderSummary.value
  const guard=replyScope(item)
  if(!canReply.value||!workspace||!actor||!conversation||!channel?.pageId||!channel.senderId||channel.platform==='unknown'||replyBlocked(item)||!import.meta.client)return false
  const attempt=crypto.randomUUID()
  const pageId=channel.pageId,recipient=channel.senderId
  const sameAccount=()=>workspace===activeAccount.value?.id&&actor===String(user.value?.id||'')
  const expiry=Date.now()+120000
  replyAttempts.value={...replyAttempts.value,[guard]:expiry}
  replyStatus.value={...replyStatus.value,[guard]:'pending'}
  if(clearTypedCode)inputMessage.value=''
  loadError.value='';sendSuccessNotice.value=''
  // Separate queues per conversation: one slow provider cannot block a different customer.
  queueConversationSend(JSON.stringify([workspace,conversation]),async()=>{
    try{
      if(!sameAccount()||!canReply.value){replyStatus.value={...replyStatus.value,[guard]:'unknown'};return}
      const res=await $fetch<{status:string;reply_set_sent?:boolean;message_events?:ChatMessage[]}>('/api/proxy/api/v1/chat/send',{
        method:'POST',retry:0,headers:{'X-Packdee-Workspace':workspace},
        body:{page_id:pageId,recipient_id:recipient,message:item.code,reply_set_id:item.replySetId||'',reply_set_attempt_id:attempt}
      })
      if(!sameAccount()){replyStatus.value={...replyStatus.value,[guard]:'unknown'};return}
      if(!res.reply_set_sent||!Array.isArray(res.message_events))throw Error('Reply not confirmed')
      mergeMessages(res.message_events.filter(x=>x.page_id===pageId&&x.sender_id===recipient))
      replyStatus.value={...replyStatus.value,[guard]:'sent'}
    }catch(error:any){
      replyStatus.value={...replyStatus.value,[guard]:'unknown'}
    }finally{
      // Keep a short duplicate guard through the request and refresh window.
      setTimeout(()=>{if(replyAttempts.value[guard]===expiry){const next={...replyAttempts.value};delete next[guard];replyAttempts.value=next;const statuses={...replyStatus.value};delete statuses[guard];replyStatus.value=statuses}},Math.max(0,expiry-Date.now()))
    }
  })
  return true
}

const mediaLibraryOpen=ref(false)
const mediaLibraryWorkspace=ref('')
const mediaLibraryChat=ref('')
const lightboxOpen = ref(false)
const lightboxUrl = ref('')
const lightboxType = ref<'image' | 'video'>('image')

const openLightbox = (url: string, type: 'image' | 'video' = 'image') => {
  if (!url) return
  lightboxUrl.value = url
  lightboxType.value = type
  lightboxOpen.value = true
}

const triggerMediaPick=()=>{if(!canReply.value||!activeSender.value||!activeAccount.value?.id)return;mediaLibraryWorkspace.value=activeAccount.value.id;mediaLibraryChat.value=activeSender.value;mediaLibraryOpen.value=true}
watch([activeSender,()=>activeAccount.value?.id],()=>{mediaLibraryOpen.value=false})
async function sendSavedMedia(id:string,asset:{id:string;kind:'image'|'video'|'audio';url:string}){
  const channel=activeSenderSummary.value,workspace=mediaLibraryWorkspace.value,conversation=mediaLibraryChat.value,actor=String(user.value?.id||'')
  if(!canReply.value||!workspace||!actor||workspace!==activeAccount.value?.id||conversation!==activeSender.value||!channel?.pageId||!channel.senderId||channel.platform==='unknown'||asset?.id!==id||!asset.url||!['image','video','audio'].includes(asset.kind))throw new Error('Conversation changed')
  const guard=actionGuardKey(workspace,conversation,'media',id)
  if(!queueChatAction({workspace,actor,conversation,pageId:channel.pageId,recipientId:channel.senderId},guard,{media_id:id},asset.kind,asset.url))throw new Error('Action already queued')
}

let reconnectTimeout: any = null

const messageKey = (msg: ChatMessage) => msg.provider_mid?JSON.stringify([msg.page_id,msg.sender_id,msg.provider_mid]):msg.mid&&(msg.inbound===true||(msg.mid.startsWith('packdee-outbox:')||msg.mid.startsWith('packdee-action:')))?JSON.stringify([msg.page_id,msg.sender_id,msg.platform,msg.mid]): msg.seq_id&&msg.platform==='system'?JSON.stringify([msg.page_id,msg.sender_id,msg.seq_id]): `${msg.page_id}|${msg.sender_id}|${msg.platform}|${msg.timestamp}|${msg.type}|${msg.message}`
const mergeMessages = (items: ChatMessage[]) => {
  const viewport=messagesContainer.value
  const nearBottom=!viewport||viewport.scrollHeight-viewport.scrollTop-viewport.clientHeight<100
  const oldActive=activeSender.value
  const byKey = new Map<string, ChatMessage>()
  for (const list of Object.values(conversations.value)) for (const item of list) byKey.set(messageKey(item), item)
  for(const item of items){
    const key=messageKey(item),prior=byKey.get(key)
    // An SSE echo can arrive before or after the durable history record.
    // Never erase a persisted sequence with an unpersisted event.
    // Read cursors keep the earliest durable sequence of a replay.
    // Order review separately retains the latest observed durable sequence,
    // so legacy duplicate rows cannot make a valid draft impossible to confirm.
    const reviewSeq=Math.max(prior?.review_seq||prior?.seq_id||0,item.seq_id||0)
    byKey.set(key,{...prior,...item,id:key,seq_id:mergeChatSeq(prior?.seq_id,item.seq_id),review_seq:reviewSeq||undefined})
  }
  const next: Record<string, ChatMessage[]> = {}
  for (const item of byKey.values()) if(item.page_id&&item.sender_id)(next[conversationKey(item.page_id,item.sender_id)] ||= []).push(item)
  for (const list of Object.values(next)) {
    list.sort((a,b) => {
      const timeA=parseTimestamp(a.timestamp)
      const timeB=parseTimestamp(b.timestamp)
      return timeA - timeB
    })
  }
  conversations.value = next
  const acknowledged=new Set(items.filter(x=>(x.mid?.startsWith('packdee-outbox:')||x.mid?.startsWith('packdee-action:'))).map(x=>x.mid))
  if(acknowledged.size)pendingOutbox.value=pendingOutbox.value.filter(x=>!acknowledged.has(x.mid))
  if(activeSender.value&&!allConversationsList.value.some(c=>c.key===activeSender.value)){
    const raw=activeSender.value
    const matches=allConversationsList.value.filter(c=>c.senderId===raw)
    activeSender.value=matches.length===1?matches[0]!.key:null
  }
  if (!activeSender.value && !route.query.c && allConversationsList.value.length) {
    if (typeof window !== 'undefined' && window.innerWidth > 640) {
      activeSender.value = allConversationsList.value[0]?.key || null
    }
  }
  if(nearBottom||oldActive!==activeSender.value)scrollToBottom()
}

const fetchHistoryAndLeads = async (_silent = false) => {
  const workspace=activeAccount.value?.id
  if(!workspace)return
  if(historyTask?.workspace===workspace)return historyTask.promise
  const ticket:NonNullable<typeof historyTask>={workspace,promise:Promise.resolve()}
  historyTask=ticket
  ticket.promise=(async()=>{
    try{
      const [historyRes, leadsRes] = await Promise.allSettled([
        $fetch<{items: ChatMessage[];readCursors?:ReadCursor[]|null}>('/api/proxy/api/v1/chat/history',{headers:{'X-Packdee-Workspace':workspace},retry:0}),
        $fetch<{items: Lead[]}>('/api/proxy/api/v1/leads',{headers:{'X-Packdee-Workspace':workspace},retry:0})
      ])
      if(historyTask!==ticket||workspace!==activeAccount.value?.id)return
      const historyOK=historyRes.status==='fulfilled'&&Array.isArray(historyRes.value.items)
      const leadsOK=leadsRes.status==='fulfilled'&&Array.isArray(leadsRes.value.items)
      // Keep the last verified data when either read fails; never replace leads with a fake empty list.
      if(leadsOK&&leadsRes.status==='fulfilled'){
        const fresh:Record<string,Lead>={}
        for(const lead of leadsRes.value.items){if(!lead.pageId||!lead.senderId)continue;const key=conversationKey(lead.pageId,lead.senderId);const old=fresh[key];if(!old||parseTimestamp(old.updatedAt)<parseTimestamp(lead.updatedAt))fresh[key]=lead}
        leads.value=fresh
      }
      if(historyOK&&historyRes.status==='fulfilled'){applyReadCursors(historyRes.value.readCursors);mergeMessages(historyRes.value.items);scheduleRead()}
      inboxProblem.value=!historyOK||!leadsOK
      inboxPhase.value=historyOK&&leadsOK?'ready':allConversationsList.value.length?'ready':'error'
    }finally{
      if(historyTask===ticket&&workspace===activeAccount.value?.id){
        historyRefreshAt=Date.now()
        historyTask=undefined
      }
    }
  })()
  return ticket.promise
}

const connectLiveChat = () => {
  if (evtSource.value) {
    evtSource.value.close()
    evtSource.value = null
  }

  const streamWorkspace=activeAccount.value?.id
  const url = '/api/proxy/api/v1/chat/stream'
  try {
    const es = new EventSource(url)
    evtSource.value = es

    es.onopen = async () => {
      if(streamWorkspace!==activeAccount.value?.id){es.close();return}
      liveConnected.value = true
      await fetchHistoryAndLeads(true)
    }

    es.onmessage = (event) => {
      if(streamWorkspace!==activeAccount.value?.id){es.close();return}
      let data: ChatMessage
      try {
        data = JSON.parse(event.data) as ChatMessage
      } catch {
        return
      }
      if(streamWorkspace)alertIncomingMessage(streamWorkspace,data)
      if (data.type !== 'lead_alert') {
        mergeMessages([data])
      }
      // Confirmed message events already contain the exact message. Only lead
      // notifications need an immediate history/lead sync; periodic recovery
      // handles missed events without reloading once per outbound item.
      if(data.type==='lead_alert')void fetchHistoryAndLeads(true)
    }

    es.onerror = () => {
      if(streamWorkspace!==activeAccount.value?.id){es.close();return}
      liveConnected.value = false
      es.close()
      evtSource.value = null
      clearTimeout(reconnectTimeout)
      reconnectTimeout = setTimeout(() => {
        connectLiveChat()
      }, 5000)
    }
  } catch {
    liveConnected.value = false
  }
}

onMounted(() => {
  isMounted.value = true
  if (import.meta.server) return
  restorePendingQuick()
  if (route.query.c && typeof route.query.c === 'string') {
    activeSender.value = String(route.query.c);readTarget.value=activeSender.value
  }
  window.addEventListener('focus',scheduleRead);document.addEventListener('visibilitychange',scheduleRead)
  window.addEventListener('resize',onMessageViewportResize);window.visualViewport?.addEventListener('resize',onMessageViewportResize)
  connectLiveChat()
  void fetchHistoryAndLeads()
  pollTimer = setInterval(() => { if(!liveConnected.value||Date.now()-historyRefreshAt>=15000)void fetchHistoryAndLeads(true) }, 3000)
})

onUnmounted(() => {
  window.removeEventListener('focus',scheduleRead);document.removeEventListener('visibilitychange',scheduleRead)
  window.removeEventListener('resize',onMessageViewportResize);window.visualViewport?.removeEventListener('resize',onMessageViewportResize)
  messageViewportObserver?.disconnect();cancelAnimationFrame(resizeFrame)
  if (evtSource.value) {
    evtSource.value.close()
  }
  clearTimeout(reconnectTimeout)
  historyTask=undefined
  if (pollTimer) clearInterval(pollTimer)
})

const formatTime = (ts: string) => {
  if (!isMounted.value) return ''
  if (ts === 'now') return l({lo:'ດຽວນີ້',th:'เมื่อสักครู่',en:'Just now'})
  const time=parseTimestamp(ts)
  return time?formatBusinessTime(time):''
}
</script>

<template>
  <div class="chat-page" :class="{'has-recovery':pendingQuickOrder||quickRecoveryNotice||quickRecoveryError}">
    <div v-if="pendingQuickOrder||quickRecoveryNotice||quickRecoveryError" class="quick-recovery" role="status">
      <template v-if="pendingQuickOrder">
        <strong>{{l({lo:'ອໍເດີ Chat ຍັງບໍ່ຢືນຢັນ',th:'ออเดอร์แชทยังไม่ยืนยัน',en:'Unconfirmed chat order'})}} · {{channelLabel(String(pendingQuickOrder.payload.pageId))}} · {{pendingQuickOrder.payload.customerName}}</strong>
        <p>{{quickRecoveryNotice||l({lo:'ກວດບິນເດີມກ່ອນສ້າງໃໝ່ ຢ່າເກັບເງິນຊ້ຳ.',th:'ตรวจบิลเดิมก่อนสร้างใหม่ อย่าเก็บเงินซ้ำ',en:'Resolve the original order before creating another. Do not collect twice.'})}}</p>
        <div class="quick-recovery-actions"><button type="button" :disabled="submittingOrder" @click="submitQuickOrder">{{l({lo:'ກວດອໍເດີເດີມ',th:'ตรวจออเดอร์เดิม',en:'Retry same order'})}}</button><button v-if="pendingQuickOrder.payload.reservationId&&!pendingQuickOrder.reservationClosed" type="button" :disabled="submittingOrder" @click="closeQuickReservation">{{l({lo:'ປິດການຈອງ ແລະກວດ',th:'ปิดการจองและตรวจ',en:'Close reservation & verify'})}}</button></div>
      </template>
      <template v-else-if="quickRecoveryError"><strong>{{l({lo:'ອ່ານອໍເດີຄ້າງບໍ່ໄດ້',th:'อ่านออเดอร์ค้างไม่ได้',en:'Pending order state unavailable'})}}</strong><button @click="restorePendingQuick">{{l({lo:'ໂຫຼດຄືນ',th:'โหลดใหม่',en:'Reload'})}}</button></template>
      <template v-else><span>{{quickRecoveryNotice}}</span> <NuxtLink v-if="recoveredOrder" :to="{path:'/orders',query:{order:recoveredOrder.id}}">{{recoveredOrder.orderNumber}}</NuxtLink><button type="button" @click="quickRecoveryNotice='';recoveredOrder=undefined" aria-label="Dismiss">×</button></template>
    </div>
  <CommentInbox v-if="inboxTab==='comments'" :key="activeAccount?.id" :reply-sets="replySets" @messages="inboxTab='messages'"/>
  <div v-else class="chat-layout" :class="{ 'mobile-in-chat': activeSender }">
    <div v-if="!mobileInbox||!activeSender" class="chat-sidebar" :class="{ 'mobile-hidden': activeSender }">
      <div class="sidebar-header" :class="{'filters-expanded':chatFiltersOpen,'search-expanded':mobileSearchOpen||!!searchQuery}">
        <AppHeader v-if="mobileInbox" inbox class="mobile-inbox-top">
          <template #status><span class="mobile-connection-state" role="status" :aria-label="liveConnected?'Real-time':l({lo:'ກຳລັງເຊື່ອມຕໍ່',th:'กำลังเชื่อมต่อ',en:'Connecting'})" :title="liveConnected?'Real-time':'Connecting'" :class="{online:liveConnected}"/></template>
          <button type="button" class="inbox-icon-action" :aria-expanded="chatFiltersOpen" :aria-label="l({lo:'ກອງ',th:'กรอง',en:'Filter'})" @click="chatFiltersOpen=!chatFiltersOpen"><v-icon icon="mdi-tune-variant" size="22"/><i v-if="chatFilterCount||selectedStatusFilter!=='all'" class="filter-indicator"/></button>
          <button type="button" class="inbox-icon-action" :aria-expanded="mobileSearchOpen||!!searchQuery" :aria-label="l({lo:'ຄົ້ນຫາແຊັດ',th:'ค้นหาแชท',en:'Search chats'})" @click="mobileSearchOpen=!mobileSearchOpen;if(!mobileSearchOpen)searchQuery=''"><v-icon icon="mdi-magnify" size="24"/></button>
        </AppHeader>
          <AppPageHeader class="desktop-inbox-head" :title="l({lo:'ກ່ອງຂໍ້ຄວາມ',th:'กล่องข้อความ',en:'Live inbox'})">
          <span class="live-state" :class="{online:liveConnected}"><i/>{{ liveConnected ? l({lo:'Real-time',th:'Real-time',en:'Live'}) : l({lo:'ກຳລັງເຊື່ອມຕໍ່...',th:'กำลังเชื่อมต่อ...',en:'Connecting'}) }}</span>
        </AppPageHeader>
        <div class="inbox-channel-tabs" role="group" :aria-label="l({lo:'ກ່ອງຂໍ້ຄວາມ',th:'กล่องข้อความ',en:'Inbox'})"><button type="button" aria-pressed="true">{{l({lo:'ຂໍ້ຄວາມ',th:'ข้อความ',en:'Messages'})}}</button><button type="button" aria-pressed="false" @click="openComments">{{l({lo:'Comment',th:'ความคิดเห็น',en:'Comments'})}}</button></div>
        <AppListControls class="inbox-search-controls" v-model:search="searchQuery"
           :search-label="l({lo:'ຄົ້ນຫາແຊັດ',th:'ค้นหาแชท',en:'Search chats'})">
          <button type="button" class="inbox-filter-toggle" :aria-expanded="chatFiltersOpen" @click="chatFiltersOpen=!chatFiltersOpen"><v-icon icon="mdi-filter-variant" size="22"/><span>{{l({lo:'ກອງ',th:'กรอง',en:'Filter'})}}<template v-if="chatFilterCount"> ({{chatFilterCount}})</template></span></button>
        </AppListControls>
        <div class="inbox-read-filters" role="group" :aria-label="l({lo:'ສະຖານະອ່ານ',th:'สถานะการอ่าน',en:'Read status'})">
          <button type="button" :aria-pressed="readFilter==='all'&&!adRepliesOnly&&(!mobileInbox||selectedStatusFilter==='all')" @click="readFilter='all';adRepliesOnly=false;if(mobileInbox)selectedStatusFilter='all'">{{l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'})}}</button>
          <button type="button" :disabled="!readEvidenceReady" :aria-pressed="readFilter==='unread'" @click="readFilter='unread'">{{l({lo:'ຍັງບໍ່ອ່ານ',th:'ยังไม่ได้อ่าน',en:'Unread'})}} <span v-if="readEvidenceReady&&unreadChats" class="read-filter-count">{{unreadChats}}</span></button>
          <button type="button" class="mobile-quick-filter" :aria-pressed="selectedStatusFilter==='new'" @click="selectedStatusFilter=selectedStatusFilter==='new'?'all':'new'">{{l({lo:'ໃໝ່',th:'ใหม่',en:'New'})}}</button>
          <button type="button" class="mobile-quick-filter" :aria-pressed="adRepliesOnly" @click="adRepliesOnly=!adRepliesOnly">{{l({lo:'ຈາກ Ads',th:'จาก Ads',en:'Ad replies'})}}</button>
        </div>
        <p v-if="inboxPhase==='ready'&&(!readEvidenceReady||readWriteError)" class="read-evidence-warning" role="status">{{l({lo:'ຍັງກວດສະຖານະອ່ານບໍ່ໄດ້',th:'ยังตรวจสถานะการอ่านไม่ได้',en:'Read status could not be verified.'})}}</p>
        <!-- Pancake Status Filter Tabs -->
        <div class="status-filters">
          <button
            type="button"
            class="filter-pill"
            :class="{ active: selectedStatusFilter === 'all' }" :aria-pressed="selectedStatusFilter==='all'"
            @click="selectedStatusFilter = 'all'"
          >
            {{ l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'}) }}
            <span class="filter-count">{{ statusCounts.all || 0 }}</span>
          </button>
          <button
            v-for="opt in STATUS_OPTIONS"
            :key="opt.key"
            type="button"
            class="filter-pill"
            :class="{ active: selectedStatusFilter === opt.key }" :aria-pressed="selectedStatusFilter===opt.key"
            :style="selectedStatusFilter === opt.key ? { backgroundColor: opt.bg, borderColor: opt.color, color: opt.color } : {}"
            @click="selectedStatusFilter = opt.key"
          >
            <span class="status-dot" :style="{ backgroundColor: opt.color }"></span>
            {{ l(opt.label) }}
            <span class="filter-count" v-if="statusCounts[opt.key]">{{ statusCounts[opt.key] }}</span>
          </button>
        </div>

        <!-- Pancake Staff Filter -->
        <div class="staff-filter-row" v-if="chatFiltersOpen && teamMembers.length > 0">
          <button
            type="button"
            class="staff-filter-btn"
            :class="{ active: selectedStaffFilter === 'all' }"
            @click="selectedStaffFilter = 'all'"
          >
            {{ l({lo:'ທຸກແອດມິນ',th:'ทุกแอดมิน',en:'All Staff'}) }}
          </button>
          <button
            type="button"
            class="staff-filter-btn"
            :class="{ active: selectedStaffFilter === 'mine' }"
            @click="selectedStaffFilter = 'mine'"
          >
            <v-icon icon="mdi-account" size="18" class="mr-1"/>
            {{ l({lo:'ຂອງຂ້ອຍ',th:'ของฉัน',en:'My Chats'}) }}
          </button>
          <button
            type="button"
            class="staff-filter-btn"
            :class="{ active: selectedStaffFilter === 'unassigned' }"
            @click="selectedStaffFilter = 'unassigned'"
          >
            {{ l({lo:'ຍັງບໍ່ມອບໝາຍ',th:'ยังไม่มอบหมาย',en:'Unassigned'}) }}
          </button>
        </div>
      </div>

      <div v-if="chatFiltersOpen" class="channel-filters">
        <select v-model="selectedChannelFilter" :aria-label="l({lo:'ຊ່ອງທາງ',th:'ช่องทาง',en:'Channel'})">
          <option value="all">{{l({lo:'ທຸກຊ່ອງທາງ',th:'ทุกช่องทาง',en:'All channels'})}}</option><option value="facebook">Facebook Page</option><option value="whatsapp">WhatsApp</option><option value="instagram">Instagram</option>
        </select>
        <select v-model="selectedPageFilter" :aria-label="l({lo:'Page / ເບີ',th:'เพจ / เบอร์',en:'Page / phone'})">
          <option value="all">{{l({lo:'ທຸກ Page / ເບີ',th:'ทุกเพจ / เบอร์',en:'All pages / numbers'})}}</option><option v-for="p in pageFilterOptions" :key="p.id" :value="p.id">{{p.name}}</option>
        </select>
      </div>
      <button v-if="chatFiltersOpen&&chatFilterCount" class="inbox-clear" type="button" @click="selectedStaffFilter='all';selectedChannelFilter='all';selectedPageFilter='all'">{{l({lo:'ລ້າງຕົວກອງ',th:'ล้างตัวกรอง',en:'Clear filters'})}}</button>
      <div class="conversation-list" ref="conversationList">
        <ClientOnly>
          <v-skeleton-loader v-if="inboxPhase==='loading'&&!filteredConversations.length" type="list-item-avatar-three-line, list-item-avatar-three-line, list-item-avatar-three-line" aria-busy="true"/>
          <div v-if="inboxProblem" class="inbox-history-warning" role="status"><span>{{l({lo:'ໂຫຼດແຊັດບາງສ່ວນບໍ່ສຳເລັດ',th:'โหลดแชทบางส่วนไม่สำเร็จ',en:'Some conversations could not be loaded'})}}</span><button type="button" @click="fetchHistoryAndLeads()">{{l({lo:'ລອງໃໝ່',th:'ลองใหม่',en:'Retry'})}}</button></div>
          <div v-if="inboxPhase==='ready'&&!inboxProblem&&filteredConversations.length === 0" class="empty-list">
            <v-icon icon="mdi-chat-question-outline" size="32" class="mb-2"/>
            <p>{{locale==='lo'?'ບໍ່ພົບການສົນທະນາ':'No conversations found.'}}</p>
          </div>
          <div
            v-for="item in shownConversations"
            :key="item.key"
            class="conv-item" tabindex="0" role="button"
            :aria-current="activeSender===item.key?'true':undefined"
            @keydown.enter.prevent="selectConversation(item.key)" @keydown.space.prevent="selectConversation(item.key)"
            :class="{ active: activeSender === item.key, 'is-unread': unreadFor(item.key)>0 }"
            :aria-label="item.senderName+(readEvidenceReady&&unreadFor(item.key)?' · '+unreadFor(item.key)+' '+l({lo:'ຂໍ້ຄວາມໃໝ່',th:'ข้อความใหม่',en:'unread messages'}):'')"
            @click="selectConversation(item.key)"
          >
            <div class="conv-avatar">
              <img
                v-if="item.senderPic"
                :src="item.senderPic"
                alt="Profile"
                class="avatar-img" loading="lazy"
              />
              <v-icon v-else :icon="item.platform==='whatsapp'?'mdi-whatsapp':item.platform==='instagram'?'mdi-instagram':'mdi-facebook-messenger'" />
              <span class="platform-mini-badge" :class="item.platform">
                <v-icon :icon="item.platform==='whatsapp'?'mdi-whatsapp':item.platform==='instagram'?'mdi-instagram':'mdi-facebook-messenger'" size="9"/>
              </span>
            </div>
            <div class="conv-details">
              <div class="conv-top-row">
                <span class="conv-name" :title="item.senderName">{{ item.senderName }}</span>
                <span class="conv-time">{{ formatPancakeTime(item.lastTime) }}</span>
              </div>
              <div class="conv-mid-row">
                <span class="conv-preview" :title="inboxPreview(item)">{{inboxPreview(item)}}</span>
                <span v-if="unreadFor(item.key)" class="conv-unread-count" :aria-label="String(unreadFor(item.key))">{{unreadFor(item.key)>99?'99+':unreadFor(item.key)}}</span>
              </div>
              <div class="conv-meta">
                <span class="status-pill-badge" :style="{color:getStatusInfo(item.status).color,backgroundColor:getStatusInfo(item.status).bg,borderColor:getStatusInfo(item.status).border,'--status-dot':getStatusInfo(item.status).color}">{{l(getStatusInfo(item.status).label)}}</span>
                <span class="meta-tag page-tag" v-if="item.pageId" :title="platformLabel(item.platform)+' · '+channelLabel(item.pageId)"><span class="desktop-page-platform"><v-icon icon="mdi-flag" size="10"/> {{platformLabel(item.platform)}} · </span>{{channelLabel(item.pageId)}}</span>
                <span class="meta-tag ad-tag" v-if="item.lead?.sourceType === 'ad' && item.lead.sourceId" :title="item.lead.sourceId"><v-icon icon="mdi-bullhorn" size="10"/> Ad: {{ item.lead.sourceId }}</span>
              </div>
            </div>
          </div>
          <button v-if="shownConversations.length<filteredConversations.length" type="button" class="conversation-more" @click="conversationLimit+=60">{{l({lo:'ເບິ່ງເພີ່ມ',th:'ดูเพิ่มเติม',en:'Show more'})}} · {{shownConversations.length}} / {{filteredConversations.length}}</button>
        </ClientOnly>
      </div>
    </div>

    <div class="chat-main" v-if="activeSender">
      <div class="chat-header">
        <div class="chat-header-info">
          <button class="mobile-chat-back" @click="goBackToList()" :title="locale === 'lo' ? 'ກັບຄືນ' : 'Back'">
            <v-icon icon="mdi-arrow-left" size="22"/>
          </button>
          <div class="mobile-chat-avatar" aria-hidden="true"><img v-if="activeSenderSummary?.senderPic" :src="activeSenderSummary.senderPic" alt=""/><v-icon v-else icon="mdi-account-circle-outline" size="28"/></div>
          <div class="chat-header-user">
            <h3>{{ activeSenderSummary?.senderName || getSenderName(conversations[activeSender]) }}</h3>
            <div class="chat-header-sub">
              <span class="mobile-header-status"><i :style="{background:getStatusInfo(activeLeadStatus).color}"/>{{l(getStatusInfo(activeLeadStatus).label)}}</span>
              <span class="platform-badge" :class="activeSenderSummary?.platform">
                {{ platformLabel(activeSenderSummary?.platform) }}
              </span>
              <span class="header-page-id" v-if="activeSenderSummary?.pageId">
                <v-icon icon="mdi-flag" size="12"/> {{ channelLabel(activeSenderSummary.pageId) }}
              </span>
            </div>
          </div>
        </div>
        <div class="chat-header-actions" v-if="activeSender">
          <!-- Pancake Status Menu Dropdown -->
          <v-menu location="bottom end">
            <template #activator="{ props }">
              <button
                type="button"
                v-bind="props"
                class="current-status-btn"
                :title="l(getStatusInfo(activeLeadStatus).label)"
                :aria-label="l({lo:'ປ່ຽນສະຖານະ',th:'เปลี่ยนสถานะ',en:'Change status'}) + ': ' + l(getStatusInfo(activeLeadStatus).label)"
                :style="{
                  color: getStatusInfo(activeLeadStatus).color,
                  backgroundColor: getStatusInfo(activeLeadStatus).bg,
                  borderColor: getStatusInfo(activeLeadStatus).border
                }"
              >
                <v-icon :icon="getStatusInfo(activeLeadStatus).icon" size="15" class="mr-1"/>
                <span>{{ l(getStatusInfo(activeLeadStatus).label) }}</span>
                <v-icon icon="mdi-chevron-down" size="15" class="ml-1"/>
              </button>
            </template>
            <v-list density="compact" class="pancake-status-menu">
              <v-list-subheader class="status-menu-header">
                {{ l({lo:'ປ່ຽນສະຖານະລູກຄ້າ',th:'เปลี่ยนสถานะลูกค้า',en:'Change Status'}) }}
              </v-list-subheader>
              <v-list-item
                v-for="opt in STATUS_OPTIONS"
                :key="opt.key"
                :value="opt.key"
                class="status-menu-item"
                :class="{ active: activeLeadStatus === opt.key }"
                @click="changeLeadStatus(activeSender, opt.key)"
              >
                <template #prepend>
                  <span class="status-dot-menu" :style="{ backgroundColor: opt.color }"></span>
                </template>
                <v-list-item-title :style="{ color: opt.color, fontWeight: activeLeadStatus === opt.key ? 750 : 500 }">
                  {{ l(opt.label) }}
                </v-list-item-title>
                <template #append v-if="activeLeadStatus === opt.key">
                  <v-icon icon="mdi-check" size="16" :style="{ color: opt.color }"/>
                </template>
              </v-list-item>
            </v-list>
          </v-menu>

          <!-- Quick Order Button -->
          <button
            type="button"
            v-if="canOrder" class="action-btn-order" :class="{'has-chat-draft':!!chatOrderSuggestion}" :disabled="!quickRecoveryReady||!!pendingQuickOrder||submittingOrder"
            @click="quickOrderDialog = true"
            :title="chatOrderSuggestion?l({lo:'ຮ່າງອໍເດີຈາກແຊັດ',th:'ร่างออเดอร์จากแชต',en:'Order draft from chat'}):l({lo:'ສ້າງອໍເດີດ່ວນ (Order)',th:'สร้างออเดอร์ด่วน (Order)',en:'Quick Order'})"
            :aria-label="chatOrderSuggestion?l({lo:'ກວດຮ່າງອໍເດີຈາກແຊັດ',th:'ตรวจร่างออเดอร์จากแชต',en:'Review chat order draft'}):l({lo:'ສ້າງອໍເດີ',th:'สร้างออเดอร์',en:'Create order'})"
          >
            <v-icon :icon="chatOrderSuggestion?'mdi-clipboard-text-outline':'mdi-cart-plus'" size="14" class="mr-1"/>
            <span>{{ chatOrderSuggestion?l({lo:'ຮ່າງອໍເດີ',th:'ร่างออเดอร์',en:'Draft'}):l({lo:'ສ້າງອໍເດີ',th:'สร้างออเดอร์',en:'Order'}) }}</span>
          </button>

          <div class="mobile-chat-more">
            <v-menu location="bottom end" :offset="6">
              <template #activator="{props}"><button type="button" class="chat-more-trigger" v-bind="props" :aria-label="l({lo:'ເມນູ Chat',th:'เมนูแชท',en:'Conversation menu'})"><v-icon icon="mdi-dots-horizontal" size="24"/></button></template>
              <v-list density="comfortable" min-width="220">
                <v-list-item prepend-icon="mdi-account-details-outline" :title="l({lo:'ຂໍ້ມູນລູກຄ້າ (CRM)',th:'ข้อมูลลูกค้า (CRM)',en:'Customer details (CRM)'})" @click="pancakeDrawerOpen=true"/>
                <v-list-subheader>{{l({lo:'ປ່ຽນສະຖານະ',th:'เปลี่ยนสถานะ',en:'Change status'})}}</v-list-subheader>
                <v-list-item v-for="opt in STATUS_OPTIONS" :key="opt.key" :title="l(opt.label)" :active="activeLeadStatus===opt.key" @click="changeLeadStatus(activeSender,opt.key)"><template #prepend><span class="status-dot-menu" :style="{backgroundColor:opt.color}"/></template></v-list-item>
              </v-list>
            </v-menu>
          </div>
          <!-- Pancake CRM Details Toggle -->
          <button
            type="button"
            class="action-btn-crm"
            :class="{ active: pancakeDrawerOpen }"
            @click="pancakeDrawerOpen = !pancakeDrawerOpen"
            :title="l({lo:'ຂໍ້ມູນລູກຄ້າ & CRM Pancake',th:'ข้อมูลลูกค้า & CRM Pancake',en:'Customer CRM Details'})"
          >
            <v-icon icon="mdi-account-details-outline" size="16" class="mr-1"/>
            <span>CRM</span>
          </button>
        </div>
      </div>
      <NuxtLink v-if="linkedOrder && conversationKey(linkedOrder.pageId||'',linkedOrder.senderId||'')===activeSender" class="linked-order" :to="{path:'/orders',query:{order:linkedOrder.id}}">
        <v-icon icon="mdi-check-circle-outline" size="17"/> {{ linkedOrder.orderNumber }} · {{ linkedOrder.fulfillmentStatus }} · {{ linkedOrder.totalAmount.toLocaleString() }} {{ linkedOrder.currency }}
        <span class="bill-link-label">{{l({lo:'ເບິ່ງບິນ',th:'ดูบิล',en:'View bill'})}}</span><v-icon icon="mdi-chevron-right" size="17"/>
      </NuxtLink>
      <button v-if="canOrder&&chatOrderSuggestion&&!pendingQuickOrder&&quickRecoveryReady&&!submittingOrder" type="button" data-testid="chat-order-suggestion" class="linked-order chat-order-suggestion" @click="quickOrderDialog=true">
        <v-icon icon="mdi-clipboard-text-outline" size="20"/><span><strong>{{l({lo:'ຮ່າງອໍເດີຈາກແຊັດ',th:'ร่างออเดอร์จากแชต',en:'Order draft from chat'})}}</strong><small>{{draftContactSummary}}</small></span><span class="bill-link-label">{{l({lo:'ກວດ',th:'ตรวจสอบ',en:'Review'})}}</span><v-icon icon="mdi-chevron-right" size="18"/>
      </button>
      <div v-if="chatIntent&&canReply&&!(chatIntent.kind==='purchase'&&chatOrderSuggestion)" class="linked-order chat-intent" data-testid="chat-intent" :data-intent="chatIntent.kind">
        <v-icon icon="mdi-message-text-outline" size="19"/><span class="intent-description"><strong>{{l(intentLabels[chatIntent.kind])}}</strong><small v-if="intentQuote">{{intentQuote}}</small><small v-else-if="chatIntent.productName">{{chatIntent.productName}}</small></span>
        <button v-if="intentQuote" type="button" class="intent-quote" data-testid="insert-intent-quote" :disabled="!!inputMessage.trim()" @click="insertIntentQuote">{{l({lo:'ເຕີມຄຳຕອບ',th:'เติมคำตอบ',en:'Use draft'})}}</button>
      </div>
      <div v-if="statusNotice" class="status-notice-bar">
        <v-icon icon="mdi-check-circle" size="15"/>
        <span>{{ statusNotice }}</span>
      </div>

      <div class="chat-messages" ref="messagesContainer" @scroll.passive="onMessageScroll">
        <ClientOnly>
          <div
            v-for="{msg,joinsPrevious,joinsNext} in messageGroups"
            :key="msg.id"
            v-memo="[msg,joinsPrevious,joinsNext,activeSenderSummary?.senderPic,locale,isMounted]"
            class="message-bubble"
            :class="[msg.type==='order_created'&&msg.platform==='system'?'system-event':isOutgoing(msg)?'outgoing':'incoming',{'joins-previous':joinsPrevious,'joins-next':joinsNext}]"
          >
            <span v-if="!isOutgoing(msg)&&!joinsNext" class="mobile-message-avatar" aria-hidden="true"><img v-if="activeSenderSummary?.senderPic" :src="activeSenderSummary.senderPic" alt=""/><v-icon v-else icon="mdi-account-circle-outline" size="23"/></span>
            <div class="bubble-content" :class="{'bubble-media':msg.type==='image'||msg.type==='video'}">
              <div v-if="msg.type === 'image' && msg.message" class="chat-media-wrapper">
                <img
                  :src="msg.message"
                  :alt="locale==='lo'?'ຮູບຈາກການສົນທະນາ':'Conversation image'"
                  class="message-image cursor-pointer"
                  loading="lazy"
                  @click="openLightbox(msg.message, 'image')"
                />
                <button
                  type="button"
                  class="media-view-btn"
                  :title="locale==='lo'?'ເບິ່ງຮູບໃຫຍ່':'View full image'"
                  @click.stop="openLightbox(msg.message, 'image')"
                >
                  <v-icon icon="mdi-magnify-plus-outline" size="14" />
                </button>
              </div>
              <div v-else-if="msg.type === 'video' && msg.message" class="chat-video-wrapper">
                <video
                  :src="msg.message"
                  controls
                  playsinline
                  preload="metadata"
                  class="message-video"
                />
                <div class="video-sub-actions mt-1 d-flex align-center justify-space-between">
                  <button
                    type="button"
                    class="text-caption text-primary d-inline-flex align-center gap-1 border-0 bg-transparent cursor-pointer"
                    @click="openLightbox(msg.message, 'video')"
                  >
                    <v-icon icon="mdi-arrow-expand" size="13" />
                    <span>{{ locale==='lo'?'ເບິ່ງເຕັມຈໍ':'View Full' }}</span>
                  </button>
                  <a
                    :href="msg.message"
                    target="_blank"
                    rel="noopener noreferrer"
                    class="text-caption text-medium-emphasis d-inline-flex align-center gap-1 text-decoration-none ml-2"
                  >
                    <v-icon icon="mdi-open-in-new" size="13" />
                    <span>{{ locale==='lo'?'ເປີດ / ດາວໂຫຼດ':'Open / Download' }}</span>
                  </a>
                </div>
              </div>
              <audio v-else-if="msg.type === 'audio' && msg.message" :src="msg.message" controls class="message-audio"/>
              <span v-else-if="msg.type === 'image'" class="media-placeholder">{{locale==='lo'?'ຮູບພາບ':'Image'}}</span>
              <div v-else-if="msg.type==='wa_attachment'" class="wa-attachment-reference"><v-icon icon="mdi-paperclip" size="20"/><div><strong>{{waAttachmentLabel(msg.message)}}</strong><small v-if="waAttachment(msg.message).filename">{{waAttachment(msg.message).filename}}</small><span v-if="waAttachment(msg.message).caption">{{waAttachment(msg.message).caption}}</span>
                <template v-if="msg.mid&&waOpened[msg.mid]">
                  <img v-if="waOpened[msg.mid]?.mime.startsWith('image/')" :src="waOpened[msg.mid]?.url" class="message-image" :alt="waAttachmentLabel(msg.message)"/>
                  <video v-else-if="waOpened[msg.mid]?.mime.startsWith('video/')" :src="waOpened[msg.mid]?.url" controls playsinline class="message-video"/>
                  <audio v-else-if="waOpened[msg.mid]?.mime.startsWith('audio/')" :src="waOpened[msg.mid]?.url" controls class="message-audio"/>
                  <a :href="waOpened[msg.mid]?.url" :download="waOpened[msg.mid]?.name">{{l({lo:'ດາວໂຫຼດ',th:'ดาวน์โหลด',en:'Download'})}}</a>
                </template>
                <button v-else type="button" class="wa-media-open" :disabled="!msg.mid||!!waLoading" @click="openWaMedia(msg)">{{waLoading===msg.mid?l({lo:'ກຳລັງໂຫຼດ',th:'กำลังโหลด',en:'Loading'}):l({lo:'ເປີດໄຟລ໌',th:'เปิดไฟล์',en:'Open attachment'})}}</button>
                <small v-if="waMediaError===msg.mid" role="status">{{l({lo:'ດຶງໄຟລ໌ຈາກ WhatsApp ບໍ່ໄດ້ · ລອງອີກຄັ້ງ',th:'ดึงไฟล์จาก WhatsApp ไม่ได้ · ลองอีกครั้ง',en:'WhatsApp file unavailable · retry'})}}</small>
              </div></div>
              <span v-else class="chat-text-parts"><template v-for="(part,i) in splitChatLinks(displayOrderNotice(msg.message,msg.type,msg.platform))" :key="i"><a v-if="part.url" class="chat-link-button" :href="part.url" target="_blank" rel="noopener noreferrer" :title="part.text"><v-icon icon="mdi-link" size="16"/><span>{{l({lo:'ເປີດ Link',th:'เปิดลิงก์',en:'Open link'})}}<small>{{part.host}}</small></span><v-icon icon="mdi-open-in-new" size="16"/></a><span v-else>{{part.text}}</span></template></span>
            </div>
            <div class="bubble-time">{{ formatTime(msg.timestamp) }}</div>
            <div v-if="msg.localState" class="outbox-state" :class="msg.localState" role="status">
              <v-icon :icon="msg.localState==='pending'?'mdi-clock-outline':'mdi-alert-circle-outline'" size="13"/>
              {{msg.localState==='pending'?l({lo:'ກຳລັງສົ່ງ',th:'กำลังส่ง',en:'Sending'}):msg.localState==='failed'?l({lo:'ສົ່ງບໍ່ໄດ້',th:'ส่งไม่ได้',en:'Not sent'}):l({lo:'ບໍ່ທັນຢືນຢັນ · ກວດກ່ອນສົ່ງໃໝ່',th:'ยังไม่ยืนยัน ตรวจสอบก่อนส่งอีกครั้ง',en:'Unconfirmed · check before sending again'})}}
            </div>
          </div>
        </ClientOnly>
      </div>

      <div class="chat-input-wrapper">
        <!-- Quick 1-Tap Codes Bar: Specially optimized for iPhone 11 and Mobile -->
        <div class="quick-chips-bar" v-if="canReply&&availableCodes.length">
          <div class="quick-chips-header">
            <span class="quick-chips-title">
              <v-icon icon="mdi-flash" size="14" color="primary"/>
              {{ l({lo:'ສົ່ງດ່ວນ (1-Tap):',th:'ส่งด่วน (1-Tap):',en:'Quick Codes:'}) }}
            </span>
            <button type="button" class="more-codes-link" @click="replySetsDialog = true">
              {{ l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'}) }}
              <v-icon icon="mdi-chevron-right" size="14"/>
            </button>
          </div>
          <div class="quick-chips-scroll">
            <button
              v-for="item in availableCodes.slice(0, 12)"
              :key="item.code"
              type="button"
              class="quick-tap-chip"
              @click="selectCode(item)"
              :disabled="replyBlocked(item)"
              :title="item.details"
            >
              <span class="chip-text">{{ item.name }}</span>
              <span v-if="item.code!==item.name&&!/^[A-Z]+-[A-F0-9]{6,}$/i.test(item.code)" class="chip-badge">#{{ item.code }}</span>
            </button>
          </div>
        </div>

        <div v-if="canReply&&matchingCodes.length" class="code-suggestions">
          <span class="suggestion-label"><v-icon icon="mdi-flash" size="14"/> {{ l({lo:'ໂຄ້ດທີ່ກົງກັນ:',th:'โค้ดที่ตรงกัน:',en:'Matching codes:'}) }}</span>
          <button
            v-for="codeItem in matchingCodes"
            :key="codeItem.code"
            type="button"
            class="suggestion-chip"
            @click="selectCode(codeItem, true)"
            :disabled="replyBlocked(codeItem)"
            :title="codeItem.details"
          >
            <strong>#{{ codeItem.code }}</strong>
            <small>{{ codeItem.name }}</small>
          </button>
        </div>

        <div v-if="replySending" class="chat-notice-success" role="status">{{l({lo:'ກຳລັງສົ່ງຊຸດຂໍ້ຄວາມ…',th:'กำลังส่งชุดข้อความ…',en:'Sending message set…'})}}</div>
        <div v-else-if="replyUnconfirmed" class="chat-error" role="alert">{{l({lo:'ກວດແຊັດກ່ອນສົ່ງຊ້ຳ',th:'ตรวจแชตก่อนส่งซ้ำ อาจส่งไปแล้วบางส่วน',en:'Check the chat before sending again; some messages may already be sent.'})}}</div>
        <div v-if="sendSuccessNotice" class="chat-notice-success">
          <v-icon icon="mdi-check-circle" size="16"/>
          <span>{{ sendSuccessNotice }}</span>
        </div>

        <div v-if="catalogProblems.length" class="inbox-history-warning" role="status"><span>{{l({lo:'ໂຫຼດຂໍ້ມູນບໍ່ຄົບ',th:'โหลดข้อมูลไม่ครบ',en:'Some chat tools unavailable'})}}: {{catalogProblems.map(x=>x.label).join(', ')}}</span><button type="button" :disabled="catalogRetrying" @click="retryChatCatalog">{{l({lo:'ລອງໃໝ່',th:'ลองใหม่',en:'Retry'})}}</button></div>
        <div v-if="canReply && nativeLink && ['facebook','whatsapp'].includes(activeSenderSummary?.platform||'')" class="native-link-preview">
          <span><v-icon icon="mdi-link-variant" size="18"/> {{ nativeLink.host }}</span>
          <button type="button" :disabled="chatActionBlocked(currentButtonKey)" @click="sendNativeButton">{{l({lo:'ສົ່ງເປັນ Button',th:'ส่งเป็นปุ่ม',en:'Send as button'})}}</button>
        </div>
        <div v-if="canReply" class="chat-input">
          <div v-if="loadError" class="chat-error">{{loadError}}</div>
          <div class="mobile-composer-tools">
            <v-menu location="top start" :offset="8">
              <template #activator="{ props }">
                <button type="button" v-bind="props" class="mobile-tools-trigger" :aria-label="l({lo:'ເພີ່ມຂໍ້ຄວາມ ຫຼື ໄຟລ໌',th:'เพิ่มข้อความหรือไฟล์',en:'Message and attachment tools'})">
                  <v-icon icon="mdi-plus" size="24"/>
                </button>
              </template>
              <v-list density="comfortable" min-width="210">
                <v-list-item prepend-icon="mdi-lightning-bolt" :title="l({lo:'ຊຸດຂໍ້ຄວາມ / ໂຄ້ດ',th:'ชุดข้อความ / โค้ด',en:'Reply sets and codes'})" @click="replySetsDialog = true"/>
                <v-list-item prepend-icon="mdi-chat-quote-outline" :title="l({lo:'ຕອບດ່ວນ',th:'ตอบด่วน',en:'Quick replies'})" @click="cannedPhrasesDialog = true"/>
                <v-list-item prepend-icon="mdi-paperclip" :title="l({lo:'ໄຟລ໌ ແລະ ຮູບພາບ',th:'ไฟล์และรูปภาพ',en:'Files and images'})" @click="triggerMediaPick"/>
              </v-list>
            </v-menu>
          </div>
          <button
            type="button"
            class="quick-reply-btn"
            @click="replySetsDialog = true"
            :title="l({lo:'ເລືອກຊຸດຂໍ້ຄວາມ / ໂຄ້ດ',th:'เลือกชุดข้อความ / โค้ด',en:'Quick Reply Sets & Codes'})"
          >
            <v-icon icon="mdi-lightning-bolt" size="18"/>
            <span class="quick-btn-text">{{ l({lo:'ໂຄ້ດ',th:'โค้ด',en:'Code'}) }}</span>
          </button>
          <button
            type="button"
            class="quick-reply-btn canned-btn"
            @click="cannedPhrasesDialog = true"
            :title="l({lo:'ຄຳຕອບມາດຕະຖານ / ຕອບດ່ວນ (Pancake)',th:'คำตอบมาตรฐาน / ตอบด่วน (Pancake)',en:'Canned Quick Replies'})"
          >
            <v-icon icon="mdi-chat-quote-outline" size="18"/>
            <span class="quick-btn-text">{{ l({lo:'ຕອບດ່ວນ',th:'ตอบด่วน',en:'Quick'}) }}</span>
          </button>
          <button
            type="button"
            class="quick-reply-btn attach-btn"
            @click="triggerMediaPick"
            :title="l({ lo: 'ອັບໂຫລດໄຟລ໌ ສຽງ / ວິດີໂອ / ຮູບພາບ ຂຶ້ນ Cloudflare R2', th: 'อัปโหลดไฟล์ เสียง / วิดีโอ / รูปภาพ ขึ้น Cloudflare R2', en: 'Attach Audio / Video / Image to Cloudflare R2' })"
          >
            <v-icon icon="mdi-paperclip" size="18"/>
            <span class="quick-btn-text">{{ l({ lo: 'ໄຟລ໌', th: 'ไฟล์', en: 'Attach' }) }}</span>
          </button>
          <textarea
            ref="composerInput"
            v-model="inputMessage"
            @keydown.enter="onComposerEnter"
            rows="1"
            inputmode="text"
            enterkeyhint="send"
            autocomplete="off"
            autocapitalize="sentences"
            :aria-label="l({ lo: 'ພິມຂໍ້ຄວາມຕອບກັບ', th: 'พิมพ์ข้อความตอบกลับ', en: 'Type a message to reply' })"
            :placeholder="l({
              lo: 'ພິມຂໍ້ຄວາມ',
              th: 'พิมพ์ข้อความ',
              en: 'Message'
            })"
          ></textarea>
          <button class="message-send-btn" type="button" :aria-label="l({lo:'ສົ່ງຂໍ້ຄວາມ',th:'ส่งข้อความ',en:'Send message'})" :disabled="!inputMessage.trim()" @mousedown.prevent @click="sendComposerMessage">
            <v-icon icon="mdi-send"/>
          </button>
        </div>
        <p v-else class="chat-error" role="status">{{l({lo:'ສິດເບິ່ງ Chat ເທົ່ານັ້ນ',th:'สิทธิ์ดูแชทเท่านั้น',en:'Read-only chat access'})}}</p>
      </div>
    </div>

    <div class="chat-empty" v-else>
      <v-icon icon="mdi-message-text-outline" size="64" />
      <p>{{locale==='lo'?'ເລືອກການສົນທະນາເພື່ອເບິ່ງ ແລະຕອບຂໍ້ຄວາມ':'Select a conversation to view and reply.'}}</p>
    </div>

    <!-- Pancake CRM Details Sidebar / Drawer -->
    <aside
      class="pancake-drawer open"
      v-if="activeSender && pancakeDrawerOpen"
    >
      <div class="pancake-drawer-header">
        <div class="drawer-title-group">
          <v-icon icon="mdi-badge-account-horizontal-outline" color="primary" size="20"/>
          <h3>{{ l({lo:'ຂໍ້ມູນລູກຄ້າ CRM',th:'ข้อมูลลูกค้า CRM',en:'Customer CRM'}) }}</h3>
        </div>
        <button type="button" class="close-drawer-btn" @click="pancakeDrawerOpen = false" :title="l({lo:'ປິດ',th:'ปิด',en:'Close'})">
          <v-icon icon="mdi-close" size="18"/>
        </button>
      </div>

      <div class="pancake-drawer-content" v-if="activeSenderSummary">
        <!-- Customer Profile Card -->
        <div class="pancake-card profile-card">
          <div class="customer-avatar-lg">
            <img
              v-if="activeSenderSummary.senderPic"
              :src="activeSenderSummary.senderPic"
              alt="Avatar"
            />
            <v-icon v-else :icon="activeSenderSummary.platform === 'whatsapp' ? 'mdi-whatsapp' : 'mdi-facebook-messenger'" size="28"/>
          </div>
          <div class="customer-profile-info">
            <div class="customer-name-edit">
              <input
                v-model="leadForm.name"
                class="name-input"
                :aria-label="l({ lo: 'ຊື່ລູກຄ້າ', th: 'ชื่อลูกค้า', en: 'Customer Name' })"
                :placeholder="l({lo:'ຊື່ລູກຄ້າ...',th:'ชื่อลูกค้า...',en:'Customer name...'})"
                @blur="saveLeadInfo"
              />
            </div>
            <div class="customer-id-row">
              <span class="platform-chip" :class="activeSenderSummary.platform">
                {{ platformLabel(activeSenderSummary.platform) }}
              </span>
              <span class="customer-id-text" :title="activeSenderSummary.senderId">ID: {{ activeSenderSummary.senderId.slice(-8) }}</span>
              <button type="button" class="icon-btn-mini" @click="copyToClipboard(activeSenderSummary.senderId, 'ID')" :title="l({lo:'ກັອບປີ້ ID',th:'คัดลอก ID',en:'Copy ID'})">
                <v-icon :icon="copiedField === 'ID' ? 'mdi-check' : 'mdi-content-copy'" size="13"/>
              </button>
            </div>
          </div>
        </div>

        <!-- 1-Click Status Quick Changer -->
        <div class="pancake-card">
          <div class="pancake-section-label">
            <v-icon icon="mdi-flag-outline" size="15"/>
            <span>{{ l({lo:'ສະຖານະປັດຈຸບັນ',th:'สถานะปัจจุบัน',en:'Current Status'}) }}</span>
          </div>
          <div class="pancake-status-selector">
            <button
              v-for="opt in STATUS_OPTIONS"
              :key="opt.key"
              type="button"
              class="crm-status-btn"
              :class="{ active: activeLeadStatus === opt.key }"
              :style="activeLeadStatus === opt.key ? { backgroundColor: opt.bg, borderColor: opt.color, color: opt.color } : {}"
              @click="changeLeadStatus(activeSender, opt.key)"
            >
              <span class="status-dot-sm" :style="{ backgroundColor: opt.color }"></span>
              {{ l(opt.label) }}
            </button>
          </div>
        </div>

        <!-- Staff Assignment (Pancake Feature) -->
        <div class="pancake-card">
          <div class="pancake-section-label">
            <v-icon icon="mdi-account-tie" size="15"/>
            <span>{{ l({lo:'ແອດມິນຜູ້ຮັບຜິດຊອບ',th:'แอดมินผู้รับผิดชอบ',en:'Assigned Staff'}) }}</span>
          </div>
          <div class="staff-select-wrapper">
            <select
              :value="leadForm.assignedUserId"
              :aria-label="l({ lo: 'ແອດມິນຜູ້ຮັບຜິດຊອບ', th: 'แอดมินผู้รับผิดชอบ', en: 'Assigned Staff' })"
              @change="onAssignStaff(($event.target as HTMLSelectElement).value)"
              class="staff-select"
            >
              <option value="">-- {{ l({lo:'ຍັງບໍ່ໄດ້ມອບໝາຍ',th:'ยังไม่ได้มอบหมาย',en:'Unassigned'}) }} --</option>
              <option v-for="staff in teamMembers" :key="staff.id" :value="staff.id">
                {{ staff.name }} ({{ staff.role }})
              </option>
            </select>
          </div>
        </div>

        <!-- Contact: Phone & Address -->
        <div class="pancake-card">
          <div class="pancake-section-label">
            <v-icon icon="mdi-phone-outline" size="15"/>
            <span>{{ l({lo:'ເບີໂທລະສັບ',th:'เบอร์โทรศัพท์',en:'Phone Number'}) }}</span>
            <div class="label-actions" v-if="leadForm.phone">
              <a :href="'tel:' + leadForm.phone" class="icon-link-mini" :title="l({lo:'ໂທອອກ',th:'โทรออก',en:'Call'})">
                <v-icon icon="mdi-phone" size="14"/>
              </a>
              <button type="button" class="icon-btn-mini" @click="copyToClipboard(leadForm.phone, 'phone')" :title="l({lo:'ກັອບປີ້ເບີໂທ',th:'คัดลอกเบอร์',en:'Copy Phone'})">
                <v-icon :icon="copiedField === 'phone' ? 'mdi-check' : 'mdi-content-copy'" size="13"/>
              </button>
            </div>
          </div>
          <div class="input-with-action">
            <input
              v-model="leadForm.phone"
              type="tel"
              class="crm-input"
              :aria-label="l({ lo: 'ເບີໂທລະສັບ', th: 'เบอร์โทรศัพท์', en: 'Phone Number' })"
              :placeholder="l({lo:'ປ້ອນເບີໂທ (ເຊັ່ນ 020...)',th:'เบอร์โทรศัพท์ (เช่น 08...)',en:'Phone number...'})"
              @blur="saveLeadInfo"
            />
          </div>

          <div class="pancake-section-label mt-3">
            <v-icon icon="mdi-map-marker-outline" size="15"/>
            <span>{{ l({lo:'ທີ່ຢູ່ຈັດສົ່ງ',th:'ที่อยู่จัดส่ง',en:'Delivery Address'}) }}</span>
            <div class="label-actions" v-if="leadForm.address">
              <button type="button" class="icon-btn-mini" @click="copyToClipboard(leadForm.address, 'address')" :title="l({lo:'ກັອບປີ້ທີ່ຢູ່',th:'คัดลอกที่อยู่',en:'Copy Address'})">
                <v-icon :icon="copiedField === 'address' ? 'mdi-check' : 'mdi-content-copy'" size="13"/>
              </button>
            </div>
          </div>
          <textarea
            v-model="leadForm.address"
            rows="2"
            class="crm-textarea"
            :aria-label="l({ lo: 'ທີ່ຢູ່ຈັດສົ່ງ', th: 'ที่อยู่จัดส่ง', en: 'Delivery Address' })"
            :placeholder="l({lo:'ບ້ານ, ເມືອງ, ແຂວງ, ຈຸດສັງເກດ...',th:'ที่อยู่จัดส่ง, ตำบล/อำเภอ/จังหวัด...',en:'Delivery address details...'})"
            @blur="saveLeadInfo"
          ></textarea>
        </div>

        <div v-if="activeSender" class="pancake-card">
          <div class="pancake-section-label"><span>{{l({lo:'ການຍິນຍອມຕິດຕາມ',th:'ความยินยอมติดตาม',en:'Follow-up consent'})}}</span></div>
          <p>{{l({lo:'ເປີດເມື່ອລູກຄ້າຍິນຍອມແທ້. ສົ່ງໄດ້ສະເພາະໃນຊ່ວງທີ່ Channel ອະນຸຍາດ.',th:'เปิดเมื่อได้รับความยินยอมจริง ส่งเฉพาะช่วงเวลาที่ช่องทางอนุญาต',en:'Enable only with actual customer consent, within the allowed messaging window.'})}}</p>
          <v-btn v-if="!leads[activeSender]?.followUpConsentAt" variant="outlined" @click="updateLeadField(activeSender,{followUpConsent:true})">{{l({lo:'ລູກຄ້າຍິນຍອມແລ້ວ',th:'ลูกค้ายินยอมแล้ว',en:'Customer consent received'})}}</v-btn>
          <v-btn v-else variant="outlined" color="error" @click="updateLeadField(activeSender,{followUpConsent:false})">{{l({lo:'ຢຸດການຕິດຕາມ',th:'หยุดติดตาม',en:'Stop follow-up'})}}</v-btn>
          <small v-if="leads[activeSender]?.followUpState">{{leads[activeSender]?.followUpState}}</small>
        </div>
        <!-- Customer Tags (Pancake Feature) -->
        <div class="pancake-card">
          <div class="pancake-section-label">
            <v-icon icon="mdi-tag-multiple-outline" size="15"/>
            <span>{{ l({lo:'ປ້າຍກຳກັບລູກຄ້າ (Tags)',th:'แท็กลูกค้า (Tags)',en:'Customer Tags'}) }}</span>
          </div>
          <div class="tags-cloud">
            <button
              v-for="t in PRESET_TAGS"
              :key="t.key"
              type="button"
              class="crm-tag-chip"
              :class="{ selected: hasTag(t.key) }"
              :style="hasTag(t.key) ? { backgroundColor: t.bg, borderColor: t.border, color: t.color } : {}"
              @click="toggleCustomerTag(activeSender, t.key)"
            >
              <v-icon :icon="hasTag(t.key) ? 'mdi-check-circle' : 'mdi-plus-circle-outline'" size="18" class="mr-1"/>
              {{ t.label }}
            </button>
          </div>
        </div>

        <!-- Staff Internal Notes / Memo -->
        <div class="pancake-card">
          <div class="pancake-section-label">
            <v-icon icon="mdi-note-text-outline" size="15"/>
            <span>{{ l({lo:'ໝາຍເຫດພາຍໃນ (Staff Memo)',th:'บันทึกภายใน (Staff Memo)',en:'Internal Notes'}) }}</span>
          </div>
          <textarea
            v-model="leadForm.notes"
            rows="3"
            class="crm-textarea"
            :aria-label="l({ lo: 'ໝາຍເຫດພາຍໃນ', th: 'บันทึกภายใน', en: 'Internal Notes' })"
            :placeholder="l({lo:'ບັນທຶກຂໍ້ມູນພິເສດ, ປະຫວັດການສັ່ງ...',th:'บันทึกรายละเอียดเพิ่มเติม, ความต้องการ...',en:'Staff notes, order history memo...'})"
            @blur="saveLeadInfo"
          ></textarea>
          <div class="notes-footer">
            <button type="button" class="btn-save-note" @click="saveLeadInfo">
              <v-icon icon="mdi-content-save-outline" size="14" class="mr-1"/>
              {{ l({lo:'ບັນທຶກ',th:'บันทึก',en:'Save'}) }}
            </button>
          </div>
        </div>

      </div>
    </aside>

    <!-- Mobile Pancake Backdrop -->
    <div
      v-if="activeSender && pancakeDrawerOpen"
      class="pancake-backdrop"
      @click="pancakeDrawerOpen = false"
    ></div>

    <!-- Quick Reply Sets / Codes Dialog -->
    <v-dialog v-model="replySetsDialog" max-width="520">
      <v-card class="reply-sets-dialog-card">
        <v-card-title class="dialog-title">
          <v-icon icon="mdi-lightning-bolt" color="primary" class="mr-2"/>
          <span>{{ l({lo:'ຊຸດຂໍ້ຄວາມ ແລະ ໂຄ້ດສິນຄ້າ',th:'ชุดข้อความ และ โค้ดสินค้า',en:'Reply Sets & Product Codes'}) }}</span>
        </v-card-title>
        <v-card-text class="dialog-body">
          <p class="dialog-hint">
            {{ l({
              lo:'ພຽງແຕ່ພິມຊື່ ຫຼື ໂຄ້ດໃນຊ່ອງແຊັດ (ເຊັ່ນ #P01 ຫຼື ຊຸດ1) ລະບົບກໍຈະສົ່ງຊຸດຂໍ້ຄວາມໃຫ້ລູກຄ້າທັນທີ, ຫຼືກົດເລືອກຈາກລາຍການລຸ່ມນີ້:',
              th:'เพียงพิมพ์ชื่อหรือโค้ดในช่องแชท (เช่น #P01 หรือ ชุด1) ระบบจะส่งชุดข้อความให้ลูกค้าทันที หรือกดเลือกจากรายการด้านล่าง:',
              en:'Type the name or code in chat (e.g. #P01 or Set1) to send the sequence, or select from the list below:'
            }) }}
          </p>
          <v-text-field
            v-model="dialogSearch"
            density="compact"
            variant="outlined"
            prepend-inner-icon="mdi-magnify"
            :placeholder="l({lo:'ຄົ້ນຫາຊື່ ຫຼື ໂຄ້ດ...',th:'ค้นหาชื่อ หรือ โค้ด...',en:'Search name or code...'})"
            hide-details
            class="mb-3"
          />
          <div v-if="filteredDialogCodes.length" class="codes-list">
            <div v-for="item in filteredDialogCodes" :key="item.code" class="code-card">
              <div class="code-info">
                <div class="code-badge">#{{ item.code }}</div>
                <strong>{{ item.name }}</strong>
                <small>{{ item.details }}</small>
              </div>
              <div class="code-actions">
                <button type="button" class="btn-send-now" @click="selectCode(item)" :disabled="replyBlocked(item)">
                  {{ l({lo:'ສົ່ງເລີຍ',th:'ส่งเลย',en:'Send now'}) }}
                </button>
              </div>
            </div>
          </div>
          <div v-else class="empty-codes">
            <p>{{ l({lo:'ບໍ່ພົບຊຸດຂໍ້ຄວາມ ຫຼື ໂຄ້ດທີ່ກົງກັນ',th:'ไม่พบชุดข้อความหรือโค้ดที่ตรงกัน',en:'No matching Reply Sets or Codes found.'}) }}</p>
          </div>
        </v-card-text>
        <v-card-actions>
          <v-spacer/>
          <v-btn variant="text" @click="replySetsDialog = false">{{ l({lo:'ປິດ',th:'ปิด',en:'Close'}) }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- Canned Phrases Modal (Pancake Style) -->
    <v-dialog v-model="cannedPhrasesDialog" max-width="540">
      <v-card class="canned-dialog-card">
        <v-card-title class="dialog-title">
          <v-icon icon="mdi-chat-quote" color="primary" class="mr-2"/>
          <span>{{ l({lo:'ຂໍ້ຄວາມຕອບດ່ວນ / ຄຳຕອບມາດຕະຖານ',th:'ข้อความตอบด่วน / คำตอบมาตรฐาน',en:'Canned Quick Responses'}) }}</span>
        </v-card-title>
        <v-card-text class="dialog-body">
          <div class="canned-tabs">
            <button
              v-for="cat in CANNED_CATEGORIES"
              :key="cat.key"
              type="button"
              class="canned-cat-btn"
              :class="{ active: selectedCannedCategory === cat.key }"
              @click="selectedCannedCategory = cat.key"
            >
              <v-icon :icon="cat.icon" size="14" class="mr-1"/>
              {{ l(cat.label) }}
            </button>
          </div>

          <div class="canned-list">
            <div v-for="phrase in filteredCannedPhrases" :key="phrase.id" class="canned-item-card">
              <div class="canned-header">
                <div class="canned-title">
                  <v-icon :icon="phrase.icon" size="16" color="primary" class="mr-1"/>
                  <strong>{{ l(phrase.title) }}</strong>
                </div>
                <div class="canned-actions">
                  <button type="button" class="btn-insert" @click="insertPhrase(phrase, false)">
                    <v-icon icon="mdi-pencil-outline" size="18" class="mr-1"/>
                    {{ l({lo:'ໃສ່ໃນແຊັດ',th:'ใส่ในแชท',en:'Insert'}) }}
                  </button>
                  <button type="button" class="btn-send-now" @click="insertPhrase(phrase, true)">
                    <v-icon icon="mdi-send" size="18" class="mr-1"/>
                    {{ l({lo:'ສົ່ງເລີຍ',th:'ส่งทันที',en:'Send'}) }}
                  </button>
                </div>
              </div>
              <p class="canned-text-preview">{{ l(phrase.text) }}</p>
            </div>
          </div>
        </v-card-text>
        <v-card-actions>
          <v-spacer/>
          <v-btn variant="text" @click="cannedPhrasesDialog = false">{{ l({lo:'ປິດ',th:'ปิด',en:'Close'}) }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <AppEditorDialog v-model="quickOrderDialog" max-width="540" :persistent="submittingOrder||quickHoldBusy||!!pendingQuickOrder">
      <v-card rounded="lg">
        <v-card-title class="d-flex align-center justify-space-between">
          {{ l({lo:'ສ້າງອໍເດີ',th:'สร้างออเดอร์',en:'Create order'}) }}
          <v-btn icon="mdi-close" variant="text" aria-label="Cancel" :disabled="submittingOrder||!!pendingQuickOrder" @click="quickOrderDialog=false"/>
        </v-card-title>
        <v-card-text class="sale-fields"><fieldset :disabled="submittingOrder||!!pendingQuickOrder" class="quick-fields">
          <p class="step-progress" ref="quickStepTitle" tabindex="-1">{{quickStep}} / 2 · {{quickStep===1?l({lo:'ສິນຄ້າ',th:'สินค้า',en:'Products'}):l({lo:'ຂົນສົ່ງ & ຊຳລະ',th:'จัดส่งและชำระเงิน',en:'Delivery & payment'})}}</p>
          <p v-if="appliedChatCart?.reason==='ambiguous'" role="status" class="text-caption" data-testid="chat-cart-review-needed">{{l({lo:'ລາຍການຊ້ຳ ຫຼື ຂໍ້ມູນບໍ່ຊັດ · ກວດສິນຄ້າຈາກແຊັດກ່ອນ',th:'รายการซ้ำหรือข้อมูลไม่ชัดเจน · ตรวจสอบสินค้าจากแชตก่อน',en:'Duplicate or unclear items · check the chat before selecting'})}}</p>
          <p v-else-if="appliedChatSuggestion" class="text-caption" data-testid="chat-draft-review">{{l({lo:'ດຶງຈາກແຊັດແລ້ວ · ກວດສິນຄ້າ ແລະຂໍ້ມູນກ່ອນຢືນຢັນ',th:'ดึงจากแชตแล้ว · ตรวจสินค้าและข้อมูลก่อนยืนยัน',en:'Filled from chat · review items and details before confirming'})}}</p>
          <section v-if="appliedChatSuggestion" class="draft-contact-summary" data-testid="draft-contact-summary">
            <div><v-icon icon="mdi-phone-outline" size="16"/><span>{{recipient.phone||l({lo:'ກວດເບີໂທຜູ້ຮັບ',th:'ตรวจเบอร์ผู้รับ',en:'Check recipient phone'})}}</span></div>
            <div><v-icon icon="mdi-map-marker-outline" size="16"/><span>{{appliedChatSuggestion.addressUncertain||appliedChatSuggestion.regionUncertain||appliedChatSuggestion.branchUncertain||appliedChatSuggestion.villageUncertain?l({lo:'ທີ່ຢູ່ບໍ່ຊັດ · ກວດຄືນ',th:'ที่อยู่ไม่ชัดเจน · ตรวจสอบ',en:'Ambiguous address · review'}):appliedChatSuggestion.branch||recipient.address||preferredDestinationName||[appliedChatSuggestion.district,appliedChatSuggestion.province].filter(Boolean).join(' · ')||l({lo:'ກວດທີ່ຢູ່ຈັດສົ່ງ',th:'ตรวจที่อยู่จัดส่ง',en:'Check shipping address'})}}</span></div>
          </section>
          <section v-if="unreadDraftMessages.length" class="draft-inbound-review" role="status" data-testid="draft-new-message-review">
            <strong><v-icon icon="mdi-message-alert-outline" size="18"/> {{newDraftMessageLabel}} ({{unreadDraftMessages.length}})</strong>
            <div class="draft-inbound-list"><p v-for="msg in unreadDraftMessages" :key="msg.id">{{msg.type==='text'?msg.message:l({lo:'ໄຟລ໌ໃໝ່ · ກວດໃນແຊັດ',th:'ไฟล์ใหม่ · ตรวจในแชต',en:'New attachment · review in chat'})}}</p></div>
            <button v-if="newDraftContact" type="button" data-testid="apply-new-draft-contact" @click="applyNewDraftContact">{{l({lo:'ໃຊ້ເບີໂທ/ທີ່ຢູ່ລ່າສຸດ',th:'ใช้เบอร์/ที่อยู่ล่าสุด',en:'Use latest contact'})}}</button>
            <button type="button" data-testid="acknowledge-draft-messages" @click="acknowledgeDraftMessages">{{l({lo:'ກວດແລ້ວ',th:'ตรวจแล้ว',en:'Reviewed'})}}</button>
          </section>
          <section v-show="quickStep===1" data-testid="quick-order-products">
          <h3>{{l({lo:'ລາຍການຂາຍ',th:'รายการขาย',en:'Order items'})}}</h3>
          <label>{{l({lo:'ສາງຕັດ Stock',th:'คลังตัดสต็อก',en:'Stock location'})}}<select v-model="quickOrderForm.warehouseId"><option value="">{{l({lo:'ສາງຫຼັກ',th:'คลังหลัก',en:'Default warehouse'})}}</option><option v-for="w in warehouses" :key="w.id" :value="w.id">{{w.name}}</option></select></label>
          <small v-if="quickStockLoading">{{l({lo:'ກຳລັງກວດ Stock',th:'กำลังตรวจสต็อก',en:'Checking stock'})}}…</small>
          <button v-if="quickStockFailed" type="button" @click="quickStock.refresh(quickIds,quickWarehouse)">Retry stock</button>
          <ChatProductPicker v-model="quickOrderForm.productId" :products="products" :label="l({lo:'ສິນຄ້າ',th:'สินค้า',en:'Product'})" :placeholder="l({lo:'ຄົ້ນຫາສິນຄ້າ',th:'ค้นหาสินค้า',en:'Search products'})" :disabled="submittingOrder||!!pendingQuickOrder"/>
          <small>{{ boundId && boundId===quickOrderForm.productId ? l({lo:'ຈາກໂຄສະນາ',th:'จากโฆษณา',en:'Saved Ad binding'}) : l({lo:'ບໍ່ລະບຸໂຄສະນາ',th:'ไม่ระบุโฆษณา',en:'Unattributed'}) }}</small>
          <div class="sale-pair">
            <label v-if="availableColorsForQuickOrder.length">{{l({lo:'ສີ',th:'สี',en:'Color'})}}<select v-model="quickOrderForm.color" @change="userVariantKeys.add('primary')"><option v-for="c in availableColorsForQuickOrder" :key="c">{{c}}</option></select></label>
            <label v-if="availableSizesForQuickOrder.length">{{l({lo:'ຂະໜາດ',th:'ขนาด',en:'Size'})}}<select v-model="quickOrderForm.size" @change="userVariantKeys.add('primary')"><option v-for="size in availableSizesForQuickOrder" :key="size">{{size}}</option></select></label>
            </div>
          <div class="qty"><label for="quick-qty">{{l({lo:'ຈຳນວນ',th:'จำนวน',en:'Quantity'})}}</label>
           <button type="button" aria-label="−1" :disabled="quickOrderForm.quantity<=1" @click="quickOrderForm.quantity--">−</button>
           <NumericInput id="quick-qty" min="1" :max="quickStock.available(quickOrderForm)" v-model.number="quickOrderForm.quantity"/>
           <button type="button" aria-label="+1" :disabled="quickOrderForm.quantity>=(quickStock.available(quickOrderForm)??0)" @click="quickOrderForm.quantity++">+</button>
          </div>
          <small v-if="quickOrderForm.productId">Stock: {{quickStockLoading?'…':quickStock.available(quickOrderForm)??'—'}} · {{(quotedPrice*quickOrderForm.quantity).toLocaleString()}} {{selectedOrderProduct?.currency||'LAK'}}</small>
          <NuxtLink v-if="selectedOrderProduct&&quickWarehouse&&!quickStockLoading&&!quickStockFailed&&!quickStock.configured.value.includes(quickOrderForm.productId)&&can('pages:connect')" :to="{path:'/products',query:{stock:'uncounted',stockLocation:quickWarehouse}}" class="text-primary text-caption">{{l({lo:'ໄປກວດນັບ Stock ໃນສາງ',th:'ไปตรวจนับสต็อกในคลัง',en:'Count warehouse stock'})}}</NuxtLink>
          <small v-if="selectedOrderProduct && !quotedPrice">{{l({lo:'ກວດລາຄາ ແລະ ສິນຄ້າໃນສາງ',th:'ตรวจสอบราคาและสต็อก',en:'Check price and stock for this option.'})}}</small>
          <div v-for="(line,index) in extraItems" :key="line.key" class="cart-line">
            <div class="cart-line-head"><strong>{{l({lo:'ສິນຄ້າ',th:'สินค้า',en:'Item'})}} {{index+2}}</strong><button type="button" :aria-label="l({lo:'ລຶບລາຍການ',th:'ลบรายการ',en:'Remove item'})" @click="extraItems.splice(index,1)"><v-icon icon="mdi-close" size="20"/></button></div>
            <ChatProductPicker v-model="line.productId" :products="products" :label="l({lo:'ສິນຄ້າ',th:'สินค้า',en:'Product'})" :placeholder="l({lo:'ຄົ້ນຫາສິນຄ້າ',th:'ค้นหาสินค้า',en:'Search products'})" :disabled="submittingOrder||!!pendingQuickOrder" @change="setCartProduct(line)"/>
            <div class="sale-pair"><label v-if="cartColors(line.productId).length">{{l({lo:'ສີ',th:'สี',en:'Color'})}}<select v-model="line.color" @change="userVariantKeys.add(line.key)"><option v-for="c in cartColors(line.productId)" :key="c">{{c}}</option></select></label><label v-if="cartSizes(line.productId).length">{{l({lo:'ຂະໜາດ',th:'ขนาด',en:'Size'})}}<select v-model="line.size" @change="userVariantKeys.add(line.key)"><option v-for="size in cartSizes(line.productId)" :key="size">{{size}}</option></select></label></div>
            <div class="qty"><label :for="'qty-'+line.key">{{l({lo:'ຈຳນວນ',th:'จำนวน',en:'Quantity'})}}</label><button type="button" :disabled="line.quantity<=1" @click="line.quantity--">−</button><NumericInput :id="'qty-'+line.key" min="1" :max="quickStock.available(line)" v-model.number="line.quantity"/><button type="button"  :disabled="line.quantity>=(quickStock.available(line)??0)" @click="line.quantity++">+</button></div>
            <small v-if="line.productId">Stock: {{quickStockLoading?'…':quickStock.available(line)??'—'}} · {{extraQuote(line)?(extraQuote(line)*line.quantity).toLocaleString():l({lo:'ກວດລາຄາ ແລະ Stock',th:'ตรวจราคาและสต็อก',en:'Check price and stock'})}} {{products.find(p=>p.id===line.productId)?.currency||'LAK'}}</small>
          </div>
          <button type="button" class="add-cart-line" :disabled="extraItems.length>=29" @click="addCartLine"><v-icon icon="mdi-plus" size="20"/> {{l({lo:'ເພີ່ມສິນຄ້າ',th:'เพิ่มสินค้า',en:'Add product'})}}</button>
          <details v-if="canInviteCustomer && boundId && boundId===quickOrderForm.productId && !extraItems.length" class="mb-3">
            <summary>{{l({lo:'ສົ່ງລິ້ງໃຫ້ລູກຄ້າສັ່ງເອງ',th:'ส่งลิงก์ให้ลูกค้าสั่งเอง',en:'Customer self-checkout'})}}</summary>
            <p class="text-caption">{{l({lo:"ລູກຄ້າເລືອກສີ ແລະ ຂະໜາດເອງ. ບໍ່ຈອງ Stock ຈົນກວ່າຢືນຢັນ.",th:"ลูกค้าเลือกสีและขนาดเอง ยังไม่จองสต็อกจนกว่าจะยืนยัน",en:"Customer chooses the variant. Stock is not reserved until confirmation."})}}</p>
            <v-btn :disabled="preparing" @click="inviteCustomer(false)">{{l({lo:'ສ້າງລິ້ງ',th:'สร้างลิงก์',en:'Prepare link'})}}</v-btn>
            <v-btn :disabled="preparing || invitation==='Sent'" @click="inviteCustomer(true)">{{l({lo:'ສົ່ງໃນແຊັດ',th:'ส่งในแชต',en:'Send in chat'})}}</v-btn>
            <p v-if="invitation" style="overflow-wrap:anywhere;user-select:all">{{ invitation }}</p>
          </details>
          </section>
          <section v-show="quickStep===2" data-testid="quick-order-delivery">
 <p v-if="quickOrderForm.reservationId" class="text-caption" role="status">{{l({lo:"ຈອງ Stock ໄວ້ຮອດ",th:"จองสต็อกถึง",en:"Stock held until"})}} {{new Date(quickOrderForm.reservationExpiresAt).toLocaleTimeString([], {hour:"2-digit",minute:"2-digit"})}}</p>
          <div class="order-step-summary"><div><strong>{{cartItems.length}} {{l({lo:'ລາຍການ',th:'รายการ',en:'items'})}} · {{cartSubtotal.toLocaleString()}} {{selectedOrderProduct?.currency||'LAK'}}</strong><div v-for="(item,index) in cartItems" :key="index" class="draft-summary-item"><ChatProductThumb :product="item.product" :size="36"/><small>{{item.product?.name}} · {{[item.line.color,item.line.size].filter(Boolean).join(' / ')}} × {{item.line.quantity}}</small></div></div><button type="button" @click="changeQuickStep(1)">{{l({lo:'ແກ້ໄຂສິນຄ້າ',th:'แก้ไขสินค้า',en:'Edit items'})}}</button></div>
          <h3>{{l({lo:'ການຈັດສົ່ງ',th:'การจัดส่ง',en:'Delivery'})}}</h3>
          <label>{{l({lo:'ຜູ້ຮັບ',th:'ผู้รับ',en:'Recipient'})}}<input v-model.trim="recipient.name" maxlength="255"></label>
          <label>{{l({lo:'ເບີໂທ',th:'เบอร์โทร',en:'Phone'})}}<input v-model.trim="recipient.phone" type="tel" maxlength="50"></label>
          <small v-if="appliedChatSuggestion?.phoneUncertain&&!recipient.phone" role="status" data-testid="chat-phone-review">{{l({lo:'ເບີໂທໃນແຊັດບໍ່ຊັດ · ກວດຄືນກ່ອນຢືນຢັນ',th:'เบอร์ในแชตไม่ถูกต้องหรือไม่ชัดเจน · โปรดตรวจสอบ',en:'Phone in chat is invalid or ambiguous · please check'})}}</small>
            <label>{{l({lo:'ວິທີຮັບສິນຄ້າ',th:'ขนส่ง',en:'Delivery method'})}}<select v-model="quickOrderForm.deliveryCourier" :aria-label="l({lo:'ບໍລິສັດຂົນສົ່ງ',th:'บริษัทขนส่ง',en:'Delivery method'})" class="order-select">
                <option disabled value="">{{l({lo:'ເລືອກຂົນສົ່ງ',th:'เลือกขนส่ง',en:'Choose delivery method'})}}</option><option v-for="carrier in shippingChoices" :key="carrier.value" :value="carrier.value">{{carrier.label}}</option>
              </select></label>
          <template v-if="quickOrderForm.deliveryCourier==='Anousith Express'">
            <AnousithPicker compact origin v-model:branch="quickOrderForm.shippingOriginBranchId" :saved="quickOriginName"/>
            <label v-if="can('settings:update')&&quickOrderForm.shippingOriginBranchId" class="remember-destination"><input type="checkbox" v-model="quickOrderForm.rememberOrigin"> {{l({lo:'ຈື່ສາຂາຕົ້ນທາງຂອງສາງນີ້',th:'จำสาขาต้นทางของคลังนี้',en:'Remember origin for this warehouse'})}}</label>
            <AnousithPicker compact district-first ref="quickOrderPicker" :suggested="chatDraftBranch" :suggested-district="appliedChatSuggestion?.district" :suggested-province="appliedChatSuggestion?.province" :suggested-village="appliedChatSuggestion?.village" :suggested-village-uncertain="appliedChatSuggestion?.villageUncertain" :suggested-region-uncertain="appliedChatSuggestion?.regionUncertain" v-model:branch="quickOrderForm.branchId" v-model:category="quickOrderForm.carrierCategoryId" :saved="preferredDestinationName"/>
            <label v-if="quickOrderForm.branchId" class="remember-destination"><input type="checkbox" v-model="rememberDestination"> {{l({lo:'ຈື່ສາຂານີ້ໄວ້ສຳລັບລູກຄ້າ',th:'จำสาขานี้สำหรับลูกค้า',en:'Remember this customer’s branch'})}}</label>
          </template>
          <label v-else-if="quickOrderForm.deliveryCourier!=='Store Pickup'">{{l({lo:'ທີ່ຢູ່',th:'ที่อยู่',en:'Delivery address'})}}<textarea v-model.trim="recipient.address" rows="2"/></label>
          <h3>{{l({lo:'ຍອດເກັບເງິນ',th:'ยอดเรียกเก็บ',en:'Amount due'})}}</h3>
          <div class="sale-pair">
            <label>{{l({lo:'ການຊຳລະ',th:'การชำระเงิน',en:'Payment'})}}<select v-model="recipient.method"><option v-if="quickOrderForm.deliveryCourier!=='Store Pickup'" value="cod">COD</option><option v-else value="cash">{{l({lo:'ຈ່າຍຕອນມາຮັບ',th:'จ่ายเมื่อมารับ',en:'Pay at pickup'})}}</option><option value="transfer">{{l({lo:'ໄດ້ຮັບເງິນໂອນແລ້ວ',th:'ได้รับเงินโอนแล้ว',en:'Transfer received'})}}</option></select></label>
            <label v-if="quickOrderForm.deliveryCourier!=='Store Pickup'">{{l({lo:'ຄ່າສົ່ງທີ່ເກັບຈາກລູກຄ້າ',th:'ค่าส่งที่เก็บจากลูกค้า',en:'Shipping charged to customer'})}} · {{products.find(p=>p.id===quickOrderForm.productId)?.currency || 'LAK'}}<NumericInput :step="(products.find(p=>p.id===quickOrderForm.productId)?.currency || 'LAK')==='LAK'?1:0.01"  min="0" v-model.number="quickOrderForm.shippingFee"/></label>
          </div>
          <label v-if="['facebook','whatsapp'].includes(activeSenderSummary?.platform||'')" class="remember-destination"><input v-model="sendConfirmation" type="checkbox"> {{l({lo:"ສົ່ງຂໍ້ຄວາມຢືນຢັນ Order ໃຫ້ລູກຄ້າໃນ Chat",th:"ส่งข้อความยืนยันออเดอร์ให้ลูกค้าในแชต",en:"Send order confirmation to customer in chat"})}}</label>
          <details><summary>{{ quickOrderForm.deliveryCourier }} · {{l({lo:'ສາງ ແລະ ໝາຍເຫດ',th:'คลังและบันทึก',en:'Warehouse & notes'})}}</summary>


            <label v-if="quickOrderForm.deliveryCourier!=='Store Pickup' && !supportsAutomaticShipping(quickOrderForm.deliveryCourier)">{{l({lo:'ເລກພັດສະດຸ',th:'เลขพัสดุ',en:'Tracking'})}}<input v-model.trim="quickOrderForm.deliveryTracking"></label>
            <label>{{l({lo:'ໝາຍເຫດ',th:'หมายเหตุ',en:'Notes'})}}<textarea rows="2" v-model="quickOrderForm.notes"/></label>
          </details>

          </section>
        </fieldset></v-card-text>
        <div class="sale-footer">
          <p v-if="orderError" role="alert">{{ orderError }}</p>
          <template v-if="selectedOrderProduct">
            <small>{{cartItems.length}} {{l({lo:'ລາຍການ',th:'รายการ',en:'items'})}} · {{cartQuantity}} {{l({lo:'ອັນ',th:'ชิ้น',en:'units'})}}</small>
            <small v-if="quickStep===2 && quickOrderForm.deliveryCourier!=='Store Pickup'">{{l({lo:'ສິນຄ້າ',th:'สินค้า',en:'Items'})}} {{cartSubtotal.toLocaleString()}} + {{l({lo:'ຄ່າສົ່ງ',th:'ค่าส่ง',en:'Shipping'})}} {{Number(quickOrderForm.shippingFee||0).toLocaleString()}} {{selectedOrderProduct.currency||'LAK'}}</small>
            <strong v-if="quickStep===2">{{recipient.method==='cod'?'COD':recipient.method==='cash'?l({lo:'ຈ່າຍຕອນຮັບ',th:'จ่ายเมื่อรับ',en:'Pay at pickup'}):'Paid'}} · {{ cartSubtotal ? selectedOrderTotal : '—' }} {{selectedOrderProduct.currency || 'LAK'}}</strong>
          </template>
          <small v-if="(quickStep===1?quickCartIssue:quickOrderIssue)&&!orderError" aria-live="polite">{{quickStep===1?quickCartIssue:quickOrderIssue}}</small>
          <v-btn v-if="quickStep===1" block color="primary" size="large" :loading="quickHoldBusy" :disabled="quickHoldBusy||!!quickCartIssue" @click="changeQuickStep(2)">{{l({lo:'ຕໍ່ໄປ · ການຈັດສົ່ງ',th:'ถัดไป · จัดส่ง',en:'Next · Delivery'})}}</v-btn>
          <v-btn v-if="quickStep===2" block color="primary" size="large" :loading="submittingOrder" :disabled="(!pendingQuickOrder&&!!quickOrderIssue)||submittingOrder" @click="submitQuickOrder">
            {{pendingQuickOrder?l({lo:'ລອງອໍເດີເດີມ',th:'ลองออเดอร์เดิม',en:'Retry same order'}):l({lo:'ຢືນຢັນອໍເດີ',th:'ยืนยันออเดอร์',en:'Confirm order'})}}
          </v-btn>
        </div>
      </v-card>
    </AppEditorDialog>

    <ShipmentPreparation v-if="shippingOrder" :key="shippingOrder.id" :order="shippingOrder" @close="shippingOrder=undefined" @saved="shippingSaved"/>
    <ChatMediaLibrary v-if="canReply&&mediaLibraryOpen" v-model="mediaLibraryOpen" :workspace="mediaLibraryWorkspace" :send="sendSavedMedia"/>
    <v-dialog v-model="lightboxOpen" max-width="900" class="chat-media-lightbox">
      <v-card class="lightbox-card">
        <div class="lightbox-header">
          <span class="lightbox-title">
            <v-icon :icon="lightboxType === 'video' ? 'mdi-video' : 'mdi-image'" class="mr-1" size="20" />
            {{ lightboxType === 'video' ? (locale === 'lo' ? 'ເບິ່ງວິດີໂອ' : 'Video Viewer') : (locale === 'lo' ? 'ເບິ່ງຮູບພາບ' : 'Image Viewer') }}
          </span>
          <div class="lightbox-actions">
            <a :href="lightboxUrl" target="_blank" rel="noopener noreferrer" class="lightbox-btn" :title="locale === 'lo' ? 'ເປີດໃນແທັບໃໝ່ / ດາວໂຫຼດ' : 'Open in new tab / Download'">
              <v-icon icon="mdi-open-in-new" size="18" />
            </a>
            <button type="button" class="lightbox-btn" @click="lightboxOpen = false">
              <v-icon icon="mdi-close" size="20" />
            </button>
          </div>
        </div>
        <div class="lightbox-body">
          <img v-if="lightboxType === 'image'" :src="lightboxUrl" alt="Preview" class="lightbox-img" />
          <video v-else-if="lightboxType === 'video'" :src="lightboxUrl" controls autoplay playsinline class="lightbox-video" />
        </div>
      </v-card>
    </v-dialog>
  </div>
  </div>
</template>

<style scoped>
.inbox-channel-tabs{display:flex;gap:6px;border-bottom:1px solid var(--color-border);margin:3px 0}.inbox-channel-tabs button{min-height:44px;padding:0 12px;font-weight:600;color:var(--color-text-secondary)}.inbox-channel-tabs button[aria-pressed=true]{color:#0866ff;border-bottom:2px solid #0866ff}
.outbox-state{display:flex;align-items:center;gap:3px;justify-content:flex-end;font-size:11px;color:#677589;margin-top:2px;line-height:1.3}.outbox-state.unknown,.outbox-state.failed{color:#a6501b}
.chat-text-parts{white-space:pre-wrap;overflow-wrap:anywhere}
.chat-link-button{display:flex;align-items:center;gap:8px;max-width:100%;min-height:44px;padding:7px 10px;margin:6px 0;border-radius:8px;background:var(--color-surface);border:1px solid var(--color-border);color:var(--color-primary);font-weight:700;text-decoration:none}
.chat-link-button>span{flex:1;min-width:0}.chat-link-button small{display:block;color:var(--color-text-muted);font-size:11px;font-weight:500;overflow-wrap:anywhere}

.chat-page{min-width:0}
.quick-recovery{padding:10px 12px;margin-bottom:10px;border:1px solid #ead3a4;background:#fff8e9;border-radius:12px;color:var(--color-text);font-size:13px;overflow-wrap:anywhere}
.quick-recovery p{margin:4px 0}
.quick-recovery button{min-height:44px;background:transparent;font-weight:650;color:var(--color-primary);padding:0 9px}
.quick-recovery-actions{display:flex;flex-wrap:wrap;gap:6px}
.quick-recovery-actions button:first-child{background:#0866ff;color:white;border-radius:8px}
.chat-page.has-recovery .chat-layout{height:calc(100dvh - 295px);max-height:calc(100dvh - 295px);min-height:260px}

.inbox-read-filters{display:flex;gap:6px;padding:2px 0}
.inbox-read-filters button{min-height:44px;padding:0 14px;border:1px solid var(--color-border);border-radius:22px;background:var(--color-surface);color:var(--color-text);font-weight:600}
.inbox-read-filters button[aria-pressed=true]{background:#e7f0ff;border-color:#b9d1f5;color:#174d9b}
.inbox-read-filters button:disabled{opacity:.5}
.read-filter-count,.conv-unread-count{display:inline-flex;align-items:center;justify-content:center;min-width:21px;height:21px;padding:0 5px;border-radius:12px;background:#0866ff;color:white;font-size:11px;font-weight:750;flex-shrink:0}
.read-evidence-warning{font-size:12px;color:#8a4b10;margin:0}
.chat-layout .conv-item:not(.is-unread) .conv-name{font-weight:500}
.chat-layout .conv-item.is-unread .conv-name,.chat-layout .conv-item.is-unread .conv-preview{font-weight:750;color:var(--color-text)}
.chat-layout .conv-item.is-unread .conv-time{color:#0866ff;font-weight:700}
.chat-layout .conv-preview{min-width:0;flex:1;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.chat-layout .conv-mid-row{display:flex;align-items:center;gap:8px}
.chat-layout .conv-item.is-unread:not(.active){background:#f7faff}

.chat-layout {
  display: flex;
  height: calc(100vh - 180px);
  max-height: calc(100dvh - 180px);
  min-height: 520px;
  background: var(--color-surface);
  border-radius: 12px;
  border: 1px solid var(--color-border);
  overflow: hidden;
}

.chat-sidebar {
  width: 340px;
  border-right: 1px solid var(--color-border);
  display: flex;
  flex-direction: column;
  background: var(--color-surface);
}

.sidebar-header {
  padding: 16px 14px 12px;
  border-bottom: 1px solid var(--color-border);
  display: flex;
  flex-direction: column;
  gap: 10px;
  background: var(--color-surface);
}

.sidebar-header-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.sidebar-header h2 {
  margin: 0;
  font-size: 17px;
  font-weight: 750;
}
.live-state{display:flex;align-items:center;gap:6px;color:var(--color-text-muted);font-size: 12px;font-weight:600}.live-state i{width:7px;height:7px;border-radius:50%;background:var(--color-warning)}.live-state.online{color:var(--color-success)}.live-state.online i{background:#22c55e;box-shadow:0 0 0 3px rgba(34,197,94,.16)}

.sidebar-search {
  position: relative;
  display: flex;
  align-items: center;
}
.sidebar-search input {
  width: 100%;
  height: 36px;
  border: 1px solid var(--color-border);
  border-radius: 18px;
  padding: 0 32px 0 34px;
  font-size: 13px;
  background: var(--color-background);
  color: var(--color-text);
  outline: none;
  transition: border-color 0.15s ease;
}
.sidebar-search input:focus {
  border-color: var(--color-primary);
}
.sidebar-search .search-icon {
  position: absolute;
  left: 10px;
  color: var(--color-text-muted);
  pointer-events: none;
}
.clear-search-btn {
  position: absolute;
  right: 8px;
  background: transparent;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
  display: grid;
  place-items: center;
  padding: 2px;
  border-radius: 50%;
}

.status-filters {
  display: flex;
  align-items: center;
  gap: 6px;
  overflow-x: auto;
  white-space: nowrap;
  padding-bottom: 2px;
  -webkit-overflow-scrolling: touch;
  scrollbar-width: none;
}
.status-filters::-webkit-scrollbar {
  display: none;
}

.filter-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 10px;
  border-radius: 14px;
  font-size: 12px;
  font-weight: 700;
  border: 1px solid var(--color-border);
  background: var(--color-background);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: all 0.15s ease;
  flex-shrink: 0;
}
.filter-pill:hover {
  border-color: var(--color-primary);
  color: var(--color-primary);
}
.filter-pill.active {
  background: var(--color-primary);
  border-color: var(--color-primary);
  color: var(--color-surface) !important;
}
.filter-count {
  padding: 1px 5px;
  border-radius: 10px;
  background: rgba(0,0,0,0.06);
  font-size: 12px;
  font-weight: 750;
}
.filter-pill.active .filter-count {
  background: rgba(255,255,255,0.25);
  color: var(--color-surface);
}
.status-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  display: inline-block;
}

.conversation-list {
  flex: 1;
  overflow-y: auto;
}

.empty-list {
  padding: 30px 20px;
  text-align: center;
  color: var(--color-text-muted);
  font-size: 13px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
}

.conv-item {
  display: flex;
  padding: 12px 14px;
  gap: 12px;
  border-bottom: 1px solid var(--color-border);
  cursor: pointer;
  transition: all 0.15s ease;
  position: relative;
}

.conv-item:hover {
  background: var(--color-background);
}

.conv-item.active {
  background: var(--color-primary-soft);
  color: var(--color-primary-dark, inherit);
}

.conv-avatar {
  position: relative;
  width: 44px;
  height: 44px;
  border-radius: 50%;
  background: var(--color-surface-soft);
  display: grid;
  place-items: center;
  overflow: visible;
  flex-shrink: 0;
}
.avatar-img {
  width: 44px;
  height: 44px;
  border-radius: 50%;
  object-fit: cover;
}
.platform-mini-badge {
  position: absolute;
  bottom: -2px;
  right: -2px;
  width: 17px;
  height: 17px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  box-shadow: 0 1px 3px rgba(0,0,0,0.12);
}
.platform-mini-badge.facebook { color: var(--color-facebook); }
.platform-mini-badge.whatsapp { color: var(--color-whatsapp); }

.conv-details {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.conv-top-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.conv-name {
  font-weight: 700;
  font-size: 13.5px;
  color: var(--color-text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.conv-time {
  font-size: 12px;
  color: var(--color-text-muted);
  flex-shrink: 0;
  font-weight: 500;
}

.conv-mid-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}
.status-pill-badge {
  display: inline-flex;
  align-items: center;
  padding: 2px 7px;
  border-radius: 10px;
  font-size: 12px;
  font-weight: 750;
  border: 1px solid transparent;
  flex-shrink: 0;
  line-height: 1.2;
}

.conv-preview {
  font-size: 12.5px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  flex: 1;
}

.chat-main {
  flex: 1;
  display: flex;
  flex-direction: column;
}


.chat-header {
  padding: 12px 18px;
  border-bottom: 1px solid var(--color-border);
  display: flex;
  justify-content: space-between;
  align-items: center;
  background: var(--color-surface);
  gap: 12px;
}

.chat-header-info {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.chat-header-user {
  min-width: 0;
}

.chat-header-user h3 {
  margin: 0;
  font-size: 15px;
  font-weight: 750;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.chat-header-sub {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 3px;
}

.header-page-id {
  font-size: 12px;
  color: var(--color-text-muted);
  display: inline-flex;
  align-items: center;
  gap: 3px;
}

.platform-badge {
  font-size: 12px;
  padding: 2px 7px;
  border-radius: 10px;
  font-weight: 700;
  text-transform: uppercase;
}
.platform-badge.facebook { background: #E7F3FF; color: var(--color-facebook); }
.platform-badge.whatsapp { background: #E7FCE3; color: var(--color-whatsapp); }

.chat-header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.current-status-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 6px 12px;
  border-radius: 20px;
  font-size: 12px;
  font-weight: 750;
  border: 1px solid transparent;
  cursor: pointer;
  transition: all 0.15s ease;
}
.current-status-btn:hover {
  opacity: 0.88;
  box-shadow: 0 2px 6px rgba(0,0,0,0.08);
}

.action-btn-purchased {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  background: var(--color-success);
  color: white;
  border: none;
  padding: 6px 14px;
  border-radius: 20px;
  cursor: pointer;
  font-size: 12px;
  font-weight: 750;
  transition: background 0.15s ease;
}
.action-btn-purchased:hover {
  background: var(--color-success);
}

.purchased-pill {
  display: inline-flex;
  align-items: center;
  padding: 5px 12px;
  border-radius: 20px;
  background: var(--color-success-soft);
  color: var(--color-success);
  border: 1px solid var(--color-success-border);
  font-size: 12px;
  font-weight: 750;
}

.status-notice-bar {
  padding: 7px 18px;
  background: var(--color-primary-soft);
  color: var(--color-primary-hover);
  font-size: 12px;
  font-weight: 650;
  display: flex;
  align-items: center;
  gap: 8px;
  border-bottom: 1px solid var(--color-primary-soft);
}

.status-dot-menu {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  display: inline-block;
  margin-right: 8px;
}

.pancake-status-menu {
  min-width: 190px;
  border-radius: 12px !important;
  padding: 6px !important;
}

.status-menu-header {
  font-size: 12px !important;
  font-weight: 750 !important;
  color: var(--color-text-muted) !important;
  padding: 4px 12px !important;
}

.status-menu-item {
  border-radius: 8px !important;
  margin-bottom: 2px !important;
  cursor: pointer !important;
  padding: 6px 12px !important;
}
.status-menu-item:hover {
  background: var(--color-background) !important;
}
.status-menu-item.active {
  background: var(--color-primary-soft) !important;
}

.chat-messages {
  flex: 1;
  padding: 20px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 16px;
  background: var(--color-background);
}

.message-bubble {
  max-width: 70%;
  display: flex;
  flex-direction: column;
}

.message-bubble.incoming {
  align-self: flex-start;
}

.message-bubble.outgoing {
  align-self: flex-end;
  align-items: flex-end;
}

.bubble-content {
  padding: 12px 16px;
  border-radius: 16px;
  font-size: 14px;
  line-height: 1.4;
}
.wa-attachment-reference{display:flex;gap:8px;align-items:flex-start}.wa-attachment-reference>div{display:grid;gap:3px;min-width:0;overflow-wrap:anywhere}.wa-attachment-reference small{opacity:.75}.wa-media-open{min-height:44px;font-weight:600;color:rgb(var(--v-theme-primary));text-align:left}.message-image,.message-video{display:block;max-width:min(280px,65vw);max-height:260px;width:auto;height:auto;border-radius:10px;object-fit:contain}.message-audio{display:block;width:min(360px,60vw);max-width:100%}.media-placeholder{font-weight:600}

.incoming .bubble-content {
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-bottom-left-radius: 4px;
}

.outgoing .bubble-content {
  background: var(--color-primary);
  color: var(--color-surface);
  border-bottom-right-radius: 4px;
}

.bubble-time {
  font-size: 12px;
  color: var(--color-text-muted);
  margin-top: 4px;
}

.chat-input-wrapper {
  position: relative;
  border-top: 1px solid var(--color-border);
  background: var(--color-surface);
}

.quick-chips-bar {
  padding: 8px 14px 6px;
  background: var(--color-surface);
  border-bottom: 1px solid var(--color-border);
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.quick-chips-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.quick-chips-title {
  font-size: 12px;
  font-weight: 750;
  color: var(--color-text-secondary);
  display: flex;
  align-items: center;
  gap: 4px;
}
.more-codes-link {
  background: none;
  border: none;
  color: var(--color-primary);
  font-size: 12px;
  font-weight: 700;
  cursor: pointer;
  display: flex;
  align-items: center;
  padding: 0;
}
.quick-chips-scroll {
  display: flex;
  align-items: center;
  gap: 8px;
  overflow-x: auto;
  padding-bottom: 4px;
  -webkit-overflow-scrolling: touch;
  scrollbar-width: none;
}
.quick-chips-scroll::-webkit-scrollbar {
  display: none;
}
.quick-tap-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: 18px;
  border: 1px solid var(--color-border);
  background: var(--color-background);
  color: var(--color-text);
  font-size: 12px;
  cursor: pointer;
  white-space: nowrap;
  flex-shrink: 0;
  transition: all 0.15s ease;
  touch-action: manipulation;
}
.quick-tap-chip:active, .quick-tap-chip:hover {
  border-color: var(--color-primary);
  background: var(--color-primary-soft);
}
.quick-tap-chip .chip-badge {
  color: var(--color-primary);
  font-weight: 800;
  font-size: 12px;
}
.quick-tap-chip .chip-text {
  font-weight: 600;
  color: var(--color-text);
}

.code-suggestions {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 14px;
  background: var(--color-surface-soft);
  border-bottom: 1px solid var(--color-border-subtle);
  overflow-x: auto;
  white-space: nowrap;
  -webkit-overflow-scrolling: touch;
}

.suggestion-label {
  font-size: 12px;
  font-weight: 750;
  color: var(--color-primary);
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.suggestion-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: 14px;
  font-size: 12px;
  color: var(--color-text);
  cursor: pointer;
  transition: all 0.15s ease;
  flex-shrink: 0;
}
.suggestion-chip:hover {
  background: var(--color-primary-soft);
  border-color: var(--color-primary);
}
.suggestion-chip strong {
  color: var(--color-primary);
  font-weight: 750;
}
.suggestion-chip small {
  color: var(--color-text-secondary);
  font-size: 12px;
}

.native-link-preview{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:6px 12px;border-top:1px solid var(--color-border);min-width:0}
.native-link-preview span{font-size:13px;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.native-link-preview button{min-height:44px;flex-shrink:0;border:1px solid var(--color-border);border-radius:8px;padding:0 12px;color:var(--color-primary);background:var(--color-surface-soft);font-weight:650}
.native-link-preview button:disabled{opacity:.4;cursor:not-allowed}
.chat-notice-success {
  padding: 8px 16px;
  background: var(--color-success-soft);
  color: var(--color-success);
  font-size: 12px;
  font-weight: 650;
  display: flex;
  align-items: center;
  gap: 8px;
  border-bottom: 1px solid var(--color-success-border);
}

.quick-reply-btn {
  height: 44px;
  padding: 0 12px;
  border-radius: 22px;
  border: 1px solid var(--color-border);
  background: var(--color-surface-soft);
  color: var(--color-primary);
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  font-weight: 750;
  cursor: pointer;
  transition: all 0.15s ease;
  flex-shrink: 0;
}
.quick-reply-btn:hover {
  background: var(--color-primary-soft);
  border-color: var(--color-primary);
}
.attach-btn {
  color: var(--color-info);
}
.attach-btn:hover {
  background: #f0f9ff;
  border-color: var(--color-info);
}

.reply-sets-dialog-card {
  border-radius: 18px !important;
}
.dialog-title {
  display: flex;
  align-items: center;
  font-size: 18px;
  font-weight: 750;
  padding: 20px 24px 12px;
}
.dialog-body {
  padding: 0 24px 16px;
}
.dialog-hint {
  font-size: 12px;
  color: var(--color-text-secondary);
  line-height: 1.5;
  margin-bottom: 12px;
}
.codes-list {
  display: grid;
  gap: 10px;
  max-height: 380px;
  overflow-y: auto;
  padding-right: 4px;
}
.code-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 14px;
  border: 1px solid var(--color-border);
  border-radius: 12px;
  background: var(--color-background);
}
.code-info {
  display: grid;
  gap: 2px;
  min-width: 0;
}
.code-badge {
  display: inline-block;
  padding: 2px 7px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  border-radius: 6px;
  font-size: 12px;
  font-weight: 800;
  width: fit-content;
}
.code-info strong {
  font-size: 13px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.code-info small {
  font-size: 12px;
  color: var(--color-text-secondary);
}
.code-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}
.btn-insert, .btn-send-now {
  height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  font-size: 12px;
  font-weight: 700;
  cursor: pointer;
}
.btn-insert {
  border: 1px solid var(--color-border);
  background: var(--color-surface);
  color: var(--color-text);
}
.btn-insert:hover {
  background: var(--color-surface-hover);
}
.btn-send-now {
  border: none;
  background: var(--color-primary);
  color: white;
}
.btn-send-now:hover {
  background: var(--color-primary-dark);
}
.empty-codes {
  padding: 30px 10px;
  text-align: center;
  color: var(--color-text-muted);
  font-size: 13px;
}

.chat-input {
  position: relative;
  padding: 14px 16px;
  display: flex;
  align-items: center;
  gap: 10px;
}
.chat-error{position:absolute;left:16px;right:16px;bottom:calc(100% + 8px);padding:8px 12px;color:var(--color-error);background:var(--color-error-soft);border:1px solid color-mix(in srgb,var(--color-error) 30%,transparent);border-radius:9px;font-size:12px;z-index:10}

.chat-input textarea {
  flex: 1 1 0;
  min-width: 0;
  box-sizing:border-box;
  height:44px;
  min-height:44px;
  max-height:112px;
  resize:none;
  overflow-y:auto;
  border:1px solid var(--color-border);
  border-radius:22px;
  padding:10px 16px;
  font:inherit;
  font-size:16px;
  line-height:22px;
  color:var(--color-text);
  background:var(--color-surface);
  outline:none;
}

.chat-input textarea:focus {border-color:var(--color-primary)}
.chat-input textarea:focus-visible{outline:2px solid var(--color-primary);outline-offset:1px}

.chat-input button {
  width: 44px;
  height: 44px;
  border-radius: 50%;
  border: none;
  background: var(--color-primary);
  color: var(--color-surface);
  cursor: pointer;
  display: grid;
  place-items: center;
}
.chat-input button:disabled{opacity:.45;cursor:not-allowed}

.chat-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  color: var(--color-text-muted);
  gap: 16px;
}
.mobile-chat-back {
  display: none;
}
@media(max-width:860px){
  .chat-layout{height:calc(100dvh - 120px)}
  .chat-sidebar{width:270px}
  .sidebar-header{padding:12px 10px}
  .sidebar-header h2{font-size:15px}
  .conv-item{padding:10px 8px}
  .conv-name{font-size:12.5px}
  .conv-preview{font-size: 12px}
  .chat-header,.chat-messages{padding:12px}
  .message-bubble{max-width:88%}
}
@media(max-width:640px){
  .chat-layout{
    height: calc(100dvh - 125px);
    border-radius: 12px;
  }
  .chat-layout.mobile-in-chat {
    border-radius:0;border:0;margin:0;min-height:0;flex:1 1 auto;position:relative;
  }
  .chat-sidebar{width:100%!important;border-right:none}
  .chat-sidebar.mobile-hidden{display:none!important}
  .chat-main{width:100%!important;height:100%;display:flex;flex-direction:column}
  .chat-empty{display:none!important}
  .mobile-chat-back{
    display: inline-grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border: none;
    border-radius: 12px;
    background: var(--color-background);
    color: var(--color-text);
    cursor: pointer;
    margin-right: 8px;
    flex-shrink: 0;
    touch-action: manipulation;
  }
  .mobile-chat-back:active {
    background: var(--color-primary-soft);
    color: var(--color-primary);
  }
  .chat-header{
    padding: max(10px, env(safe-area-inset-top)) 12px 10px;
    flex-wrap: wrap;
    gap: 8px;
    min-height: 54px;
  }
  .chat-header-actions{gap:6px}
  .current-status-btn{
    padding: 7px 11px;
    font-size: 12px;
    min-height: 40px;
    border-radius: 10px;
    touch-action: manipulation;
  }
  .action-btn-purchased{
    padding: 7px 11px;
    font-size: 12px;
    min-height: 40px;
    border-radius: 10px;
    touch-action: manipulation;
  }
  .purchased-pill{padding:5px 10px;font-size: 12px}
  .chat-messages{
    padding: 12px 10px;
    -webkit-overflow-scrolling: touch;
  }
  .message-bubble {
    max-width: 90%;
  }
  .chat-input-wrapper {
    padding-bottom: max(12px, env(safe-area-inset-bottom));
    background: var(--color-surface);
  }
  .chat-input {
    padding: 8px 10px;
    gap: 8px;
  }
  .chat-input textarea {
    height: 44px;
    font-size: 16px;
  }
  .chat-input button {
    width: 44px;
    height: 44px;
    touch-action: manipulation;
  }
  .quick-reply-btn {
    height: 44px;
    padding: 0 10px;
    touch-action: manipulation;
  }
}

.status-badge {
  font-size: 12px;
  padding: 4px 8px;
  line-height: 1.4;
  border-radius: 4px;
  margin-left: 6px;
  background: #f0f0f0;
  color: #555;
  text-transform: capitalize;
  display: inline-block;
  vertical-align: middle;
}
.status-badge.new { background: #E7F3FF; color: var(--color-facebook); }
.status-badge.purchased { background: #E7FCE3; color: var(--color-whatsapp); }

.conv-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-top: 6px;
}
.meta-tag {
  font-size: 12px;
  padding: 2px 6px;
  border-radius: 12px;
  background: var(--color-background);
  color: var(--color-text-muted);
  display: flex;
  align-items: center;
  gap: 2px;
}
.ad-tag { background: #FFF3E0; color: #E65100; }
.page-tag { background: #F3E5F5; color: #7B1FA2; }

/* Header Action Buttons */
.action-btn-order {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  background: var(--color-primary);
  color: white;
  border: none;
  padding: 6px 13px;
  border-radius: 20px;
  cursor: pointer;
  font-size: 12px;
  font-weight: 750;
  transition: all 0.15s ease;
  touch-action: manipulation;
}
.action-btn-order:hover {
  background: var(--color-primary-dark);
}

.action-btn-crm {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  background: var(--color-surface-soft);
  color: var(--color-text);
  border: 1px solid var(--color-border);
  padding: 6px 12px;
  border-radius: 20px;
  cursor: pointer;
  font-size: 12px;
  font-weight: 750;
  transition: all 0.15s ease;
  touch-action: manipulation;
}
.action-btn-crm:hover, .action-btn-crm.active {
  background: var(--color-primary-soft);
  color: var(--color-primary);
  border-color: var(--color-primary);
}

/* Sidebar Staff Filter */
.staff-filter-row {
  display: flex;
  align-items: center;
  gap: 5px;
  overflow-x: auto;
  white-space: nowrap;
  scrollbar-width: none;
  padding-top: 2px;
}
.staff-filter-row::-webkit-scrollbar {
  display: none;
}
.staff-filter-btn {
  padding: 3px 9px;
  border-radius: 12px;
  font-size: 12px;
  font-weight: 650;
  border: 1px solid var(--color-border);
  background: var(--color-background);
  color: var(--color-text-secondary);
  cursor: pointer;
  display: inline-flex;
  align-items: center;
  transition: all 0.15s ease;
  flex-shrink: 0;
}
.staff-filter-btn.active {
  background: var(--color-surface-soft);
  border-color: var(--color-primary);
  color: var(--color-primary);
  font-weight: 750;
}

/* Canned Button in Chat Input */
.canned-btn {
  color: var(--color-purple);
  background: var(--color-purple-soft);
  border-color: var(--color-purple-border);
}
.canned-btn:hover {
  background: var(--color-purple-soft);
  border-color: var(--color-purple);
}

/* Pancake CRM Drawer (Desktop) */
.pancake-drawer {
  width: 320px;
  border-left: 1px solid var(--color-border);
  background: var(--color-surface);
  display: flex;
  flex-direction: column;
  flex-shrink: 0;
  overflow: hidden;
  transition: width 0.2s ease, opacity 0.2s ease;
}
.pancake-drawer-header {
  padding: 14px 16px;
  border-bottom: 1px solid var(--color-border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  background: var(--color-surface);
}
.drawer-title-group {
  display: flex;
  align-items: center;
  gap: 8px;
}
.drawer-title-group h3 {
  margin: 0;
  font-size: 14px;
  font-weight: 750;
  color: var(--color-text);
}
.close-drawer-btn {
  background: none;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
  padding: 4px;
  border-radius: 6px;
  display: grid;
  place-items: center;
}
.close-drawer-btn:hover {
  background: var(--color-background);
  color: var(--color-text);
}

.pancake-drawer-content {
  flex: 1;
  overflow-y: auto;
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.pancake-card {
  padding: 12px;
  border: 1px solid var(--color-border);
  border-radius: 12px;
  background: var(--color-background);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.profile-card {
  flex-direction: row;
  align-items: center;
  gap: 12px;
}
.customer-avatar-lg {
  width: 48px;
  height: 48px;
  border-radius: 50%;
  background: var(--color-surface-soft);
  display: grid;
  place-items: center;
  flex-shrink: 0;
  overflow: hidden;
}
.customer-avatar-lg img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.customer-profile-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.name-input {
  width: 100%;
  font-size: 14px;
  font-weight: 750;
  border: 1px solid transparent;
  background: transparent;
  color: var(--color-text);
  padding: 2px 4px;
  border-radius: 6px;
  outline: none;
}
.name-input:focus {
  border-color: var(--color-primary);
  background: var(--color-surface);
}
.customer-id-row {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
}
.platform-chip {
  padding: 1px 6px;
  border-radius: 8px;
  font-size: 12px;
  font-weight: 700;
  text-transform: uppercase;
}
.platform-chip.facebook { background: #E7F3FF; color: var(--color-facebook); }
.platform-chip.whatsapp { background: #E7FCE3; color: var(--color-whatsapp); }
.customer-id-text {
  color: var(--color-text-muted);
}
.icon-btn-mini {
  background: none;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
  padding: 2px;
  display: grid;
  place-items: center;
  border-radius: 4px;
}
.icon-btn-mini:hover {
  color: var(--color-primary);
  background: var(--color-surface-soft);
}
.icon-link-mini {
  color: var(--color-success);
  text-decoration: none;
  display: grid;
  place-items: center;
  padding: 2px;
  border-radius: 4px;
}
.icon-link-mini:hover {
  background: var(--color-success-soft);
}

.pancake-section-label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  font-weight: 750;
  color: var(--color-text-secondary);
  gap: 4px;
}
.pancake-section-label span {
  flex: 1;
}
.label-actions {
  display: flex;
  align-items: center;
  gap: 4px;
}

.pancake-status-selector {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 6px;
}
.crm-status-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 8px;
  border-radius: 8px;
  font-size: 12px;
  font-weight: 700;
  border: 1px solid var(--color-border);
  background: var(--color-surface);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: all 0.15s ease;
  white-space: nowrap;
}
.status-dot-sm {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  flex-shrink: 0;
}

.staff-select-wrapper {
  position: relative;
}
.staff-select {
  width: 100%;
  height: 36px;
  border: 1px solid var(--color-border);
  border-radius: 8px;
  padding: 0 10px;
  font-size: 12px;
  background: var(--color-surface);
  color: var(--color-text);
  outline: none;
  cursor: pointer;
}
.staff-select:focus {
  border-color: var(--color-primary);
}

.crm-input {
  width: 100%;
  height: 36px;
  border: 1px solid var(--color-border);
  border-radius: 8px;
  padding: 0 10px;
  font-size: 12.5px;
  background: var(--color-surface);
  color: var(--color-text);
  outline: none;
}
.crm-input:focus {
  border-color: var(--color-primary);
}
.crm-textarea {
  width: 100%;
  border: 1px solid var(--color-border);
  border-radius: 8px;
  padding: 8px 10px;
  font-size: 12px;
  background: var(--color-surface);
  color: var(--color-text);
  outline: none;
  resize: vertical;
}
.crm-textarea:focus {
  border-color: var(--color-primary);
}

.tags-cloud {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.crm-tag-chip {
  display: inline-flex;
  align-items: center;
  padding: 4px 8px;
  border-radius: 12px;
  font-size: 12px;
  font-weight: 700;
  border: 1px solid var(--color-border);
  background: var(--color-surface);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: all 0.15s ease;
}
.crm-tag-chip:hover {
  border-color: var(--color-primary);
}

.notes-footer {
  display: flex;
  justify-content: flex-end;
}
.btn-save-note {
  display: inline-flex;
  align-items: center;
  padding: 5px 12px;
  border-radius: 6px;
  background: var(--color-primary);
  color: white;
  border: none;
  font-size: 12px;
  font-weight: 700;
  cursor: pointer;
}
.btn-save-note:hover {
  background: var(--color-primary-dark);
}

.order-cta-card {
  background: linear-gradient(135deg, var(--color-success-soft) 0%, var(--color-success-soft) 100%);
  border-color: var(--color-success-border);
}
.btn-quick-order-full {
  width: 100%;
  height: 42px;
  border: none;
  border-radius: 10px;
  background: var(--color-success);
  color: white;
  font-size: 13px;
  font-weight: 800;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  box-shadow: 0 2px 8px rgba(22,163,74,0.25);
  transition: all 0.15s ease;
  touch-action: manipulation;
}
.btn-quick-order-full:hover {
  background: var(--color-success);
  box-shadow: 0 4px 12px rgba(22,163,74,0.35);
}

.pancake-backdrop {
  display: none;
}

/* Canned Phrases Dialog */
.canned-dialog-card {
  border-radius: 18px !important;
}
.canned-tabs {
  display: flex;
  align-items: center;
  gap: 6px;
  overflow-x: auto;
  white-space: nowrap;
  padding-bottom: 8px;
  margin-bottom: 12px;
  scrollbar-width: none;
}
.canned-tabs::-webkit-scrollbar {
  display: none;
}
.canned-cat-btn {
  display: inline-flex;
  align-items: center;
  padding: 5px 11px;
  border-radius: 14px;
  font-size: 12px;
  font-weight: 700;
  border: 1px solid var(--color-border);
  background: var(--color-background);
  color: var(--color-text-secondary);
  cursor: pointer;
  flex-shrink: 0;
  transition: all 0.15s ease;
}
.canned-cat-btn.active {
  background: var(--color-purple);
  border-color: var(--color-purple);
  color: white;
}
.canned-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-height: 380px;
  overflow-y: auto;
  padding-right: 4px;
}
.canned-item-card {
  padding: 12px;
  border: 1px solid var(--color-border);
  border-radius: 12px;
  background: var(--color-background);
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.canned-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.canned-title {
  display: flex;
  align-items: center;
  font-size: 13px;
  font-weight: 750;
  color: var(--color-text);
}
.canned-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}
.canned-text-preview {
  margin: 0;
  font-size: 12px;
  color: var(--color-text-secondary);
  line-height: 1.45;
  white-space: pre-line;
}

/* Quick Order Dialog */
.quick-order-card {
  border-radius: 18px !important;
}
.order-form-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.order-label {
  font-size: 12px;
  font-weight: 750;
  color: var(--color-text-secondary);
}
.order-select, .order-input {
  width: 100%;
  height: 40px;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  padding: 0 12px;
  font-size: 13px;
  background: var(--color-background);
  color: var(--color-text);
  outline: none;
}
.order-select:focus, .order-input:focus {
  border-color: var(--color-primary);
}
.order-form-row {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: 10px;
}
.qty-stepper {
  display: flex;
  align-items: center;
  border: 1px solid var(--color-border);
  border-radius: 10px;
  overflow: hidden;
  height: 40px;
  background: var(--color-background);
}
.qty-stepper button {
  width: 38px;
  height: 100%;
  border: none;
  background: var(--color-surface-soft);
  color: var(--color-text);
  font-size: 16px;
  font-weight: 800;
  cursor: pointer;
  display: grid;
  place-items: center;
}
.qty-input {
  flex: 1;
  width: 44px;
  text-align: center;
  border: none;
  background: transparent;
  font-size: 14px;
  font-weight: 750;
  outline: none;
}
.readonly-price {
  height: 40px;
  display: flex;
  align-items: center;
  padding: 0 12px;
  background: var(--color-surface-soft);
  border: 1px solid var(--color-border);
  border-radius: 10px;
  font-size: 13px;
  font-weight: 750;
  color: var(--color-text);
}
.order-summary-box {
  margin-top: 14px;
  padding: 12px 14px;
  background: var(--color-success-soft);
  border: 1px solid var(--color-success-border);
  border-radius: 12px;
}
.summary-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 13px;
  color: var(--color-success);
}
.total-price {
  font-size: 16px;
  font-weight: 850;
  color: var(--color-success);
}
.dialog-actions-padding {
  padding: 12px 24px 16px !important;
}

/* Mobile & Tablet Responsive Rules for Pancake CRM Drawer */
@media(max-width:1024px) {
  .pancake-drawer {
    position: fixed;
    top: 0;
    right: -360px;
    bottom: 0;
    width: min(340px, 86vw);
    z-index: 1000;
    box-shadow: -4px 0 24px rgba(0,0,0,0.2);
    transition: right 0.25s cubic-bezier(0.16, 1, 0.3, 1);
  }
  .pancake-drawer.open {
    right: 0;
  }
  .pancake-backdrop {
    display: block;
    position: fixed;
    top: 0;
    left: 0;
    right: 0;
    bottom: 0;
    background: rgba(0,0,0,0.4);
    z-index: 999;

  }
}

.chat-media-wrapper {
  position: relative;
  display: inline-block;
  max-width: 100%;
}
.chat-media-wrapper .message-image {
  cursor: pointer;
  transition: opacity 0.15s ease;
  border-radius: 8px;
  display: block;
}
.chat-media-wrapper .message-image:hover {
  opacity: 0.92;
}
.media-view-btn {
  position: absolute;
  right: 6px;
  bottom: 6px;
  background: rgba(0, 0, 0, 0.65);
  color: #fff;
  border: none;
  border-radius: 4px;
  width: 24px;
  height: 24px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  opacity: 0.85;
  transition: opacity 0.15s;
}
.media-view-btn:hover {
  opacity: 1;
}
.chat-video-wrapper {
  max-width: 100%;
}
.video-sub-actions button,
.video-sub-actions a {
  font-size:12px;
}
.lightbox-card {
  background: #111827 !important;
  color: #fff;
  border-radius: 12px;
  overflow: hidden;
}
.lightbox-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 16px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
}
.lightbox-title {
  font-size: 14px;
  font-weight: 600;
  display: flex;
  align-items: center;
}
.lightbox-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}
.lightbox-btn {
  background: rgba(255, 255, 255, 0.15);
  border: none;
  color: #fff;
  width: 32px;
  height: 32px;
  border-radius: 6px;
  display: grid;
  place-items: center;
  cursor: pointer;
  text-decoration: none;
  transition: background 0.15s;
}
.lightbox-btn:hover {
  background: rgba(255, 255, 255, 0.25);
}
.lightbox-body {
  padding: 16px;
  display: grid;
  place-items: center;
  background: #030712;
  min-height: 260px;
  max-height: 75vh;
  overflow: auto;
}
.lightbox-img {
  max-width: 100%;
  max-height: 70vh;
  object-fit: contain;
  border-radius: 6px;
}
.lightbox-video {
  max-width: 100%;
  max-height: 70vh;
  border-radius: 6px;
  outline: none;
}

.sale-fields,.sale-footer{display:grid;gap:10px}
.sale-fields label{display:block;min-width:0;font-size:14px}
.sale-fields :is(input,select,textarea){display:block;width:100%;font-size:16px;border:1px solid var(--color-border);border-radius:9px;padding:9px;margin-top:4px;min-height:44px}
.sale-fields summary{cursor:pointer;padding:8px 0;color:var(--color-primary)}
.sale-pair{display:grid;grid-template-columns:repeat(auto-fit,minmax(84px,1fr));gap:8px}
.sale-footer{padding:12px 20px;border-top:1px solid var(--color-border);overflow-wrap:anywhere}
.sale-footer [role=alert]{color:var(--color-error)}
.linked-order{padding:9px 14px;display:flex;align-items:center;gap:6px;color:var(--color-primary);background:#edf5ff;font-size:13px;overflow-wrap:anywhere}
@media(max-width:640px){
.chat-layout.mobile-in-chat{position:relative;inset:auto;margin:0;max-height:none;min-height:0}
.chat-header-actions{flex-wrap:wrap}
.action-btn-order,.action-btn-crm{min-height:40px}
}

.chat-layout,.sale-fields,.sale-footer{font-family:"Noto Sans Lao","Noto Sans Thai",system-ui,sans-serif;color:#18243a;line-height:1.55}
.chat-sidebar,.chat-main{min-width:0}
.chat-header{padding:8px 16px;gap:8px;flex-wrap:wrap}
.chat-header-actions{gap:8px;flex-wrap:wrap}
.chat-layout :is(.current-status-btn,.action-btn-order,.action-btn-crm,.quick-reply-btn,.staff-filter-btn,.close-drawer-btn),.sale-fields summary,.sale-fields :deep(.v-btn),.sale-footer :deep(.v-btn){min-height:44px;min-width:44px;border-radius:8px}
.chat-layout .filter-pill{min-height:44px;height:auto;border:0!important;border-bottom:2px solid transparent!important;border-radius:0;background:transparent!important;padding:8px 12px;color:#52627b!important}
.chat-layout .filter-pill.active{border-bottom-color:#2459a5!important;color:#174d9b!important;font-weight:700}
.chat-layout .conv-item.active{background:#edf4ff;box-shadow:inset 3px 0 #2459a5}
.chat-layout .conv-item:focus-visible{outline:2px solid #2459a5;outline-offset:-2px}
.chat-layout .conv-item:active,.chat-layout button:active,.sale-fields summary:active{filter:brightness(.94)}
.chat-messages{background:#f4f6fa;padding:16px;gap:12px}
.bubble-content{font-size:15px;line-height:1.6;border-radius:12px;padding:8px 12px;overflow-wrap:anywhere}

.sale-fields{gap:12px;overflow-y:auto;min-height:0;align-content:start;scroll-padding:24px}
.sale-fields h3{font-size:16px;color:#205493}
.sale-fields h3:not(:first-child){border-top:1px solid #dde5ef;padding-top:16px;margin-top:4px}
.sale-fields .qty{display:flex;align-items:center}
.qty label{margin-right:auto}
.qty button{width:44px;height:44px;background:#edf4ff;color:#18559c;border-radius:8px;font-size:20px}
.qty button:disabled{color:#66778a;background:#f6f7f9}
.qty button:active{background:#dceaff}
.sale-fields .qty input{width:70px;margin:0 4px;text-align:center;appearance:textfield}
.sale-pair:empty{display:none}
.sale-footer{flex-shrink:0;background:white}
.sale-footer strong{font-size:18px;font-variant-numeric:tabular-nums}
.linked-order{min-height:44px}.bill-link-label{margin-left:auto;font-weight:650;white-space:nowrap}
@media(max-height:480px){.sale-footer small{display:none}.sale-footer{padding-block:4px}}

.step-progress{font-size:13px;color:#52677d;font-weight:650;margin:0 0 12px}.order-step-summary{display:flex;align-items:flex-start;justify-content:space-between;gap:12px;padding:12px;border:1px solid #dce5ef;border-radius:10px;margin-bottom:14px}.order-step-summary>div{min-width:0}.draft-summary-item{display:flex;align-items:center;gap:8px;margin-top:8px}.order-step-summary small{display:block;overflow-wrap:anywhere;min-width:0}.order-step-summary button{min-height:44px;color:#165bb3;white-space:nowrap}.sale-footer{padding:12px 16px calc(12px + env(safe-area-inset-bottom));gap:8px}
.sale-fields label{font-weight:600}
.sale-fields :is(input,textarea,select){font-weight:400;background:#fff}
.sale-fields :is(input,textarea,select):focus-visible{outline:2px solid #2459a5}
@media(max-width:640px){
.chat-layout:not(.mobile-in-chat){max-height:calc(100dvh - var(--packdee-mobile-header-height) - var(--packdee-mobile-nav-height) - 16px - env(safe-area-inset-top) - env(safe-area-inset-bottom));min-height:0}
.chat-header{padding:max(8px,env(safe-area-inset-top)) 12px 8px}
.chat-header-actions{width:100%;justify-content:space-between}
.chat-header-info{max-width:100%}
.message-bubble{max-width:86%}
.chat-input-wrapper{padding-bottom:max(8px,env(safe-area-inset-bottom))}
}
@media(prefers-reduced-motion:no-preference){.conv-item,.chat-layout button{transition:background-color .14s,filter .14s,box-shadow .14s}}
@media(prefers-reduced-motion:reduce){.chat-layout *,.sale-fields *,.sale-footer *{transition:none!important;animation:none!important}}
 .channel-filters{display:grid;grid-template-columns:1fr 1fr;gap:6px;padding:6px 12px 8px;min-width:0}.channel-filters select{min-width:0;width:100%;min-height:38px;border:1px solid var(--color-border,#d9e1ea);border-radius:8px;background:var(--color-surface,#fff);padding:6px;font-size:12px;color:var(--color-text,#253c54)}.cart-line{border:1px solid #dce4ec;border-radius:10px;padding:12px;display:grid;gap:10px;margin:10px 0}.cart-line-head{display:flex;justify-content:space-between;align-items:center}.cart-line-head button{width:44px;height:44px;color:#7b3540}.add-cart-line{display:flex;align-items:center;justify-content:center;gap:8px;width:100%;min-height:48px;border:1px solid #bdd3ee;color:#2360aa;background:#f3f8ff;border-radius:10px;font-weight:650;margin:10px 0}.conv-meta .page-tag{max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}

.remember-destination{display:flex!important;align-items:center;gap:8px;min-height:44px;font-weight:500}.remember-destination input{width:18px!important;height:18px!important;min-height:18px!important;accent-color:var(--color-primary,#2563eb);margin:0!important}
.inbox-filter-toggle {display:inline-flex;align-items:center;gap:5px;min-height:44px;min-width:44px;border:1px solid var(--color-border);background:var(--color-surface);color:var(--color-text-secondary);border-radius:8px;padding:0 9px;cursor:pointer;font-size:13px}
.inbox-filter-toggle[aria-expanded=true]{background:var(--color-primary-soft);color:var(--color-primary)}
.inbox-clear{min-height:44px;color:var(--color-primary);border:0;background:none;align-self:flex-end;margin-right:12px;cursor:pointer}
.chat-layout .sidebar-header :deep(.packdee-page-header){margin-bottom:0}
.chat-layout .sidebar-header :deep(.packdee-list-controls){margin-bottom:0}
.chat-layout .channel-filters select{min-height:44px;font-size:13px}
.chat-layout .conv-item.active{box-shadow:none;background:var(--color-primary-softer)}
.inbox-history-warning{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px 12px;background:var(--color-warning-soft);color:#754600;font-size:13px}
.inbox-history-warning button,.conversation-more{min-height:44px;color:var(--color-primary);font-weight:600;border:0;background:transparent;cursor:pointer}
.conversation-more{display:block;width:100%;border-top:1px solid var(--color-border-subtle);margin:0;padding:10px 14px;text-align:center;font-size:14px}
.conversation-more:hover{background:var(--color-surface-soft)}
/* The conversation is the workspace. Keep controls within one row on phones. */
.mobile-composer-tools{display:none}
.chat-main,.chat-messages{min-height:0;min-width:0}
.chat-header,.chat-input-wrapper{flex-shrink:0;min-width:0}
.chat-input .message-send-btn{flex:0 0 44px}
@media(max-width:640px){
  .chat-main .chat-header{flex-wrap:nowrap;gap:4px;padding:env(safe-area-inset-top) 8px 0;min-height:46px}
  .chat-header-info{flex:1 1 0;min-width:0;gap:4px}
  .mobile-chat-back{margin-right:0;background:transparent;border-radius:50%}
  .chat-header-user{flex:1 1 0}
  .chat-header-user h3{font-size:14px;line-height:1.35}
  .chat-header-sub{min-width:0;gap:4px;margin-top:1px;white-space:nowrap;overflow:hidden}
  .platform-badge{font-size:10px;padding:0;background:transparent!important;text-transform:none;white-space:nowrap;flex-shrink:0}
  .header-page-id{font-size:10px;min-width:0;overflow:hidden;display:block;text-overflow:ellipsis;white-space:nowrap}
  .header-page-id .v-icon{display:none}
  .chat-main .chat-header-actions{width:auto;flex:0 0 auto;gap:2px;flex-wrap:nowrap;justify-content:flex-end}
  .chat-header-actions button{width:44px;min-width:44px;min-height:44px;padding:0;justify-content:center;border-radius:12px;gap:0}
  .chat-header-actions button span:not(.v-icon),.chat-header-actions .current-status-btn .v-icon:last-child{display:none}
  .chat-header-actions button .v-icon{font-size:20px!important;margin:0!important}
  .chat-main .chat-messages{padding:10px 12px;gap:9px}
  .chat-layout .quick-chips-bar,.chat-input .quick-reply-btn{display:none}
  .mobile-composer-tools{display:block;flex:0 0 44px}
  .chat-input .mobile-tools-trigger{border-radius:50%;background:var(--color-primary-softer);color:var(--color-primary);border:0}
  .chat-main .chat-input{display:grid;grid-template-columns:44px minmax(0,1fr) 44px;align-items:end;gap:6px;padding:2px 8px}
  .chat-input textarea{width:100%;min-width:0;padding:11px 12px;font-size:16px;line-height:22px;height:44px}
  .chat-input-wrapper{padding-bottom:env(safe-area-inset-bottom,0px)}
  .code-suggestions{padding:4px 8px;min-height:44px}
  .suggestion-label{display:none}
  .suggestion-chip{min-height:40px}
  .native-link-preview{padding:4px 8px}
  :global(html.packdee-keyboard-open .chat-main :is(.linked-order,.status-notice-bar,.chat-header-actions,.chat-header-sub)){display:none}
  :global(html.packdee-keyboard-open .chat-main .chat-input-wrapper){padding-bottom:0}
  :global(html.packdee-keyboard-open .chat-main .chat-messages){padding:5px 10px;gap:5px}
  :global(html.packdee-keyboard-open .chat-main .bubble-content){padding:5px 10px}
  :global(html.packdee-keyboard-open .chat-main .bubble-time){margin-top:1px;font-size:11px}
}
/* Match the same compact reading mode in a short visual viewport, including landscape. */
@media(max-width:640px) and (max-height:480px){
  .chat-main :is(.linked-order,.status-notice-bar,.chat-header-actions,.chat-header-sub){display:none}
  .chat-main .chat-input-wrapper{padding-bottom:0}
  .chat-main .chat-messages{padding:5px 10px;gap:5px}
  .chat-main .bubble-content{padding:5px 10px}
  .chat-main .bubble-time{margin-top:1px;font-size:11px}
}
/* Mobile inbox and conversation: native-feeling, white, no nested frame. */
.mobile-inbox-top,.mobile-quick-filter,.mobile-chat-avatar,.mobile-header-status,.mobile-chat-more,.mobile-message-avatar{display:none}
@media(max-width:640px){
  .chat-layout:not(.mobile-in-chat){height:calc(100dvh - var(--packdee-mobile-nav-height) - env(safe-area-inset-bottom));max-height:calc(100dvh - var(--packdee-mobile-nav-height) - env(safe-area-inset-bottom));border:0;border-radius:0;background:white}
  .chat-page.has-recovery .chat-layout:not(.mobile-in-chat){height:calc(100dvh - 220px - env(safe-area-inset-bottom));max-height:calc(100dvh - 220px - env(safe-area-inset-bottom))}
  .chat-sidebar{background:white}
  .chat-sidebar .sidebar-header{padding:env(safe-area-inset-top) 12px 4px;gap:3px;border:0;background:#fff}
  .chat-sidebar .mobile-inbox-top{display:flex}
  .mobile-connection-state{display:inline-block;width:7px;height:7px;border-radius:50%;background:#98a2b3;margin-left:4px;vertical-align:middle}.mobile-connection-state.online{background:#26955d}
  .desktop-inbox-head{display:none!important}
  .inbox-icon-action{position:relative;flex:0 0 44px;width:44px;height:44px;display:grid;place-items:center;color:#263443;border-radius:50%;background:transparent;border:0}
  .inbox-icon-action[aria-expanded=true]{background:#edf3f8;color:var(--color-primary)}
  .filter-indicator{position:absolute;right:8px;top:7px;width:7px;height:7px;border-radius:50%;background:var(--color-primary)}
  .chat-sidebar .inbox-search-controls{display:none}
  .chat-sidebar .search-expanded .inbox-search-controls{display:flex}
  .chat-sidebar .inbox-search-controls .inbox-filter-toggle{display:none}
  .chat-sidebar .inbox-read-filters{gap:6px;padding:3px 0 4px;overflow-x:auto;scrollbar-width:none;white-space:nowrap}
  .chat-sidebar .inbox-read-filters button{flex:0 0 auto;min-height:44px;padding:0 11px;border:0;background:#f4f5f7;border-radius:7px;font-size:13px;color:#202d3b;font-weight:600}
  .chat-sidebar .inbox-read-filters button[aria-pressed=true]{color:#1257ad;background:#e8f1ff}
  .mobile-quick-filter{display:inline-flex;align-items:center}
  .chat-sidebar .status-filters{display:none}
  .chat-sidebar .filters-expanded .status-filters{display:flex}
  .chat-sidebar .conversation-list{min-height:0;background:#fff}
  .chat-sidebar .conv-item{padding:10px 14px;gap:12px;border:0;align-items:center;min-height:77px}
  .chat-sidebar .conv-avatar,.chat-sidebar .avatar-img{width:55px;height:55px;border-radius:50%}
  .chat-sidebar .platform-mini-badge{width:20px;height:20px;border:2px solid white;bottom:-1px;right:-1px;box-shadow:none;background:#fff}
  .chat-sidebar .platform-mini-badge .v-icon{font-size:13px!important}
  .chat-sidebar .conv-details{gap:1px}
  .chat-sidebar .conv-name{font-size:15px;font-weight:600;line-height:1.35}
  .chat-sidebar .conv-preview{font-size:14px;line-height:1.45;color:#24313c}
  .chat-sidebar .conv-time{font-size:11px}
  .chat-sidebar .conv-meta{margin-top:2px;display:flex;gap:4px;flex-wrap:nowrap;min-width:0;overflow:hidden}
  .chat-sidebar .conv-meta :is(.status-pill-badge,.meta-tag){white-space:nowrap;overflow:hidden;text-overflow:ellipsis;border:0;border-radius:4px;font-size:11px;font-weight:600;padding:2px 5px;min-width:0;max-width:60%}
  .chat-sidebar .conv-meta .status-pill-badge{flex:0 0 auto;max-width:40%;color:#253443!important;background:#f2f4f6!important;display:inline-flex}
  .chat-sidebar .conv-meta .status-pill-badge::before{content:'';width:6px;height:6px;background:var(--status-dot,#64748b);border-radius:50%;margin-inline-end:4px;flex:none}
  .chat-sidebar .conv-meta .page-tag{display:block;max-width:35%;background:#f2f4f7}
  .chat-sidebar .conv-meta .ad-tag{display:block;flex:1;max-width:none;background:#e4eff8;color:#294768}
  .desktop-page-platform{display:none}
  .chat-sidebar .conv-item.is-unread .conv-name,.chat-sidebar .conv-item.is-unread .conv-preview{font-weight:750}
  .chat-sidebar .conv-item.is-unread:not(.active){background:white}
  .chat-main .chat-header{background:#fff;min-height:54px;gap:2px;border-color:#eef0f3;padding:env(safe-area-inset-top) 7px 0}
  .chat-main .mobile-chat-avatar{display:grid;place-items:center;flex:0 0 34px;width:34px;height:34px;border-radius:50%;overflow:hidden;background:#f1f3f6;color:#536579}
  .mobile-chat-avatar img,.mobile-message-avatar img{width:100%;height:100%;object-fit:cover;border-radius:50%}
  .chat-main .chat-header-info{gap:5px}
  .chat-main .chat-header-user h3{font-size:15px;font-weight:700}
  .chat-main .chat-header-sub{gap:4px}
  .mobile-header-status{display:inline-flex;align-items:center;gap:3px;font-size:10px;white-space:nowrap;max-width:55%;overflow:hidden}
  .mobile-header-status i{width:6px;height:6px;border-radius:50%;flex:none}
  .chat-header-sub .platform-badge{display:none}
  .chat-header-sub .header-page-id{background:#edf3f8;padding:1px 4px;border-radius:3px;color:#35465a}
  .chat-main .chat-header-actions .current-status-btn,.chat-main .chat-header-actions .action-btn-crm{display:none}
  .mobile-chat-more{display:block}
  .chat-main .chat-header-actions button{border:0;background:transparent;color:var(--color-primary);border-radius:50%}
  .chat-main .chat-header-actions .action-btn-order .v-icon{font-size:22px!important}
  .chat-main .chat-messages{background:white;padding:8px 9px;gap:7px}
  .message-bubble{position:relative;max-width:78%}
  .message-bubble.incoming{margin-left:30px}
  .mobile-message-avatar{display:grid;place-items:center;position:absolute;bottom:18px;left:-30px;width:24px;height:24px;border-radius:50%;background:#f1f3f6;color:#526579}
  .message-bubble .bubble-content{border:0;padding:6px 11px;border-radius:18px;color:#17232f;line-height:1.43}
  .message-bubble.incoming .bubble-content{background:#f0f2f5}
  .message-bubble.outgoing .bubble-content{background:#e4efff;color:#15263a}
  .message-bubble.joins-next .bubble-time{display:none}
  .message-bubble.joins-next.incoming .bubble-content{border-bottom-left-radius:5px}
  .message-bubble.joins-previous.incoming .bubble-content{border-top-left-radius:5px}
  .message-bubble.joins-next.outgoing .bubble-content{border-bottom-right-radius:5px}
  .message-bubble.joins-previous.outgoing .bubble-content{border-top-right-radius:5px}
  .message-bubble.joins-previous{margin-top:-5px}
  .message-bubble .bubble-time{margin-top:2px;font-size:10px;color:#6a7580}
  .chat-link-button{border:0;background:#fff;border-radius:10px;color:#1256ad;text-align:center}
  .chat-input-wrapper{border:0;background:#fff}
  .chat-main .chat-input{padding:2px 7px;gap:5px}
  .chat-main .chat-input textarea{border:0;background:#f0f2f5;border-radius:22px;padding-inline:12px;pointer-events:auto;touch-action:manipulation;-webkit-user-select:text;user-select:text;position:relative;z-index:1;color:var(--color-text);caret-color:var(--color-primary)}
  .chat-main .chat-input .mobile-tools-trigger{background:transparent;color:var(--color-primary)}
  .chat-main .chat-input .message-send-btn{background:transparent;color:var(--color-primary)}
  .chat-main .chat-input .message-send-btn:not(:disabled):active,.chat-main .chat-input .mobile-tools-trigger:active{background:var(--color-primary-softer)}
  .chat-main .chat-input textarea::placeholder{color:var(--color-text-secondary)}
  :global(html.packdee-keyboard-open .chat-main .chat-header-actions){display:flex}
  :global(html.packdee-keyboard-open .chat-main .chat-header-sub){display:flex}
  :global(html.packdee-keyboard-open .chat-main .chat-header){min-height:46px}
  :global(html.packdee-keyboard-open .chat-main .chat-input textarea){max-height:88px}
  :global(html.packdee-keyboard-open .chat-main .chat-messages){gap:5px;padding:5px 9px}
  :global(html.packdee-keyboard-open .chat-main .message-bubble.joins-previous){margin-top:-3px}
}
@media(max-width:640px) and (max-height:480px){
  .chat-main .chat-header{min-height:46px}
  .chat-main .chat-input textarea{max-height:88px}
  .chat-main .chat-header-actions,.chat-main .chat-header-sub{display:flex}
  .chat-main .chat-messages{gap:5px;padding:5px 9px}
  .chat-main .message-bubble.joins-previous{margin-top:-3px}
}
.chat-main .message-bubble .bubble-content.bubble-media{padding:0;background:transparent;border:0}.chat-media-wrapper .message-image{max-width:min(280px,65vw);max-height:260px;width:auto;height:auto;object-fit:contain}.chat-media-wrapper .media-view-btn{width:44px;height:44px;display:grid;place-items:center}.quick-tap-chip{min-height:44px}.quick-tap-chip .chip-text{max-width:180px;overflow:hidden;text-overflow:ellipsis}
.chat-main .message-bubble.system-event{align-self:center;align-items:center;max-width:94%;margin:8px 0;padding:0}.chat-main .message-bubble.system-event .bubble-content{color:var(--color-text-secondary);background:var(--color-surface-soft,#f2f4f7);border:1px solid var(--color-border-subtle,#dce2ea);font-size:12px;line-height:1.5;text-align:center;padding:5px 10px;border-radius:10px}.chat-main .message-bubble.system-event .bubble-time{display:none}
.draft-inbound-review{border:1px solid #e3c687;background:#fff9eb;border-radius:12px;padding:12px;margin:8px 0;color:#7b4910}.draft-inbound-review strong{display:flex;align-items:center;gap:4px}.draft-inbound-list{max-height:135px;overflow-y:auto;white-space:pre-wrap;overflow-wrap:anywhere}.draft-inbound-list p{margin:8px 0}.draft-inbound-review button{min-height:44px;font-weight:700;color:#174e98}
.chat-intent{flex:none;gap:8px}.intent-description{flex:1;min-width:0}.intent-description strong,.intent-description small{display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.intent-description small{font-weight:400}.intent-quote{min-height:36px;white-space:nowrap;font-weight:700}.intent-quote:disabled{opacity:.45}
.draft-contact-summary{display:grid;gap:4px;padding:10px 12px;border:1px solid #dce8f7;border-radius:10px;background:#f5f9ff;font-size:13px}.draft-contact-summary>div{display:flex;align-items:flex-start;gap:8px;min-width:0}.draft-contact-summary span{overflow-wrap:anywhere}
.action-btn-order.has-chat-draft{position:relative;background:#ecfdf5;color:#087c55;border-color:#a7f3d0}.action-btn-order.has-chat-draft::after{content:"";position:absolute;right:4px;top:4px;width:8px;height:8px;border:1px solid white;border-radius:50%;background:#0c9b64}
.chat-order-suggestion{min-height:44px;flex:none;display:flex;align-items:center;text-align:left;gap:8px}.chat-order-suggestion>span:nth-child(2){flex:1;min-width:0}.chat-order-suggestion strong,.chat-order-suggestion small{display:block;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.chat-order-suggestion small{font-weight:400}
</style>

<style scoped>.quick-fields{border:0;padding:0;margin:0;min-width:0;display:contents}.inbox-filter-toggle {display:inline-flex;align-items:center;gap:5px;min-height:44px;min-width:44px;border:1px solid var(--color-border);background:var(--color-surface);color:var(--color-text-secondary);border-radius:8px;padding:0 9px;cursor:pointer;font-size:13px}
.inbox-filter-toggle[aria-expanded=true]{background:var(--color-primary-soft);color:var(--color-primary)}
.inbox-clear{min-height:44px;color:var(--color-primary);border:0;background:none;align-self:flex-end;margin-right:12px;cursor:pointer}
.chat-layout .sidebar-header :deep(.packdee-page-header){margin-bottom:0}
.chat-layout .sidebar-header :deep(.packdee-list-controls){margin-bottom:0}
.chat-layout .channel-filters select{min-height:44px;font-size:13px}
.chat-layout .conv-item.active{box-shadow:none;background:var(--color-primary-softer)}
.inbox-history-warning{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px 12px;background:var(--color-warning-soft);color:#754600;font-size:13px}
.inbox-history-warning button,.conversation-more{min-height:44px;color:var(--color-primary);font-weight:600;border:0;background:transparent;cursor:pointer}
.conversation-more{display:block;width:100%;border-top:1px solid var(--color-border-subtle);margin:0;padding:10px 14px;text-align:center;font-size:14px}
.conversation-more:hover{background:var(--color-surface-soft)}
</style>
