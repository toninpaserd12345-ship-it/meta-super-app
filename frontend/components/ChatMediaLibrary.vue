<script setup lang="ts">
import {onBeforeRouteLeave,onBeforeRouteUpdate} from 'vue-router'
import {normalizeMediaFile} from '~/composables/useMediaUpload'
interface Media {id:string;name:string;kind:'image'|'video'|'audio';url:string;size:number}
const props=defineProps<{workspace:string;send?:(id:string,asset:Media)=>Promise<void>;choose?:(asset:Media)=>Promise<void>|void;kind?:Media['kind']}>()
const open=defineModel<boolean>({required:true})
const {activeAccount}=useAuth();const {l}=useLocale()
const items=ref<Media[]>([]),selected=ref<Media>(),search=ref(''),offset=ref(0),more=ref(false),loading=ref(false),uploading=ref(false),sending=ref(false),notice=ref(''),error=ref(''),picker=ref<HTMLInputElement>()
const api='/api/proxy/api/v1/chat/media';let generation=0
// This is a transient target-specific selector, not a restorable data route.
// A device Back closes it without changing the conversation or reply item.
function requestClose(){
 if(uploading.value||sending.value)return false
 open.value=false
 return true
}
defineExpose({requestClose})
function interceptNavigation(){if(!open.value)return true;requestClose();return false}
onBeforeRouteLeave(interceptNavigation)
onBeforeRouteUpdate(interceptNavigation)
const stable=()=>open.value&&activeAccount.value?.id===props.workspace
const matchingItems=computed(()=>items.value.filter(item=>!props.kind||item.kind===props.kind))
const acceptMedia=computed(()=>props.kind?props.kind+'/*':'image/*,audio/*,video/*')
const sizeLabel=(size:number)=>size>=1024*1024?(size/(1024*1024)).toFixed(1)+' MB':Math.max(1,Math.round(size/1024))+' KB'
async function load(next=false){if(loading.value||!stable())return;const g=++generation;loading.value=true;error.value='';if(!next){offset.value=0;items.value=[];selected.value=undefined;more.value=false}
 try{const res=await $fetch<{items:Media[];hasMore:boolean;nextOffset:number}>(api,{headers:{'X-Packdee-Workspace':props.workspace},query:{search:search.value,offset:offset.value},retry:0});if(g!==generation||!stable())return;items.value=next?[...items.value,...res.items.filter(x=>!items.value.some(y=>y.id===x.id))]:res.items;offset.value=res.nextOffset;more.value=res.hasMore}catch{if(g===generation)error.value=l({lo:'ໂຫຼດ Media Library ບໍ່ສຳເລັດ',th:'โหลดคลังสื่อไม่สำเร็จ',en:'Could not load media library.'})}finally{if(g===generation)loading.value=false}}
watch(open,v=>{generation++;loading.value=false;if(v){search.value='';selected.value=undefined;notice.value='';void load()}},{immediate:true})
async function upload(event:Event){const input=event.currentTarget as HTMLInputElement,raw=input.files?.[0];if(!raw||!stable()||uploading.value){input.value='';return};uploading.value=true;notice.value='';error.value='';const g=generation
 try{let file=raw;const needsConversion=/\.(heic|heif|hif|mov|qt)$/i.test(raw.name)||/heic|heif|quicktime|x-mov/i.test(raw.type);if(needsConversion){try{file=await normalizeMediaFile(raw)}catch{}};if(file.size>25*1024*1024){error.value=l({lo:'ໄຟລ໌ໃຫຍ່ເກີນ 25 MB',th:'ไฟล์เกิน 25 MB',en:'File exceeds 25 MB.'});return}if(!stable()||g!==generation)return
 if(props.kind&&!file.type.startsWith(props.kind+'/')){error.value=l({lo:'ເລືອກໄຟລ໌ຕາມປະເພດຂໍ້ຄວາມ',th:'เลือกไฟล์ตามประเภทข้อความ',en:'Choose a file of the requested media type.'});return}
 const body=new FormData();body.append('file',file);const res=await $fetch<{item:Media;reused:boolean}>(api,{method:'POST',headers:{'X-Packdee-Workspace':props.workspace},body,retry:0});if(!stable()||g!==generation)return;selected.value=!props.kind||res.item.kind===props.kind?res.item:undefined;items.value=[res.item,...items.value.filter(i=>i.id!==res.item.id)];notice.value=res.reused?l({lo:'ພົບໄຟລ໌ເດີມ: ບໍ່ເພີ່ມພື້ນທີ່ R2',th:'พบไฟล์เดิม ไม่เพิ่มพื้นที่ R2',en:'Existing file reused; no extra R2 storage.'}):l({lo:'ເກັບໄຟລ໌ໄວ້ໃຊ້ຄືນແລ້ວ',th:'บันทึกไว้ใช้ซ้ำแล้ว',en:'Saved for reuse.'})
 }catch{if(stable())error.value=l({lo:'ບັນທຶກໄຟລ໌ບໍ່ສຳເລັດ; ກວດປະເພດໄຟລ໌.',th:'บันทึกไฟล์ไม่สำเร็จ ตรวจชนิดไฟล์',en:'Could not save media; check file format.'})}finally{uploading.value=false;input.value=''}}
