// Exercise the real Vue setup in SSR, without a DOM, credentials or network.
import { readFileSync } from 'node:fs'
import assert from 'node:assert/strict'
import { parse, compileScript } from 'vue/compiler-sfc'
import { renderToString } from 'vue/server-renderer'
import * as vue from 'vue'
import ts from 'typescript'

const filename='components/AnousithShipmentPreparation.vue'
const {descriptor}=parse(readFileSync(filename,'utf8'),{filename})
const script=compileScript(descriptor,{id:'shipment'})
const js=ts.transpileModule(script.content,{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}}).outputText
const phoneExports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/order-phone.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(phoneExports)
const calls=[],exports={},activeAccount=vue.ref({id:'shop'})
const inject={exports,require:name=>name==='vue'?vue:name.includes('order-phone')?phoneExports:{},useLocale:()=>({l:x=>x.en}),useAuth:()=>({activeAccount}),
  $fetch:async(path,opts)=>{calls.push({path,...opts});return {state:'accepted',parcelId:'fixture-id'}},...Object.fromEntries(['ref','reactive','computed','nextTick','onMounted'].map(k=>[k,vue[k]]))}
new Function(...Object.keys(inject),js)(...Object.values(inject))
const component=exports.default
const order={id:'synthetic',pageId:'fixture-page',senderId:'fixture-sender',customerPlatform:'facebook',customerName:'Fixture',customerPhone:'02012345678',items:[{productName:'Scarf',color:'black',size:'M',quantity:2,weightKg:0.25,packageLengthCm:25,packageWidthCm:20,packageHeightCm:5}],currency:'LAK',subtotal:100000,discount:0,shippingFee:2000,totalAmount:102000,isCod:true,codAmount:102000,branchId:'to',shippingOriginBranchId:'from',shippingOriginBranchName:'Fixture origin',carrierCategoryId:'46'}
let vm,saved=0
const app=vue.createSSRApp({...component,setup(props,ctx){vm=component.setup(props,ctx);return ()=>vue.h('div',vm.draft.recipient)}},
 {order,onSaved:()=>saved++})
assert.match(await renderToString(app),/Fixture/)
assert.equal(vm.draft.parcelName,'Scarf · black · M · × 2')
assert.equal(vm.draft.weightKg,0.5)
assert.equal(vm.draft.lengthCm,25)
assert.equal(vm.draft.widthCm,20)
assert.equal(vm.draft.heightCm,10)
assert.equal(vm.draft.originBranchId,'from')
assert.equal(vm.from.value,'Fixture origin')
assert.equal(vm.draft.codAmount,102000)
assert.equal(vm.draft.autoSendBill,true)
assert.equal(vm.destinationDue.value,null)
vm.origin.value={selected:{name:'Fixture origin',provinceId:'1'}}
vm.destination.value={selected:{name:'Fixture destination',provinceId:'1'}}
Object.assign(vm.draft,{lengthCm:20,widthCm:10,heightCm:10})
assert.equal(vm.destinationDue.value,110000)
vm.draft.feePaid=true
assert.equal(vm.destinationDue.value,102000)
vm.draft.feePaid=false
assert.equal(vm.currencyAmount(vm.draft.codAmount),'102,000 LAK')
assert.equal(vm.currencyAmount(order.shippingFee),'2,000 LAK')
vm.draft.heightCm=null
await vm.save()
assert.ok(vm.error.value)
assert.equal(vm.reviewing.value,false)
Object.assign(vm.draft,{originBranchId:'from',lengthCm:20,widthCm:10,heightCm:10,weightKg:1})
vm.phone.value='2000000000'
await vm.save()
assert.equal(vm.reviewing.value,false)
assert.equal(calls.length,0)
vm.phone.value='2012345678'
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
assert.deepEqual(Object.keys(call.body).sort(),['branchId','carrierCategoryId','deliveryCourier','rememberOrigin','shipmentDraft'])
assert.equal(call.body.branchId,'to')
assert.equal(call.body.rememberOrigin,false)
assert.equal(call.body.shipmentDraft.originBranchId,'from')
assert.equal(call.body.shipmentDraft.codAmount,102000)
assert.equal(call.body.shipmentDraft.autoSendBill,true)
assert.equal(call.body.shipmentDraft.phone,'+8562012345678')
calls.length=0
vm.rememberOrigin.value=true
await vm.save(true)
assert.equal(calls.length,2)
assert.equal(calls[1].path,'/api/shipping/synthetic')
assert.equal(calls[1].body.confirm,true)
assert.equal(calls[1].retry,0)
console.log('PASS carrier-specific shipment prefill, validation, review, tenant change, single draft write and explicit sync')
