import {readFileSync} from 'node:fs'
import assert from 'node:assert/strict'
import {ref,watch} from 'vue'
import {randomUUID} from 'node:crypto'
import ts from 'typescript'

const source=readFileSync(new URL('../composables/useDraftStockReservation.ts',import.meta.url),'utf8').replace('import.meta.client','false')
const exports={}
let calls=[],lost=true,failRelease=false
const fetcher=async(path,opts)=>{
 calls.push({path,opts})
 assert.equal(opts.headers['X-Packdee-Workspace'],'fixture-shop')
 if(opts.method==='DELETE'){
  if(failRelease)throw {statusCode:503}
  return
 }
 if(lost){lost=false;throw {statusCode:503}}
 return {id:opts.body.requestKey,warehouseId:opts.body.warehouseId,state:'active',expiresAt:new Date(Date.now()+15*60000).toISOString()}
}
new Function('exports','ref','onScopeDispose','$fetch','crypto',ts.transpile(source,{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(exports,ref,()=>{},fetcher,{randomUUID})
const draft=exports.useDraftStockReservation(),items=[{productId:'fixture',color:'Black',size:'M',quantity:2}]
await assert.rejects(()=>draft.acquire('fixture-shop','warehouse',items))
const first=calls[0].opts.body.requestKey
const hold=await draft.acquire('fixture-shop','warehouse',items)
assert.equal(hold.id,first)
assert.deepEqual(calls[0].opts.body,calls[1].opts.body)
failRelease=true
assert.equal(await draft.release(),false)
assert.equal(draft.hold.value.id,first)
failRelease=false
assert.equal(await draft.release(),true)
assert.equal(draft.hold.value,undefined)
const next=await draft.acquire('fixture-shop','warehouse',items)
assert.notEqual(next.id,first)
draft.forget()
assert.equal(draft.hold.value,undefined)
assert.equal(await draft.release(),true)
assert.equal(calls.filter(c=>c.opts.method==='DELETE').length,2)

const src2=readFileSync(new URL('../composables/useCartStock.ts',import.meta.url),'utf8')
const stockExports={}
const key=JSON.stringify(["Black","M"])
new Function('exports','ref','watch','useAuth','$fetch',ts.transpile(src2,{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(stockExports,ref,watch,()=>({activeAccount:ref({id:'fixture-shop'})}),async()=>({items:[{productId:'fixture',warehouseId:'warehouse',quantity:2,skuStock:JSON.stringify({[key]:2}),availableQuantity:0,availableSkuStock:JSON.stringify({[key]:0})}]}))
const stock=stockExports.useCartStock()
await stock.refresh(['fixture'],'warehouse')
assert.equal(stock.available(items[0]),0)
assert.equal(stock.check(items),false)
await stock.refreshLocation('warehouse')
assert.equal(stock.available(items[0]),0)
console.log('PASS: draft network retry, explicit release, renewal, successful checkout forget, reserved SKU availability')
