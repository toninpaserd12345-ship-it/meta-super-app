import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const src=ts.transpile(readFileSync(new URL('../utils/public-order-status.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS})
const mod={exports:{}};new Function('exports',src)(mod.exports)
const {publicOrderStatusLabel:l}=mod.exports
const labels=['packed','awaiting_branch_receipt','branch_received','in_transit','arrived','returning','returned','delivered','carrier_review'].map(l)
assert.equal(new Set(labels).size,labels.length)
assert.equal(l('constructor'),l('invalid'))
assert.equal(l(null),l('invalid'))
assert.equal(l('packed'),'ແພັກສິນຄ້າແລ້ວ')
console.log('PASS public tracking status labels distinguish verified shipping steps')
