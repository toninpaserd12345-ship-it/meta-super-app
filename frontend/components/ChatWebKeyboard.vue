<script setup lang="ts">
import {keyboardRows,type KeyboardLanguage} from '~/utils/web-keyboard'
const emit=defineEmits<{key:[value:string];close:[];native:[];paste:[]}>()
const {l,locale}=useLocale()
const language=ref<KeyboardLanguage>(locale.value==='th'?'th':locale.value==='en'?'en':'lo')
const shift=ref(false),symbols=ref(false)
const rows=computed(()=>keyboardRows(language.value,shift.value,symbols.value))
const label=(s:string)=>/^\p{M}/u.test(s)?'◌'+s:s
function choose(value:KeyboardLanguage){language.value=value;shift.value=false;symbols.value=false}
function type(value:string){emit('key',value);if(shift.value&&language.value==='en'&&!symbols.value)shift.value=false}
</script>
<template>
 <section class="web-keys" :aria-label="l({lo:'ແປ້ນພິມ Web',th:'แป้นพิมพ์เว็บ',en:'Web keyboard'})" @mousedown.prevent>
  <div class="web-key-toolbar">
   <button v-for="lang in (['lo','th','en'] as const)" :key="lang" type="button" :aria-pressed="language===lang" @click="choose(lang)">{{lang==='lo'?'ລາວ':lang==='th'?'ไทย':'EN'}}</button>
   <button type="button" aria-label="Paste" @click="emit('paste')"><v-icon icon="mdi-content-paste" size="18"/></button>
   <button type="button" aria-label="Cursor left" @click="emit('key','ArrowLeft')">←</button><button type="button" aria-label="Cursor right" @click="emit('key','ArrowRight')">→</button>
   <button type="button" class="native-keyboard" @click="emit('native')">{{l({lo:'Keyboard ເຄື່ອງ',th:'แป้นเครื่อง',en:'Native'})}}</button>
   <button type="button" :aria-label="l({lo:'ເຊື່ອງແປ້ນພິມ',th:'ซ่อนแป้นพิมพ์',en:'Hide keyboard'})" @click="emit('close')"><v-icon icon="mdi-chevron-down" size="22"/></button>
  </div>
  <div v-for="(row,index) in rows" :key="index" class="web-key-row"><button v-for="(char,i) in row" :key="i" class="web-key" type="button" :aria-label="char" @click="type(char)">{{label(char)}}</button></div>
  <div class="web-key-row">
   <button type="button" class="web-key action" @click="symbols=!symbols">{{symbols?'ABC':'123'}}</button>
   <button type="button" class="web-key action" aria-label="Shift" :aria-pressed="shift" @click="symbols=false;shift=!shift"><v-icon icon="mdi-arrow-up-bold-outline" size="20"/></button>
   <button type="button" class="web-key space" aria-label="Space" @click="type(' ')">{{language==='lo'?'ຫວ່າງ':language==='th'?'เว้นวรรค':'Space'}}</button>
   <button type="button" class="web-key action" aria-label="Backspace" @click="emit('key','Backspace')"><v-icon icon="mdi-backspace-outline" size="21"/></button>
  </div>
 </section>
</template>
<style scoped>
.web-keys{display:grid;gap:4px;padding:5px 4px 5px;background:#e9edf2;border-top:1px solid #e1e6ed;min-width:0;touch-action:manipulation;user-select:none;-webkit-user-select:none}.web-key-toolbar,.web-key-row{display:flex;gap:3px;justify-content:center;min-width:0}.web-key-toolbar{align-items:center;justify-content:space-between;padding:0 2px 2px}.web-key-toolbar button{color:#34475c;border:0;background:#d8dfe8;min-width:27px;padding:0 6px;border-radius:7px;font-size:11px;height:32px;white-space:nowrap}.web-key-toolbar .native-keyboard{overflow:hidden;text-overflow:ellipsis;min-width:0;flex:1}.web-key-toolbar button[aria-pressed=true],.web-key[aria-pressed=true]{background:#c9dcf8;color:#1454aa;font-weight:700}.web-key{background:white;color:#17263b;border:0;border-radius:6px;height:40px;flex:1 1 0;max-width:44px;min-width:0;padding:0;font:600 17px/1.25 var(--font-family,system-ui,sans-serif);box-shadow:0 1px 1px #bfc8d4}.web-key:active,.web-key-toolbar button:active{background:#bfd4ef}.web-key.action{flex:2 1 0;max-width:60px;background:#d4dde9;font-size:14px}.web-key.space{flex:7 1 0;max-width:none;font-size:13px}@media(max-height:480px){.web-key{height:31px}.web-key-toolbar button{height:28px}.web-keys{gap:3px;padding:3px}}
</style>
