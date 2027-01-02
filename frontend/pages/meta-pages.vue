<script setup lang="ts">
import type { AutomationFlow, ItemsResponse, Product, ReplySet } from '~/types/automation'
import { useWorkspacePlan } from '~/composables/useWorkspacePlan'
definePageMeta({ middleware: 'auth' })
interface MetaPage { id:string;name:string;category:string;pictureUrl?:string;phoneNumber?:string;tokenReady:boolean;connected:boolean;webhookStatus:string;lastInboundAt?:number;tokenExpiresAt?:number;dataAccessExpiresAt?:number;grantedPermissions?:string[] }
interface WhatsAppDiagnostics { state:string;message:string;requiredPermissions:string[];grantedPermissions?:string[];missingPermissions?:string[];issues?:string[];businessCount:number;whatsAppBusinessAccountCount:number;phoneNumberCount:number }
interface PageList { items:MetaPage[];mode:string;whatsappDiagnostics?:WhatsAppDiagnostics }
interface OAuthStart { authorizationUrl:string }
interface WhatsAppSignupConfig { appId:string;configId:string;version:string;enabled:boolean }
interface WhatsAppSignupSession { businessId?:string;wabaId?:string;phoneNumberId?:string }
const { can } = useAuth()
const { l } = useLocale()
const { refreshPlanStatus } = useWorkspacePlan()
const route = useRoute()
if (!can('pages:read')) throw createError({statusCode:403,statusMessage:'You do not have permission to view Meta Pages.'})
const [
  { data, pending, error, refresh },
  { data: automationData },
  { data: productData },
  { data: replySetData },
  { data: subData },
] = await Promise.all([
  useApi<PageList>('/proxy/api/v1/meta/pages'),
  useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations'),
  useApi<ItemsResponse<Product>>('/proxy/api/v1/products'),
  useApi<ReplySet[]>('/proxy/api/v1/replies'),
  useApi<any>('/proxy/api/v1/billing/subscription').catch(() => ({ data: ref(null) })),
])
const planMaxPages = computed(() => {
  const sub = subData.value
  if (!sub || sub.planId === 'free' || !sub.plan) return 1
  return sub.plan.maxPages || 1
})
const loadErrorMessage = computed(() => {
  const value:any = error.value
  return value?.data?.error?.message || value?.data?.message || value?.statusMessage || 'Unable to load Pages from Meta. Reconnect Facebook and try again.'
})
const needsReconnect = computed(() => {
  const value:any = error.value
  return value?.data?.error?.code === 'meta_reconnect_required' || Number(value?.statusCode || value?.status) === 428
})
const toggling = ref<string|null>(null)
const authorizing = ref(false)
const activating = ref(false)
const whatsAppConnecting = ref(false)
const whatsAppWaitHint = ref(false)
const whatsAppConfig = ref<WhatsAppSignupConfig|null>(null)
const whatsAppSession = ref<WhatsAppSignupSession>({})
const whatsAppCode = ref('')
const whatsAppDetailsOpen = ref(false)

const pickerOpen = ref(false)
const activeView = ref('pending')
const expandedPages = ref<string[]>([])
const openedPageId = ref('')
const permissionsOpen = ref(false)
const selectedPermissions = ref<string[]>([])
const optionalPermissions=[
  {value:'pages_manage_posts',label:'Manage posts',description:'Create and manage Page posts'},
  {value:'pages_manage_engagement',label:'Manage engagement',description:'Reply to and manage Page comments'},
  {value:'read_insights',label:'Insights',description:'Read Page performance insights'},
  {value:'ads_management',label:'Manage ads',description:'Turn Campaigns, Ad Sets and Ads on or off from this workspace'},
]
const search = ref('')
const selected = ref<string[]>([])
const statusFilter = ref<'all'|'active'|'available'>('all')
const mainPlatformFilter = ref<'all'|'whatsapp'>('all')
const pageFilter = computed<'all' | 'active' | 'available' | 'whatsapp'>({
  get: () => mainPlatformFilter.value === 'whatsapp' ? 'whatsapp' : statusFilter.value,
  set: value => {
    statusFilter.value = value === 'whatsapp' ? 'all' : value
    mainPlatformFilter.value = value === 'whatsapp' ? 'whatsapp' : 'all'
  },
})
const message = ref('')
const messageType = ref<'success'|'error'>('success')
const failedPictures = ref<Record<string, boolean>>({})
const pictureAttempts = ref<Record<string, number>>({})
const pages=computed(()=>data.value?.items||[])
const activePages=computed(()=>pages.value.filter(page=>page.connected))
const inactivePages=computed(()=>pages.value.filter(page=>!page.connected))
const whatsappPages=computed(()=>pages.value.filter(page=>page.category.toLowerCase().includes('whatsapp')))
const whatsappDiagnostics=computed(()=>data.value?.whatsappDiagnostics)

const availablePages=computed(()=>inactivePages.value.filter(page=>!search.value||page.name.toLowerCase().includes(search.value.toLowerCase())))
const productsById=computed(()=>new Map((productData.value?.items||[]).map(item=>[item.id,item])))
const replySetsById=computed(()=>new Map((replySetData.value||[]).map(item=>[item.id,item])))
const pageAutomations=(pageId:string)=>(automationData.value?.items||[]).filter(item=>item.pageId===pageId)
const pageRelationCounts=(pageId:string)=>{
  const flows=pageAutomations(pageId)
  return {automations:flows.length,active:flows.filter(item=>item.isActive).length,targets:flows.reduce((sum,item)=>sum+item.targets.length,0)}
}
const togglePageDetails=(pageId:string)=>{
  expandedPages.value=expandedPages.value.includes(pageId)?expandedPages.value.filter(id=>id!==pageId):[...expandedPages.value,pageId]
}

const pageSearch = ref('')
const visiblePages=computed(()=>pages.value.filter(page=>{
  const matchesStatus=statusFilter.value==='all'||(statusFilter.value==='active'?page.connected:!page.connected)
  const matchesPlatform=mainPlatformFilter.value==='all'||page.category.toLowerCase().includes('whatsapp')
  const matchesSearch=!pageSearch.value.trim()||page.name.toLowerCase().includes(pageSearch.value.trim().toLowerCase())||page.id.includes(pageSearch.value.trim())
  return matchesStatus&&matchesPlatform&&matchesSearch
}))
const pagePictureUrl=(page:MetaPage)=>page.category.toLowerCase().includes('whatsapp') ? (page.pictureUrl||'') : `https://graph.facebook.com/v20.0/${page.id}/picture?type=normal`;//`/api/meta/page-picture/${encodeURIComponent(page.id)}?attempt=${pictureAttempts.value[page.id]||0}`
const pictureAvailable=(page:MetaPage)=>!failedPictures.value[page.id]
const handlePictureError=(pageId:string)=>{
  const attempt=pictureAttempts.value[pageId]||0
  if(attempt<2){pictureAttempts.value={...pictureAttempts.value,[pageId]:attempt+1};return}
  failedPictures.value={...failedPictures.value,[pageId]:true}
}
if(route.query.meta==='connected'){messageType.value='success';pickerOpen.value=availablePages.value.length>0;message.value=pickerOpen.value?'ເຊື່ອມຕໍ່ Facebook ສຳເລັດ. ກະລຸນາເລືອກບັນຊີທີ່ຕ້ອງການເປີດໃຊ້ງານ.':'ເຊື່ອມຕໍ່ Facebook ສຳເລັດ. ເພຈທັງໝົດພ້ອມໃຊ້ງານແລ້ວ.';await navigateTo('/meta-pages',{replace:true})}
if(route.query.meta==='error'){messageType.value='error';message.value=String(route.query.reason||'Facebook authorization failed.');await navigateTo('/meta-pages',{replace:true})}
function tokenExpiry(page:MetaPage){if(!page.tokenExpiresAt)return 'No fixed expiry reported';return `Expires ${new Intl.DateTimeFormat(undefined,{dateStyle:'medium'}).format(new Date(page.tokenExpiresAt*1000))}`}
async function connectFacebook(){
  if (!can('pages:connect') || authorizing.value) return
  authorizing.value=true
  try{
    const result=await $fetch<OAuthStart>('/api/proxy/api/v1/meta/oauth/start',{method:'POST',body:{permissions:selectedPermissions.value},timeout:10000})
    window.location.assign(result.authorizationUrl)
  }
  catch{messageType.value='error';message.value='Unable to start Facebook Login. Please sign in to this app again and retry.';authorizing.value=false}
}
function apiMessage(error:any,fallback:string){
  const code = error?.data?.error?.code
  const msg = error?.data?.error?.message||error?.data?.message||error?.data?.statusMessage||error?.statusMessage
  if (code === 'plan_limit_exceeded' || (msg && msg.includes('plan_limit_exceeded'))) {
    return 'ແພັກເກດປັດຈຸບັນຂອງທ່ານເຊື່ອມຕໍ່ໄດ້ຕາມໂຄຕ້າເທົ່ານັ້ນ ກະລຸນາອັບເກຣດແພັກເກດເພື່ອເຊື່ອມຕໍ່ເພີ່ມ'
  }
  return msg || fallback
}
async function setPageEnabled(page:MetaPage,enabled:boolean){
  clearApiCache('/proxy/api/v1/meta/pages?source=saved')
  if (!can('pages:connect') || toggling.value !== null) return
  if(enabled && !page.connected && activePages.value.length >= planMaxPages.value) {
    messageType.value='error'
    message.value=`ແພັກເກດປັດຈຸບັນຂອງທ່ານເຊື່ອມຕໍ່ໄດ້ສູງສຸດ ${planMaxPages.value} ເພຈເທົ່ານັ້ນ (ກະລຸນາປິດເພຈເກົ່າກ່ອນ ຫຼື ອັບເກຣດແພັກເກດເພື່ອເຊື່ອມຕໍ່ເພີ່ມ)`
    return
  }
  if(!enabled&&!confirm(`ປິດການໃຊ້ງານສຳລັບ “${page.name}”? ຂໍ້ຄວາມໃໝ່ຈາກເພຈນີ້ຈະບໍ່ເຂົ້າລະບົບຈົນກວ່າຈະເປີດຄືນ.`))return
  toggling.value=page.id;message.value=''
  try{await $fetch(`/api/proxy/api/v1/meta/pages/${enabled?'connect':'disconnect'}`,{method:'POST',body:{pageId:page.id}});await refresh();clearApiCache('/proxy/api/v1/meta/pages?source=saved');await refreshPlanStatus();messageType.value='success';message.value=`${page.name}: ${enabled?'ເປີດການໃຊ້ງານສຳເລັດ':'ປິດການໃຊ້ງານສຳເລັດ'}.`}
  catch(error:any){messageType.value='error';message.value=apiMessage(error,`Unable to ${enabled?'enable':'pause'} ${page.name}. Check the Page permission and try again.`);await refresh();clearApiCache('/proxy/api/v1/meta/pages?source=saved');await refreshPlanStatus()}
  finally{toggling.value=null}
}

