import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const src=ts.transpile(readFileSync(new URL('../utils/product-share-text.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS})
const mod={exports:{}};new Function('exports',src)(mod.exports)
const {validProductShareText:v}=mod.exports
assert.equal(v('ສິນຄ້າທົດລອງ ແພັກດີ ສີຟ້າ ຂະໜາດກາງ ຄຸນນະພາບດີ ສຳລັບລູກຄ້າ','110,000 ກີບ','ກ'.repeat(1000)),true)
assert.equal(v('ກ'.repeat(121),'',''),false)
assert.equal(v('😀'.repeat(120),'',''),true)
assert.equal(v('ກ','ກ'.repeat(81),''),false)
assert.equal(v('ກ','','ກ'.repeat(1001)),false)
assert.equal(v(' ','',''),false)
console.log('PASS product share uses Unicode character counts instead of UTF-8 byte length')
