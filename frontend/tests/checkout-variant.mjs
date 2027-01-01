import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/checkout-variant.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {initialCheckoutVariant}=exports
const p={colors:'Black,White',sizes:'M,L',variants:JSON.stringify([{color:'Black',size:'M',quantity:0},{color:'Black',size:'L',quantity:2},{color:'White',size:'M',quantity:5}])}
assert.deepEqual(initialCheckoutVariant(p),{color:'Black',size:'L'})
assert.deepEqual(initialCheckoutVariant(p,1,v=>v.color==='White'?4:0),{color:'White',size:'M'})
assert.deepEqual(initialCheckoutVariant({colors:'Red',sizes:'M'}),{color:'Red',size:'M'})
assert.deepEqual(initialCheckoutVariant(undefined),{color:'',size:''})
console.log('PASS choose available variant, preserve valid combinations and warehouse availability')
