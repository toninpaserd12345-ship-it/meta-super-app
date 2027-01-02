<script setup lang="ts">
import type { ReplyItem, ReplyItemType, ReplySet } from '~/types/automation'
import { normalizeMediaFile } from '~/composables/useMediaUpload'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { detailHistoryMarker, detailHistoryBack } from '~/config/navigation'

definePageMeta({ middleware:'auth',key:route=>route.path })

const route = useRoute()
const router = useRouter()
const {back}=useAppNavigation()
const isNew=String(route.params.id)==='new'
const createdSetId=ref('')
const { can, activeAccount, user } = useAuth()
const editorAccountId = activeAccount.value?.id
const { locale, l } = useLocale()
const tr = (lo:string, th:string, en:string) => l({lo,th,en})
const canEdit = computed(()=>can('pages:connect') && !!editorAccountId && activeAccount.value?.id===editorAccountId)
if (!can('pages:read') || (isNew && !canEdit.value)) throw createError({ statusCode: 403, statusMessage: 'You do not have permission to view Reply Sets.' })

const { data: replySet, pending, error, refresh } = await useApi<ReplySet>(`/proxy/api/v1/replies/${String(route.params.id)}`,{immediate:!isNew,watch:false})
const name = ref('')
type EditableReplyItem = ReplyItem & { editorKey: string }
let editorSequence = 0
const keyForEditor = () => 'reply-item-' + (++editorSequence)
const items = ref<EditableReplyItem[]>(isNew?[{editorKey:keyForEditor(),type:'text',content:'',orderIndex:0,isEnabled:true}]:[])
const saving = ref(false)
const uploadingIndex = ref(-1)
const notice = ref('')
const noticeType = ref<'success' | 'error'>('success')
const previewOpen = computed(()=>route.query.preview==='1')
const replyPreviewScope=()=>editorAccountId&&user.value?.id!=null?editorAccountId+':'+user.value.id:''
async function openReplyPreview(){
 const current=router.currentRoute.value
 if(current.query.preview==='1')return
 await router.push({path:current.path,query:{...current.query,preview:'1'},state:{packdeeReplyPreview:detailHistoryMarker(replyPreviewScope(),String(route.params.id),current.fullPath)}})
}
function closeReplyPreview(){
 const current=router.currentRoute.value
 if(current.query.preview!=='1')return
 const state=router.options.history.state
 if(detailHistoryBack(state.packdeeReplyPreview,state.back,replyPreviewScope(),String(route.params.id),current.fullPath)){router.back();return}
 const query={...current.query};delete query.preview
 void router.replace({path:current.path,query})
}
const requestingMic = ref(false)
type SavedReplyMedia={id:string;kind:'image'|'video'|'audio';url:string}
const libraryOpen=ref(false)
const libraryRef=ref<{requestClose:()=>boolean}|null>(null)
const libraryTarget=ref('')
const libraryKind=ref<SavedReplyMedia['kind']>()

let editorDisposed = false
const viewerUrl = ref('')
const viewerType = ref<'image' | 'video'>('image')
const viewerOpen = ref(false)

function viewFullMedia(url: string, type: 'image' | 'video' = 'image') {
  if (!url) return
  viewerUrl.value = url
  viewerType.value = type
  viewerOpen.value = true
}

watch(replySet, (value) => {
  if (!value) return
  name.value = value.name
  items.value = [...(value.items || [])]
    .sort((first, second) => first.orderIndex - second.orderIndex)
    .map(item => ({ ...item, editorKey:keyForEditor(), isEnabled: item.isEnabled !== false }))
}, { immediate: true })

const validMediaUrl = (value: string) => {
  try { const url=new URL(value.trim());return url.protocol==='https:' && !!url.hostname && !url.username && !url.password } catch { return false }
}
const validReplyItem = (item: ReplyItem) => !item.isEnabled || Boolean(item.content.trim() && (item.type === 'text' || validMediaUrl(item.content)))
const canSave = computed(() => Boolean(
  name.value.trim() && [...name.value.trim()].length<=120
  && items.value.length && items.value.length<=100
  && items.value.some(item => item.isEnabled)
  && items.value.every(validReplyItem),
))

const messageTypes = computed<Array<{type:ReplyItemType;label:string;description:string;icon:string}>>(()=>[
  {type:'text',label:tr('ຂໍ້ຄວາມ','ข้อความ','Text'),description:tr('ພິມຂໍ້ຄວາມ','พิมพ์ข้อความ','Write message'),icon:'mdi-text'},
  {type:'image',label:tr('ຮູບ','รูปภาพ','Image'),description:tr('ເພີ່ມຮູບ','เพิ่มรูป','Add image'),icon:'mdi-image-outline'},
  {type:'video',label:tr('ວິດີໂອ','วิดีโอ','Video'),description:tr('ເພີ່ມວິດີໂອ','เพิ่มวิดีโอ','Add video'),icon:'mdi-video-outline'},
  {type:'audio',label:tr('ສຽງ','เสียง','Audio'),description:tr('ເພີ່ມສຽງ','เพิ่มเสียง','Add audio'),icon:'mdi-microphone-outline'},
])
const actionsLocked = computed(()=>!canEdit.value || !!createdSetId.value || saving.value || uploadingIndex.value !== -1 || recordingIndex.value !== -1 || requestingMic.value || libraryOpen.value)
const cleanItems = () => items.value.map(({editorKey,...item},index)=>({...item,orderIndex:index}))
const changed = computed(()=>isNew ? !createdSetId.value && Boolean(name.value.trim() || items.value.some(i=>i.content.trim()) || items.value.length!==1 || items.value[0]?.type!=='text' || !items.value[0]?.isEnabled) : Boolean(replySet.value && (name.value.trim()!==replySet.value.name || JSON.stringify(cleanItems().map(({type,content,isEnabled})=>({type,content,isEnabled})))!==JSON.stringify([...(replySet.value.items||[])].sort((a,b)=>a.orderIndex-b.orderIndex).map(({type,content,isEnabled})=>({type,content,isEnabled:isEnabled!==false}))))))

