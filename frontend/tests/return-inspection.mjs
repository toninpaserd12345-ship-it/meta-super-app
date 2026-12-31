import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/return-inspection.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {returnPayload,returnPendingKey,restorePendingReturn,releaseAfterFailure}=exports
const line={orderItemId:'qa-sku',sellable:1,damaged:1,lost:0}
const body=returnPayload('test-key',' QA only ',[line,{orderItemId:'skip',sellable:0,damaged:0,lost:0}])
line.sellable=9
assert.deepEqual(body,{requestKey:'test-key',confirmed:true,note:'QA only',items:[{orderItemId:'qa-sku',sellable:1,damaged:1,lost:0}]})
const p={workspace:'qa-shop',actor:'qa-user',orderId:'qa-order',payload:body}
assert.notEqual(returnPendingKey('qa-shop','qa-user'),returnPendingKey('other','qa-user'))
assert.deepEqual(restorePendingReturn(JSON.stringify(p),'qa-shop','qa-user'),p)
assert.equal(restorePendingReturn(JSON.stringify(p),'other','qa-user'),null)
assert.equal(restorePendingReturn(JSON.stringify(p),'qa-shop','other'),null)
assert.equal(restorePendingReturn('{broken','qa-shop','qa-user'),null)
assert.equal(restorePendingReturn(JSON.stringify({...p,payload:{...body,items:[]}}),'qa-shop','qa-user'),null)
for(const status of [undefined,503,500,429,502,409,400,403])assert.equal(releaseAfterFailure(status,true),false)
for(const status of [undefined,503,500,429,502])assert.equal(releaseAfterFailure(status,false),false)
assert.equal(releaseAfterFailure(409,false),true)
const src=readFileSync(new URL('../pages/orders/returns.vue',import.meta.url),'utf8')
assert.match(src,/pendingReturn\.value\?\?/);assert.match(src,/body:p\.payload/);assert.match(src,/retry:0/);assert.match(src,/sessionStorage\.setItem/)
const pos=readFileSync(new URL('../pages/pos.vue',import.meta.url),'utf8')
assert.match(pos,/return stock\.available\(/)
assert.match(pos,/sort\(\(a,b\)=>Number\(readyToSell\(b\)\)-Number\(readyToSell\(a\)\)\)/)
console.log('PASS return retries preserve immutable request across reload; POS uses location SKU evidence')
const saveSource=src.slice(src.indexOf('async function save(){'),src.indexOf('watch(()=>activeAccount.value?.id'))
const saveJS=ts.transpile(saveSource,{target:ts.ScriptTarget.ES2022})
const makeRef=value=>({value})
const requests=[]
let persisted=null,loads=0
const scope={
  activeAccount:makeRef({id:'qa-shop'}),user:makeRef({id:'qa-user'}),can:()=>true,saving:makeRef(false),valid:makeRef(true),pendingReturn:makeRef(null),chosen:makeRef('qa-order'),note:makeRef('QA only'),lines:makeRef([{orderItemId:'qa-item',sellable:1,damaged:0,lost:0}]),confirm:makeRef(true),error:makeRef(''),success:makeRef(''),
  returnPayload,returnPendingKey,releaseAfterFailure,crypto:{randomUUID:()=> 'qa-retry-key'},base:'/api/proxy/api/v1/orders',l:o=>o.en,
  persist:p=>{persisted=JSON.parse(JSON.stringify(p));return true},
  clearPending:key=>{assert.equal(key,returnPendingKey('qa-shop','qa-user'));scope.pendingReturn.value=null;persisted=null},
  load:async()=>{loads++},
  $fetch:async(path,opts)=>{assert.equal(path,'/api/proxy/api/v1/orders/qa-order/return-inspections');assert.equal(opts.retry,0);requests.push(JSON.parse(JSON.stringify(opts.body))); if(requests.length===1)throw {statusCode:503};return {id:'qa-inspection'}}
}
const save=Function(...Object.keys(scope),saveJS+'; return save()')
await save(...Object.values(scope))
assert.ok(persisted)
assert.equal(scope.pendingReturn.value.payload.requestKey,'qa-retry-key')
assert.equal(loads,0)
scope.lines.value[0].sellable=8
scope.note.value='changed'
scope.valid.value=false
// Result ambiguous, same payload survives a reload and never uses changed form data.
scope.pendingReturn.value=restorePendingReturn(JSON.stringify(persisted),'qa-shop','qa-user')
await save(...Object.values(scope))
assert.equal(requests.length,2)
assert.deepEqual(requests[0],requests[1])
assert.equal(loads,1)
assert.equal(persisted,null)
assert.equal(scope.pendingReturn.value,null)
console.log('PASS real return save function retries same request after 503 without adding new quantities')
