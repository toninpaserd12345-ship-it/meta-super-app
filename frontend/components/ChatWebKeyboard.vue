<script setup lang="ts">
import {keyboardRows,keyboardPlatform,nextKeyboardLanguage,keyboardEmojiRows,type KeyboardLanguage} from '~/utils/web-keyboard'
const props=defineProps<{canSend:boolean}>()
const emit=defineEmits<{key:[value:string];close:[];submit:[];native:[];paste:[]}>()
const {l,locale}=useLocale()
const language=ref<KeyboardLanguage>(locale.value==='th'?'th':locale.value==='en'?'en':'lo')
const platform=ref<'ios'|'android'>('ios')
const shift=ref(false),caps=ref(false),languageMenu=ref(false),mode=ref<'letters'|'symbols'|'emoji'>('letters')
const rows=computed(()=>mode.value==='emoji'?keyboardEmojiRows():keyboardRows(language.value,shift.value||caps.value,mode.value==='symbols'))
const label=(s:string)=>/^\p{M}/u.test(s)?'◌'+s:s
const languageName=computed(()=>language.value==='lo'?'ລາວ':language.value==='th'?'ไทย':'English')
let shiftTime=0,repeatTimeout:ReturnType<typeof setTimeout>|undefined,repeatTimer:ReturnType<typeof setInterval>|undefined,repeated=false,spaceStart:number|null=null,spaceMoved=false,globeTimer:ReturnType<typeof setTimeout>|undefined,globeHeld=false
onMounted(()=>{platform.value=keyboardPlatform(navigator.userAgent);try{const saved=localStorage.getItem('packdee.chat.keyboard.lang');if(saved==='lo'||saved==='th'||saved==='en')language.value=saved}catch{}})
function setLanguage(value:KeyboardLanguage){language.value=value;shift.value=false;caps.value=false;mode.value='letters';languageMenu.value=false;try{localStorage.setItem('packdee.chat.keyboard.lang',value)}catch{}}
function stopGlobe(){if(globeTimer)clearTimeout(globeTimer);globeTimer=undefined}
function startGlobe(event:PointerEvent){stopGlobe();globeHeld=false;try{(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)}catch{};globeTimer=setTimeout(()=>{globeHeld=true;languageMenu.value=true},420)}
function revealLanguageMenu(){stopGlobe();languageMenu.value=true;globeHeld=true}
function globeClick(){stopGlobe();if(globeHeld){globeHeld=false;return}if(languageMenu.value){languageMenu.value=false;return}setLanguage(nextKeyboardLanguage(language.value))}
function toggleShift(){if(mode.value!=='letters'){mode.value='letters';return}if(language.value==='en'){const now=Date.now();if(now-shiftTime<350&&!caps.value){caps.value=true;shift.value=false}else if(caps.value){caps.value=false;shift.value=false}else shift.value=!shift.value;shiftTime=now}else shift.value=!shift.value}
function type(value:string){emit('key',value);if(shift.value&&language.value==='en'&&mode.value==='letters')shift.value=false}
let lastTouchKey='',lastTouchTime=0,touchStart:{x:number;y:number}|null=null
function startLetter(event:PointerEvent){if(event.pointerType==='touch')touchStart={x:event.clientX,y:event.clientY}}
function endLetter(event:PointerEvent,value:string){if(event.pointerType!=='touch'||!touchStart)return;const moved=Math.hypot(event.clientX-touchStart.x,event.clientY-touchStart.y)>12;touchStart=null;if(moved)return;lastTouchKey=value;lastTouchTime=performance.now();type(value)}
function clickLetter(event:MouseEvent,value:string){if(event.detail>0&&lastTouchKey===value&&performance.now()-lastTouchTime<650){lastTouchKey='';return}type(value)}
function cancelLetter(){touchStart=null}
function stopRepeat(){if(repeatTimeout)clearTimeout(repeatTimeout);if(repeatTimer)clearInterval(repeatTimer);repeatTimeout=undefined;repeatTimer=undefined}
function startRepeat(event:PointerEvent){stopRepeat();repeated=false;try{(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)}catch{};repeatTimeout=setTimeout(()=>{repeated=true;emit('key','Backspace');repeatTimer=setInterval(()=>emit('key','Backspace'),85)},420)}
function deleteKey(){if(!repeated)emit('key','Backspace');repeated=false;stopRepeat()}
function startSpace(event:PointerEvent){spaceStart=event.clientX;spaceMoved=false;try{(event.currentTarget as HTMLElement).setPointerCapture(event.pointerId)}catch{}}
function moveSpace(event:PointerEvent){if(spaceStart===null)return;const d=event.clientX-spaceStart;if(Math.abs(d)<15)return;spaceMoved=true;emit('key',d<0?'ArrowLeft':'ArrowRight');spaceStart=event.clientX}
function endSpace(){spaceStart=null}
function insertSpace(){if(!spaceMoved)type(' ');spaceMoved=false;spaceStart=null}
onBeforeUnmount(()=>{stopRepeat();stopGlobe()})
</script>
<template>
 <section class="web-keys" :class="['keyboard-'+platform,'keyboard-'+language]" :aria-label="l({lo:'ແປ້ນພິມ Web',th:'แป้นพิมพ์เว็บ',en:'Web keyboard'})" @mousedown.prevent>
  <div v-if="languageMenu" class="language-menu" role="group" :aria-label="l({lo:'ເລືອກພາສາ',th:'เลือกภาษา',en:'Choose language'})">
   <button v-for="lang in (['lo','th','en'] as const)" :key="lang" type="button" :aria-pressed="lang===language" @click="setLanguage(lang)">{{lang==='lo'?'ລາວ':lang==='th'?'ไทย':'English'}}</button>
   <button type="button" @click="languageMenu=false;emit('native')">{{l({lo:'Keyboard ເຄື່ອງ',th:'แป้นเครื่อง',en:'Native keyboard'})}}</button>
   <button type="button" @click="languageMenu=false;emit('paste')">{{l({lo:'ວາງ',th:'วาง',en:'Paste'})}}</button>
  </div>
  <div v-for="(row,index) in rows" :key="index" class="web-key-row" :class="{'last-letter-row':index===rows.length-1}">
   <button v-if="index===rows.length-1&&mode==='letters'" type="button" class="web-key modifier shift" aria-label="Shift" :aria-pressed="shift||caps" @click="toggleShift"><v-icon :icon="caps?'mdi-caps-lock':(shift?'mdi-arrow-up-bold':'mdi-arrow-up-bold-outline')" size="22"/></button>
   <button v-for="(char,i) in row" :key="i" class="web-key letter" type="button" :aria-label="char" :data-preview="label(char)" @pointerdown="startLetter" @pointerup="endLetter($event,char)" @pointercancel="cancelLetter" @click="clickLetter($event,char)">{{label(char)}}</button>
   <button v-if="index===rows.length-1" type="button" class="web-key modifier delete" aria-label="Backspace" @pointerdown="startRepeat" @pointerup="stopRepeat" @pointercancel="stopRepeat" @lostpointercapture="stopRepeat" @click="deleteKey"><v-icon icon="mdi-backspace-outline" size="22"/></button>
  </div>
  <div class="web-key-row bottom-row">
   <button type="button" class="web-key modifier numbers" :aria-label="mode==='letters'?'Numbers':'Letters'" @click="mode=mode==='letters'?'symbols':'letters'">{{mode==='letters'?'123':'ABC'}}</button>
   <button type="button" class="web-key modifier globe" :aria-label="l({lo:'ປ່ຽນພາສາ',th:'เปลี่ยนภาษา',en:'Change language'})+' '+languageName" :aria-expanded="languageMenu" @pointerdown="startGlobe" @pointerup="stopGlobe" @pointercancel="stopGlobe" @lostpointercapture="stopGlobe" @contextmenu.prevent="revealLanguageMenu" @keydown.down.prevent="languageMenu=!languageMenu" @click="globeClick"><v-icon icon="mdi-web" size="22"/></button>
   <button type="button" class="web-key modifier emoji" aria-label="Emoji" :aria-pressed="mode==='emoji'" @click="mode=mode==='emoji'?'letters':'emoji'"><v-icon icon="mdi-emoticon-happy-outline" size="22"/></button>
   <button type="button" class="web-key space" aria-label="Space" @pointerdown="startSpace" @pointermove="moveSpace" @pointerup="endSpace" @pointercancel="endSpace" @lostpointercapture="endSpace" @click="insertSpace">{{languageName}}</button>
   <button type="button" class="web-key return" :disabled="!props.canSend" :aria-label="l({lo:'ສົ່ງຂໍ້ຄວາມ',th:'ส่งข้อความ',en:'Send message'})" @click="emit('submit')"><v-icon icon="mdi-arrow-up" size="23"/></button>
   <button type="button" class="web-key modifier hide" :aria-label="l({lo:'ເຊື່ອງແປ້ນພິມ',th:'ซ่อนแป้นพิมพ์',en:'Hide keyboard'})" @click="emit('close')"><v-icon icon="mdi-keyboard-close-outline" size="21"/></button>
  </div>
 </section>