function addItem(type: ReplyItemType) {
  if(actionsLocked.value||items.value.length>=100)return
  const editorKey=keyForEditor()
  // A fresh blank text row is a starting point, not a required extra message.
  if(isNew&&items.value.length===1&&items.value[0]?.type==='text'&&!items.value[0]?.content.trim()&&type!=='text'){
    items.value=[{type,content:'',orderIndex:0,isEnabled:true,editorKey}]
  } else {
    items.value.push({ type, content: '', orderIndex: items.value.length, isEnabled: true, editorKey })
  }
  if(import.meta.client)void nextTick(()=>document.getElementById(editorKey)?.scrollIntoView({block:'start',behavior:'smooth'}))
}

function removeItem(index: number) {
  if(actionsLocked.value)return
  items.value.splice(index, 1)
}

function duplicateItem(index: number) {
  if(actionsLocked.value||items.value.length>=100)return
  const item = items.value[index]
  if (!item) return
  items.value.splice(index + 1, 0, {
    ...item,
    editorKey:keyForEditor(),
    id:undefined,
    content: item.content,
    orderIndex: index + 1,
    isEnabled: true,
  })
}

function insertVariable(index: number, variable: string) {
  if (actionsLocked.value || !items.value[index]) return
  items.value[index].content = (items.value[index].content ? items.value[index].content + ' ' : '') + variable
}

function moveItem(index: number, direction: number) {
  if(actionsLocked.value)return
  const target = index + direction
  if (target < 0 || target >= items.value.length) return
  const current = items.value[index]
  const other = items.value[target]
  if (!current || !other) return
  items.value[index] = other
  items.value[target] = current
}

function acceptFor(type: ReplyItemType) {
  if (type === 'audio') return 'audio/*, .mp3, .m4a, .wav, .ogg, .opus, .aac, .weba'
  if (type === 'video') return 'video/*, .mp4, .mov, .webm, .3gp, .qt'
  if (type === 'image') return 'image/*, .jpg, .jpeg, .png, .webp, .gif, .heic, .heif'
  return `${type}/*`
}

function errorMessage(error: unknown, fallback: string) {
  const value = error as { data?: { error?: string | { message?: string }; message?: string }; statusMessage?: string }
  const upstream = value.data?.error
  return (typeof upstream === 'string' ? upstream : upstream?.message) || value.data?.message || value.statusMessage || fallback
}

function extractFiles(value: unknown): File[] {
  if (!value) return []
  if (value instanceof File) return [value]
  if (Array.isArray(value)) return value.filter((f): f is File => f instanceof File)
  if (typeof FileList !== 'undefined' && value instanceof FileList) {
    return Array.from(value)
  }
  if (typeof Event !== 'undefined' && value instanceof Event) {
    const target = (value as Event).target as HTMLInputElement
    if (target?.files) return Array.from(target.files)
  }
  if (typeof value === 'object' && value !== null && 'target' in value) {
    const target = (value as any).target
    if (target?.files) return Array.from(target.files)
  }
  return []
}

const recordingIndex = ref(-1)
const mediaRecorder = ref<MediaRecorder | null>(null)
const audioChunks = ref<Blob[]>([])
const recordingTime = ref(0)
let recordingTimer: any = null
let recordingStream: MediaStream | null = null

async function startRecording(index: number) {
  if(actionsLocked.value || !items.value[index])return
  const target=items.value[index].editorKey
  requestingMic.value=true
  try {
    const stream = await navigator.mediaDevices.getUserMedia({ audio: true })
    if(editorDisposed || !canEdit.value || items.value[index]?.editorKey!==target){stream.getTracks().forEach(track=>track.stop());return}
    recordingStream=stream
    const recorder = new MediaRecorder(stream)
    mediaRecorder.value = recorder
    audioChunks.value = []
    recordingIndex.value = index
    recordingTime.value = 0

    recorder.ondataavailable = (e) => {
      if (e.data.size > 0) audioChunks.value.push(e.data)
    }

    recorder.onstop = async () => {
      stream.getTracks().forEach(track => track.stop())
      recordingStream=null
      if (editorDisposed || audioChunks.value.length === 0 || items.value[index]?.editorKey!==target) {recordingIndex.value=-1;return}
      const mimeType = recorder.mimeType || 'audio/webm'
      const audioBlob = new Blob(audioChunks.value, { type: mimeType })
      const ext = mimeType.includes('mp4') || mimeType.includes('m4a') ? '.m4a' : mimeType.includes('ogg') ? '.ogg' : '.webm'
      const file = new File([audioBlob], `voice_recording_${Date.now()}${ext}`, { type: mimeType })
      recordingIndex.value=-1
      await uploadMedia(file, index)
    }

    recorder.start(200)
    recordingTimer = setInterval(() => {
      recordingTime.value++
    }, 1000)
  } catch (err: any) {
    recordingStream?.getTracks().forEach(track=>track.stop());recordingStream=null;recordingIndex.value=-1
    noticeType.value = 'error'
    notice.value = locale.value === 'lo' ? 'ບໍ່ສາມາດເຂົ້າເຖິງໄມໂຄຣໂຟນໄດ້ ກະລຸນາອະນຸຍາດການໃຊ້ໄມ' : 'Could not access microphone.'
  } finally { requestingMic.value=false }
}

function stopRecording() {
  if (mediaRecorder.value && mediaRecorder.value.state !== 'inactive') {
    mediaRecorder.value.stop()
  }
  if (recordingTimer) {
    clearInterval(recordingTimer)
    recordingTimer = null
  }
}

function openReplyLibrary(index:number){
  const item=items.value[index]
  if(actionsLocked.value||!item||item.type==='text')return
  libraryTarget.value=item.editorKey
  libraryKind.value=item.type
  libraryOpen.value=true
}
function chooseReplyMedia(asset:SavedReplyMedia){
  if(!libraryOpen.value||!canEdit.value||editorDisposed||asset.kind!==libraryKind.value||!validMediaUrl(asset.url))throw new Error('Invalid selection')
  const item=items.value.find(row=>row.editorKey===libraryTarget.value)
  if(!item||item.type!==asset.kind)throw new Error('Message changed')
  item.content=asset.url
}
function triggerNativeUpload(index: number) {
  if(actionsLocked.value)return
  const el = document.getElementById(`native-file-${index}`) as HTMLInputElement
  el?.click()
}

