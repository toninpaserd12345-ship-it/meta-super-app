import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {ref,computed} from 'vue'
import ts from 'typescript'
const source=readFileSync(new URL('../pages/live-chat.vue',import.meta.url),'utf8')
const start=source.indexOf('const fetchHistoryAndLeads =')
const end=source.indexOf('const connectLiveChat =',start)
assert.ok(start>=0&&end>start)
const code=ts.transpile('let historyTask;let historyRefreshAt=0;'+source.slice(start,end),{target:ts.ScriptTarget.ES2022})
const activeAccount=ref({id:'fixture-a'}), leads=ref({}), conversations=ref([]), inboxPhase=ref('loading'), inboxProblem=ref(false)
let calls=0, mode='success', release
const barrier=()=>new Promise(resolve=>release=resolve)
let waiting
const $fetch=async (path,options)=>{
 calls++
 assert.equal(options.headers['X-Packdee-Workspace'],activeAccount.value.id)
 if(mode==='fail')throw Error('offline')
 if(mode==='wait')await waiting
 return {items:path.endsWith('/leads')?[{pageId:'p',senderId:'s',name:mode,updatedAt:1}]:[{id:mode}]}
}
const scope={activeAccount,leads,inboxPhase,inboxProblem,$fetch,applyReadCursors:()=>{},scheduleRead:()=>{},mergeMessages:items=>{conversations.value=items},allConversationsList:computed(()=>conversations.value),conversationKey:(p,s)=>p+':'+s,parseTimestamp:Number}
const fetchHistoryAndLeads=Function(...Object.keys(scope),code+';return fetchHistoryAndLeads')(...Object.values(scope))
await Promise.all([fetchHistoryAndLeads(),fetchHistoryAndLeads()])
assert.equal(calls,2)
assert.equal(inboxPhase.value,'ready')
assert.equal(inboxProblem.value,false)
assert.equal(leads.value['p:s'].name,'success')
mode='fail';await fetchHistoryAndLeads()
assert.equal(inboxProblem.value,true)
assert.equal(inboxPhase.value,'ready')
assert.equal(leads.value['p:s'].name,'success')
assert.equal(conversations.value[0].id,'success')
mode='wait';waiting=barrier()
const stale=fetchHistoryAndLeads()
activeAccount.value={id:'fixture-b'}
mode='new';await fetchHistoryAndLeads()
release();await stale
assert.equal(leads.value['p:s'].name,'new')
assert.equal(conversations.value[0].id,'new')
console.log('PASS initial load, concurrent read coalescing, offline data retention and stale workspace protection')
