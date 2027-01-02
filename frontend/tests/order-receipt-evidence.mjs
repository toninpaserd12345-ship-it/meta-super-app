import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/order-receipt-evidence.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {orderReceiptEvidence,packingPaymentEvidence}=exports
const o={currency:'LAK',isCod:true,codAmount:112000,carrierReferencePrice:8000,shipmentDraft:{feePaid:false,cod:true,codAmount:112000},paymentStatus:'unpaid',fulfillmentStatus:'confirmed',carrierSyncState:'synced',deliveryTracking:'8260000000001'}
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
assert.equal(orderReceiptEvidence({...o,deliveryTracking:'unverified'},true).trackingVerified,false)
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
assert.match(copied,/tacking_number=8260000000001/)
scope.selectedOrder.value={...data,carrierSyncState:undefined,deliveryTracking:'FAKE-TRACKING',paymentStatus:'refunded'}
await run(...Object.values(scope))
assert.doesNotMatch(copied,/FAKE-TRACKING|tacking_number|120000 LAK/)
assert.match(copied,/Refunded/)
assert.doesNotMatch(copied,/Actual freight/)
console.log('PASS copied customer receipt distinguishes estimate, verified bill link and refund')

const noticeExports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/customer-notice.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(noticeExports)
const {customerNotice,officialNoticeBill}=noticeExports
for(const state of ['pending','attempted','needs_review','sent','window_closed','manual','skipped','unknown','constructor']){
 const notice=customerNotice(state)
 for(const lang of ['lo','th','en'])assert.ok(notice.label[lang])
 assert.equal(notice.tone==='success',state==='sent')
}
assert.match(customerNotice('attempted').hint.en,/before sending again/)
assert.match(customerNotice('needs_review').hint.en,/before sending again/)
const verified={carrierRegistryVerified:true,carrierSyncState:'synced',deliveryCourier:'Anousith Express',deliveryTracking:'1234567890123',carrierBillUrl:'https://app.anousith.express/landing/search_tracking/bill_share?tacking_number=1234567890123'}
assert.equal(officialNoticeBill(verified),verified.carrierBillUrl)
for(const patch of [{carrierRegistryVerified:false},{carrierSyncState:'accepted'},{carrierBillUrl:'https://example.org'},{deliveryTracking:'1234567890124'},{deliveryCourier:'Other'},{carrierBillUrl:verified.carrierBillUrl+'&unexpected=1'}])assert.equal(officialNoticeBill({...verified,...patch}),'')
assert.match(source,/data-testid="bill-notice-status"/)
console.log('PASS customer notice status localization, no false success, official carrier link only')
const billExports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/unified-bills.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(billExports)
const {unifiedBills,billSearch,billStage,billStageMatches,isCurrentCarrierBill,unifiedVisibleBill,carrierParcelStatusKey}=billExports
const orders=[{id:'same',orderNumber:'SALE-1',customerPhone:'02012345678',deliveryTracking:'1234567890123',createdAt:'2026-12-30T10:00:00Z',totalAmount:110000,items:[{productName:'Shirt'}]}]
const parcels=[{_id:'same',trackingId:'1234567890123',linkedOrderId:'same',linkedOrderNumber:'SALE-1',itemValueKIP:112000,originReceiveDate:'2026-12-31T10:00:00Z'},{_id:'same',trackingId:'1234567890123'},{_id:'unlinked',trackingId:'1234567890124',itemStatus:'REQUESTED'}]
const batches=[{id:'same',provider:'Anousith Express',reference:'COD-1',netLak:104000,transferredAt:'2026-12-31T12:00:00Z',lines:[{orderId:'same'}]}]
const rows=unifiedBills(orders,parcels,batches)
assert.equal(rows.length,4)
assert.deepEqual(rows.map(b=>b.kind),['cod','parcel','order','parcel'])
assert.equal(new Set(rows.map(r=>r.key)).size,4)
assert.equal(rows.filter(r=>billSearch(r,'SALE-1')).length,2)
assert.equal(rows.filter(r=>billSearch(r,'1234567890123')).length,2)
assert.equal(rows.filter(r=>billSearch(r,'02012345678')).length,1)
assert.equal(rows.filter(r=>billSearch(r,'COD-1')).length,1)
assert.equal(rows.filter(r=>billSearch(r,'shirt')).length,1)
assert.equal(rows[0].batch.netLak,104000)
assert.equal(rows[1].parcel.itemValueKIP,112000)
assert.equal(rows[2].order.totalAmount,110000)
assert.equal(unifiedBills([],[],[]).length,0)
const register=readFileSync(new URL('../components/UnifiedBillRegister.vue',import.meta.url),'utf8')
assert.match(register,/allowedCarrier\.value\?\$fetch/)
assert.match(register,/allowedCOD\.value\?\$fetch/)
assert.match(register,/key!==revision\|\|workspace!==activeAccount\.value\?\.id/)
assert.match(register,/Anousith data is incomplete/)
assert.match(register,/salesHistoryOrders\(props.orders,activeAccount.value\?\.id/)
console.log('PASS unified bill register keeps distinct records, deduplicates carrier tracking and searches links without combining amounts')

assert.equal(billStage({kind:'parcel',parcel:{itemStatus:'REQUESTED'}}),'waiting')
assert.equal(billStage({kind:'parcel',parcel:{itemStatus:'ORIGIN_BRANCH_RECEIVED_FORWARD'}}),'accepted')
assert.equal(billStage({kind:'parcel',parcel:{itemStatus:'COMPLETED',isBackward:1}}),'returned')
assert.equal(billStage({kind:'parcel',parcel:{itemStatus:'TRANSIT_TO_ORIGIN_BRANCH'}}),'returned')
assert.equal(billStage({kind:'parcel',parcel:{itemStatus:'COMPLETED'}}),'review')
assert.equal(billStage({kind:'parcel',parcel:{itemStatus:'COMPLETED',isBackward:0}}),'completed')
assert.equal(carrierParcelStatusKey({itemStatus:'COMPLETED',isBackward:1}),'RETURN_COMPLETED')
assert.equal(carrierParcelStatusKey({itemStatus:'COMPLETED',isBackward:null}),'COMPLETION_REVIEW')
assert.equal(isCurrentCarrierBill({itemStatus:'RETURN_COMPLETED'}),true)
assert.equal(billStage({kind:'cod'}),'other')
assert.equal(billStage({kind:'order',order:{fulfillmentStatus:'confirmed',carrierSyncState:'accepted'}}),'other')
assert.equal(billStage({kind:'parcel',parcel:{itemStatus:'LOCKED'}}),'preparing')
assert.equal(billStage({kind:'parcel',parcel:{itemStatus:'TRANSIT_TO_DEST_BRANCH'}}),'transit')
assert.equal(billStage({kind:'parcel',parcel:{itemStatus:'DEST_BRANCH_RECEIVED_FORWARD'}}),'destination')
assert.equal(billStage({kind:'order',order:{fulfillmentStatus:'delivered',carrierTrackingStatus:'REQUESTED'}}),'other')
const linkedSales={...orders[0],deliveryCourier:'Anousith Express',carrierSyncState:'synced'}
const linkedRows=unifiedBills([linkedSales],[{...parcels[0],itemStatus:'REQUESTED'}],[])
assert.equal(linkedRows.filter(r=>unifiedVisibleBill(r,'all',linkedRows)).length,1)
assert.equal(linkedRows.filter(r=>unifiedVisibleBill(r,'order',linkedRows)).length,1)
assert.equal(linkedRows.filter(r=>billStage(r)==='waiting').length,1)


const packing={...o,totalAmount:112000,shippingFee:2000,prepaidAmount:0,deliveryCourier:'Anousith Express'}
assert.equal(packingPaymentEvidence(packing,true).payment,'cod')
assert.equal(packingPaymentEvidence(packing,true).freightMode,'recipient')
assert.equal(packingPaymentEvidence(packing,true).includesOrderShipping,true)
assert.equal(packingPaymentEvidence(packing,true).actualDeductions,null)
assert.equal(packingPaymentEvidence({...packing,shipmentDraft:{...packing.shipmentDraft,feePaid:true}},true).freightMode,'shop')
assert.equal(packingPaymentEvidence({...packing,shipmentDraft:undefined},true).freightMode,'unknown')
assert.equal(packingPaymentEvidence({...packing,isCod:false,paymentStatus:'paid',deliveryCourier:'Store Pickup'},false).freightMode,'pickup')
assert.equal(packingPaymentEvidence({...packing,codRecordedGrossLak:112000,codRecordedNetLak:104000},true).actualDeductions,8000)
assert.equal(packingPaymentEvidence({...packing,codAmount:50000},true).includesOrderShipping,false)
assert.equal(packingPaymentEvidence({...packing,paymentStatus:'paid'},true).payment,'paid')
assert.equal(packingPaymentEvidence({...packing,codTransferStatus:'settled'},true).payment,'cod_review')
console.log('PASS packing payment cues distinguish payer, COD, paid and recorded deductions')

const {salesHistoryOrders}=billExports
const saleFixtures=[{id:'pos',accountId:'shop',origin:'pos'},{id:'chat',accountId:'shop',origin:'live_chat'},{id:'foreign',accountId:'other',origin:'pos'}]
assert.deepEqual(salesHistoryOrders(saleFixtures,'shop',true).map(o=>o.id),['pos'])
assert.deepEqual(salesHistoryOrders(saleFixtures,'shop',false).map(o=>o.id),['pos','chat'])
assert.deepEqual(salesHistoryOrders(saleFixtures,undefined,true),[])
assert.match(register,/!props.posOnly&&can\('settings:update'\)/)
assert.match(register,/!props.posOnly&&can\('analytics:read'\)/)
assert.match(source,/:pos-only="posReceiptHistory"/)
assert.match(readFileSync(new URL('../pages/pos.vue',import.meta.url),'utf8'),/query:\{view:'bills',origin:'pos'\}/)
console.log('PASS POS receipt history scopes POS sales, suppresses carrier and COD requests, direct receipt navigation')

const {linkedCarrierOrder,carrierReceiptState,carrierHandoffRows}=billExports
const handed={...linkedSales,dispatchHandoffAt:'2027-01-01T01:00:00Z',carrierParcelId:'same'}
const realParcel={...parcels[0],itemStatus:'TRANSIT_TO_DEST_BRANCH',originReceiveDate:'2027-01-01T03:00:00Z'}
assert.equal(linkedCarrierOrder(realParcel,[handed]),handed)
assert.equal(linkedCarrierOrder({...realParcel,trackingId:'OTHER'},[handed]),undefined)
assert.equal(linkedCarrierOrder({...realParcel,_id:'different'},[handed]),undefined)
assert.equal(linkedCarrierOrder({...realParcel,billSource:'carrier_replacement'},[handed]),undefined)
assert.equal(carrierReceiptState(realParcel),'confirmed')
assert.equal(carrierReceiptState({itemStatus:'REQUESTED'}),'waiting')
assert.equal(carrierReceiptState({itemStatus:'LOCKED'}),'unverified')
assert.equal(carrierReceiptState(undefined),'unverified')
assert.equal(carrierHandoffRows([handed], [realParcel], '2027-01-01',s=>s.slice(0,10))[0].state,'confirmed')
assert.equal(carrierHandoffRows([handed], [], '2027-01-01',s=>s.slice(0,10))[0].state,'unverified')
assert.equal(carrierHandoffRows([{...handed,dispatchHandoffAt:undefined}], [realParcel], '2027-01-01',s=>s.slice(0,10)).length,0)
console.log('PASS handoff counts use verified branch receipt dates and exact order/parcel tracking')

const rekeyed={...realParcel,trackingId:'8260000000009',billSource:'carrier_replacement',associationKind:'carrier_rekey',parentTracking:handed.deliveryTracking,allocations:[{orderItemId:'item-1',quantity:2}]}
const twoItems={...handed,items:[{id:'item-1',quantity:2}]}
assert.equal(carrierHandoffRows([twoItems],[rekeyed],'2027-01-01',s=>s.slice(0,10))[0].state,'confirmed')
assert.equal(carrierHandoffRows([twoItems],[realParcel,rekeyed],'2027-01-01',s=>s.slice(0,10))[0].state,'unverified')
assert.equal(carrierHandoffRows([twoItems],[{...rekeyed,allocations:[{orderItemId:'item-1',quantity:1}]}],'2027-01-01',s=>s.slice(0,10))[0].state,'unverified')
console.log('PASS rekeyed carrier bills reconcile only fully acknowledged allocations; duplicate originals flagged')

const issuedOnly={...handed,dispatchHandoffAt:undefined,carrierSubmittedAt:'2027-01-01T01:00:00Z'}
assert.equal(carrierHandoffRows([issuedOnly],[realParcel],'2027-01-01',s=>s.slice(0,10),'issued').length,1)
assert.equal(carrierHandoffRows([issuedOnly],[realParcel],'2027-01-01',s=>s.slice(0,10),'handoff').length,0)
assert.equal(carrierReceiptState({...realParcel,itemStatus:'REQUESTED'}),'unverified')
console.log('PASS issue-day and physical handoff-day cohorts are separate')

assert.equal(carrierReceiptState({...realParcel,itemStatus:'LOCKED'}),'unverified')

// The current receipt lanes use the exact carrier filters, not local packing.
const providerStages=['TRANSIT_TO_DEST_BRANCH','TRANSIT_TO_ORIGIN_BRANCH','DEST_BRANCH_RECEIVED_FORWARD','ORIGIN_BRANCH_RECEIVED_BACKWARD','DEST_BRANCH_RECEIVED_BACKWARD','ORIGIN_BRANCH_RECEIVED_FORWARD']
for(const itemStatus of providerStages)assert.equal(billStageMatches({kind:'parcel',parcel:{itemStatus}},'accepted'),true)
for(const itemStatus of ['REQUESTED','LOCKED','COMPLETED','UNKNOWN'])assert.equal(billStageMatches({kind:'parcel',parcel:{itemStatus}},'accepted'),false)
assert.equal(billStageMatches({kind:'parcel',parcel:{itemStatus:'REQUESTED'}},'waiting'),true)
assert.equal(isCurrentCarrierBill({itemStatus:'LOCKED'}),false)
assert.equal(isCurrentCarrierBill({itemStatus:'COMPLETED'}),true)
assert.equal(carrierReceiptState({...realParcel,itemStatus:'UNKNOWN'}),'unverified')
console.log('PASS exact Anousith waiting/received filters; no LOCKED active lane; unknown not confirmed')

// The receipt must not label a completed store pickup or POS as a carrier delivery.
const orderPage=readFileSync(new URL('../pages/orders/index.vue',import.meta.url),'utf8')
const fulfillment=orderPage.slice(orderPage.indexOf('function visibleFulfillment'),orderPage.indexOf('const providerLocked'))
assert.match(fulfillment,/o\.deliveryCourier==='Store Pickup'.*Picked up/)
assert.match(fulfillment,/o\.origin==='pos'.*Counter sale fulfilled/)

assert.equal(orderReceiptEvidence({...o,fulfillmentStatus:'returned',returnFee:0},true).returnFee,null)
assert.equal(orderReceiptEvidence({...o,fulfillmentStatus:'returned',returnFee:9000},true).returnFee,9000)

const {receiptShowSubtotal,receiptMethodLabel,receiptCashTender}=exports
const simple={subtotal:100000,totalAmount:100000,discount:0,shippingFee:0}
assert.equal(receiptShowSubtotal(simple),false)
for(const patch of [{discount:1000,totalAmount:99000},{shippingFee:8000,totalAmount:108000},{totalAmount:90000}])assert.equal(receiptShowSubtotal({...simple,...patch}),true)
assert.equal(receiptMethodLabel('cash').lo,'ເງິນສົດ')
assert.equal(receiptMethodLabel('Bank Transfer').en,'Bank transfer')
assert.equal(receiptMethodLabel('transfer').en,'Bank transfer')
assert.equal(receiptMethodLabel('unknown').en,'Method unspecified')
const cash={paymentStatus:'paid',paymentMethod:'cash',cashReceived:100000,changeAmount:0}
assert.deepEqual(receiptCashTender(cash),{received:100000,change:0})
assert.deepEqual(receiptCashTender({...cash,changeAmount:undefined}),{received:100000,change:null})
for(const patch of [{paymentStatus:'refunded'},{paymentStatus:'unpaid'},{paymentMethod:'transfer'},{cashReceived:undefined}])assert.equal(receiptCashTender({...cash,...patch}),null)
assert.match(source,/pdfReceiptRevision.value!==revision/)
assert.match(source,/v-if="receiptShowSubtotal\(selectedOrder\)" class="pos-print-total"/)
console.log('PASS receipt total shown once, localized payment method and recorded cash tender only')

const timingSource=readFileSync(new URL('../utils/carrier-followup.ts',import.meta.url),'utf8')
const timingExports={}
new Function('exports',ts.transpileModule(timingSource,{compilerOptions:{module:ts.ModuleKind.CommonJS}}).outputText)(timingExports)
const {carrierFollowupTotal,validCarrierFollowupCounts}=timingExports
const timing={days3:1,days5:1,days7:1,returning:1,awaitingBranch:1,needsReview:1,transitOverdue:2,pickupOverdue:1}
assert.equal(carrierFollowupTotal(timing),6)
assert.equal(validCarrierFollowupCounts(timing),true)
assert.equal(validCarrierFollowupCounts({...timing,transitOverdue:4}),false)
assert.equal(validCarrierFollowupCounts({...timing,pickupOverdue:undefined}),false)
assert.equal(validCarrierFollowupCounts({...timing,transitOverdue:undefined,pickupOverdue:undefined}),true)
console.log('PASS pickup/transit counts are overlapping breakdowns, not extra notification tasks')
