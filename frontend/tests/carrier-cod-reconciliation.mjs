import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/carrier-cod-reconciliation.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2020}))(exports)
const {compareCarrierCOD}=exports
const report={collectedKip:23948000,collectedThb:0,collectedUsd:0}
const group=(count,kip,thb=0,usd=0)=>({count,kip,thb,usd})
const cod={total:26,covered:26,complete:true,unknown:0,unconfirmed:group(5,2329000),awaitingTransfer:group(0,0),transferred:group(21,21619000)}
assert.deepEqual(compareCarrierCOD(report,cod),[{currency:'LAK',accountCollected:23948000,statementTotal:23948000,difference:0}])
assert.equal(compareCarrierCOD({...report,collectedKip:25486000},cod)[0].difference,-1538000)
assert.deepEqual(compareCarrierCOD(report,{...cod,covered:25,complete:false}),[])
assert.deepEqual(compareCarrierCOD(report,{...cod,unknown:1}),[])
assert.equal(compareCarrierCOD(report,{...cod,transferred:group(21,null)})[0].statementTotal,null)
assert.equal(compareCarrierCOD({...report,collectedThb:0.3},{...cod,unconfirmed:group(5,2329000,0.1),transferred:group(21,21619000,0.2)}).find(r=>r.currency==='THB').difference,0)
console.log('PASS exact provider COD reference comparison, incomplete and unknown values never fabricated')
