import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const src=ts.transpile(readFileSync(new URL('../utils/customer-phone-search.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS})
const mod={exports:{}};new Function('exports',src)(mod.exports)
const {matchesCustomerPhone:m}=mod.exports
for(const q of ['12345678','02012345678','020 1234-5678','+856 20 12345678','00856-20-12345678','1234'])assert.equal(m('12345678',q),true,q)
for(const q of ['02012345679','abc','+66 20 12345678',''])assert.equal(m('12345678',q),false,q)
for(const q of ['0301234567','+856301234567'])assert.equal(m('1234567',q),true,q)
assert.equal(m('00000000','02000000000'),false)
console.log('PASS authorized customer list recognizes Lao phone formats and rejects dummy subscribers')
