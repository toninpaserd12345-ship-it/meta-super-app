import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/carrier-history.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const next=exports.nextHistoryStep
const initial={scanId:'',offset:0,restart:false},first={scanId:'one',offset:100,total:203,state:'running'}
assert.deepEqual(next(initial,first),{scanId:'one',offset:100,restart:false})
const cursor=next(initial,first)
assert.deepEqual(next(cursor,{...first,offset:200}),{scanId:'one',offset:200,restart:false})
for(const patch of [{offset:100},{offset:99},{offset:500},{scanId:'two'},{total:20001},{state:'changed'},{offset:100.5}])assert.throws(()=>next(cursor,{...first,...patch}))
assert.deepEqual(next({...cursor,restart:true},{...first,scanId:'two'}),{scanId:'two',offset:100,restart:false})
const proxy=readFileSync(new URL('../server/api/anousith/[...action].ts',import.meta.url),'utf8')
assert.match(proxy,/if\(getHeader\(event,'x-packdee-workspace'\)!==workspace\)/)
assert.match(proxy,/if\(action==='inbox'\|\|history\)requireClaim\(auth,'orders:read'\)/)
assert.match(proxy,/history\?\{workspace,scanId:input.scanId,offset:input.offset,restart:input.restart\}/)
const page=readFileSync(new URL('../pages/orders/carrier-history.vue',import.meta.url),'utf8')
assert.match(page,/const endpoint='\/api\/anousith\/history'/)
assert.match(page,/retry:0/)
assert.match(page,/while\(!stop.value&&seq===generation&&w===activeAccount.value\?\.id\)/)
assert.match(page,/catch\(e\)\{if\(seq===generation\)problem.value=describe\(e\)\}/)
console.log('PASS carrier history cursor, duplicate/stalled/rotated scan detection, tenant scope, explicit pause and no blind retries')

const parse=exports.selectedCarrierTracking
assert.equal(parse('8263654208485'),'8263654208485')
assert.equal(parse('https://app.anousith.express/landing/search_tracking/bill_share?tacking_number=8263654208485'),'8263654208485')
for(const bad of ['https://evil.example/landing/search_tracking/bill_share?tacking_number=8263654208485','https://app.anousith.express/landing/search_tracking/bill_share?tacking_number=8263654208485&tacking_number=8263654208486','bad','http://app.anousith.express/landing/search_tracking/bill_share?tacking_number=8263654208485'])assert.equal(parse(bad),'')