function togglePagePicker(pageId: string) {
  if (selected.value.includes(pageId)) {
    selected.value = selected.value.filter(id => id !== pageId)
  } else {
    if (activePages.value.length + selected.value.length >= planMaxPages.value) {
      messageType.value = 'error'
      message.value = `ແພັກເກດປັດຈຸບັນຂອງທ່ານເຊື່ອມຕໍ່ໄດ້ສູງສຸດ ${planMaxPages.value} ເພຈເທົ່ານັ້ນ (ກະລຸນາອັບເກຣດແພັກເກດເພື່ອເຊື່ອມຕໍ່ເພີ່ມ)`
      return
    }
    selected.value.push(pageId)
  }
}

function toggleSelectAll() {
  const remaining = Math.max(0, planMaxPages.value - activePages.value.length)
  if (selected.value.length > 0) {
    selected.value = []
  } else {
    if (remaining <= 0) {
      messageType.value = 'error'
      message.value = `ແພັກເກດປັດຈຸບັນຂອງທ່ານເຊື່ອມຕໍ່ໄດ້ສູງສຸດ ${planMaxPages.value} ເພຈເທົ່ານັ້ນ (ກະລຸນາອັບເກຣດແພັກເກດເພື່ອເຊື່ອມຕໍ່ເພີ່ມ)`
      return
    }
    selected.value = availablePages.value.slice(0, remaining).map(p => p.id)
  }
}
async function activateSelected(){
  if(!selected.value.length || activating.value || !can('pages:connect'))return
  activating.value=true;message.value=''
  const chosen=[...selected.value]
  const results=await Promise.allSettled(chosen.map(pageId=>$fetch('/api/proxy/api/v1/meta/pages/connect',{method:'POST',body:{pageId}})))
  const successIds=chosen.filter((_,index)=>results[index]?.status==='fulfilled')
  const failed=chosen.length-successIds.length
  selected.value=selected.value.filter(id=>!successIds.includes(id));await refresh();clearApiCache('/proxy/api/v1/meta/pages?source=saved');await refreshPlanStatus();activating.value=false
  if(!failed){pickerOpen.value=false;messageType.value='success';message.value=`ເປີດການໃຊ້ງານສຳເລັດ ${successIds.length} ບັນຊີ. ລະບົບພ້ອມຮັບຂໍ້ຄວາມແລ້ວ.`;return}
  const firstRejection = results.find(r => r.status === 'rejected') as PromiseRejectedResult | undefined
  const failReason = firstRejection?.reason
  messageType.value='error'
  message.value=`ເປີດການໃຊ້ງານສຳເລັດ ${successIds.length} ຈາກ ${chosen.length} ບັນຊີ. ຜິດພາດ ${failed} ບັນຊີ: ${apiMessage(failReason, 'ເນື່ອງຈາກ Meta ປະຕິເສດສິດໃນການເຂົ້າເຖິງ')}`
}

declare global {
  interface Window {
    FB?: { init:(options:Record<string,unknown>)=>void;login:(callback:(response:any)=>void,options:Record<string,unknown>)=>void }
    fbAsyncInit?:()=>void
  }
}

let whatsAppMessageHandler:((event:MessageEvent)=>void)|null=null
let whatsAppHintTimer:ReturnType<typeof setTimeout>|null=null
let whatsAppTimeoutTimer:ReturnType<typeof setTimeout>|null=null
function clearWhatsAppTimers(){
  if(whatsAppHintTimer)clearTimeout(whatsAppHintTimer)
  if(whatsAppTimeoutTimer)clearTimeout(whatsAppTimeoutTimer)
  whatsAppHintTimer=null;whatsAppTimeoutTimer=null;whatsAppWaitHint.value=false
}
function startWhatsAppTimers(){
  clearWhatsAppTimers()
  whatsAppHintTimer=setTimeout(()=>{whatsAppWaitHint.value=true},8000)
  whatsAppTimeoutTimer=setTimeout(()=>{
    whatsAppConnecting.value=false;whatsAppCode.value='';whatsAppSession.value={};whatsAppWaitHint.value=false
    messageType.value='error'
    message.value='Meta did not finish the connection. Add meta-super-app-frontend.pages.dev to Allowed Domains for the JavaScript SDK in Meta, then try again.'
  },120000)
}
async function loadFacebookSDK(config:WhatsAppSignupConfig){
  if(window.FB){
    try{window.FB.init({appId:config.appId,cookie:true,xfbml:false,version:config.version})}catch{}
    return
  }
  await new Promise<void>((resolve,reject)=>{
    const existing=document.getElementById('facebook-jssdk') as HTMLScriptElement|null
    window.fbAsyncInit=()=>{
      try{window.FB?.init({appId:config.appId,cookie:true,xfbml:false,version:config.version})}catch{}
      resolve()
    }
    if(existing){
      if(window.FB){
        try{window.FB.init({appId:config.appId,cookie:true,xfbml:false,version:config.version})}catch{}
        resolve()
      }
      return
    }
    const script=document.createElement('script')
    script.id='facebook-jssdk'
    script.async=true
    script.defer=true
    script.crossOrigin='anonymous'
    script.src='https://connect.facebook.net/en_US/sdk.js'
    script.onload=()=>{
      if(window.FB){
        try{window.FB.init({appId:config.appId,cookie:true,xfbml:false,version:config.version})}catch{}
        resolve()
      }
    }
    script.onerror=()=>reject(new Error('Facebook SDK could not be loaded'))
    document.head.appendChild(script)
  })
}
async function finishWhatsAppSignup(){
  if(!whatsAppCode.value)return
  clearWhatsAppTimers()
  const code=whatsAppCode.value;const session={...whatsAppSession.value};whatsAppCode.value='';whatsAppSession.value={}
  try{
    await $fetch('/api/proxy/api/v1/meta/whatsapp/signup/complete',{
      method:'POST',
      body:{
        code,
        businessId:session.businessId||'',
        wabaId:session.wabaId||'',
        phoneNumberId:session.phoneNumberId||''
      },
      timeout:30000
    })
    await refresh()
    clearApiCache('/proxy/api/v1/meta/pages?source=saved');await refreshPlanStatus()
    messageType.value='success'
    message.value='ເຊື່ອມຕໍ່ WhatsApp ສຳເລັດ. ລະບົບພ້ອມຮັບຂໍ້ຄວາມແລ້ວ.'
  }catch(error:any){
    messageType.value='error'
    message.value=apiMessage(error,'WhatsApp setup could not be completed. Check the selected Business Account and phone number.')
  }
  finally{whatsAppConnecting.value=false}
}
async function connectWhatsApp(){
  if(!can('pages:connect'))return
  whatsAppConnecting.value=true;message.value='';whatsAppCode.value='';whatsAppSession.value={}
  try{
    const config=await $fetch<WhatsAppSignupConfig>('/api/proxy/api/v1/meta/whatsapp/signup/config')
    whatsAppConfig.value=config
    if(!config.enabled)throw new Error('WhatsApp Embedded Signup is not configured on the API server.')
    await loadFacebookSDK(config)
    if(!window.FB)throw new Error('Facebook SDK is unavailable.')
    startWhatsAppTimers()
    window.FB.login((response:any)=>{
      const code=response?.authResponse?.code
      if(!code){clearWhatsAppTimers();whatsAppConnecting.value=false;messageType.value='error';message.value='WhatsApp connection was cancelled or Meta did not return an authorization code.';return}
      whatsAppCode.value=String(code)
      setTimeout(()=>{void finishWhatsAppSignup()},500)
    },{
      config_id:config.configId,
      response_type:'code',
      override_default_response_type:true,
      extras:{
        setup:{},
        sessionInfoVersion:'3'
      }
    })
  }catch(error:any){clearWhatsAppTimers();whatsAppConnecting.value=false;messageType.value='error';message.value=error?.message||'Unable to start WhatsApp connection.'}
}
function cancelWhatsAppConnection(){
  clearWhatsAppTimers()
  whatsAppConnecting.value=false
  whatsAppCode.value=''
  whatsAppSession.value={}
  message.value=''
}
const directWhatsAppOpen = ref(false)
const directConnecting = ref(false)
const directForm = ref({
  accessToken: '',
  wabaId: '',
  phoneNumberId: ''
})

