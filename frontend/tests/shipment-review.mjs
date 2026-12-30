// Exercise the real Vue setup in SSR, without a DOM, credentials or network.
import { readFileSync } from 'node:fs'
import assert from 'node:assert/strict'
import { parse, compileScript } from 'vue/compiler-sfc'
import { renderToString } from 'vue/server-renderer'
import * as vue from 'vue'
import ts from 'typescript'

const filename='components/ShipmentPreparation.vue'
const {descriptor}=parse(readFileSync(filename,'utf8'),{filename})
const script=compileScript(descriptor,{id:'shipment'})
const js=ts.transpileModule(script.content,{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText
const calls=[],exports={},activeAccount=vue.ref({id:'shop'})
const inject={exports,require:name=>name==='vue'?vue:{},useLocale:()=>({l:x=>x.en}),useAuth:()=>({activeAccount}),
  $fetch:(path,opts)=>calls.push({path,...opts}),...Object.fromEntries(['ref','reactive','computed','nextTick'].map(k=>[k,vue[k]]))}
new Function(...Object.keys(inject),js)(...Object.values(inject))
const component=exports.default
const order={id:'synthetic',customerName:'Fixture',customerPhone:'02000000000',items:[{productName:'Scarf'}],currency:'LAK',isCod:true,codAmount:10000}
let vm,saved=0
const app=vue.createSSRApp({...component,setup(props,ctx){vm=component.setup(props,ctx);return ()=>vue.h('div',vm.draft.recipient)}},
 {order,branch:'to',category:'cat',saved:'',onSaved:()=>saved++})
assert.match(await renderToString(app),/Fixture/)
assert.equal(vm.draft.parcelName,'Scarf')
assert.equal(vm.draft.codAmount,10000)
await vm.save()
assert.ok(vm.error.value)
assert.equal(vm.reviewing.value,false)
Object.assign(vm.draft,{originBranchId:'from',lengthCm:10,widthCm:5,heightCm:4,weightKg:1})
await vm.save()
assert.equal(vm.reviewing.value,true)
assert.equal(calls.length,0)
activeAccount.value.id='other'
await vm.save()
assert.equal(calls.length,0)
activeAccount.value.id='shop'
await Promise.all([vm.save(),vm.save()])
assert.equal(calls.length,1)
assert.equal(saved,1)
const [call]=calls
assert.equal(call.method,'PUT')
assert.equal(call.path,'/api/proxy/api/v1/orders/synthetic/status')
assert.equal(call.headers['X-Packdee-Workspace'],'shop')
assert.deepEqual(Object.keys(call.body).sort(),['branchId','carrierCategoryId','deliveryCourier','shipmentDraft'])
assert.equal(call.body.branchId,'to')
assert.equal(call.body.shipmentDraft.originBranchId,'from')
assert.equal(call.body.shipmentDraft.phone,'+8562000000000')
console.log('PASS shipment prefill, validation, review, workspace change, single draft write')
