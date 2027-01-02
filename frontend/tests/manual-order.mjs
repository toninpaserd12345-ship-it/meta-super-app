import {readFileSync} from 'node:fs'
import {ref,shallowRef} from 'vue'
import ts from 'typescript'
import assert from 'node:assert/strict'
const source=readFileSync(new URL('../pages/orders/index.vue',import.meta.url),'utf8')
const code=source.slice(source.indexOf('async function submitCreateOrder()'),source.indexOf('async function openReceipt('))
const js=ts.transpile(code,{target:ts.ScriptTarget.ES2022})
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/manual-order-recovery.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {manualRecoveryKey,restoreManualOrder,clearRejectedManual}=exports
const pending=shallowRef(), dialog=ref(true)
assert.notEqual(manualRecoveryKey('a:b','c'),manualRecoveryKey('a','b:c'))
for(const status of [400,403,422,503])assert.equal(clearRejectedManual(status,'',false,false),false)
assert.equal(clearRejectedManual(400,'order_rejected',false,false),true)
assert.equal(clearRejectedManual(400,'order_rejected',true,false),false)
assert.equal(clearRejectedManual(400,'reservation_unavailable',true,false),false)
assert.equal(clearRejectedManual(400,'reservation_unavailable',true,true),true)

let stockReads=0,attempts=0,first
const scope={
 creating:ref(false),pendingManualOrder:pending,manualScope:ref({workspace:'qa-shop',actor:'qa-user'}),manualRecoveryReady:ref(true),can:x=>['orders:create','settings:update'].includes(x),
 orderForm:{customerName:'Fixture',customerPhone:'02012345678',customerAddress:'Synthetic',shippingFee:0,discount:0,warehouseId:'qa-wh',shippingOriginBranchId:'qa-from',rememberOrigin:true,currency:'LAK',paymentStatus:'unpaid',paymentMethod:'COD',deliveryCourier:'Anousith Express',deliveryTracking:'',notes:'QA',items:[{productId:'qa',color:'black',size:'M',quantity:2,unitPrice:100000}]},
 notice:ref(''),noticeType:ref(),validOrderPhone:()=>true,l:x=>x.en,manualStock:{refresh:async()=>{stockReads++},check:()=>stockReads===1},
 manualIds:ref(['qa']),manualDraft:{forget:()=>{}},persistManual:p=>{pending.value=structuredClone(p);return true},clearManual:()=>{pending.value=undefined},checkoutErrorCode:e=>e?.data?.data?.code||'',clearRejectedManual,manualStep:ref(2),crypto:{randomUUID:()=> 'fixture-next'},createRequestKey:'fixture-key',formSubtotal:ref(200000),formTotal:ref(200000),draftBranch:ref('qa-dest'),draftCategory:ref('46'),createDialog:dialog,refresh:async()=>{throw {statusCode:503}},supportsAutomaticShipping:()=>false,canPrepare:()=>false,prepare:()=>{},
 $fetch:async(path,opts)=>{assert.equal(path,'/api/proxy/api/v1/orders');assert.equal(opts.headers['X-Packdee-Workspace'],'qa-shop');attempts++;const body=JSON.parse(JSON.stringify(opts.body));if(attempts===1){first=body;throw {statusCode:503}}assert.deepEqual(body,first);if(attempts===2)throw {statusCode:403};return {id:'qa-order',orderNumber:'QA-1',deliveryCourier:'Other'}}
}
const call=Function(...Object.keys(scope),js+'; return submitCreateOrder()')
await call(...Object.values(scope))
assert.ok(pending.value)
assert.throws(()=>restoreManualOrder(JSON.stringify(pending.value),'qa-shop','other'))
pending.value=restoreManualOrder(JSON.stringify(pending.value),'qa-shop','qa-user')
scope.orderForm.items=[]
await call(...Object.values(scope))
assert.ok(pending.value)
await call(...Object.values(scope))
assert.equal(stockReads,1)
assert.equal(attempts,3)
assert.equal(pending.value,undefined)
assert.equal(dialog.value,false)
assert.equal(scope.noticeType.value,'success')
assert.equal(first.paymentStatus,'unpaid')
assert.equal(first.codAmount,200000)
assert.equal(first.customerAddress,'')
assert.equal(first.branchId,'qa-dest')
assert.equal(first.shippingOriginBranchId,'qa-from')
assert.equal(first.rememberOrigin,true)
console.log('PASS: manual order retry preserves payload and does not recheck deducted stock')

