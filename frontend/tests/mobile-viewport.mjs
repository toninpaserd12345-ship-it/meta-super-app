import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/mobile-viewport.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {keyboardViewport,conversationViewportHeight,conversationViewportTop}=exports
const normal={width:390,layoutHeight:844,normalHeight:844,visualHeight:844,offsetTop:0,scale:1,editing:false}
assert.equal(keyboardViewport(normal).keyboard,false)
assert.deepEqual(keyboardViewport({...normal,editing:true,visualHeight:470,offsetTop:38}),{keyboard:true,height:470,top:38})
assert.deepEqual(keyboardViewport({...normal,editing:true,layoutHeight:470,visualHeight:470}),{keyboard:true,height:470,top:0})
assert.equal(keyboardViewport({...normal,editing:true,visualHeight:790}).keyboard,false)
assert.equal(keyboardViewport({...normal,editing:true,scale:2,visualHeight:410}).keyboard,false)
assert.equal(keyboardViewport({...normal,width:1024,editing:true,visualHeight:470}).keyboard,false)
assert.equal(keyboardViewport({...normal,editing:false,visualHeight:470}).keyboard,false)
console.log('PASS mobile visual viewport keyboard, zoom, desktop and browser chrome cases')

assert.equal(keyboardViewport({...normal,editing:false,wasKeyboardOpen:true,visualHeight:470}).keyboard,true)
assert.equal(keyboardViewport({...normal,editing:false,wasKeyboardOpen:true,visualHeight:844}).keyboard,false)
assert.equal(conversationViewportHeight(844,470,1),470)
assert.equal(conversationViewportHeight(470,470,1),470)
assert.equal(conversationViewportHeight(844,400,2),844)
assert.equal(conversationViewportHeight(844,0,1),844)
assert.equal(conversationViewportTop(510,1),510)
assert.equal(conversationViewportTop(-8,1),0)
assert.equal(conversationViewportTop(510,2),0)
console.log('PASS visual viewport survives transient iOS blur, pan and respects zoom')

// Scoped Vue CSS must never compile a descendant selector into a root-only
// selector: hiding the HTML element blurs the native iOS input immediately.
const {parse,compileStyle}=await import('@vue/compiler-sfc')
for(const file of ['../pages/live-chat.vue','../pages/auto-replies.vue','../pages/replies/[id].vue']){
  const filename=new URL(file,import.meta.url).pathname
  const {descriptor}=parse(readFileSync(filename,'utf8'),{filename})
  for(const style of descriptor.styles.filter(x=>x.scoped&&x.content.includes('packdee-keyboard-open'))){
    const compiled=compileStyle({source:style.content,filename,id:'data-v-keyboard-qa',scoped:true})
    assert.equal(compiled.errors.length,0)
    const selectors=[...compiled.code.matchAll(/html\.packdee-keyboard-open[^{}]*\{/g)].map(m=>m[0].slice(0,-1).trim())
    assert.ok(selectors.length>0,filename)
    assert.ok(selectors.every(selector=>selector.startsWith('html.packdee-keyboard-open ')),JSON.stringify(selectors))
    assert.ok(selectors.every(selector=>selector.trim()!=='html.packdee-keyboard-open'),filename)
  }
}
console.log('PASS compiled keyboard rules target descendants, never the HTML root')
