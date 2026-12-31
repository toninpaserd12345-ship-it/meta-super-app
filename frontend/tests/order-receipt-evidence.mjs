import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/order-receipt-evidence.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {orderReceiptEvidence}=exports
const o={currency:'LAK',isCod:true,codAmount:112000,carrierReferencePrice:8000,shipmentDraft:{feePaid:false,cod:true,codAmount:112000},paymentStatus:'unpaid',fulfillmentStatus:'confirmed',carrierSyncState:'synced',deliveryTracking:'QA-TEST'}
assert.equal(orderReceiptEvidence(o,true).amountAtDestinationEstimate,120000)
assert.equal(orderReceiptEvidence(o,true).actualFreight,null)
assert.equal(orderReceiptEvidence({...o,actualShipping:7000},true).amountAtDestinationEstimate,120000)
assert.equal(orderReceiptEvidence({...o,shipmentDraft:{...o.shipmentDraft,feePaid:true}},true).amountAtDestinationEstimate,112000)
assert.equal(orderReceiptEvidence({...o,carrierReferencePrice:null},true).amountAtDestinationEstimate,null)
for(const patch of [{currency:'USD'},{paymentStatus:'refunded'},{fulfillmentStatus:'returned'},{fulfillmentStatus:'delivered'},{codTransferStatus:'settled'},{shipmentDraft:undefined},{codAmount:null},{codAmount:50000}]){
  assert.equal(orderReceiptEvidence({...o,...patch},true).amountAtDestinationEstimate,null)
}
assert.equal(orderReceiptEvidence(o,false).amountAtDestinationEstimate,null)
assert.equal(orderReceiptEvidence({...o,carrierSyncState:undefined},true).trackingVerified,false)
assert.equal(orderReceiptEvidence(o,true).trackingVerified,true)
assert.equal(orderReceiptEvidence({...o,isCod:false,paymentStatus:'paid',shipmentDraft:{feePaid:false,cod:false}},true).amountAtDestinationEstimate,8000)
assert.equal(orderReceiptEvidence({...o,actualShipping:0,fees:0},true).fees,0)
console.log('PASS receipt separates order/COD/carrier quote/actual amounts and unverified tracking')

const source=readFileSync(new URL('../pages/orders/index.vue',import.meta.url),'utf8')
const copySource=source.slice(source.indexOf('async function copyReceiptText()'),source.indexOf('const manualOriginName='))
const data={...o,orderNumber:'QA-ONLY',subtotal:110000,shippingFee:2000,discount:0,totalAmount:112000,customerName:'Synthetic QA',customerPhone:'',customerAddress:'',deliveryCourier:'Anousith Express',items:[],createdAt:'',notes:''}
let copied=''
const scope={selectedOrder:{value:data},orderReceiptEvidence,supportsAutomaticShipping:c=>c==='Anousith Express',formatMoney:(n,c)=>String(n)+' '+c,formatDate:()=>'',payment:v=>v.paymentStatus==='refunded'?'Refunded':'COD',initSenderInfo:()=>{},senderShopName:{value:'QA'},senderShopPhone:{value:''},senderShopAddress:{value:''},navigator:{clipboard:{writeText:async t=>{copied=t}}},noticeType:{value:''},notice:{value:''},l:x=>x.en,copiedReceipt:{value:false},setTimeout:()=>{}}
const run=Function(...Object.keys(scope),ts.transpile(copySource,{target:ts.ScriptTarget.ES2022})+'; return copyReceiptText()')
await run(...Object.values(scope))
assert.match(copied,/120000 LAK/)
assert.match(copied,/112000 LAK/)
assert.match(copied,/8000 LAK/)
assert.match(copied,/tacking_number=QA-TEST/)
scope.selectedOrder.value={...data,carrierSyncState:undefined,deliveryTracking:'FAKE-TRACKING',paymentStatus:'refunded'}
await run(...Object.values(scope))
assert.doesNotMatch(copied,/FAKE-TRACKING|tacking_number|120000 LAK/)
assert.match(copied,/Refunded/)
assert.doesNotMatch(copied,/Actual freight/)
console.log('PASS copied customer receipt distinguishes estimate, verified bill link and refund')