</template>
<style scoped>
.web-keys{--key-surface:#fff;--key-background:#d1d5dc;--key-modifier:#b6bdc9;--key-text:#111820;--key-shadow:0 1px 1px #818b9b70;--key-radius:7px;position:relative;display:grid;gap:6px;padding:7px 4px 8px;background:var(--key-background);border-radius:12px 12px 0 0;color:var(--key-text);min-width:0;touch-action:manipulation;user-select:none;-webkit-user-select:none}
.language-menu{position:absolute;z-index:8;bottom:calc(100% + 5px);left:8px;display:grid;min-width:160px;background:#fff;border-radius:13px;box-shadow:0 5px 20px #31445d33;padding:5px;max-width:calc(100% - 16px)}.language-menu button{min-height:40px;padding:8px 12px;text-align:left;border:0;background:transparent;color:#17263b;font-size:14px;border-radius:8px}.language-menu button[aria-pressed=true]{background:#e1ecfb;color:#154d95;font-weight:600}.keyboard-android{--key-background:#e6e9ee;--key-modifier:#cbd4e0;--key-shadow:none;--key-radius:10px;border-radius:0;gap:5px;padding-top:6px}
.web-key-row{display:flex;gap:4px;justify-content:center;min-width:0;align-items:center}
.web-key{appearance:none;background:var(--key-surface);color:var(--key-text);border:0;border-radius:var(--key-radius);height:44px;flex:1 1 0;max-width:44px;min-width:0;padding:0;display:grid;place-items:center;position:relative;font:400 21px/1.2 -apple-system,BlinkMacSystemFont,var(--font-family,system-ui),sans-serif;box-shadow:var(--key-shadow);touch-action:manipulation;-webkit-tap-highlight-color:transparent}
.keyboard-lo .letter,.keyboard-th .letter{font-family:var(--font-family,system-ui);font-size:18px;font-weight:500}
.web-key:focus-visible{outline:2px solid var(--color-primary);outline-offset:1px;z-index:3}.web-key:active{background:#b7c8dd}.web-key.letter:active{z-index:4}.keyboard-ios .web-key.letter:active::after{content:attr(data-preview);position:absolute;bottom:calc(100% + 3px);left:50%;transform:translateX(-50%);background:var(--key-surface);box-shadow:0 2px 6px #53647c40;border-radius:10px;width:46px;height:46px;display:grid;place-items:center;font-size:24px;pointer-events:none}.web-key.modifier{background:var(--key-modifier);font-size:16px}.web-key.modifier[aria-pressed=true]{background:var(--key-surface);color:#182b45}.web-key.modifier:active{background:#a5b5cb}.web-key.shift,.web-key.delete{flex:1.4 1 0;max-width:52px}.keyboard-en .last-letter-row{padding-inline:2px}.keyboard-en .last-letter-row .shift,.keyboard-en .last-letter-row .delete{flex:1.4 1 0;margin-inline:2px}.bottom-row{gap:5px}.bottom-row .modifier{max-width:46px;flex:1.05 1 0}.bottom-row .space{flex:4.6 1 0;max-width:none;font-size:14px;touch-action:none}.bottom-row .return{flex:1.4 1 0;max-width:56px;background:var(--color-primary,#0875df);color:white}.bottom-row .return:disabled{background:var(--key-modifier);color:#677587;opacity:1}.bottom-row .hide{max-width:37px}.keyboard-android .return{border-radius:22px}.keyboard-android .shift,.keyboard-android .delete{border-radius:19px}
@media(max-width:375px){.web-keys{gap:5px;padding-inline:3px}.web-key-row{gap:3px}.keyboard-lo .letter,.keyboard-th .letter{font-size:17px}.bottom-row{gap:4px}.bottom-row .space{flex:4 1 0}}
@media(max-height:480px){.web-key{height:32px}.web-keys{gap:3px;padding-block:4px}.keyboard-ios .web-key.letter:active::after{height:36px;width:36px;font-size:20px}}
@media(prefers-reduced-motion:reduce){.web-key:active{transform:none}}
</style>
