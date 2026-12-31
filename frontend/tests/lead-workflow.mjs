import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
import {ref} from 'vue'
const source=readFileSync(new URL('../pages/leads.vue',import.meta.url),'utf8')
const piece=(a,b)=>source.slice(source.indexOf(a),source.indexOf(b,source.indexOf(a)))
const js=ts.transpile(piece('async function markLeadRead','function copySenderId')+piece('function openLiveChat','let evtSource'),{target:ts.ScriptTarget.ES2022})
const activeAccount=ref({id:'fixture-shop'}),purchaseConfirmation=ref(null),updatingStatusId=ref(null),noticeType=ref('success'),notice=ref('')
let permission=true,calls=[],route
const scope={activeAccount,purchaseConfirmation,updatingStatusId,noticeType,notice,l:x=>x.en,can:()=>permission,$fetch:async(path,options)=>{calls.push({path,options})},refresh:async()=>{},conversationKey:(a,b)=>JSON.stringify([a,b]),router:{push:value=>{route=value}}}
const {requestLeadStatus,updateLeadStatus,openLiveChat}=Function(...Object.keys(scope),js+';return {requestLeadStatus,updateLeadStatus,openLiveChat}')(...Object.values(scope))
const lead={id:'fixture-lead',accountId:'fixture-shop',pageId:'page-b',senderId:'same-sender',status:'new'}
openLiveChat(lead)
assert.deepEqual(route,{path:'/live-chat',query:{c:JSON.stringify(['page-b','same-sender'])}})
requestLeadStatus(lead,'purchased');assert.equal(calls.length,0);assert.equal(purchaseConfirmation.value.id,lead.id)
await updateLeadStatus(lead,'purchased')
assert.equal(calls.length,1);assert.equal(calls[0].options.query.pageId,'page-b');assert.equal(calls[0].options.headers['X-Packdee-Workspace'],'fixture-shop')
await updateLeadStatus({...lead,accountId:'other'},'new');assert.equal(calls.length,1)
permission=false;await updateLeadStatus(lead,'new');assert.equal(calls.length,1)
console.log('PASS page-scoped lead action, chat identity, purchase confirmation, and workspace/role guards')
