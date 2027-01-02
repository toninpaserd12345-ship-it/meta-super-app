import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
import {ref} from 'vue'
const source=readFileSync(new URL('../pages/live-chat.vue',import.meta.url),'utf8');const code=source.slice(source.indexOf('async function sendSavedMedia('),source.indexOf('\nlet reconnectTimeout:',source.indexOf('async function sendSavedMedia(')))
let calls=0;const scope={canReply:ref(true),activeSenderSummary:ref({pageId:'page',senderId:'sender',platform:'facebook'}),mediaLibraryWorkspace:ref('shop'),mediaLibraryChat:ref('chat'),activeAccount:ref({id:'shop'}),activeSender:ref('chat'),sendSuccessNotice:ref(''),l:x=>x.en,setTimeout:()=>{},fetchHistoryAndLeads:async()=>{},scrollToBottom:()=>{},$fetch:async(path,opts)=>{calls++;assert.equal(path,'/api/proxy/api/v1/chat/send');assert.equal(opts.retry,0);assert.deepEqual(opts.body,{page_id:'page',recipient_id:'sender',media_id:'asset'});assert.equal(opts.headers['X-Packdee-Workspace'],'shop')}}
const call=Function(...Object.keys(scope),ts.transpile(code,{target:ts.ScriptTarget.ES2022})+';return sendSavedMedia("asset")');await call(...Object.values(scope));assert.equal(calls,1);scope.activeSender.value='other';await assert.rejects(call(...Object.values(scope)));scope.activeSender.value='chat';scope.activeAccount.value={id:'other'};await assert.rejects(call(...Object.values(scope)));scope.activeAccount.value={id:'shop'};scope.canReply.value=false;await assert.rejects(call(...Object.values(scope)));assert.equal(calls,1)
console.log('PASS saved media ID, no reupload, workspace/conversation guards')

const lib=readFileSync(new URL('../components/ChatMediaLibrary.vue',import.meta.url),'utf8')
const sendSource=lib.slice(lib.indexOf('async function send(){'),lib.indexOf('</script>'))
const state={props:{kind:'image',choose:async(asset)=>{assert.equal(asset.id,'asset');state.chooses++},send:async()=>{state.sends++}},stable:()=>true,selected:ref({id:'asset',kind:'image',url:'https://example.invalid/asset.png'}),sending:ref(false),uploading:ref(false),error:ref(''),open:ref(true),l:x=>x.en,chooses:0,sends:0}
const makeSend=Function(...Object.keys(state),ts.transpile(sendSource,{target:ts.ScriptTarget.ES2022})+';return send')
const select=makeSend(...Object.values(state))
await select();assert.equal(state.chooses,1);assert.equal(state.sends,0);assert.equal(state.open.value,false)
state.open.value=true;state.selected.value.kind='audio';await select();assert.equal(state.chooses,1);assert.equal(state.sends,0)
state.selected.value.kind='image';delete state.props.choose;await select();assert.equal(state.sends,1)
console.log('PASS media library selection is separate from chat sending and filters by requested kind')

const closeCode=lib.slice(lib.indexOf('function requestClose(){'),lib.indexOf('onBeforeRouteLeave(interceptNavigation)')).replace('defineExpose({requestClose})','')
const closable=ref(true),uploadPending=ref(false),sendPending=ref(false)
const testClose=Function('open','uploading','sending',ts.transpile(closeCode,{target:ts.ScriptTarget.ES2022})+';return {requestClose,interceptNavigation}')(closable,uploadPending,sendPending)
uploadPending.value=true;assert.equal(testClose.interceptNavigation(),false);assert.equal(closable.value,true)
uploadPending.value=false;sendPending.value=true;assert.equal(testClose.interceptNavigation(),false);assert.equal(closable.value,true)
sendPending.value=false;assert.equal(testClose.interceptNavigation(),false);assert.equal(closable.value,false)
assert.equal(testClose.interceptNavigation(),true)
console.log('PASS media Back closes transient library and blocks pending upload/send')
