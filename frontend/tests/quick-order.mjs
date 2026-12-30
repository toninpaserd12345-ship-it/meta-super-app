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
const [productId,warehouseId,id,requestKey]=process.argv.slice(2)
const product={id:productId,salePrice:100,currency:'LAK',variants:JSON.stringify([{color:'red',size:'M',quantity:2,price:105}])}
let body
const scope={
  computed,requestKey,selectedOrderProduct:ref(product),products:ref([product]),warehouses:ref([{id:warehouseId}]),
  quickOrderForm:{productId,quantity:1,color:'red',size:'M'},activeSender:ref('test'),
  recipient:{name:'Synthetic',address:'Fixture',phone:'000',method:'cod'},
  conversations:ref({}),leads:ref({test:{id,pageId:'page'}}),submittingOrder:ref(false),
  linkedOrder:ref(),activeAccount:ref({id:'local'}),shippingOrder:ref(),supportsAutomaticShipping:c=>c==='Anousith Express',nextTick:async()=>{},orderError:ref(''),quickOrderDialog:ref(true),statusNotice:ref(''),loadError:ref(''),setTimeout:()=>{},
  $fetch:async(path,options)=>{
    assert.equal(path,'/api/proxy/api/v1/orders')
    assert.equal(options.method,'POST')
    body={...options.body,creatorId:"spoofed",origin:"spoofed",customerPlatform:"spoofed"}
    return {id:'fixture',accountId:'local',deliveryCourier:'Anousith Express',senderId:'test',fulfillmentStatus:'confirmed',orderNumber:'TEST',totalAmount:105,currency:'LAK'}
  }
}
await Function(...Object.keys(scope),js+';return submitQuickOrder()')(...Object.values(scope))
assert.equal(scope.quickOrderDialog.value,false)
assert.equal(body.items[0].unitPrice,105)
assert.equal(scope.linkedOrder.value.id,'fixture')
assert.equal(scope.shippingOrder.value.id,'fixture')
process.stdout.write(JSON.stringify(body))