async function uploadMedia(value: unknown, index: number) {
  const files = extractFiles(value)
  const rawFile = files[0]
  if (!rawFile || !items.value[index] || actionsLocked.value || editorDisposed) return
  const target=items.value[index].editorKey

  uploadingIndex.value = index
  notice.value = ''

  let file = rawFile
  try {
    file = await normalizeMediaFile(rawFile)
  } catch (e) {
    console.warn('normalizeMediaFile error:', e)
  }

  if (file.size > 25 * 1024 * 1024) {
    const sizeMb = (file.size / (1024 * 1024)).toFixed(1)
    noticeType.value = 'error'
    notice.value = locale.value === 'lo' ? `ຂະໜາດໄຟລ໌ (${sizeMb}MB) ເກີນກຳນົດ (ສູງສຸດ 25MB)` : `File size (${sizeMb}MB) exceeds 25MB limit.`
    uploadingIndex.value = -1
    return
  }
  try {
    if(editorDisposed || !canEdit.value)return
    const requested=items.value.find(item=>item.editorKey===target)?.type
    if(!requested || !file.type.startsWith(requested+'/'))throw new Error(tr('ປະເພດໄຟລ໌ບໍ່ກົງກັບຂໍ້ຄວາມ','ประเภทไฟล์ไม่ตรงกับข้อความ','File type does not match the message.'))
    const formData = new FormData()
    formData.append('file', file)
    const result = await $fetch<{item:SavedReplyMedia;reused:boolean}>('/api/proxy/api/v1/chat/media', {method:'POST',headers:{'X-Packdee-Workspace':editorAccountId!},body:formData,retry:0})
    const item=items.value.find(i=>i.editorKey===target)
    if(!item || editorDisposed || !canEdit.value)return
    if(item.type!==result.item.kind || !validMediaUrl(result.item.url))throw new Error('Invalid media type or URL')
    item.content = result.item.url
    noticeType.value = 'success'
    notice.value = result.reused ? tr('ໃຊ້ໄຟລ໌ເດີມແລ້ວ','ใช้ไฟล์เดิมแล้ว','Reused existing media.') : tr('ເພີ່ມໄຟລ໌ເຂົ້າ Media Library ແລ້ວ','เพิ่มไฟล์เข้าคลังแล้ว','Media saved to library.')
  } catch (error) {
    noticeType.value = 'error'
    notice.value = errorMessage(error, 'Media upload failed. You can paste a public HTTPS URL instead.')
  } finally {
    uploadingIndex.value = -1
  }
}

async function saveChanges() {
  if ((!isNew && !replySet.value) || !canSave.value || !changed.value || actionsLocked.value) return
  saving.value = true
  notice.value = ''
  const formattedItems = cleanItems()
  try {
    if(isNew){
      const created=await $fetch<ReplySet>('/api/proxy/api/v1/replies',{method:'POST',headers:{'X-Packdee-Workspace':editorAccountId!},retry:0,body:{name:name.value.trim(),items:formattedItems.map(({type,content,orderIndex,isEnabled})=>({type,content,orderIndex,isEnabled}))}})
      // A nonempty server response confirms one atomic write. Never issue a
      // second create, even if navigation or a proxy response is interrupted.
      if(!created?.id)throw new Error(tr('ບໍ່ສາມາດຢືນຢັນການສ້າງໄດ້; ກວດລາຍການກ່ອນລອງຄືນ','ยืนยันผลการสร้างไม่ได้ ตรวจรายการก่อนลองอีกครั้ง','Could not confirm creation. Check the reply list before retrying.'))
      createdSetId.value=created.id
      clearApiCache('/proxy/api/v1/replies')
      if(!Array.isArray(created.items)||created.items.length!==formattedItems.length)throw new Error(tr('ສ້າງຊຸດແລ້ວ ແຕ່ລຳດັບຍັງບໍ່ຄົບ; ເປີດຊຸດທີ່ສ້າງ','สร้างชุดแล้วแต่ข้อความยังไม่ครบ เปิดชุดที่สร้างไว้','The set exists but the message sequence could not be confirmed. Open the created set.'))
      await router.replace('/replies/'+encodeURIComponent(created.id))
      return
    }
    if(!replySet.value)return
    if (name.value.trim() !== replySet.value.name) {
      await $fetch(`/api/proxy/api/v1/replies/${replySet.value.id}`, {
        method: 'PUT', headers:{'X-Packdee-Workspace':editorAccountId!},
        body: { name: name.value.trim() },
      })
    }
    if(editorDisposed || !canEdit.value)return
    await $fetch(`/api/proxy/api/v1/replies/${replySet.value.id}/items`, {
      method: 'PUT', headers:{'X-Packdee-Workspace':editorAccountId!},
      body: { items: formattedItems },
    })
    clearApiCache('/proxy/api/v1/replies')
    await refresh()
    noticeType.value = 'success'
    notice.value = tr('ບັນທຶກຊຸດຂໍ້ຄວາມແລ້ວ','บันทึกชุดข้อความแล้ว','Reply set saved.')
  } catch (error) {
    noticeType.value = 'error'
    notice.value = errorMessage(error, 'Unable to save this Reply Set.')
  } finally {
    saving.value = false
  }
}
function closeTransientReplyOverlay(){
  if(libraryOpen.value){libraryRef.value?.requestClose();return false}
  if(viewerOpen.value){viewerOpen.value=false;return false}
  return true
}
onBeforeRouteUpdate(()=>closeTransientReplyOverlay())
onBeforeRouteLeave(()=>{
  if(!closeTransientReplyOverlay())return false
  if(createdSetId.value)return true
  if(saving.value || uploadingIndex.value!==-1 || recordingIndex.value!==-1 || requestingMic.value || libraryOpen.value)return false
  return !changed.value || confirm(tr('ອອກຈາກໜ້ານີ້ໂດຍບໍ່ບັນທຶກ?','ออกโดยไม่บันทึก?','Leave without saving changes?'))
})
onBeforeUnmount(()=>{
  editorDisposed=true
  if(recordingTimer)clearInterval(recordingTimer)
  if(mediaRecorder.value && mediaRecorder.value.state!=='inactive')mediaRecorder.value.stop()
  recordingStream?.getTracks().forEach(track=>track.stop());recordingStream=null
})
</script>