// Exercise the actual external carrier adoption recovery functions with lost
// response, refresh and exact payload replay. No carrier API or real writes.
const carrierSource=readFileSync(new URL('../pages/orders/carrier-inbox.vue',import.meta.url),'utf8')
const carrierCode=carrierSource.slice(carrierSource.indexOf('function adoptIdentity()'),carrierSource.indexOf("let adoptRequest = ''"))+'\n'+carrierSource.slice(carrierSource.indexOf('async function saveAdopt()'),carrierSource.indexOf('onMounted(()=>{restoreAdoption();void load()})'))
const cm={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/carrier-adoption-recovery.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(cm)
const {carrierAdoptionKey,restoreCarrierAdoption,freshAdoptionRejected}=cm
const storage=new Map(),pendingCarrier=shallowRef(null),carrierAdopted=shallowRef(),carrierParcel=shallowRef({trackingId:'synthetic-carrier'}),carrierInbox=shallowRef({rows:[{trackingId:'synthetic-carrier'}]})
const local={getItem:k=>storage.get(k)||null,setItem:(k,v)=>storage.set(k,v),removeItem:k=>storage.delete(k)}
const workspace=ref({id:'fixture-shop'}),actor=ref({id:'fixture-owner'}),version=1
const uuid1='11111111-1111-4111-8111-111111111111',uuid2='22222222-2222-4222-8222-222222222222',uuid3='33333333-3333-4333-8333-333333333333'
let carrierAttempts=0,originalPayload
const carrierScope={
 activeAccount:workspace,user:actor,pendingAdoption:pendingCarrier,recoveryReady:ref(true),recoveryError:ref(''),recoveryBusy:ref(false),localStorage:local,carrierAdoptionKey,restoreCarrierAdoption,freshAdoptionRejected,
 adopted:carrierAdopted,inbox:carrierInbox,rows:ref(carrierInbox.value.rows),closeAdopt:()=>{carrierParcel.value=undefined},adopting:carrierParcel,adoptionVersion:version,adoptReady:ref(true),adoptMode:ref('deduct_now'),adoptConfirmed:ref(true),adoptBusy:ref(false),adoptRequest:uuid1,adoptWarehouse:ref(uuid2),adoptDate:ref('2026-12-30'),shipFee:ref(1000),discount:ref(0),adoptItems:ref([{productId:uuid3,color:'black',size:'L',quantity:2,unitPrice:10000}]),adoptProblem:ref(''),
 tr:(a,b,c)=>c,checkoutErrorCode:e=>e?.data?.data?.code||'',
 $fetch:async(path,opts)=>{assert.equal(path,'/api/proxy/api/v1/anousith/adopt');assert.equal(opts.headers['X-Packdee-Workspace'],'fixture-shop');assert.equal(opts.retry,0);carrierAttempts++;let b=JSON.parse(JSON.stringify(opts.body));if(carrierAttempts===1){originalPayload=b;throw {statusCode:503}}assert.deepEqual(b,originalPayload);return {id:'fixture-existing-order',orderNumber:'ORD-RECOVERED'}}
}
const carrierJS=ts.transpile(carrierCode.replaceAll('if(!import.meta.client)return',''),{target:ts.ScriptTarget.ES2022})
const carrierFns=Function(...Object.keys(carrierScope),carrierJS+';return {saveAdopt,restoreAdoption,retryAdoption}')(...Object.values(carrierScope))
await carrierFns.saveAdopt()
assert.ok(pendingCarrier.value)
assert.equal(carrierAttempts,1)
const raw=local.getItem(carrierAdoptionKey('fixture-shop','fixture-owner'))
assert.throws(()=>restoreCarrierAdoption(raw,'fixture-shop','other-owner'))
assert.throws(()=>restoreCarrierAdoption(raw,'foreign-shop','fixture-owner'))
assert.equal(freshAdoptionRejected(503,'',false),false)
assert.equal(freshAdoptionRejected(409,'conflict',true),false)
assert.equal(freshAdoptionRejected(409,'conflict',false),true)
carrierScope.adoptItems.value=[];pendingCarrier.value=null
carrierFns.restoreAdoption()
assert.deepEqual(pendingCarrier.value.payload,originalPayload)
await carrierFns.retryAdoption()
assert.equal(carrierAttempts,2)
assert.equal(carrierAdopted.value.id,'fixture-existing-order')
assert.equal(pendingCarrier.value,null)
assert.equal(storage.size,0)
console.log('PASS external carrier order lost-response recovery, exact payload and workspace isolation')
