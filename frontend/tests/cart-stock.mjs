import {readFileSync} from 'node:fs'
import assert from 'node:assert/strict'
import {ref,watch} from 'vue'
import ts from 'typescript'
const source=readFileSync(new URL('../composables/useCartStock.ts',import.meta.url),'utf8')
const exports={}
const account=ref({id:'synthetic'})
const key=(c,s)=>JSON.stringify([c,s])
let rows=[{productId:'qa',warehouseId:'main',quantity:14,skuStock:JSON.stringify({[key('black','M')]:2,[key('black','L')]:3,[key('white','M')]:4,[key('white','L')]:5})}]
const fetcher=async(_url,opts)=>{assert.equal(opts.headers['X-Packdee-Workspace'],'synthetic');return {items:rows}}
new Function('exports','ref','watch','useAuth','$fetch',ts.transpile(source,{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(exports,ref,watch,()=>({activeAccount:account}),fetcher)
const stock=exports.useCartStock()
await stock.refresh(['qa'],'main')
const line={productId:'qa',color:'white',size:'L',quantity:5}
assert.equal(stock.available(line),5)
assert.deepEqual(stock.configured.value,['qa'])
assert.equal(stock.available({...line,color:'black',size:'M'}),2)
assert.equal(stock.available({...line,size:'XL'}),0)
assert.equal(stock.check([line]),true)
assert.equal(stock.check([{...line,quantity:6}]),false)
assert.equal(stock.check([{...line,quantity:3},{...line,quantity:3}]),false)
rows=[{productId:'qa',warehouseId:'main',quantity:14}]
await stock.refresh(['qa'],'main')
assert.equal(stock.available(line),undefined)
assert.equal(stock.check([line]),false)
assert.equal(stock.available({productId:'qa'}),14)
console.log('PASS: selected SKU stock, duplicate quantities, missing SKU maps and workspace header')

rows=[];await stock.refresh(['qa'],'main');assert.deepEqual(stock.configured.value,[]);assert.equal(stock.available({productId:'qa'}),0);console.log('PASS uncounted not treated as configured')