<template>
  <div class="reply-editor packdee-focus-editor" data-testid="reply-editor" :data-mode="isNew?'new':'edit'">
    <div class="back-row"><v-btn variant="text" prepend-icon="mdi-arrow-left" :disabled="recordingIndex!==-1 || uploadingIndex!==-1 || saving" @click="back('/replies')">{{tr('ຊຸດຂໍ້ຄວາມ','ชุดข้อความ','Reply sets')}}</v-btn></div>

    <section v-if="replySet || isNew" class="page-head">
      <div>
        <h1>{{ isNew ? tr('ສ້າງຊຸດຂໍ້ຄວາມ','สร้างชุดข้อความ','New reply set') : replySet?.name }}</h1>
        <span>{{ isNew ? tr('ໃສ່ຊື່ ແລະຂໍ້ຄວາມ ແລ້ວບັນທຶກເທື່ອດຽວ','ใส่ชื่อและข้อความ แล้วบันทึกครั้งเดียว','Name your set, add messages, and save once.') : tr('ຈັດລຳດັບຂໍ້ຄວາມທີ່ລູກຄ້າຈະໄດ້ຮັບ','จัดลำดับข้อความที่ลูกค้าจะได้รับ','Arrange the messages customers receive.') }}</span>
      </div>
    </section>

    <v-alert v-if="notice" :type="noticeType" variant="tonal" closable class="mb-4" @click:close="notice=''">{{ notice }}</v-alert>
    <v-alert v-if="!isNew && error" type="error" variant="tonal">This Reply Set could not be loaded. <button class="inline-action" @click="refresh()">Try again</button></v-alert>
    <div v-else-if="!isNew && pending" class="loading"><v-progress-circular indeterminate color="primary"/></div>

    <template v-else-if="replySet || isNew">
      <section class="name-panel">
        <v-text-field v-model="name" :readonly="actionsLocked" :label="locale==='lo'?'ຊື່ຊຸດຂໍ້ຄວາມ':'Reply Set name'" variant="outlined" maxlength="120" :placeholder="isNew ? tr('ຕົວຢ່າງ: ລາຄາເສື້ອ','ตัวอย่าง: ราคาเสื้อ','e.g. Shirt prices') : undefined" counter hide-details/>
        <p v-if="isNew" class="reply-help">{{tr('ຊື່ນີ້ໃຊ້ເປັນຄຳສັ່ງຕອບໃນແຊັດໄດ້.','ชื่อนี้ใช้เป็นคำสั่งตอบกลับในแชทได้','This set name can be used as a chat reply command.')}}</p><p v-else class="reply-help">{{tr('ຈັດລຳດັບແຕ່ເທິງລົງລຸ່ມ. ການບັນທຶກຈະມີຜົນຕໍ່ Automation ທີ່ໃຊ້ຊຸດນີ້.','จัดลำดับจากบนลงล่าง การบันทึกมีผลกับ Automation ที่ใช้ชุดนี้','Messages are sent in order. Saving updates automations using this set.')}}</p>
      </section>

      <div class="builder-layout">
        <section class="sequence" :aria-label="tr('ລຳດັບຂໍ້ຄວາມ','ลำดับข้อความ','Message sequence')">
          <div class="sequence-head"><div><h2>{{tr('ລຳດັບຂໍ້ຄວາມ','ลำดับข้อความ','Message sequence')}}</h2><span>{{items.filter(i=>i.isEnabled).length}} / {{items.length}} {{tr('ເປີດໃຊ້','เปิดใช้','enabled')}}</span></div><span v-if="changed">{{tr('ຍັງບໍ່ບັນທຶກ','ยังไม่บันทึก','Unsaved changes')}}</span></div>
          <div v-if="canEdit" class="add-message-controls" :aria-label="tr('ເພີ່ມຂໍ້ຄວາມ','เพิ่มข้อความ','Add message')">
            <button v-for="option in messageTypes" :key="option.type" type="button" :disabled="actionsLocked" @click="addItem(option.type)"><v-icon :icon="option.icon" size="20"/><span>{{option.label}}</span><v-icon icon="mdi-plus" size="14"/></button>
          </div>
          <section v-if="!items.length" class="sequence-empty">
            <v-icon icon="mdi-message-plus-outline" size="32"/>
            <h3>{{ locale==='lo'?'ເລີ່ມຕົ້ນເພີ່ມຂໍ້ຄວາມທຳອິດ':'Add the first message' }}</h3>
            <p>{{ locale==='lo'?'ເລືອກປະເພດຂໍ້ຄວາມດ້ານເທິງ':'Choose a message type above.' }}</p>
          </section>
          <article v-for="(item,index) in items" :key="item.editorKey" :id="item.editorKey" class="message-card" :class="{ disabled: !item.isEnabled }">
            <div v-if="items.length>1" class="order-controls">
              <v-btn icon="mdi-chevron-up" variant="text" size="small" :disabled="actionsLocked || index===0" :aria-label="`Move message ${index+1} up`" @click="moveItem(index,-1)"/>
              <strong>{{ index + 1 }}</strong>
              <v-btn icon="mdi-chevron-down" variant="text" size="small" :disabled="actionsLocked || index===items.length-1" :aria-label="`Move message ${index+1} down`" @click="moveItem(index,1)"/>
            </div>
            <div class="message-editor" :class="{single:items.length===1}">
              <div class="message-title">
                <span><v-icon :icon="messageTypes.find(option=>option.type===item.type)?.icon" size="18"/>{{ messageTypes.find(option=>option.type===item.type)?.label || item.type }}</span>
                <div class="message-actions">
                  <v-switch v-model="item.isEnabled" :disabled="actionsLocked" color="success" density="compact" hide-details :label="item.isEnabled ? (locale==='lo'?'ສົ່ງ':'Send') : (locale==='lo'?'ຂ້າມ':'Skip')"/>
                  <v-btn icon="mdi-content-copy" variant="text" size="small" color="primary" :title="locale==='lo'?'ຄັດລອກຂັ້ນຕອນນີ້':'Duplicate'" :aria-label="`Duplicate message ${index+1}`" :disabled="actionsLocked" @click="duplicateItem(index)"/>
                  <v-btn icon="mdi-delete-outline" variant="text" size="small" color="error" :aria-label="`Delete message ${index+1}`" :disabled="actionsLocked" @click="removeItem(index)"/>
                </div>
              </div>

              <template v-if="item.type==='text'">
              <v-textarea v-model="item.content" :readonly="actionsLocked" :label="locale==='lo'?'ເນື້ອໃນຂໍ້ຄວາມ':'Message text'" variant="outlined" rows="4" auto-grow maxlength="2000" counter hide-details/>
              <details v-if="canEdit" class="reply-variables"><summary>{{tr('ເພີ່ມຂໍ້ມູນສິນຄ້າ / Emoji','เพิ่มข้อมูลสินค้า / Emoji','Insert product fields / emoji')}}</summary><div class="variable-controls d-flex align-center gap-1 flex-wrap">
                <span class="text-caption text-medium-emphasis mr-1">{{ locale==='lo'?'ຕົວປ່ຽນ:':'Variables:' }}</span>
                <v-chip size="small" variant="tonal" color="primary" :disabled="actionsLocked" @click="insertVariable(index, '{{product.name}}')">+ &#123;&#123;product.name&#125;&#125;</v-chip>
                <v-chip size="small" variant="tonal" color="primary" :disabled="actionsLocked" @click="insertVariable(index, '{{product.price}}')">+ &#123;&#123;product.price&#125;&#125;</v-chip>
                <v-chip size="small" variant="tonal" color="primary" :disabled="actionsLocked" @click="insertVariable(index, '{{product.description}}')">+ &#123;&#123;product.description&#125;&#125;</v-chip>
                <span class="text-disabled mx-1">|</span>
                <v-chip v-for="em in ['👍','❤️','😊','🙏','🔥','✅']" :key="em" size="small" variant="text" :disabled="actionsLocked" @click="insertVariable(index, em)">{{ em }}</v-chip>
              </div></details>

              </template>
              <template v-else>
                <div v-if="validMediaUrl(item.content)" class="media-container mb-3">
                  <div v-if="item.type==='image'" class="position-relative">
                    <v-img
                      :src="item.content" :alt="tr('ຮູບໃນຂໍ້ຄວາມ','รูปในข้อความ','Message image')"
                      max-height="240"
                      contain
                      class="media-preview rounded-lg cursor-pointer"
                      @click="viewFullMedia(item.content, 'image')"
                    />
                    <div class="d-flex justify-end mt-1">
                      <v-btn variant="text" size="x-small" color="primary" prepend-icon="mdi-magnify-plus" @click="viewFullMedia(item.content, 'image')">
                        {{ locale==='lo'?'ເບິ່ງຮູບເຕັມ':'View full' }}
                      </v-btn>
                    </div>
                  </div>
                  <div v-else-if="item.type==='video'" class="video-preview-wrapper">
                    <video
                      :key="item.content"
                      :src="item.content"
                      controls
                      playsinline
                      preload="metadata"
                      class="media-preview media-preview-video"
                    >
                      <source :src="item.content">
                      {{ locale==='lo'?'ບຣາວເຊີຂອງທ່ານບໍ່ຮອງຮັບການຫຼິ້ນວິດີໂອໂດຍກົງ':'Your browser does not support the video tag.' }}
                    </video>
                    <div class="d-flex align-center justify-space-between mt-1 px-1">
                      <button
                        type="button"
                        class="text-caption text-primary d-inline-flex align-center gap-1 border-0 bg-transparent cursor-pointer"
                        @click="viewFullMedia(item.content, 'video')"
                      >
                        <v-icon icon="mdi-arrow-expand" size="14"/>
                        <span>{{ locale==='lo'?'ເບິ່ງເຕັມຈໍ':'View fullscreen' }}</span>
                      </button>
                      <a :href="item.content" target="_blank" rel="noopener noreferrer" class="text-caption text-medium-emphasis d-inline-flex align-center gap-1 text-decoration-none">
                        <v-icon icon="mdi-open-in-new" size="14"/>
                        <span>{{ locale==='lo'?'ເປີດເບິ່ງວິດີໂອ / ດາວໂຫຼດ':'Open / Download video' }}</span>
                      </a>
                    </div>
                  </div>
                  <div v-else-if="item.type==='audio'" class="audio-preview-wrapper">
                    <audio
                      :key="item.content"
                      :src="item.content"
                      controls
                      preload="metadata"
                      class="audio-preview"
                    >
                      <source :src="item.content">
                      {{ locale==='lo'?'ບຣາວເຊີຂອງທ່ານບໍ່ຮອງຮັບການຫຼິ້ນສຽງໂດຍກົງ':'Your browser does not support audio.' }}
                    </audio>
                    <div class="d-flex align-center justify-space-between mt-1 px-1">
                      <a :href="item.content" target="_blank" rel="noopener noreferrer" class="text-caption text-primary d-inline-flex align-center gap-1 text-decoration-none">
                        <v-icon icon="mdi-open-in-new" size="14"/>
                        <span>{{ locale==='lo'?'ເປີດຟັງສຽງ / ດາວໂຫຼດ':'Open / Download audio' }}</span>
                      </a>
                    </div>
                  </div>
                </div>

                <!-- Voice Recording Quick Bar if Audio -->
                <div v-if="item.type==='audio' && canEdit" class="voice-recorder-bar mb-3">
                  <v-btn
                    v-if="recordingIndex !== index"
                    color="error"
                    variant="tonal"
                    prepend-icon="mdi-microphone"
                    size="small"
                    :disabled="actionsLocked" @click="startRecording(index)"
                  >
                    {{ locale==='lo'?' ກົດອັດສຽງດຽວນີ້ (Record Voice)':' Record Voice' }}
                  </v-btn>
                  <div v-else class="recording-active-bar d-flex align-center gap-2">
                    <span class="recording-dot"></span>
                    <strong class="text-error font-weight-bold">Recording: {{ recordingTime }}s</strong>
                    <v-btn color="error" size="small" prepend-icon="mdi-stop" @click="stopRecording">
                      {{ locale==='lo'?'ຢຸດ ແລະ ອັບໂຫລດ (Stop & Save)':'Stop & Upload' }}
                    </v-btn>
                  </div>
                </div>

                <div v-if="canEdit" class="upload-row">
                  <v-btn variant="flat" color="primary" prepend-icon="mdi-image-multiple-outline" :disabled="actionsLocked" @click="openReplyLibrary(index)">{{tr('ເລືອກຈາກ Media Library','เลือกจากคลังสื่อ','Choose from media library')}}</v-btn>
                  <input
                    :id="`native-file-${index}`"
                    type="file"
                    :accept="acceptFor(item.type)"
                    style="display: none"
                    aria-label="Upload media file"
                    @change="uploadMedia($event, index)"
                  />
                  <v-btn
                    color="primary"
                    variant="outlined"
                    prepend-icon="mdi-cloud-upload-outline"
                    size="small"
                     :disabled="actionsLocked" :loading="uploadingIndex === index"
                    @click="triggerNativeUpload(index)"
                  >
                    {{ locale==='lo' ? ` ເລືອກໄຟລ໌ ${item.type === 'audio' ? 'ສຽງ (Voice)' : item.type === 'video' ? 'ວິດີໂອ (Video)' : 'ຮູບພາບ'} ຂຶ້ນ Cloudflare` : ` Choose ${item.type} file` }}
                  </v-btn>
                  <span class="text-caption text-medium-emphasis">({{ item.type === 'audio' ? 'MP3, M4A, WAV, OGG, AAC' : item.type === 'video' ? 'MP4, MOV, WebM, 3GP' : 'JPG, PNG, HEIC, WebP' }} · Max 25MB)</span>
                </div>
                <details class="reply-source-url" :open="!!item.content && !validMediaUrl(item.content)"><summary>{{tr('URL ສື່','URL สื่อ','Media URL')}}</summary>
                <v-text-field v-model="item.content" :readonly="actionsLocked"  :label="tr('ລິ້ງສື່ HTTPS','ลิงก์สื่อ HTTPS','Media HTTPS URL')" variant="outlined" prepend-inner-icon="mdi-link" :error-messages="item.isEnabled && !!item.content && !validMediaUrl(item.content) ? [tr('ຕ້ອງເປັນ URL HTTPS ທີ່ຖືກຕ້ອງ','ต้องเป็น URL HTTPS ที่ถูกต้อง','Enter a valid HTTPS URL')] : []" hide-details="auto" class="mb-2"/>

                </details>
              </template>
            </div>
          </article>
        </section>
      </div>
      <p v-if="canEdit && changed && !canSave" class="reply-help" role="status">{{tr('ກວດຊື່ ແລະຂໍ້ຄວາມທີ່ເປີດໃຊ້. ສື່ຕ້ອງເປັນ HTTPS.','ตรวจชื่อและข้อความที่เปิดใช้ สื่อต้องเป็น HTTPS','Check the name and enabled messages; media must have valid HTTPS URLs.')}}</p>
      <v-alert v-if="createdSetId" type="info" variant="tonal"><NuxtLink :to="'/replies/'+createdSetId">{{tr('ເປີດຊຸດທີ່ສ້າງແລ້ວ','เปิดชุดที่สร้างแล้ว','Open created reply set')}}</NuxtLink></v-alert>
      <footer class="editor-actions reply-editor-actions">
        <v-btn variant="outlined" prepend-icon="mdi-eye-outline" @click="openReplyPreview">{{tr('ຕົວຢ່າງ','ตัวอย่าง','Preview')}}</v-btn>
        <v-btn v-if="canEdit" color="primary" variant="flat" prepend-icon="mdi-content-save-outline" :loading="saving" :disabled="actionsLocked || !canSave || !changed" @click="saveChanges">{{isNew?tr('ສ້າງຊຸດ','สร้างชุด','Create set'):tr('ບັນທຶກ','บันทึก','Save')}}</v-btn>
      </footer>
      <NuxtLink v-if="!isNew && !changed && canSave && canEdit" class="reply-automation-link"  :to="{path:'/auto-replies',query:{replySet:replySet?.id}}">{{tr('ນຳໄປໃຊ້ໃນ Automation','ใช้ใน Automation','Use in automation')}} <v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>

      <ChatMediaLibrary v-if="libraryOpen && editorAccountId" ref="libraryRef" v-model="libraryOpen" :workspace="editorAccountId" :choose="chooseReplyMedia" :kind="libraryKind"/>
      <!-- Live Preview Dialog -->
      <AppEditorDialog :model-value="previewOpen" :close-on-back="false" @update:model-value="value=>{if(!value)closeReplyPreview()}" max-width="480" scrollable>
        <v-card rounded="xl" class="pa-4">
          <div class="d-flex align-center justify-between mb-3">
            <div class="d-flex align-center gap-2">
              <v-avatar color="primary" size="32"><v-icon icon="mdi-robot-outline" color="white" size="18"/></v-avatar>
              <div>
                <strong class="text-subtitle-2">{{ name || tr('ຊຸດຂໍ້ຄວາມໃໝ່','ชุดข้อความใหม่','New reply set') }}</strong>
                <div class="text-caption text-medium-emphasis">{{tr('ຕົວຢ່າງແຊັດ · ບໍ່ໄດ້ສົ່ງຈິງ','ตัวอย่างแชท · ไม่ได้ส่งจริง','Chat preview · nothing sent')}}</div>
              </div>
            </div>
            <v-spacer/>
            <v-btn icon="mdi-close" variant="text" size="small" aria-label="Close reply preview" @click="closeReplyPreview"/>
          </div>
          <v-card-text class="pa-0"><div class="chat-preview">
            <div v-for="(item, idx) in items.filter(i => i.isEnabled)" :key="idx" class="chat-preview-item">
              <div class="text-caption text-disabled mb-1 font-weight-bold">{{idx+1}} · {{messageTypes.find(option=>option.type===item.type)?.label||item.type}}</div>
              <div v-if="item.type==='text'" class="chat-preview-bubble">
                {{ item.content || '(empty message)' }}
              </div>
              <v-img v-else-if="item.type==='image' && validMediaUrl(item.content)" :src="item.content" max-height="180" :alt="tr('ຮູບໃນຂໍ້ຄວາມ','รูปในข้อความ','Message image')" class="rounded-lg bg-white" contain/>
              <video v-else-if="item.type==='video' && validMediaUrl(item.content)" :src="item.content" controls playsinline preload="metadata" class="chat-preview-video"/>
              <audio v-else-if="item.type==='audio' && validMediaUrl(item.content)" :src="item.content" controls class="audio-preview"/>
              <div v-else class="pa-2 rounded bg-white text-caption text-medium-emphasis">
                [{{ item.type }}: {{ item.content }}]
              </div>
            </div>
          </div>
          <div class="text-caption text-medium-emphasis mt-3 text-center">
            {{ locale==='lo'?'ລະບົບຈະສົ່ງຂໍ້ຄວາມຕາມລຳດັບເທື່ອລະອັນ ພ້ອມສະແດງສະຖານະກຳລັງພິມ...':'Messages send sequentially from top to bottom with natural typing indicators.' }}
          </div>
        </v-card-text>
