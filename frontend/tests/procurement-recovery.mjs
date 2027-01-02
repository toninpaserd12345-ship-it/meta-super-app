import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/procurement-recovery.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(exports)
const {procurementRecoveryScope,readProcurementPending,procurementDigest,sameProcurementPending,procurementConfirmed}=exports
const scope=procurementRecoveryScope('actor','workspace'),storage=new Map(),adapter={getItem:k=>storage.get(k)??null}
const payload={itemId:'item',quantity:1,reference:'private-reference'}
const digest=await procurementDigest('receipts','po',payload)
const p={kind:'receipts',purchaseId:'po',key:'00000000-0000-4000-8000-000000000001',digest}
assert.equal(readProcurementPending(adapter,scope),null)
storage.set(scope,JSON.stringify(p));assert.ok(!storage.get(scope).includes('private-reference'))
assert.deepEqual(readProcurementPending(adapter,scope),p)
assert.equal(readProcurementPending(adapter,procurementRecoveryScope('other','workspace')),null)
assert.equal(sameProcurementPending(p,'receipts','po',await procurementDigest('receipts','po',payload)),true)
assert.equal(sameProcurementPending(p,'receipts','po',await procurementDigest('receipts','po',{...payload,quantity:2})),false)
assert.equal(procurementConfirmed(p,{id:'po',events:[{requestKey:p.key}]}),true)
assert.equal(procurementConfirmed(p,{id:'other',events:[{requestKey:p.key}]}),false)
assert.equal(procurementConfirmed(p,{id:'po',events:[]}),false)
assert.equal(procurementConfirmed({...p,kind:'create',purchaseId:''},{id:'fresh',requestKey:p.key}),true)
storage.set(scope,'{}');assert.throws(()=>readProcurementPending(adapter,scope))
const ui=readFileSync(new URL('../pages/orders/procurement.vue',import.meta.url),'utf8')
assert.match(ui,/localStorage\.setItem\(scope,JSON\.stringify\(next\)\)/)
assert.match(ui,/if\(!procurementConfirmed\(p,updated\)\)throw/)
console.log('PASS persistent scoped purchase key, digest and exact read-back recovery')
