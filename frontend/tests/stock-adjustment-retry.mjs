import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/stock-adjustment-retry.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {stockAdjustmentStorageKey,restoreStockAdjustment,clearRejectedStockAdjustment}=exports
const body={requestKey:'qa-key',warehouseId:'qa-warehouse',reason:'count',note:'QA',quantity:3,color:'',size:'',counts:[]}
const stored={workspace:'qa-shop',actor:'qa-owner',productId:'qa-product',body}
assert.deepEqual(restoreStockAdjustment(JSON.stringify(stored),'qa-shop','qa-owner'),stored)
assert.equal(restoreStockAdjustment(JSON.stringify(stored),'qa-shop','qa-staff'),null)
assert.equal(restoreStockAdjustment(JSON.stringify(stored),'other','qa-owner'),null)
assert.equal(restoreStockAdjustment('{broken','qa-shop','qa-owner'),null)
assert.notEqual(stockAdjustmentStorageKey('qa-shop','qa-owner'),stockAdjustmentStorageKey('qa-shop','qa-staff'))
for(const status of [400,403,409,422]){assert.equal(clearRejectedStockAdjustment(status,false),true);assert.equal(clearRejectedStockAdjustment(status,true),false)}
for(const status of [undefined,503,502,429])assert.equal(clearRejectedStockAdjustment(status,false),false)
const source=readFileSync(new URL('../pages/products/index.vue',import.meta.url),'utf8')
const code=source.slice(source.indexOf('async function saveWarehouseStock()'),source.indexOf('// Product Detail modal',source.indexOf('async function saveWarehouseStock()')))
const makeRef=value=>({value})
const createScope=()=>{
 const events=[],requests=[]
 const scope={
 activeAccount:makeRef({id:'qa-shop'}),user:makeRef({id:'qa-owner'}),selectedProductForStock:makeRef({id:'qa-product'}),can:()=>true,canAdjust:makeRef(true),stockSaving:makeRef(false),stockLoading:makeRef(false),stockError:makeRef(false),storedAdjustment:makeRef(null),pendingAdjustment:makeRef(null),adjustmentKey:'',
 stockForm:{warehouseId:'qa-warehouse',quantity:3},stockReason:makeRef('count'),stockNote:makeRef('QA'),stockVariants:makeRef([]),variantEntries:makeRef([]),crypto:{randomUUID:()=> 'qa-key'},noticeType:makeRef(''),notice:makeRef(''),l:o=>o.en,errorMessage:()=> 'Rejected',clearRejectedStockAdjustment,setupRequested:makeRef(false),products:makeRef([]),
 persistAdjustment:p=>{scope.storedAdjustment.value=JSON.parse(JSON.stringify(p));events.push('persist');return true},
 clearAdjustment:()=>{scope.storedAdjustment.value=null;scope.pendingAdjustment.value=null;events.push('clear')},
 clearApiCache:()=>events.push('cache'),refresh:async()=>{events.push('read');throw {statusCode:503}},openWarehouseStock:async()=>{},loadSetupStock:async()=>{},
 $fetch:async(path,opts)=>{assert.equal(path,'/api/proxy/api/v1/products/qa-product/stock/adjust');assert.equal(opts.retry,0);requests.push(JSON.parse(JSON.stringify(opts.body)));events.push('write');return {status:'ok'}}
 }
 return {scope,events,requests}
}
const run=Function(...Object.keys(createScope().scope),ts.transpile(code,{target:ts.ScriptTarget.ES2022})+'; return saveWarehouseStock()')
const known=createScope()
await run(...Object.values(known.scope))
assert.deepEqual(known.events,['persist','write','clear','cache','read'])
assert.equal(known.scope.storedAdjustment.value,null)
assert.equal(known.scope.pendingAdjustment.value,null)
assert.equal(known.scope.stockError.value,true)
assert.match(known.scope.notice.value,/Movement saved, but balance refresh failed/)
const ambiguous=createScope()
ambiguous.scope.$fetch=async(path,opts)=>{ambiguous.requests.push(JSON.parse(JSON.stringify(opts.body)));throw {statusCode:ambiguous.requests.length===1?503:403}}
await run(...Object.values(ambiguous.scope))
assert.ok(ambiguous.scope.storedAdjustment.value)
ambiguous.scope.stockForm.quantity=11
ambiguous.scope.stockNote.value='changed'
await run(...Object.values(ambiguous.scope))
assert.deepEqual(ambiguous.requests[0],ambiguous.requests[1])
assert.ok(ambiguous.scope.storedAdjustment.value)
assert.match(source,/setupConfigured\.value\.includes\(p\.id\)/)
assert.match(source,/waiting\?\.body\.warehouseId\|\|preferredWarehouse\|\|setupWarehouse\.value\?\.id/)
console.log('PASS stock recovery keeps exactly one key; confirmed write remains confirmed if read fails')

const {stockMovementMode,validStockMovementQuantity}=exports
assert.equal(stockMovementMode(false,false,false,false),'count')
assert.equal(stockMovementMode(false,true,false,false),'count')
assert.equal(stockMovementMode(true,true,true,false),'count')
assert.equal(stockMovementMode(true,true,true,true),'received')
assert.equal(stockMovementMode(true,false,false,false),'received')
assert.equal(validStockMovementQuantity(0,'count'),true)
assert.equal(validStockMovementQuantity(null,'count'),false)
assert.equal(validStockMovementQuantity(1.5,'count'),false)
assert.equal(validStockMovementQuantity(1000001,'received'),false)
assert.equal(validStockMovementQuantity(0,'received'),false)
assert.equal(validStockMovementQuantity(0,'received',0,true),true)
assert.equal(validStockMovementQuantity(3,'damaged',2),false)
assert.equal(validStockMovementQuantity(2,'damaged',2),true)
assert.match(source,/currentLocation\?\(allocation\[skuKey\(v\)\]/)
console.log('PASS physical-count baseline, unknown vs zero, integer bounds and damage limits')