async function send(){
 if(!stable()||!selected.value||sending.value||uploading.value||(props.kind&&selected.value.kind!==props.kind))return
 sending.value=true;error.value=''
 try{
   if(props.choose)await props.choose(selected.value)
   else if(props.send)await props.send(selected.value.id,selected.value)
   else throw new Error('No media action')
   open.value=false
 }catch{
   if(stable())error.value=props.choose?l({lo:'ເລືອກໄຟລ໌ບໍ່ສຳເລັດ',th:'เลือกไฟล์ไม่สำเร็จ',en:'Could not select media.'}):l({lo:'ສົ່ງບໍ່ສຳເລັດ. ກວດ Chat ກ່ອນສົ່ງຊ້ຳ.',th:'ส่งไม่สำเร็จ ตรวจแชทก่อนส่งซ้ำ',en:'Could not send. Check the conversation before retrying.'})
 }finally{sending.value=false}
}
</script>
<template>
 <AppEditorDialog v-model="open" :close-on-back="false" max-width="600" :persistent="uploading||sending">
  <v-card class="library-card"><v-card-title class="d-flex justify-space-between align-center">Media Library<v-btn icon="mdi-close" variant="text" :aria-label="l({lo:'ປິດ',th:'ปิด',en:'Close'})" :disabled="uploading||sending" @click="requestClose"/></v-card-title>
   <v-card-text class="library-body">
    <div class="search"><input v-model.trim="search" :placeholder="l({lo:'ຄົ້ນຫາຊື່ໄຟລ໌',th:'ค้นหาชื่อไฟล์',en:'Search filenames'})" @keyup.enter="load()"><v-btn icon="mdi-magnify" variant="text" :aria-label="l({lo:'ຄົ້ນຫາ',th:'ค้นหา',en:'Search'})" :disabled="loading||uploading" @click="load()"/></div>
    <input ref="picker" type="file" :accept="acceptMedia" hidden @change="upload">
    <v-btn block variant="outlined" prepend-icon="mdi-upload-outline" :loading="uploading" :disabled="sending||loading" @click="picker?.click()">{{l({lo:'ເພີ່ມໄຟລ໌ໃໝ່',th:'เพิ่มไฟล์ใหม่',en:'Upload new media'})}}</v-btn>
    <p v-if="notice" role="status">{{notice}}</p><p v-if="error" role="alert">{{error}}</p><v-progress-linear v-if="loading" indeterminate/>
    <p v-if="!loading&&!matchingItems.length&&!error">{{l({lo:'ບໍ່ພົບໄຟລ໌ໃນລາຍການນີ້',th:'ไม่พบไฟล์ในรายการนี้',en:'No matching media on this page.'})}}</p>
    <div class="media-grid"><button v-for="asset in matchingItems" :key="asset.id" type="button" class="media-tile" :aria-pressed="selected?.id===asset.id" @click="selected=asset"><img v-if="asset.kind==='image'" :src="asset.url" :alt="asset.name" loading="lazy"><div v-else class="media-icon"><v-icon :icon="asset.kind==='video'?'mdi-video-outline':'mdi-volume-high'" size="30"/></div><strong>{{asset.name}}</strong><small>{{sizeLabel(asset.size)}} · {{asset.kind}}</small><v-icon v-if="selected?.id===asset.id" class="checked" icon="mdi-check-circle" size="20"/></button></div>
    <v-btn v-if="more" block variant="text" :loading="loading" @click="load(true)">{{l({lo:'ເບິ່ງຕື່ມ',th:'ดูเพิ่ม',en:'Load more'})}}</v-btn>
   </v-card-text>
   <v-card-actions class="library-actions"><span v-if="selected" class="selected-name">{{selected.name}}</span><v-btn block color="primary" variant="flat" height="48" :disabled="!selected||uploading" :loading="sending" @click="send">{{props.choose?l({lo:'ເລືອກໄຟລ໌ນີ້',th:'เลือกไฟล์นี้',en:'Use selected media'}):l({lo:'ສົ່ງໄຟລ໌ທີ່ເລືອກ',th:'ส่งไฟล์ที่เลือก',en:'Send selected media'})}}</v-btn></v-card-actions>
  </v-card>
 </AppEditorDialog>
</template>
<style scoped>
.library-card{max-height:100dvh}.library-body{min-height:0;overflow:auto;display:grid;gap:12px;align-content:start}.search{display:flex;align-items:center;gap:4px;border:1px solid #dce5ef;border-radius:8px}.search input{padding:10px;min-width:0;flex:1;font-size:16px}.media-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(min(132px,100%),1fr));gap:10px}.media-tile{position:relative;min-width:0;display:grid;gap:4px;text-align:left;padding:8px;border:1px solid #dce5ef;border-radius:10px;color:#203956}.media-tile[aria-pressed=true]{border:2px solid #1958ac;padding:7px}.media-tile img,.media-icon{width:100%;aspect-ratio:4/3;object-fit:contain;background:#f4f6fa;border-radius:6px}.media-icon{display:grid;place-items:center}.media-tile strong,.selected-name{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;font-size:14px}.media-tile small,.library-body p{font-size:13px;color:#53657b}.checked{position:absolute;right:10px;top:10px;color:#1958ac;background:white;border-radius:50%}.library-body p[role=alert]{color:#a12635}.library-actions{display:grid;gap:6px}.media-tile:focus-visible{outline:2px solid #1958ac;outline-offset:2px}
</style>