async function submitDirectWhatsApp(){
  if (directConnecting.value || !can('pages:connect')) return
  if(!directForm.value.accessToken.trim()){
    messageType.value='error'
    message.value='ກະລຸນາປ້ອນ WhatsApp Access Token / System User Token'
    return
  }
  directConnecting.value=true
  message.value=''
  try{
    await $fetch('/api/proxy/api/v1/meta/whatsapp/direct-connect',{
      method:'POST',
      body:{
        accessToken: directForm.value.accessToken.trim(),
        wabaId: directForm.value.wabaId.trim(),
        phoneNumberId: directForm.value.phoneNumberId.trim()
      },
      timeout:30000
    })
    directWhatsAppOpen.value=false
    directForm.value.accessToken=''
    await refresh()
    clearApiCache('/proxy/api/v1/meta/pages?source=saved');await refreshPlanStatus()
    messageType.value='success'
    message.value='ເຊື່ອມຕໍ່ WhatsApp ສຳເລັດຮຽບຮ້ອຍແລ້ວ! ລະບົບພ້ອມຮັບ ແລະ ສົ່ງຂໍ້ຄວາມແລ້ວ.'
  }catch(error:any){
    messageType.value='error'
    message.value=apiMessage(error, 'ບໍ່ສາມາດເຊື່ອມຕໍ່ WhatsApp ໄດ້. ກະລຸນາກວດສອບ Token ແລະ ສິດການເຂົ້າເຖິງ.')
  }finally{
    directConnecting.value=false
  }
}
onMounted(()=>{
  void $fetch<WhatsAppSignupConfig>('/api/proxy/api/v1/meta/whatsapp/signup/config').then(config=>{whatsAppConfig.value=config}).catch(()=>{})
  whatsAppMessageHandler=(event:MessageEvent)=>{
    if(!event.origin.endsWith('facebook.com'))return
    let payload:any=event.data
    if(typeof payload==='string'){try{payload=JSON.parse(payload)}catch{return}}
    if(payload?.type!=='WA_EMBEDDED_SIGNUP')return
    if(payload.event==='CANCEL'){clearWhatsAppTimers();whatsAppConnecting.value=false;messageType.value='error';message.value='WhatsApp connection was cancelled.';return}
    if(payload.event!=='FINISH')return
    const info=payload.data||{}
    whatsAppSession.value={businessId:String(info.business_id||''),wabaId:String(info.waba_id||''),phoneNumberId:String(info.phone_number_id||'')}
    if(whatsAppCode.value){void finishWhatsAppSignup()}
  }
  window.addEventListener('message',whatsAppMessageHandler)
})
onBeforeUnmount(()=>{clearWhatsAppTimers();if(whatsAppMessageHandler)window.removeEventListener('message',whatsAppMessageHandler)})
</script>

