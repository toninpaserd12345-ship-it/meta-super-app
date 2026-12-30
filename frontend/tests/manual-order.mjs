import {readFileSync} from 'node:fs'
import {ref,shallowRef} from 'vue'
import ts from 'typescript'
import assert from 'node:assert/strict'
const source=readFileSync(new URL('../pages/orders/index.vue',import.meta.url),'utf8')
const code=source.slice(source.indexOf('async function submitCreateOrder()'),source.indexOf('function openReceipt('))
const js=ts.transpile(code,{target:ts.ScriptTarget.ES2022})
const pending=shallowRef(), dialog=ref(true)
let stockReads=0,attempts=0,first
const scope={
 creating:ref(false),pendingManualOrder:pending,activeAccount:ref({id:'qa-shop'}),can:x=>x==='orders:create',
 orderForm:{customerName:'Fixture',customerPhone:'02012345678',customerAddress:'Synthetic',shippingFee:0,discount:0,warehouseId:'qa-wh',shippingOriginBranchId:'qa-from',rememberOrigin:true,currency:'LAK',paymentStatus:'unpaid',paymentMethod:'COD',deliveryCourier:'Anousith Express',deliveryTracking:'',notes:'QA',items:[{productId:'qa',color:'black',size:'M',quantity:2,unitPrice:100000}]},
 notice:ref(''),noticeType:ref(),validOrderPhone:()=>true,l:x=>x.en,manualStock:{refresh:async()=>{stockReads++},check:()=>stockReads===1},
 manualIds:ref(['qa']),createRequestKey:'fixture-key',formSubtotal:ref(200000),formTotal:ref(200000),draftBranch:ref('qa-dest'),draftCategory:ref('46'),createDialog:dialog,refresh:async()=>{},supportsAutomaticShipping:()=>false,canPrepare:()=>false,prepare:()=>{},
 $fetch:async(path,opts)=>{assert.equal(path,'/api/proxy/api/v1/orders');assert.equal(opts.headers['X-Packdee-Workspace'],'qa-shop');attempts++;const body=JSON.parse(JSON.stringify(opts.body));if(attempts===1){first=body;throw {statusCode:503}}assert.deepEqual(body,first);return {orderNumber:'QA-1',deliveryCourier:'Other'}}
}
const call=Function(...Object.keys(scope),js+'; return submitCreateOrder()')
await call(...Object.values(scope))
assert.ok(pending.value)
await call(...Object.values(scope))
assert.equal(stockReads,1)
assert.equal(attempts,2)
assert.equal(pending.value,undefined)
assert.equal(dialog.value,false)
assert.equal(first.paymentStatus,'unpaid')
assert.equal(first.codAmount,200000)
assert.equal(first.customerAddress,'')
assert.equal(first.branchId,'qa-dest')
assert.equal(first.shippingOriginBranchId,'qa-from')
assert.equal(first.rememberOrigin,true)
console.log('PASS: manual order retry preserves payload and does not recheck deducted stock')
