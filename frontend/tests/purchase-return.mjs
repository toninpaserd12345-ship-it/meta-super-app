import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/purchase-return.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(exports)
const {purchaseReturnLimits}=exports
const item={quantity:2,received:1,returned:0,landedTotal:100000}
assert.deepEqual(purchaseReturnLimits(item,1,50000),{maxQuantity:1,maxCredit:50000,valid:true})
assert.deepEqual(purchaseReturnLimits(item,2,50000),{maxQuantity:1,maxCredit:0,valid:false})
assert.equal(purchaseReturnLimits(item,1,20000).maxCredit,20000)
assert.equal(purchaseReturnLimits({...item,quantity:3,received:3,returned:1,landedTotal:100},1,100).maxCredit,33)
assert.equal(purchaseReturnLimits({...item,quantity:3,received:3,returned:2,landedTotal:100},1,100).maxCredit,34)
assert.equal(purchaseReturnLimits(item,1,0).maxCredit,0)
for(const n of [-1,0,1.5,NaN,Infinity])assert.equal(purchaseReturnLimits(item,n,50000).valid,false)
const ui=readFileSync(new URL('../pages/orders/procurement.vue',import.meta.url),'utf8')
assert.match(ui,/busy\|\|!returnValid/)
assert.match(ui,/kind==='returns'&&!returnValid.value/)
console.log('PASS exact supplier return quantity, cumulative landed cost and outstanding credit limits')