<template>
  <AppPageHeader :title="l({lo:'ຊ່ອງທາງການຂາຍ',th:'ช่องทางการขาย',en:'Sales channels'})" :subtitle="l({lo:'Facebook ແລະ WhatsApp ຂອງຮ້ານ',th:'Facebook และ WhatsApp ของร้าน',en:'Your Facebook and WhatsApp accounts.'})">
      <v-btn v-if="inactivePages.length&&can('pages:connect')" variant="text" prepend-icon="mdi-checkbox-multiple-marked-outline" @click="search='';pickerOpen=true">
        {{l({lo:'ເລືອກບັນຊີ',th:'เลือกบัญชี',en:'Select accounts'})}}
      </v-btn>
      <v-menu location="bottom end">
        <template #activator="{props}">
          <v-btn v-bind="props" color="primary" variant="flat" prepend-icon="mdi-plus" :loading="authorizing||whatsAppConnecting" :disabled="!can('pages:connect')">
            {{l({lo:'ເຊື່ອມຊ່ອງທາງ',th:'เชื่อมช่องทาง',en:'Connect channel'})}}<v-icon icon="mdi-chevron-down" end size="18"/>
          </v-btn>
        </template>
        <v-list min-width="240" max-width="min(320px, 90vw)">
          <v-list-item prepend-icon="mdi-facebook" :disabled="authorizing||whatsAppConnecting||!can('pages:connect')" @click="permissionsOpen=true">
            <v-list-item-title>{{needsReconnect?l({lo:'ເຊື່ອມ Facebook ໃໝ່',th:'เชื่อม Facebook ใหม่',en:'Reconnect Facebook'}):l({lo:'ເພີ່ມ Facebook Page',th:'เพิ่ม Facebook Page',en:'Add Facebook Page'})}}</v-list-item-title>
          </v-list-item>
          <v-list-item prepend-icon="mdi-whatsapp" :disabled="!can('pages:connect')" @click="directWhatsAppOpen=true">
            <v-list-item-title>WhatsApp · Token</v-list-item-title>
            <v-list-item-subtitle>{{l({lo:'ເຊື່ອມເບີທີ່ມີຢູ່',th:'เชื่อมเบอร์ที่มีอยู่',en:'Connect an existing number'})}}</v-list-item-subtitle>
          </v-list-item>
          <v-list-item prepend-icon="mdi-open-in-new" :disabled="whatsAppConnecting||authorizing||!can('pages:connect')" @click="connectWhatsApp">
            <v-list-item-title>WhatsApp · Meta</v-list-item-title>
            <v-list-item-subtitle>{{l({lo:'ຜ່ານ Meta Signup',th:'ผ่าน Meta Signup',en:'Via Meta signup'})}}</v-list-item-subtitle>
          </v-list-item>
        </v-list>
      </v-menu>
  </AppPageHeader>
  <div v-if="!pending&&!error" class="channel-overview" role="status">
    <span>{{l({lo:'ບັນຊີທັງໝົດ',th:'บัญชีทั้งหมด',en:'Total accounts'})}} <strong>{{pages.length}}</strong></span>
    <span>{{l({lo:'ເປີດໃຊ້',th:'เปิดใช้',en:'Enabled'})}} <strong>{{activePages.length}}</strong></span>
    <span>{{l({lo:'ຍັງບໍ່ເປີດໃຊ້',th:'ยังไม่เปิดใช้',en:'Not enabled'})}} <strong>{{inactivePages.length}}</strong></span>
  </div>
  <v-alert v-if="message" :type="messageType" variant="tonal" closable class="mb-4" @click:close="message=''">{{message}}</v-alert>
  <v-alert v-if="error" type="error" variant="tonal" class="mb-4">
    <strong>{{ needsReconnect ? l({ lo: 'ການເຊື່ອມຕໍ່ Facebook ໝົດອາຍຸ ຫຼື ຕ້ອງເຊື່ອມຕໍ່ໃໝ່', th: 'การเชื่อมต่อ Facebook หมดอายุหรือต้องเชื่อมต่อใหม่', en: 'Facebook authorization expired or requires reconnect.' }) : loadErrorMessage }}</strong><br>
    <span>
      {{ needsReconnect 
          ? l({ lo: 'ກະລຸນາກົດ “ເຊື່ອມຕໍ່ Facebook ໃໝ່” ເພື່ອຕໍ່ອາຍຸສິດການເຂົ້າເຖິງເພຈ ແລະ ຊິ້ງຂໍ້ມູນລ່າສຸດ.', th: 'กรุณากด “เชื่อมต่อ Facebook ใหม่” เพื่อต่ออายุสิทธิ์การเข้าถึงเพจและซิงค์ข้อมูลล่าสุด', en: 'Please click “Reconnect Facebook” to renew access and sync the latest pages.' })
          : l({ lo: 'ບໍ່ສາມາດໂຫຼດຂໍ້ມູນຈາກ Meta ໄດ້ໃນຂະນະນີ້. ກະລຸນາລອງໃໝ່ ຫຼື ເຊື່ອມຕໍ່ Facebook ຄືນໃໝ່.', th: 'ไม่สามารถโหลดข้อมูลจาก Meta ได้ในขณะนี้ กรุณาลองใหม่หรือเชื่อมต่อ Facebook อีกครั้ง', en: 'Unable to load connection from Meta. Retry after a moment or reconnect Facebook.' }) 
      }}
    </span>
    <div class="mt-3 d-flex ga-2 flex-wrap">
      <v-btn v-if="can('pages:connect')" color="primary" prepend-icon="mdi-facebook" :loading="authorizing" @click="permissionsOpen=true">
        {{ l({ lo: 'ເຊື່ອມຕໍ່ Facebook ໃໝ່', th: 'เชื่อมต่อ Facebook ใหม่', en: 'Reconnect Facebook' }) }}
      </v-btn>
      <v-btn variant="outlined" prepend-icon="mdi-refresh" @click="refresh()">
        {{ l({ lo: 'ລອງໃໝ່', th: 'ลองใหม่', en: 'Retry' }) }}
      </v-btn>
    </div>
  </v-alert>
  <AppListControls v-if="pages.length" v-model:search="pageSearch" v-model:filter="pageFilter"
    :search-label="l({lo:'ຄົ້ນຫາເພຈ',th:'ค้นหาเพจ',en:'Search Pages'})" :options="[
      { value: 'all', label: l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'}) },
      { value: 'active', label: l({lo:'ເປີດໃຊ້',th:'เปิดใช้',en:'Active'}) },
      { value: 'available', label: l({lo:'ຢຸດໃຊ້',th:'หยุดใช้',en:'Paused'}) },
      ...(whatsappPages.length || pageFilter === 'whatsapp' ? [{ value: 'whatsapp' as const, label: 'WhatsApp' }] : []),
    ]"/>
  <section v-if="whatsAppConnecting || whatsAppDetailsOpen" class="whatsapp-setup">
    <div class="whatsapp-setup-icon"><v-icon icon="mdi-whatsapp" size="34"/></div>
    <div class="whatsapp-setup-copy">
      <small>WHATSAPP SETUP</small>
      <h3>Connect a WhatsApp number</h3>
      <p>No WhatsApp number is connected to this workspace yet. Meta will guide you through choosing the Business Account and phone number.</p>
      <ol class="setup-steps">
        <li><span>1</span>Continue with Meta</li>
        <li><span>2</span>Choose your WhatsApp account</li>
        <li><span>3</span>ລະບົບຈະເປີດຮັບຂໍ້ຄວາມອັດຕະໂນມັດ</li>
      </ol>
      <div class="setup-actions">
        <v-btn color="success" :prepend-icon="whatsAppConnecting?'mdi-loading':'mdi-whatsapp'" :disabled="whatsAppConnecting" @click="connectWhatsApp">
          {{whatsAppConnecting?'Waiting for Meta…':'Connect WhatsApp (Pop-up)'}}
        </v-btn>
        <v-btn color="teal" variant="tonal" prepend-icon="mdi-key-variant" @click="directWhatsAppOpen=true">
          ເຊື່ອມຕໍ່ດ້ວຍ Token (ແນະນຳ)
        </v-btn>
        <v-btn v-if="whatsAppConnecting" variant="text" @click="cancelWhatsAppConnection">Cancel</v-btn>
        <v-btn v-if="whatsappDiagnostics" variant="text" append-icon="mdi-chevron-down" @click="whatsAppDetailsOpen=!whatsAppDetailsOpen">{{whatsAppDetailsOpen?'Hide technical details':'Technical details'}}</v-btn>
      </div>
      <v-alert v-if="whatsAppConnecting&&whatsAppWaitHint" type="warning" variant="tonal" density="compact" class="signup-wait-hint">
        Complete the Meta popup. If it shows “Unknown JSSDK host domain”, add <code>meta-super-app-frontend.pages.dev</code> to Meta’s Allowed Domains for the JavaScript SDK, then cancel and retry.
      </v-alert>
      <v-expand-transition>
        <div v-if="whatsAppDetailsOpen&&whatsappDiagnostics" class="diagnostic-details">
          <div class="diagnostic-counts">
            <span>Business portfolios <strong>{{whatsappDiagnostics?.businessCount}}</strong></span>
            <span>WhatsApp accounts <strong>{{whatsappDiagnostics?.whatsAppBusinessAccountCount}}</strong></span>
            <span>Phone numbers <strong>{{whatsappDiagnostics?.phoneNumberCount}}</strong></span>
          </div>
          <p>{{whatsappDiagnostics?.message}}</p>
          <p v-if="whatsappDiagnostics?.missingPermissions?.length">Missing permissions: <code>{{whatsappDiagnostics?.missingPermissions?.join(', ')}}</code></p>
          <ul v-if="whatsappDiagnostics?.issues?.length"><li v-for="issue in whatsappDiagnostics?.issues" :key="issue"><code>{{issue}}</code></li></ul>
        </div>
      </v-expand-transition>
    </div>
  </section>
  <section v-if="!error || visiblePages.length" class="page-grid" :aria-busy="pending">
    <v-skeleton-loader v-if="pending" v-for="i in 3" :key="i" type="card"/>
    <div v-else class="packdee-record-list">
      <div v-for="page in visiblePages" :key="page.id">
        <AppRecordRow :title="page.name" :subtitle="page.category" :image="pictureAvailable(page) ? pagePictureUrl(page) : undefined" icon="mdi-web" @image-error="handlePictureError(page.id)" @open="openedPageId = page.id">
          <span class="packdee-status" :data-active="page.connected">{{ page.connected ? 'ເຊື່ອມແລ້ວ' : 'ຢຸດໃຊ້' }}</span>
          <v-btn variant="text" icon="mdi-chevron-right" aria-label="ລາຍລະອຽດເພຈ" @click="openedPageId = page.id"/>
          <template #facts>
            <AppRecordFacts :items="[
              { label: 'Automation', value: pageRelationCounts(page.id).automations },
              { label: 'ເປີດໃຊ້', value: pageRelationCounts(page.id).active },
              { label: 'ເປົ້າໝາຍ', value: pageRelationCounts(page.id).targets },
            ]"/>
          </template>
        </AppRecordRow>
        <AppEditorDialog :model-value="openedPageId === page.id" max-width="560" @update:model-value="value => { if (!value) openedPageId = '' }">
          <v-card>
            <v-card-title><v-btn variant="text" icon="mdi-arrow-left" aria-label="ກັບຄືນ" @click="openedPageId = ''"/> {{ page.name }}</v-card-title>
            <v-card-text>
              <article class="page-card">
      <div class="page-avatar">
        <img v-if="pictureAvailable(page)" :src="pagePictureUrl(page)" :alt="`${page.name} profile picture`" referrerpolicy="no-referrer" class="profile-image" @error="handlePictureError(page.id)">
        <v-icon v-else-if="page.category.toLowerCase().includes('whatsapp')" icon="mdi-whatsapp" color="success" size="28"/>
        <v-icon v-else icon="mdi-facebook" color="white" size="28"/>
      </div><div class="page-info"><h3>{{page.name}}</h3><p>{{page.category}}</p><p v-if="page.phoneNumber" class="page-phone"><v-icon icon="mdi-phone-outline" size="14"/>{{page.phoneNumber}}</p><small>{{page.category.toLowerCase().includes('whatsapp')?'Phone number ID':'Page ID'}} · {{page.id}}</small><div class="token-row"><v-chip class="token-chip" :color="page.tokenReady?'success':'warning'" variant="tonal" size="x-small" :prepend-icon="page.tokenReady?'mdi-key-check':'mdi-key-alert'">{{page.category.toLowerCase().includes('whatsapp')&&page.tokenReady?l({lo:'ມີ Token ບັນທຶກແລ້ວ',th:'มี Token ที่บันทึกแล้ว',en:'Token stored'}):page.tokenReady?'Token ພ້ອມໃຊ້':'Token ບໍ່ພ້ອມ'}}</v-chip><v-chip v-if="page.tokenReady" class="token-chip" color="info" variant="tonal" size="x-small" prepend-icon="mdi-clock-outline">{{tokenExpiry(page)}}</v-chip></div></div>
      <div class="page-action">
        <div v-if="page.connected" class="d-flex flex-column align-end gap-1">
          <div class="page-toggle">
            <span><strong>ເປີດນຳໃຊ້ແລ້ວ</strong><small v-if="!page.category.toLowerCase().includes('whatsapp')">ກຳລັງຮັບຂໍ້ຄວາມ</small><small v-else>{{page.webhookStatus==='received'?l({lo:'ຮັບຂໍ້ຄວາມໄດ້ແລ້ວ',th:'เคยรับข้อความแล้ว',en:'Inbound verified'}):page.webhookStatus==='awaiting_inbound'?l({lo:'ລໍຂໍ້ຄວາມທົດສອບ',th:'รอข้อความทดสอบ',en:'Awaiting test message'}):l({lo:'ຍັງບໍ່ຢືນຢັນ Webhook',th:'ยังไม่ยืนยัน Webhook',en:'Webhook unverified'})}}</small><small v-if="page.lastInboundAt">{{new Intl.DateTimeFormat(undefined,{dateStyle:'short',timeStyle:'short',timeZone:'Asia/Vientiane'}).format(new Date(page.lastInboundAt*1000))}}</small></span>
            <v-switch :model-value="true" color="success" hide-details density="compact" :loading="toggling===page.id" :disabled="toggling!==null||!can('pages:connect')" :aria-label="`ປິດການໃຊ້ງານສຳລັບ ${page.name}`" @update:model-value="value=>setPageEnabled(page,Boolean(value))"/>
          </div>
          <div class="d-flex align-center gap-1 mt-1">
            <v-btn v-if="page.category.toLowerCase().includes('whatsapp')&&page.webhookStatus==='unverified'" variant="tonal" color="primary" prepend-icon="mdi-sync" :loading="toggling===page.id" :disabled="toggling!==null||!can('pages:connect')||!page.tokenReady" @click="setPageEnabled(page,true)">{{l({lo:'ກວດເຊື່ອມຕໍ່',th:'เชื่อมต่ออีกครั้ง',en:'Reconnect'})}}</v-btn><v-btn v-else size="x-small" variant="tonal" color="primary" prepend-icon="mdi-robot-happy-outline" to="/auto-replies">Auto Reply</v-btn>
          </div>
        </div>
        <div v-else class="d-flex flex-column gap-2"><small v-if="page.category.toLowerCase().includes('whatsapp')">{{l({lo:'ຢຸດໃຊ້ · ຍັງບໍ່ຮັບຂໍ້ຄວາມ. ເປີດແລ້ວທົດສອບຮັບຈິງກ່ອນໃຊ້ງານ.',th:'หยุดใช้งาน · ยังไม่รับข้อความ เปิดแล้วทดสอบรับจริงก่อนใช้งาน',en:'Paused · no inbound routing. Enable and verify an actual test message.'})}}</small><v-btn color="primary" variant="flat" prepend-icon="mdi-play-circle-outline" :loading="toggling===page.id" :disabled="toggling!==null||!can('pages:connect')||!page.tokenReady" @click="setPageEnabled(page,true)">ເປີດການໃຊ້ງານ</v-btn></div>
      </div>
      <div class="relation-summary">
        <button @click="togglePageDetails(page.id)"><span><v-icon icon="mdi-robot-happy-outline"/>{{pageRelationCounts(page.id).automations}} Automation</span><span><v-icon icon="mdi-check-decagram-outline"/>{{pageRelationCounts(page.id).active}} ເປີດໃຊ້</span><span><v-icon icon="mdi-target"/>{{pageRelationCounts(page.id).targets}} ເປົ້າໝາຍ</span><v-icon :icon="expandedPages.includes(page.id)?'mdi-chevron-up':'mdi-chevron-down'"/></button>
        <div v-if="expandedPages.includes(page.id)" class="relation-details">
          <div v-if="pageAutomations(page.id).length" class="relation-list">
            <NuxtLink v-for="flow in pageAutomations(page.id)" :key="flow.id" to="/auto-replies">
              <span class="relation-state" :class="{active:flow.isActive}"/><div><strong>{{flow.name}}</strong><small>{{productsById.get(flow.productId)?.name||'ສິນຄ້າຖືກລຶບ'}} → {{replySetsById.get(flow.replySetId)?.name||'ຊຸດຂໍ້ຄວາມຖືກລຶບ'}}</small><small>{{flow.targets.length}} ເປົ້າໝາຍ · {{flow.firstMessageOnly?'ຕອບສະເພາະຂໍ້ຄວາມທຳອິດ':`ພັກ ${flow.cooldownSeconds} ວິນາທີ`}}</small></div><v-icon icon="mdi-arrow-right"/>
            </NuxtLink>
          </div>
          <div v-else class="relation-empty"><span>Page ນີ້ຍັງບໍ່ມີ Automation</span><v-btn size="small" variant="tonal" color="primary" to="/auto-replies">ສ້າງ Automation</v-btn></div>
        </div>
      </div>
              </article>
            </v-card-text>
          </v-card>
        </AppEditorDialog>
      </div>
    </div>
    <v-alert v-if="!pending&&data?.mode==='live'&&!pages.length" type="info" variant="tonal" icon="mdi-facebook">
      <strong>No Facebook or WhatsApp accounts found.</strong><br>Connect Facebook and allow the required permissions. Your Facebook account must have Page access.
    </v-alert>
    <v-alert v-else-if="!pending&&!visiblePages.length" type="info" variant="tonal">{{mainPlatformFilter==='whatsapp'?'No WhatsApp phone numbers were returned for this Meta account. Confirm the number belongs to an accessible Business Portfolio, then reconnect Facebook.':'No Pages match this filter.'}}</v-alert>
  </section>

  <AppEditorDialog v-model="directWhatsAppOpen" max-width="580" persistent scrollable>
    <v-card class="pa-4">
      <v-card-title class="d-flex align-center justify-space-between pb-1">
        <div class="d-flex align-center ga-2">
          <v-icon icon="mdi-whatsapp" color="success" size="26" />
          <span class="text-h6 font-weight-bold">ເຊື່ອມຕໍ່ WhatsApp ດ້ວຍ Token</span>
        </div>
        <v-btn icon="mdi-close" aria-label="Close WhatsApp setup" variant="text" size="small" :disabled="directConnecting" @click="directWhatsAppOpen = false" />
      </v-card-title>
      <v-card-subtitle class="pb-3 text-wrap">
        ເຊື່ອມຕໍ່ WhatsApp Business ດ້ວຍ System User Token ຫຼື Permanent Token ໂດຍກົງ ເພື່ອຫຼີກລ່ຽງບັນຫາ Meta Popup Barrier.
      </v-card-subtitle>
      <v-card-text class="pt-1">
        <v-alert v-if="message && messageType === 'error'" type="error" variant="tonal" class="mb-3">{{ message }}</v-alert>
        <v-alert type="info" variant="tonal" density="compact" class="mb-4">
          <div class="font-weight-bold mb-1">ວິທີເອົາ Token ຈາກ Meta Business Settings:</div>
          <div class="text-caption">
            1. ເຂົ້າ <strong>Meta Business Settings</strong> &gt; <strong>System Users (ຜູ້ໃຊ້ລະບົບ)</strong><br>
            2. ເພີ່ມ Assets ໃຫ້ສິດ WABA  (Full Control)<br>
            3. ກົດ <strong>Generate New Token</strong> ເລືອກແອັບ Meta App<br>
            4. ຕິກເລືອກສິດ: <code>whatsapp_business_management</code> ແລະ <code>whatsapp_business_messaging</code><br>
            5. Copy Token ນັ້ນມາວາງໃສ່ຊ່ອງລຸ່ມນີ້
          </div>
        </v-alert>
        <v-text-field
          v-model="directForm.accessToken"
          label="Permanent Access Token / System User Token *"
          placeholder="EAA..."
          type="password"
          variant="outlined"
          density="comfortable"
          required
          class="mb-3"
          hint="Token ທີ່ສ້າງຈາກ Meta System User"
          persistent-hint
        />
        <v-text-field
          v-model="directForm.wabaId"
          label="WhatsApp Business Account (WABA) ID"
          placeholder="WhatsApp Business Account ID"
          variant="outlined"
          density="comfortable"
          class="mb-3"
          hint="ID ບັນຊີ WhatsApp Business ຂອງທ່ານ"
          persistent-hint
        />
        <v-text-field
          v-model="directForm.phoneNumberId"
          label="Phone Number ID (ທາງເລືອກ)"
          placeholder="ຕົວເລກ Phone Number ID"
          variant="outlined"
          density="comfortable"
          hint="ຫາກປ່ອຍວ່າງ ລະບົບຈະຄົ້ນຫາເບີໂທລະສັບທັງໝົດໃນ WABA ໃຫ້ອັດຕະໂນມັດ"
          persistent-hint
        />
      </v-card-text>
      <v-card-actions class="justify-end ga-2 pt-2">
        <v-btn variant="text" :disabled="directConnecting" @click="directWhatsAppOpen = false">ຍົກເລີກ</v-btn>
        <v-btn color="success" variant="flat" prepend-icon="mdi-check" :loading="directConnecting" :disabled="!directForm.accessToken.trim() || !can('pages:connect')" @click="submitDirectWhatsApp">ເຊື່ອມຕໍ່ທັນທີ</v-btn>
      </v-card-actions>
    </v-card>
  </AppEditorDialog>

  <v-dialog class="core-dialog" v-model="permissionsOpen" max-width="620">
    <v-card class="picker-card"><v-card-title class="picker-head"><div><small>FACEBOOK PERMISSIONS</small><h2>Choose features</h2></div><v-btn icon="mdi-close" variant="text" aria-label="Close permission settings" @click="permissionsOpen=false"/></v-card-title><v-card-text class="permission-body">
      <v-alert type="info" variant="tonal" density="compact">ສິດໃນການເຂົ້າເຖິງເພຈ ແລະ ການຮັບສົ່ງຂໍ້ຄວາມ ແມ່ນຖືກລວມໄວ້ແລ້ວອັດຕະໂນມັດ. ໃຫ້ທ່ານເລືອກສະເພາະສິດເພີ່ມເຕີມທີ່ຕ້ອງການໃຊ້ງານເທົ່ານັ້ນ.</v-alert>
      <v-checkbox v-for="item in optionalPermissions" :key="item.value" v-model="selectedPermissions" :value="item.value" color="primary" hide-details><template #label><span class="permission-label"><strong>{{item.label}}</strong><small>{{item.description}}</small></span></template></v-checkbox>
      <p class="permission-note">Meta may require App Review and Advanced Access before these features work for public users.</p>
    </v-card-text><v-card-actions class="picker-actions"><v-btn variant="text" @click="selectedPermissions=[]">Required only</v-btn><v-spacer/><v-btn color="primary" prepend-icon="mdi-facebook" :loading="authorizing" @click="permissionsOpen=false;connectFacebook()">Continue with Facebook</v-btn></v-card-actions></v-card>
  </v-dialog>

    <AppEditorDialog v-model="pickerOpen" max-width="1000" persistent scrollable>
    <v-card class="picker-card pc-wrapper">
      <div class="pc-header">
        <h3 class="pc-title">ເພີ່ມການເຊື່ອມຕໍ່</h3>
        <v-btn icon="mdi-close" variant="text" size="small" aria-label="Close Page picker" :disabled="activating" @click="pickerOpen=false"/>
      </div>
      
      <div v-if="message && messageType === 'error'" class="pa-3"><v-alert type="error" variant="tonal">{{ message }}</v-alert></div>
      <div class="pc-body">
        
        <div class="pc-sidebar" aria-hidden="true">
          <div class="pc-nav-item active">
            <v-icon color="warning" size="20">mdi-clock-outline</v-icon>
            <span>ລໍຖ້າການເປີດໃຊ້ງານ</span>
          </div>
          <div class="pc-nav-item">
            <v-icon size="20" color="primary">mdi-facebook</v-icon>
            <span>Facebook</span>
          </div>
          <div class="pc-channel-note">WhatsApp ເຊື່ອມຕໍ່ຈາກປຸ່ມ “ເຊື່ອມຕໍ່ WhatsApp” ຢູ່ດ້ານເທິງ.</div>
        </div>
        
        <div class="pc-main">
          <div class="pc-main-head">
            <div class="pc-main-title">ເລືອກເພຈເພື່ອເປີດໃຊ້ງານ</div>
            <div class="pc-search-box">
              <v-icon size="18" color="grey">mdi-magnify</v-icon>
              <input 
                type="text" 
                v-model="search" 
                :aria-label="l({ lo: 'ຄົ້ນຫາໜ້າ', th: 'ค้นหาเพจ', en: 'Search pages' })"
                :placeholder="l({ lo: 'ຄົ້ນຫາໜ້າ', th: 'ค้นหาเพจ', en: 'Search pages' })" 
              />
            </div>
          </div>
          
          <div class="pc-tabs-container">
            <div class="pc-tabs">
              <div class="pc-tab" :class="{active: activeView==='pending'}" @click="activeView='pending'">
                ລໍຖ້າການເປີດໃຊ້ງານ <span class="pc-tab-badge" v-if="availablePages.length">{{availablePages.length}}</span>
              </div>
            </div>
          </div>
          
          <div class="pc-content">
            <div v-if="availablePages.length" class="pc-grid">
              <div v-for="page in availablePages" :key="page.id" class="pc-card" :class="{'selected':selected.includes(page.id)}" @click="togglePagePicker(page.id)">
                <div class="pc-card-avatar">
                  <img v-if="pictureAvailable(page)" :src="pagePictureUrl(page)" :alt="`${page.name} profile picture`" referrerpolicy="no-referrer" class="profile-image" @error="handlePictureError(page.id)">
                  <v-icon v-else-if="page.category.toLowerCase().includes('whatsapp')" icon="mdi-whatsapp" color="success" size="32"></v-icon>
                  <v-icon v-else icon="mdi-facebook" color="white" size="32"></v-icon>
                </div>
                <div class="pc-card-info">
                  <div class="pc-card-name">{{page.name}}</div>
                  <div class="pc-card-sub">
                    <v-icon :icon="page.category.toLowerCase().includes('whatsapp')?'mdi-whatsapp':'mdi-facebook'" :color="page.category.toLowerCase().includes('whatsapp')?'success':'blue'" size="14"></v-icon>
                    <span>{{page.phoneNumber||page.id}}</span>
                  </div>
                </div>
                <v-checkbox-btn :model-value="selected.includes(page.id)" color="primary" class="pc-card-check" @click.stop="togglePagePicker(page.id)"/>
              </div>
            </div>
            <div v-else class="pc-empty">
              <v-alert type="info" variant="tonal" class="w-100">ບໍ່ມີເພຈທີ່ລໍຖ້າການເປີດໃຊ້ງານ (All available Pages are active).</v-alert>
            </div>
          </div>

          <div class="pc-footer">
            <button type="button" class="pc-footer-left" @click="toggleSelectAll">
              <v-icon size="18" class="mr-2">mdi-checkbox-multiple-marked-outline</v-icon>
              <span>ເລືອກທັງໝົດ / ບໍ່ເລືອກທັງໝົດ</span>
            </button>
            <v-btn color="primary" prepend-icon="mdi-lightning-bolt" size="large" :disabled="!selected.length" :loading="activating" class="text-none px-6" @click="activateSelected">ເປີດໃຊ້ງານ</v-btn>
          </div>
        </div>
      </div>
    </v-card>
  </AppEditorDialog>
