// Exercise the actual Live Chat submit function with synthetic refs. Capture
// the body at the Nitro boundary so the Go test can submit it through Fiber.
import { readFileSync } from 'node:fs'
import { ref, computed } from 'vue'
import ts from 'typescript'
import assert from 'node:assert/strict'
const source = readFileSync(new URL('../pages/live-chat.vue',import.meta.url),'utf8')
const part = (start,end) => source.slice(source.indexOf(start),source.indexOf(end,source.indexOf(start)))
const code = part('const quotedPrice =','const selectedOrderTotal') + part('const submitQuickOrder =','\n}\n') + '\n}\n'
const js = ts.transpile(code,{target:ts.ScriptTarget.ES2022})
const phoneExports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/order-phone.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(phoneExports)
assert.equal(phoneExports.validOrderPhone('00000000','Anousith Express'),false)
assert.equal(phoneExports.validOrderPhone('02012345678','Anousith Express'),true)
const draftContact={};new Function('exports',ts.transpile(readFileSync(new URL('../utils/chat-order-suggestion.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(draftContact)
const [productId,warehouseId,id,requestKey,secondID]=process.argv.slice(2)
const recovery={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/chat-order-recovery.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(recovery)
const original=JSON.stringify(['page','test'])
const foreign=JSON.stringify(['other-page','test'])
const pending=ref()

const product={id:productId,salePrice:100,currency:'LAK',variants:JSON.stringify([{color:'red',size:'M',quantity:2,price:105}])}
const second=secondID?{id:secondID,salePrice:200,currency:'LAK',variants:'[]'}:undefined
let body,attempts=0,stockReads=0
const scope={
  sendConfirmation:ref(true),appliedChatSuggestion:ref(null),draftConsumed:ref({}),unreadDraftMessages:ref([]),newDraftMessageLabel:ref('Review new chat'),orderReview:ref({through:Date.now()-1000}),reviewedChatSeq:ref(0),needsDraftHistoryRefresh:ref(false),fetchHistoryAndLeads:async()=>{},
  computed,ref,can:()=>true,quickWarehouse:ref(warehouseId),quickIds:ref([productId,secondID].filter(Boolean)),quickStock:{loading:ref(false),failed:ref(false),configured:ref([productId,secondID].filter(Boolean)),available:()=>5,check:()=>stockReads<=1,refresh:async()=>{stockReads++}},pendingQuickOrder:pending,quickRecoveryReady:ref(true),canOrder:ref(true),quickScope:ref({workspace:'local',actor:'qa-user'}),quickRecoveryNotice:ref(''),recoveredOrder:ref(),quickDraft:{forget:()=>{}},persistQuick:p=>{pending.value=structuredClone(p);return true},clearQuick:()=>{pending.value=undefined},clearRejectedManual:()=>false,checkoutErrorCode:()=>'',l:x=>x.en,validOrderPhone:phoneExports.validOrderPhone,normalizeLaoDraftPhone:draftContact.normalizeLaoDraftPhone,requestKey,selectedOrderProduct:ref(product),products:ref(second?[product,second]:[product]),extraItems:ref(second?[{key:'second',productId:second.id,color:'',size:'',quantity:2}]:[]),activeSenderSummary:ref({key:original,senderId:'test',pageId:'page',platform:'facebook'}),warehouses:ref([{id:warehouseId}]),
  quickOrderForm:{productId,quantity:1,color:'red',size:'M',deliveryCourier:'HAL Logistics'},activeSender:ref(original),
  recipient:{name:'Synthetic',address:'Fixture',phone:'02012345678',method:'cod'},
  conversations:ref({}),leads:ref({[original]:{id,pageId:'page'}}),submittingOrder:ref(false),
  conversationKey:(page,sender)=>JSON.stringify([page,sender]),linkedOrder:ref(),activeAccount:ref({id:'local'}),shippingOrder:ref(),supportsAutomaticShipping:c=>c==='Anousith Express',nextTick:async()=>{},orderError:ref(''),quickOrderDialog:ref(true),statusNotice:ref(''),loadError:ref(''),setTimeout:()=>{},
  $fetch:async(path,options)=>{
    assert.equal(path,'/api/proxy/api/v1/orders')
    assert.equal(options.method,'POST')
    assert.equal(options.headers['X-Packdee-Workspace'],'local')
    attempts++;if(attempts===1){body=JSON.parse(JSON.stringify(options.body));throw {statusCode:503}}
    assert.deepEqual(JSON.parse(JSON.stringify(options.body)),body)
    if(attempts===2)throw {statusCode:403}
    body={...options.body,creatorId:"spoofed",origin:"spoofed",customerPlatform:"spoofed"}
    return {id:'fixture',accountId:'local',deliveryCourier:'HAL Logistics',senderId:'test',fulfillmentStatus:'confirmed',orderNumber:'TEST',totalAmount:105,currency:'LAK',pageId:'page'}
  }
}
const run=Function(...Object.keys(scope),js+';return submitQuickOrder()')
scope.unreadDraftMessages.value=[{id:'new',message:'change size'}]
await run(...Object.values(scope))
assert.equal(attempts,0);assert.equal(stockReads,0);assert.equal(scope.orderError.value,'Review new chat')
scope.unreadDraftMessages.value=[]
await run(...Object.values(scope))
assert.ok(scope.pendingQuickOrder.value)
assert.throws(()=>recovery.restoreChatOrder(JSON.stringify(pending.value),'local','foreign'))
assert.throws(()=>recovery.restoreChatOrder(JSON.stringify({...pending.value,conversation:foreign}),'local','qa-user'))
pending.value=recovery.restoreChatOrder(JSON.stringify(pending.value),'local','qa-user')
scope.activeSender.value=foreign
scope.activeSenderSummary.value={key:foreign,senderId:'test',pageId:'other-page',platform:'facebook'}
await run(...Object.values(scope))
assert.ok(pending.value)
await run(...Object.values(scope))
assert.equal(attempts,3)
assert.equal(stockReads,1)
assert.equal(scope.pendingQuickOrder.value,undefined)
assert.equal(scope.quickOrderDialog.value,false)
assert.equal(body.items[0].unitPrice,105)
assert.equal(body.items.length,second?2:1)
if(second){assert.equal(body.items[1].productId,second.id);assert.equal(body.items[1].quantity,2);assert.equal(body.items[1].unitPrice,200)}
assert.equal(scope.linkedOrder.value,undefined)
assert.equal(scope.recoveredOrder.value.id,'fixture')
assert.equal(body.deliveryCourier,'HAL Logistics')
assert.equal(scope.shippingOrder.value,undefined)
process.stdout.write(JSON.stringify(body))
