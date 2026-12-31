import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const raw=readFileSync(new URL('../config/icon-glyphs.ts',import.meta.url),'utf8')
const js=ts.transpile(raw,{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022})
const resolve={};Function('exports',js)(resolve)
const glyphs=resolve.packdeeGlyphs
const nav=readFileSync(new URL('../config/navigation.ts',import.meta.url),'utf8')
for(const [,name] of nav.matchAll(/icon: '([^']+)'/g))assert.ok(glyphs[name],'navigation icon: '+name)
for(const [name,d] of Object.entries(glyphs)){assert.match(name,/^mdi-[a-z0-9-]+$/);assert.match(d,/^[Mm]/);assert.doesNotMatch(d,/[<>"']/)}
assert.notEqual(glyphs['mdi-robot'],glyphs['mdi-robot-off-outline'])
assert.notEqual(glyphs['mdi-plus'],glyphs['mdi-plus-circle-outline'])
for(const name of ['mdi-facebook','mdi-whatsapp','mdi-instagram','mdi-facebook-messenger'])assert.equal(glyphs[name],undefined,'preserve recognized brand marks')
const total=Object.keys(glyphs).length,unique=new Set(Object.values(glyphs)).size
assert.ok(total>=140&&unique>=60)
console.log('PASS '+unique+' original vector glyphs, '+total+' existing icon names, all navigation and semantic states; brand fallback preserved')
