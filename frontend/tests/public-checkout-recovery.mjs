import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const src=ts.transpile(readFileSync(new URL('../utils/public-checkout-recovery.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS})
const mod={exports:{}};new Function('exports',src)(mod.exports)
const {readCheckoutOffer:o,recoveredSelection:r,validCheckoutToken:t}=mod.exports
const old={Color:'Black',Size:'M',Quantity:5,Price:100}
const updated=o({name:'QA',currency:'LAK',options:[{Color:'Red',Size:'L',Quantity:1,Price:150},{...old,Quantity:2,Price:120}]})
assert.deepEqual(r(updated,old,4),{index:1,quantity:2})
assert.deepEqual(r(updated,{...old,Size:'XL'},4),{index:-1,quantity:1})
assert.equal(o({name:'QA',currency:'LAK',options:[old,old]}),null)
assert.equal(o({name:'QA',currency:'LAK',options:[{...old,Price:-1}]}),null)
assert.equal(t('f8e69315-2f9f-4dca-a2af-4e93598f0fdd'),true)
assert.equal(t('------------------------------------'),false)
const page=readFileSync(new URL('../pages/checkout.vue',import.meta.url),'utf8')
assert.match(page,/catch \{if\(seq===generation\)await recover\(seq,url\)\}/)
assert.match(page,/busy.value \|\| needsCheck.value/)
console.log('PASS uncertain checkout uses GET reconciliation; updated variants require explicit confirmation')
