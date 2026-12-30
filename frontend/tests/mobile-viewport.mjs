import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/mobile-viewport.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {keyboardViewport}=exports
const normal={width:390,layoutHeight:844,normalHeight:844,visualHeight:844,offsetTop:0,scale:1,editing:false}
assert.equal(keyboardViewport(normal).keyboard,false)
assert.deepEqual(keyboardViewport({...normal,editing:true,visualHeight:470,offsetTop:38}),{keyboard:true,height:470,top:38})
assert.deepEqual(keyboardViewport({...normal,editing:true,layoutHeight:470,visualHeight:470}),{keyboard:true,height:470,top:0})
assert.equal(keyboardViewport({...normal,editing:true,visualHeight:790}).keyboard,false)
assert.equal(keyboardViewport({...normal,editing:true,scale:2,visualHeight:410}).keyboard,false)
assert.equal(keyboardViewport({...normal,width:1024,editing:true,visualHeight:470}).keyboard,false)
assert.equal(keyboardViewport({...normal,editing:false,visualHeight:470}).keyboard,false)
console.log('PASS mobile visual viewport keyboard, zoom, desktop and browser chrome cases')