</template>

<style scoped>
.intro{display:flex;align-items:flex-start;justify-content:space-between;gap:24px;margin-bottom:16px;padding:24px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg)}.intro-actions{display:flex;align-items:center;gap:10px;flex-wrap:wrap;justify-content:flex-end}.intro p{margin:0 0 8px;color:var(--color-primary);font-size:var(--text-xs);font-weight:800;letter-spacing:.13em}.intro h2{margin:0 0 8px;font-size:var(--text-xl)}.intro span{color:var(--color-text-secondary);font-size:var(--text-md)}.connection-summary{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:12px;margin-bottom:16px}.connection-summary button{min-height:76px;display:flex;align-items:center;gap:13px;padding:14px 17px;border:1px solid var(--color-border);border-radius:var(--radius-lg);color:var(--color-text-secondary);background:var(--color-surface);text-align:left;cursor:pointer;transition:var(--transition-fast)}.connection-summary button:hover,.connection-summary button.active{color:var(--color-primary);border-color:color-mix(in srgb,var(--color-primary) 35%,var(--color-border));background:var(--color-primary-soft)}.connection-summary button>i{padding:10px;border-radius:11px;background:var(--color-background)}.connection-summary span{display:grid}.connection-summary small{font-size: 12px;font-weight:800;letter-spacing:.08em}.connection-summary strong{color:var(--color-text);font-size:20px}.page-grid{display:grid;gap:12px}.page-card{display:grid;grid-template-columns:auto 1fr auto;align-items:center;gap:16px;padding:20px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg)}.page-avatar{width:52px;height:52px;display:grid;place-items:center;overflow:hidden;color:var(--color-surface);background:var(--color-primary);border-radius:16px}.page-info h3{margin:0;font-size:15px}.page-info p{margin:3px 0;color:var(--color-text-secondary);font-size:12px}.page-info .page-phone{display:flex;align-items:center;gap:5px;color:var(--color-success);font-weight:700}.page-info small{color:var(--color-text-muted);font-size: 12px}.token-row{display:flex;gap:6px;flex-wrap:wrap}.token-chip{display:flex!important;width:max-content;margin-top:7px}.page-toggle{min-width:196px;display:flex;align-items:center;justify-content:flex-end;gap:12px;padding:8px 10px 8px 14px;color:var(--color-success);background:var(--color-success-soft);border-radius:13px}.page-toggle>span{display:grid}.page-toggle strong{font-size: 12px}.page-toggle small{color:var(--color-text-secondary);font-size: 12px}.relation-summary{grid-column:1/-1;border-top:1px solid var(--color-border-subtle)}.relation-summary>button{width:100%;display:flex;align-items:center;gap:18px;padding:14px 0 0;border:0;color:var(--color-text-secondary);background:none;cursor:pointer}.relation-summary>button span{display:flex;align-items:center;gap:6px;font-size: 12px;font-weight:700}.relation-summary>button>i:last-child{margin-left:auto}.relation-details{padding-top:13px}.relation-list{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}.relation-list a{display:grid;grid-template-columns:auto 1fr auto;align-items:center;gap:10px;padding:12px;color:var(--color-text);background:var(--color-background);border:1px solid var(--color-border);border-radius:12px;text-decoration:none}.relation-list a>div{display:grid;gap:3px;min-width:0}.relation-list strong,.relation-list small{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.relation-list strong{font-size:12px}.relation-list small{color:var(--color-text-secondary);font-size: 12px}.relation-state{width:8px;height:8px;background:var(--color-text-muted);border-radius:50%}.relation-state.active{background:var(--color-success)}.relation-empty{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:12px;color:var(--color-text-secondary);background:var(--color-background);border-radius:12px;font-size:12px}.permission-body{display:grid;gap:8px;padding:22px 24px}.permission-label{display:grid;margin-left:6px}.permission-label small,.permission-note{color:var(--color-text-muted);font-size: 12px}.permission-note{margin:8px 0 0}
.whatsapp-setup{display:grid;grid-template-columns:auto 1fr;gap:18px;margin-bottom:16px;padding:24px;background:var(--color-surface);border:1px solid color-mix(in srgb,var(--color-success) 24%,var(--color-border));border-radius:var(--radius-lg)}.whatsapp-setup-icon{width:58px;height:58px;display:grid;place-items:center;color:var(--color-success);background:var(--color-surface);border:1px solid color-mix(in srgb,var(--color-success) 22%,var(--color-border));border-radius:18px}.whatsapp-setup-copy>small{color:var(--color-success);font-size: 12px;font-weight:800;letter-spacing:.13em}.whatsapp-setup-copy h3{margin:4px 0 5px;font-size:19px}.whatsapp-setup-copy>p{max-width:720px;margin:0;color:var(--color-text-secondary);font-size:13px}.setup-steps{display:flex;gap:10px;flex-wrap:wrap;margin:18px 0;padding:0;list-style:none}.setup-steps li{display:flex;align-items:center;gap:7px;padding:8px 11px;color:var(--color-text-secondary);font-size: 12px;font-weight:700;background:var(--color-surface);border:1px solid var(--color-border);border-radius:999px}.setup-steps span{width:20px;height:20px;display:grid;place-items:center;color:white;background:var(--color-success);border-radius:50%;font-size: 12px}.setup-actions{display:flex;align-items:center;gap:5px;flex-wrap:wrap}.signup-wait-hint{max-width:780px;margin-top:12px}.signup-wait-hint code{overflow-wrap:anywhere}.diagnostic-details{margin-top:14px;padding:14px;color:var(--color-text-secondary);background:var(--color-background);border:1px solid var(--color-border);border-radius:12px}.diagnostic-counts{display:flex;gap:8px;flex-wrap:wrap;margin-bottom:9px}.diagnostic-counts span{padding:6px 9px;background:var(--color-surface);border-radius:8px;font-size: 12px}.diagnostic-details p{margin:6px 0;font-size: 12px}.diagnostic-details ul{max-height:130px;margin:8px 0 0;padding-left:18px;overflow:auto}.diagnostic-details li{margin:4px 0;font-size: 12px;word-break:break-word}
@media(max-width:640px){.intro{display:grid;padding:16px}.intro-actions{display:grid;grid-template-columns:1fr;width:100%}.intro-actions :deep(.v-chip){width:max-content}.connection-summary{grid-template-columns:repeat(2,1fr);gap:8px}.connection-summary button{min-height:64px;justify-content:center;padding:10px 8px}.connection-summary button>i{display:none}.connection-summary small{font-size: 12px;font-weight:750;letter-spacing:.04em}.connection-summary strong{font-size:19px}.whatsapp-setup{grid-template-columns:1fr;padding:16px}.whatsapp-setup-icon{width:44px;height:44px}.setup-steps{display:grid}.setup-actions{display:grid}.setup-actions :deep(.v-btn){width:100%}.page-card{grid-template-columns:auto 1fr;padding:14px;gap:12px}.page-action{grid-column:1/-1}.page-action :deep(.v-btn),.page-toggle{width:100%}.page-toggle{justify-content:space-between;min-width:0}.token-row{gap:4px}.token-chip{font-size: 12px!important}.relation-summary>button{gap:9px;flex-wrap:wrap}.relation-list{grid-template-columns:1fr}.relation-empty{align-items:flex-start;flex-direction:column}}
.picker-card{border-radius:var(--radius-lg)!important}.picker-head{display:flex;align-items:center;justify-content:space-between;padding:22px 24px;border-bottom:1px solid var(--color-border)}.picker-head small{color:var(--color-primary);font-size: 12px;font-weight:800;letter-spacing:.14em}.picker-head h2{margin:2px 0 0;font-size:20px}.picker-body{padding:22px 24px!important}.picker-toolbar{display:grid;grid-template-columns:1fr minmax(240px,320px);align-items:center;gap:20px;margin-bottom:18px}.picker-toolbar div{display:grid;gap:3px}.picker-toolbar span{color:var(--color-text-muted);font-size:12px}.picker-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}.picker-page{display:grid;grid-template-columns:auto auto 1fr;align-items:center;gap:12px;padding:14px;border:1px solid var(--color-border);border-radius:14px;cursor:pointer;transition:.18s ease}.picker-page:hover,.picker-page.is-selected{border-color:var(--color-primary);background:var(--color-primary-soft)}.picker-page>span{display:grid;min-width:0}.picker-page strong{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}.picker-page small{overflow:hidden;color:var(--color-text-muted);font-size: 12px;text-overflow:ellipsis;white-space:nowrap}.picker-actions{padding:16px 24px;border-top:1px solid var(--color-border)}
@media(max-width:700px){.picker-toolbar,.picker-grid{grid-template-columns:1fr}.picker-head,.picker-actions{padding-inline:16px}}

