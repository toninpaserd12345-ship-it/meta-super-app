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

const liveChat=readFileSync(new URL('../pages/live-chat.vue',import.meta.url),'utf8')
assert.match(liveChat,/<textarea\s+ref="composerInput"/)
assert.match(liveChat,/inputmode="text"\s+enterkeyhint="send"/)
assert.match(liveChat,/watch\(\[composerInput,inputMessage\],fitComposer/)
assert.doesNotMatch(liveChat,/mobile-business-actions/)
assert.doesNotMatch(liveChat,/ChatWebKeyboard|webKeyboardMode/)
assert.match(liveChat,/v-if="!mobileInbox\|\|!activeSender" class="chat-sidebar"/)
assert.match(liveChat,/savedConversationScroll/)
assert.match(liveChat,/nextTick\(\(\)=>\{if\(activeSender.value===senderId\)focusComposer\(\)\}\)/)
assert.match(liveChat,/const goBackToList = \(\) => \{\s*composerInput.value\?\.blur\(\)/)
assert.match(liveChat,/v-memo="\[msg,joinsPrevious,joinsNext,activeSenderSummary\?\.senderPic,locale,isMounted\]"/)
console.log('PASS native composer and mobile message rendering isolation')
