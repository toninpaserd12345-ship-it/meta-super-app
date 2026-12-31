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
const manifest=JSON.parse(readFileSync(new URL('../public/manifest.webmanifest',import.meta.url),'utf8'))
assert.equal(manifest.short_name,'Packdee')
for(const icon of manifest.icons){
 const [w,h]=icon.sizes.split('x').map(Number)
 const img=readFileSync(new URL('../public'+icon.src.split('?')[0],import.meta.url))
 assert.equal(img.readUInt32BE(16),w);assert.equal(img.readUInt32BE(20),h)
 assert.equal(img[25],2,'opaque RGB icon required')
}
const apple=readFileSync(new URL('../public/apple-touch-icon.png',import.meta.url))
assert.equal(apple.readUInt32BE(16),180);assert.equal(apple.readUInt32BE(20),180);assert.equal(apple[25],2)
const config=readFileSync(new URL('../nuxt.config.ts',import.meta.url),'utf8')
assert.match(config,/rel:'apple-touch-icon',sizes:'180x180',href:'\/apple-touch-icon\.png\?v=3'/)
assert.match(config,/apple-mobile-web-app-title/)
assert.ok(manifest.icons.some(x=>x.purpose==='maskable'&&x.src.includes('maskable')))
console.log('PASS PWA opaque icons, versioned Apple Touch Icon and maskable asset')
