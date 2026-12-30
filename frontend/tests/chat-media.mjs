import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
import {ref} from 'vue'
const source=readFileSync(new URL('../pages/live-chat.vue',import.meta.url),'utf8');const code=source.slice(source.indexOf('async function sendSavedMedia('),source.indexOf('\nlet reconnectTimeout:',source.indexOf('async function sendSavedMedia(')))
let calls=0;const scope={activeSenderSummary:ref({pageId:'page',senderId:'sender',platform:'facebook'}),mediaLibraryWorkspace:ref('shop'),mediaLibraryChat:ref('chat'),activeAccount:ref({id:'shop'}),activeSender:ref('chat'),sendSuccessNotice:ref(''),l:x=>x.en,setTimeout:()=>{},fetchHistoryAndLeads:async()=>{},scrollToBottom:()=>{},$fetch:async(path,opts)=>{calls++;assert.equal(path,'/api/proxy/api/v1/chat/send');assert.equal(opts.retry,0);assert.deepEqual(opts.body,{page_id:'page',recipient_id:'sender',media_id:'asset'});assert.equal(opts.headers['X-Packdee-Workspace'],'shop')}}
const call=Function(...Object.keys(scope),ts.transpile(code,{target:ts.ScriptTarget.ES2022})+';return sendSavedMedia("asset")');await call(...Object.values(scope));assert.equal(calls,1);scope.activeSender.value='other';await assert.rejects(call(...Object.values(scope)));scope.activeSender.value='chat';scope.activeAccount.value={id:'other'};await assert.rejects(call(...Object.values(scope)));assert.equal(calls,1)
console.log('PASS saved media ID, no reupload, workspace/conversation guards')
