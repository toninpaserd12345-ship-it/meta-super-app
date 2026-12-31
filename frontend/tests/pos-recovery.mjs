import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/pos-recovery.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {posRecoveryKey,restorePOS,clearRejectedPOS,checkoutErrorCode}=exports
const stored={workspace:'shop',actor:'employee',body:{pos:true,requestKey:'key',items:[{productId:'qa',quantity:1,unitPrice:100}]}}
assert.deepEqual(restorePOS(JSON.stringify(stored),'shop','employee'),stored)
assert.throws(()=>restorePOS(JSON.stringify(stored),'shop','other'))
assert.throws(()=>restorePOS(JSON.stringify(stored),'other','employee'))
assert.throws(()=>restorePOS('{bad','shop','employee'))
assert.notEqual(posRecoveryKey('a:b','c'),posRecoveryKey('a','b:c'))
assert.equal(clearRejectedPOS(400,false,'order_rejected'),true)
assert.equal(clearRejectedPOS(400,true,'order_rejected'),false)
for(const status of [400,403,422,undefined,409,429,503])assert.equal(clearRejectedPOS(status,false,''),false)
assert.equal(checkoutErrorCode({data:{data:{code:'order_rejected'}}}),'order_rejected')
const source=readFileSync(new URL('../pages/pos.vue',import.meta.url),'utf8')
const block=source.slice(source.indexOf('async function checkout(){'),source.indexOf('</script>'))
const code=ts.transpile(block,{target:ts.ScriptTarget.ES2022})
const ref=value=>({value})
const create=(prior)=>{const events=[],requests=[];const s={busy:ref(false),recoveryReady:ref(true),valid:ref(true),pendingRequest:ref(prior),scope:ref({workspace:'shop',actor:'employee'}),can:()=>true,error:ref(''),loadStock:async()=>{},l:o=>o.en,warehouse:ref('warehouse'),customer:ref('QA'),phone:ref(''),currency:ref('LAK'),discount:ref(0),payment:ref('cash'),received:ref(100),transferReference:ref(''),lines:ref([{key:'line',productId:'qa',quantity:1,unitPrice:100,color:'',size:''}]),crypto:{randomUUID:()=> 'key'},complete:ref(null),screen:ref('cart'),stockChecked:ref(true),clearRejectedPOS,checkoutErrorCode,
 persistPending:p=>{events.push('persist');s.pendingRequest.value=structuredClone(p);return true},clearPending:p=>{events.push('clear');s.pendingRequest.value=undefined},clearApiCache:()=>events.push('cache'),refreshProducts:async()=>{events.push('read');throw {statusCode:503}},
 $fetch:async(path,opts)=>{assert.equal(path,'/api/proxy/api/v1/orders');assert.equal(opts.retry,0);requests.push(structuredClone(opts.body));events.push('write');throw {statusCode:503}}
 };return {s,events,requests}}
async function run(s){await Function(...Object.keys(s),code+';return checkout()')(...Object.values(s))}
const first=create();await run(first.s);assert.deepEqual(first.events,['persist','write']);assert.ok(first.s.pendingRequest.value)
const reloaded=create(restorePOS(JSON.stringify(first.s.pendingRequest.value),'shop','employee'));reloaded.s.lines.value=[];reloaded.s.valid.value=false
reloaded.s.$fetch=async(path,opts)=>{reloaded.requests.push(structuredClone(opts.body));throw {statusCode:403}}
await run(reloaded.s);assert.deepEqual(reloaded.requests[0],first.requests[0]);assert.ok(reloaded.s.pendingRequest.value)
reloaded.s.$fetch=async(path,opts)=>{reloaded.requests.push(structuredClone(opts.body));reloaded.events.push('write');return {id:'receipt',orderNumber:'QA-ONE',totalAmount:100}}
await run(reloaded.s);assert.deepEqual(reloaded.requests[1],first.requests[0]);assert.deepEqual(reloaded.events,['write','clear','cache','read']);assert.equal(reloaded.s.pendingRequest.value,undefined);assert.equal(reloaded.s.complete.value.id,'receipt')
const blocked=create();blocked.s.persistPending=()=>false;await run(blocked.s);assert.equal(blocked.requests.length,0)
assert.match(source,/onMounted\(\(\)=>\{restorePending\(\)/)
console.log('PASS POS persist before write, scoped reload, same payload retry, confirmed receipt survives refresh error')