</v-card>
      </AppEditorDialog>

      <!-- Media Viewer Dialog -->
      <v-dialog class="core-dialog" v-model="viewerOpen" max-width="800">
        <v-card rounded="xl" class="overflow-hidden bg-black">
          <div class="d-flex align-center justify-space-between pa-2 bg-grey-darken-4">
            <span class="text-caption text-white font-weight-bold px-2">
              {{ viewerType === 'image' ? (locale === 'lo' ? 'ເບິ່ງຮູບພາບ' : 'Image viewer') : (locale === 'lo' ? 'ເບິ່ງວິດີໂອ' : 'Video player') }}
            </span>
            <div class="d-flex align-center gap-1">
              <v-btn
                icon="mdi-download" aria-label="Download media"
                variant="text"
                size="small"
                color="white"
                :href="viewerUrl"
                target="_blank"
                download
              />
              <v-btn icon="mdi-close" aria-label="Close media" variant="text" size="small" color="white" @click="viewerOpen = false"/>
            </div>
          </div>
          <div class="d-flex align-center justify-center pa-2" style="min-height: 280px; max-height: 80vh;">
            <img
              v-if="viewerType === 'image'"
              :src="viewerUrl"
              class="w-100 h-auto rounded"
              style="max-height: 75vh; object-fit: contain;"
              alt="Media full preview"
            >
            <video
              v-else
              :src="viewerUrl"
              controls
              autoplay
              playsinline
              class="w-100 rounded"
              style="max-height: 75vh; object-fit: contain;"
            />
          </div>
        </v-card>
      </v-dialog>
    </template>
  </div>
