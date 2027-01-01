import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/chat-links.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(exports)
const {splitChatLinks,singleNativeChatLink}=exports
let p=splitChatLinks('Order: https://example.invalid/checkout#token. Thanks')
assert.equal(p.filter(x=>x.url).length,1)
assert.equal(p.find(x=>x.url).url,'https://example.invalid/checkout#token')
assert.equal(p.map(x=>x.text).join(''),'Order: https://example.invalid/checkout#token. Thanks')
assert.equal(splitChatLinks('javascript:alert(1)').some(x=>x.url),false)
assert.equal(splitChatLinks('https://user:secret@example.invalid').some(x=>x.url),false)
assert.equal(splitChatLinks('https://app.anousith.express/landing/search_tracking/bill_share?tacking_number=123').find(x=>x.url).host,'app.anousith.express')
console.log('PASS safe clickable customer link parts')

assert.deepEqual(singleNativeChatLink('TEST: https://example.invalid/a.'),{url:'https://example.invalid/a',host:'example.invalid'})
assert.equal(singleNativeChatLink('http://example.invalid/a'),undefined)
assert.equal(singleNativeChatLink('https://example.invalid/a https://example.invalid/b'),undefined)
assert.equal(singleNativeChatLink('https://user:secret@example.invalid'),undefined)
assert.equal(singleNativeChatLink('x'.repeat(650)+' https://example.invalid'),undefined)
console.log('PASS explicit single native CTA link validation')

const composer={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/chat-composer.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(composer)
assert.equal(composer.canSubmitComposer({key:'Enter'}),true)
assert.equal(composer.canSubmitComposer({key:'Enter',isComposing:true}),false)
assert.equal(composer.canSubmitComposer({key:'Enter',keyCode:229}),false)
assert.equal(composer.canSubmitComposer({key:'Enter',shiftKey:true}),false)
assert.equal(composer.shouldClearComposerDraft('old','old',false),true)
assert.equal(composer.shouldClearComposerDraft('new draft','old',false),false)
assert.equal(composer.shouldClearComposerDraft('draft','draft',true),false)
console.log('PASS composer IME and in-flight draft protection')

const web={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/web-keyboard.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(web)
assert.equal(web.preferWebKeyboard('Mozilla iPhone',null),true)
assert.equal(web.preferWebKeyboard('Mozilla iPhone','native'),false)
assert.equal(web.preferWebKeyboard('Android',null),false)
assert.equal(web.preferWebKeyboard('Android','web'),true)
assert.ok(web.keyboardRows('lo',false,false).flat().includes('ສ'))
assert.ok(web.keyboardRows('th',false,false).flat().includes('ส'))
assert.ok(web.keyboardRows('en',true,false).flat().includes('A'))
assert.ok(web.keyboardRows('lo',false,true).flat().includes('📦'))
assert.deepEqual(web.applyKeyboardEdit('ສະບ',3,3,'າ'),{value:'ສະບາ',cursor:4})
assert.deepEqual(web.applyKeyboardEdit('ກ້',2,2,'Backspace'),{value:'ກ',cursor:1})
assert.deepEqual(web.applyKeyboardEdit('a❤️',3,3,'Backspace'),{value:'a',cursor:1})
assert.deepEqual(web.applyKeyboardEdit('abc',1,2,'ກ'),{value:'aກc',cursor:2})
assert.deepEqual(web.applyKeyboardEdit('📦a',2,2,'ArrowLeft'),{value:'📦a',cursor:0})
assert.deepEqual(web.applyKeyboardEdit('',0,0,'Backspace',true),{value:'Backspace',cursor:9})
console.log('PASS web keyboard default/fallback, multilingual keys, selection, marks and emoji')

assert.equal(web.keyboardPlatform('Mozilla Android 15'),'android')
assert.equal(web.keyboardPlatform('Mozilla iPhone'),'ios')
assert.equal(web.nextKeyboardLanguage('lo'),'th')
assert.equal(web.nextKeyboardLanguage('th'),'en')
assert.equal(web.nextKeyboardLanguage('en'),'lo')
assert.ok(web.keyboardEmojiRows().flat().includes('📦'))
console.log('PASS platform-specific keyboard and cyclic language selection')

assert.equal(web.shouldOpenWebKeyboardOnConversation('conversation',true,true),true)
assert.equal(web.shouldOpenWebKeyboardOnConversation(null,true,true),false)
assert.equal(web.shouldOpenWebKeyboardOnConversation('conversation',false,true),false)
assert.equal(web.shouldOpenWebKeyboardOnConversation('conversation',true,false),false)
console.log('PASS automatic Web Keyboard only on mobile conversation with saved Web mode')
