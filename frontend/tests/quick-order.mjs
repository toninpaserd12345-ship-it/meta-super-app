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
const [productId,warehouseId,id,requestKey,secondID]=process.argv.slice(2)
const product={id:productId,salePrice:100,currency:'LAK',variants:JSON.stringify([{color:'red',size:'M',quantity:2,price:105}])}
const second=secondID?{id:secondID,salePrice:200,currency:'LAK',variants:'[]'}:undefined
let body,attempts=0,stockReads=0
const scope={
  sendConfirmation:ref(true),
  computed,ref,quickWarehouse:ref(warehouseId),quickIds:ref([productId,secondID].filter(Boolean)),quickStock:{check:()=>stockReads<=1,refresh:async()=>{stockReads++}},pendingQuickOrder:ref(),l:x=>x.en,validOrderPhone:phoneExports.validOrderPhone,requestKey,selectedOrderProduct:ref(product),products:ref(second?[product,second]:[product]),extraItems:ref(second?[{key:'second',productId:second.id,color:'',size:'',quantity:2}]:[]),activeSenderSummary:ref({key:'test',senderId:'test',pageId:'page',platform:'facebook'}),warehouses:ref([{id:warehouseId}]),
  quickOrderForm:{productId,quantity:1,color:'red',size:'M',deliveryCourier:'HAL Logistics'},activeSender:ref('test'),
  recipient:{name:'Synthetic',address:'Fixture',phone:'02012345678',method:'cod'},
  conversations:ref({}),leads:ref({test:{id,pageId:'page'}}),submittingOrder:ref(false),
  conversationKey:(page,sender)=>JSON.stringify([page,sender]),linkedOrder:ref(),activeAccount:ref({id:'local'}),shippingOrder:ref(),supportsAutomaticShipping:c=>c==='Anousith Express',nextTick:async()=>{},orderError:ref(''),quickOrderDialog:ref(true),statusNotice:ref(''),loadError:ref(''),setTimeout:()=>{},
  $fetch:async(path,options)=>{
    assert.equal(path,'/api/proxy/api/v1/orders')
    assert.equal(options.method,'POST')
    assert.equal(options.headers['X-Packdee-Workspace'],'local')
    attempts++;if(attempts===1){body=JSON.parse(JSON.stringify(options.body));throw {statusCode:503}}
    assert.deepEqual(JSON.parse(JSON.stringify(options.body)),body)
    body={...options.body,creatorId:"spoofed",origin:"spoofed",customerPlatform:"spoofed"}
    return {id:'fixture',accountId:'local',deliveryCourier:'HAL Logistics',senderId:'test',fulfillmentStatus:'confirmed',orderNumber:'TEST',totalAmount:105,currency:'LAK'}
  }
}
const run=Function(...Object.keys(scope),js+';return submitQuickOrder()')
await run(...Object.values(scope))
assert.ok(scope.pendingQuickOrder.value)
await run(...Object.values(scope))
assert.equal(attempts,2)
assert.equal(stockReads,1)
assert.equal(scope.pendingQuickOrder.value,undefined)
assert.equal(scope.quickOrderDialog.value,false)
assert.equal(body.items[0].unitPrice,105)
assert.equal(body.items.length,second?2:1)
if(second){assert.equal(body.items[1].productId,second.id);assert.equal(body.items[1].quantity,2);assert.equal(body.items[1].unitPrice,200)}
assert.equal(scope.linkedOrder.value.id,'fixture')
assert.equal(body.deliveryCourier,'HAL Logistics')
assert.equal(scope.shippingOrder.value,undefined)
process.stdout.write(JSON.stringify(body))