.pc-wrapper { display:flex; flex-direction:column; background:var(--color-surface)!important; border-radius:12px!important; overflow:hidden; }
.pc-header { display:flex; align-items:center; justify-content:space-between; padding:16px 20px; border-bottom:1px solid var(--color-border); }
.pc-title { margin:0; font-size:16px; font-weight:600; color:var(--color-text); }
.pc-body { display:flex; min-height:500px; max-height:75vh; }
.pc-sidebar { display:none; }
.pc-nav-item { display:flex; align-items:center; gap:12px; padding:10px 14px; border-radius:8px; cursor:pointer; font-size:14px; color:#4a4a4a; font-weight:500; transition:background 0.2s; margin-bottom:4px; }
.pc-nav-item:hover { background:#eff1f4; }
.pc-nav-item.active { background:var(--color-surface); color:var(--color-text); box-shadow:0 1px 3px rgba(0,0,0,0.05); }
.pc-badge-beta { font-size: 12px; background:#ffecb3; color:#f57c00; padding:2px 6px; border-radius:4px; margin-left:auto; font-weight:bold; }
.pc-main { flex:1; display:flex; flex-direction:column; background:var(--color-surface); }
.pc-main-head { display:flex; align-items:center; justify-content:space-between; padding:16px 24px 8px; }
.pc-main-title { font-size:14px; font-weight:600; color:var(--color-text); }
.pc-search-box { display:flex; align-items:center; background:var(--color-surface-soft); border-radius:8px; padding:6px 12px; gap:8px; width:220px; }
.pc-search-box input { border:none; background:transparent; outline:none; font-size:13px; flex:1; width:100%; }
.pc-tabs-container { display:none; }
.pc-tabs { display:flex; gap:24px; }
.pc-tab { padding:12px 0; font-size:14px; font-weight:500; color:#77798b; cursor:pointer; position:relative; display:flex; align-items:center; gap:6px; }
.pc-tab.active { color:var(--color-facebook); }
.pc-tab.active::after { content:''; position:absolute; bottom:-1px; left:0; right:0; height:2px; background:var(--color-facebook); border-radius:2px 2px 0 0; }
.pc-tab-badge { background:#ff4d4f; color:white; font-size: 12px; padding:0 6px; border-radius:10px; font-weight:bold; line-height:16px; }
.pc-conn-code { display:flex; align-items:center; gap:4px; }
.pc-content { flex:1; padding:20px 24px; overflow-y:auto; background:#fbfcfd; }
.pc-grid { display:grid; grid-template-columns:repeat(2, 1fr); gap:16px; }
.page-search{width:min(100%,360px);min-width:220px}.profile-image{width:100%;height:100%;object-fit:cover}.pc-card { display:flex; align-items:center; padding:14px; background:var(--color-surface); border:1px solid var(--color-border); border-radius:8px; cursor:pointer; transition:border-color var(--transition-fast),background-color var(--transition-fast); position:relative; }
.pc-card:hover { border-color:var(--color-border-strong); box-shadow:0 2px 8px rgba(0,0,0,0.04); }
.pc-card.selected { border-color:var(--color-facebook); }
.pc-card-avatar { width:44px; height:44px; border-radius:50%; overflow:hidden; background:var(--color-surface-soft); display:flex; align-items:center; justify-content:center; margin-right:12px; flex-shrink:0; border:1px solid color-mix(in srgb,var(--color-text) 10%,transparent); }
.pc-card-info { flex:1; min-width:0; }
.pc-card-name { font-size:14px; font-weight:600; color:var(--color-text); white-space:nowrap; overflow:hidden; text-overflow:ellipsis; margin-bottom:2px; }
.pc-card-sub { display:flex; align-items:center; gap:4px; font-size:12px; color:var(--color-text-secondary); white-space:nowrap; overflow:hidden; text-overflow:ellipsis; }
.pc-card-check { position:absolute; right:12px; pointer-events:none; }
.pc-empty { display:flex; align-items:center; justify-content:center; height:100%; }
.pc-footer { padding:16px 24px; display:flex; align-items:center; justify-content:space-between; border-top:1px solid var(--color-border); background:var(--color-surface); }
.pc-footer-left { display:flex; align-items:center; font-size:13px; color:var(--color-text-secondary); cursor:pointer; user-select:none; }
.pc-hotkey { display:flex; align-items:center; gap:2px; background:var(--color-surface-soft); border:1px solid var(--color-border-strong); padding:2px 6px; border-radius:4px; font-size: 12px; margin-left:8px; font-weight:600; color:var(--color-text); }
.pc-channel-note { margin:12px; padding:12px; color:var(--color-text-secondary); background:var(--color-surface); border:1px solid var(--color-border); border-radius:10px; font-size:12px; line-height:1.55; }

@media (max-width: 640px) {
  .pc-body { min-height: 380px; max-height: 70vh; }
  .pc-main-head { flex-direction: column; align-items: stretch; gap: 10px; padding: 14px 16px; }
  .pc-search-box { width: 100%; }
  .pc-content { padding: 14px 16px; }
  .pc-grid { grid-template-columns: 1fr; gap: 10px; }
  .pc-footer { padding: 12px 16px; flex-direction: column; gap: 12px; align-items: stretch; }
  .pc-footer :deep(.v-btn) { width: 100%; }
}

/* Mobile-first Page connections. */
.app-page-head{display:flex;align-items:flex-end;justify-content:space-between;gap:20px;margin-bottom:16px;padding:4px 2px 18px;border-bottom:1px solid var(--color-border)}
.head-content{max-width:680px}.head-content h1{margin:0 0 6px;font-size:clamp(24px,5vw,31px);line-height:1.2;letter-spacing:-.025em}.head-content p{margin:0;color:var(--color-text-secondary);font-size:14px;line-height:1.6}
.head-actions{display:flex;align-items:center;justify-content:flex-end;gap:8px;flex-wrap:wrap}.head-actions :deep(.v-btn){min-height:44px}
.connection-summary{display:flex;gap:0;overflow-x:auto;margin:0 0 14px;border:1px solid var(--color-border);border-radius:14px;background:var(--color-surface);scrollbar-width:none}.connection-summary::-webkit-scrollbar{display:none}
.connection-summary button{min-width:150px;min-height:68px;flex:1;border:0;border-right:1px solid var(--color-border-subtle);border-radius:0;background:transparent}.connection-summary button:last-child{border-right:0}.connection-summary button.active{background:var(--color-primary-soft)}
.page-grid{gap:10px}.page-card{border-radius:15px;box-shadow:none}.page-action :deep(.v-btn){min-height:44px}.relation-summary>button{min-height:44px}
@media(max-width:640px){.app-page-head{display:grid;align-items:stretch;padding:0 0 14px}.head-actions{display:grid;grid-template-columns:1fr 1fr}.head-actions :deep(.v-chip){grid-column:1/-1;width:max-content}.head-actions :deep(.v-btn){width:100%;padding-inline:10px}.connection-summary{margin-right:-14px;margin-left:-14px;border-right:0;border-left:0;border-radius:0}.connection-summary button{min-width:0}.page-search{width:100%;min-width:0}.page-grid{margin:0 -14px}.page-card{grid-template-columns:52px minmax(0,1fr);gap:11px;padding:14px;border-right:0;border-left:0;border-radius:0}.page-info h3{font-size:15px;line-height:1.4}.page-info small{overflow-wrap:anywhere}.page-action{grid-column:1/-1}.page-toggle{min-height:52px}.relation-summary>button{display:grid;grid-template-columns:repeat(3,auto) 1fr;overflow-wrap:anywhere;text-align:left}.relation-summary>button>i:last-child{justify-self:end}.whatsapp-setup{margin-right:-14px;margin-left:-14px;border-right:0;border-left:0;border-radius:0}}

.pc-sidebar{display:none}
.pc-footer-left{border:0;background:none;min-height:44px;text-align:start}
.pc-main{min-width:0}
.pc-search-box{width:100%;max-width:340px;min-width:0}
.pc-search-box input{min-width:0;width:100%}
.channel-overview{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));border:1px solid var(--color-border-subtle);border-radius:12px;background:var(--color-surface);padding:12px 0;margin:0 0 12px;gap:0}
.channel-overview span{display:flex;flex-direction:column;gap:4px;padding:0 12px;color:var(--color-text-secondary);font-size:12px}
.channel-overview span+span{border-inline-start:1px solid var(--color-border-subtle)}
.channel-overview strong{font-size:19px;color:var(--color-text);font-variant-numeric:tabular-nums;line-height:1.35}
</style>