</template>

<style scoped>
.back-row{margin-bottom:10px}.page-head{display:flex;align-items:flex-start;justify-content:space-between;gap:20px;margin-bottom:16px;padding:24px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg)}.page-head p,.sequence-head small,.toolbox>small{margin:0 0 6px;color:var(--color-primary);font-size: 12px;font-weight:800;letter-spacing:.13em}.page-head h2{margin:0 0 6px;font-size:24px}.page-head span,.sequence-head span{display:block;color:var(--color-text-secondary);font-size:12px}.name-panel{display:grid;grid-template-columns:minmax(260px,.7fr) minmax(320px,1.3fr);gap:14px;align-items:center;margin-bottom:16px;padding:16px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg)}.builder-layout{display:grid;grid-template-columns:minmax(0,1fr) 320px;gap:16px;align-items:start}.sequence,.toolbox{background:var(--color-surface);border:1px solid var(--color-border);border-radius:var(--radius-lg)}.sequence{overflow:hidden}.sequence-head{display:flex;justify-content:space-between;align-items:center;gap:18px;padding:18px 20px;border-bottom:1px solid var(--color-border)}.sequence-head>div{display:grid}.sequence-empty{min-height:280px;display:grid;place-items:center;align-content:center;text-align:center;color:var(--color-text-muted)}.sequence-empty h3{margin:13px 0 4px;color:var(--color-text)}.sequence-empty p{margin:0}.message-card{display:grid;grid-template-columns:46px 1fr;gap:10px;padding:18px;border-bottom:1px solid var(--color-border-subtle);transition:var(--transition-fast)}.message-card.disabled{background:var(--color-surface-soft);opacity:.62}.message-card:last-child{border-bottom:0}.order-controls{display:flex;flex-direction:column;align-items:center}.order-controls strong{width:28px;height:28px;display:grid;place-items:center;color:white;background:var(--color-primary);border-radius:50%;font-size:12px}.message-editor{display:grid;gap:12px;min-width:0}.message-title{display:flex;align-items:center;justify-content:space-between}.message-title>span{display:flex;align-items:center;gap:7px;text-transform:capitalize;font-weight:800}.message-actions{display:flex;align-items:center;gap:4px}.media-preview{width:100%;max-height:240px;border-radius:12px;background:var(--color-background)}video.media-preview{display:block;object-fit:contain}.media-preview-video{border:1px solid var(--color-border);background:var(--color-text)}.audio-preview{width:100%;border-radius:8px}.chat-preview{min-height:280px;display:flex;flex-direction:column;gap:10px;padding:16px;background:var(--color-surface-soft);border:1px solid var(--color-border);border-radius:10px}.chat-preview-item{display:flex;flex-direction:column;align-items:flex-start;max-width:88%}.chat-preview-bubble{padding:12px 16px;white-space:pre-wrap;word-break:break-word;color:var(--color-text);background:var(--color-surface);border:1px solid var(--color-border);border-radius:12px 12px 12px 4px;line-height:1.45}.chat-preview-video{width:100%;max-height:180px;border-radius:8px;background:var(--color-text)}.upload-row{display:grid;grid-template-columns:auto minmax(240px,1fr);align-items:center;gap:12px}.upload-row>span{color:var(--color-text-muted);font-size: 12px}.toolbox{position:sticky;top:20px;padding:20px}.toolbox h3{margin:0 0 14px}.toolbox button{width:100%;display:grid;grid-template-columns:auto 1fr auto;align-items:center;gap:11px;padding:12px;border:0;border-bottom:1px solid var(--color-border-subtle);color:var(--color-text);background:none;text-align:left;cursor:pointer}.toolbox button:hover{background:var(--color-primary-soft)}.toolbox button>span{width:37px;height:37px;display:grid;place-items:center;color:var(--color-primary);background:var(--color-primary-soft);border-radius:10px}.toolbox button>div{display:grid}.toolbox button small{color:var(--color-text-muted);font-size: 12px}.loading{min-height:400px;display:grid;place-items:center}.inline-action{border:0;color:var(--color-primary);background:none;font-weight:800;cursor:pointer}
.voice-recorder-bar{display:flex;align-items:center;gap:10px}.recording-active-bar{background:var(--color-error-soft);padding:6px 12px;border-radius:20px;border:1px solid var(--color-error-border)}.recording-dot{width:10px;height:10px;background:var(--color-error);border-radius:50%;animation:pulse-red 1s infinite}@keyframes pulse-red{0%{transform:scale(0.95);box-shadow:0 0 0 0 rgba(220,38,38,0.7)}70%{transform:scale(1.1);box-shadow:0 0 0 6px rgba(220,38,38,0)}100%{transform:scale(0.95);box-shadow:0 0 0 0 rgba(220,38,38,0)}}
@media(max-width:950px){.builder-layout{grid-template-columns:1fr}.toolbox{position:static;order:-1}.name-panel{grid-template-columns:1fr}}
@media(max-width:640px){.page-head{display:grid;padding:20px}.page-head :deep(.v-btn){width:100%}.message-card{grid-template-columns:35px 1fr;padding:14px 10px}.upload-row{grid-template-columns:1fr}.sequence-head{align-items:flex-start}.sequence-head>span{max-width:130px;text-align:right}}
/* One compact sequence editor, consistent with Packdee's focused flows. */
.reply-editor{max-width:1000px;margin:auto;padding-bottom:76px}
.reply-editor .page-head{padding:0 0 12px;background:none;border:0;border-radius:0}
.reply-editor .page-head h1{font-size:26px;line-height:1.4;margin:0 0 6px}
.reply-editor .back-row{margin:0 0 6px}.reply-editor .back-row :deep(.v-btn){min-height:44px;padding-inline:0}
.reply-editor .name-panel{display:block;padding:14px;margin-bottom:14px}
.reply-help{font-size:13px;line-height:1.6;color:var(--color-text-secondary);margin:10px 0 0}
.reply-editor .builder-layout{display:block}
.sequence-head{padding:15px}.sequence-head h2{font-size:17px;line-height:1.5;margin:0;font-weight:700}
.add-message-controls{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:6px;padding:12px;border-bottom:1px solid var(--color-border-subtle)}
.add-message-controls button{display:flex;align-items:center;justify-content:center;flex-wrap:wrap;gap:4px;min-height:44px;border:1px solid var(--color-border);border-radius:8px;color:var(--color-primary);background:var(--color-surface);font:inherit;font-size:13px}
.add-message-controls button:disabled{opacity:.5}
.message-card{scroll-margin-top:12px}.message-title{gap:8px}.message-actions{flex-wrap:wrap}
.reply-editor :deep(.message-actions .v-btn),.reply-editor :deep(.order-controls .v-btn){min-width:44px;min-height:44px}
.reply-editor :deep(.variable-controls .v-chip){min-height:36px}
.reply-editor-actions{position:sticky;bottom:12px;display:flex;gap:8px;justify-content:flex-end;background:var(--color-surface);border:1px solid var(--color-border);padding:10px;margin-top:14px;border-radius:12px;z-index:35}
.reply-editor-actions :deep(.v-btn){min-height:44px}.reply-automation-link{display:inline-flex;gap:6px;align-items:center;color:var(--color-primary);min-height:44px;margin-top:8px;text-decoration:none}
@media(max-width:640px){.reply-editor .page-head h1{font-size:22px}.reply-editor .name-panel{padding:12px}.reply-editor .page-head{display:block}.message-card{grid-template-columns:minmax(0,1fr);padding:12px;gap:4px}.order-controls{flex-direction:row;gap:6px;justify-content:flex-start}.order-controls strong{background:var(--color-primary-softer);color:var(--color-primary)}.message-title{flex-wrap:wrap}.message-actions{margin-left:auto}.add-message-controls button{flex-direction:column;min-height:58px;gap:3px}.add-message-controls button :deep(.v-icon:last-child){display:none}.reply-editor-actions{position:fixed;inset:auto 0 0;margin:0;padding:9px 16px calc(9px + env(safe-area-inset-bottom));border:0;border-top:1px solid var(--color-border);border-radius:0}.reply-editor-actions :deep(.v-btn){flex:1;min-width:0}:global(html.packdee-keyboard-open .reply-editor-actions){position:static;border:1px solid var(--color-border);border-radius:10px}}
.reply-editor .upload-row{display:flex;flex-wrap:wrap;gap:8px}.reply-editor .upload-row :deep(.v-btn){min-height:44px;max-width:100%;white-space:normal}.reply-source-url{font-size:13px}.reply-source-url summary{cursor:pointer;min-height:40px;padding-block:8px;color:var(--color-text-secondary)}@media(max-width:640px){.reply-editor .upload-row{display:grid;grid-template-columns:minmax(0,1fr)}}
.message-editor.single{grid-column:1/-1}.reply-variables summary{min-height:36px;padding:8px 0;font-size:13px;color:var(--color-primary);cursor:pointer}.reply-variables .variable-controls{padding-top:6px}
@media(min-width:641px){.reply-editor-actions{position:fixed;inset:auto 0 0 var(--sidebar-width);margin:0;justify-content:flex-end;border-radius:0;border:0;border-top:1px solid var(--color-border);padding:10px 32px}.reply-editor{padding-bottom:100px}}
@media(min-width:641px) and (max-width:1023px){.reply-editor-actions{left:var(--sidebar-compact-width)}}
</style>
