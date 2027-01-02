import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const src=ts.transpile(readFileSync(new URL('../utils/chat-draft-scope.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022})
const exports={};new Function('exports',src)(exports)
const {createScopedComposerDrafts}=exports
const d=createScopedComposerDrafts()
const s=(conversation,workspace='shop',actor='staff')=>({workspace,actor,conversation})
assert.equal(d.switchConversation(s('A'),''),'')
assert.equal(d.switchConversation(s('B'),'private A'),'')
assert.equal(d.switchConversation(s('A'),'private B'),'private A')
assert.equal(d.switchConversation(s('A'),'updated A'),'updated A')
assert.equal(d.switchConversation(s(''),'updated A'),'')
assert.equal(d.switchConversation(s('B'),''),'private B')
assert.equal(d.switchConversation(s('A'),''),'updated A') // sent B is now empty
assert.equal(d.switchConversation(s('B'),''),'')
assert.equal(d.switchConversation(s('A','other-shop'),'other B'),'')
assert.equal(d.switchConversation(s('A','shop'),'other-shop A'),'')
assert.equal(d.switchConversation(s('A','shop','other-staff'),'staff A'),'')
assert.equal(d.switchConversation(s('A','shop','staff'),'other staff'),'')
d.clear()
assert.equal(d.switchConversation(s('B'),'previous session'),'')
const small=createScopedComposerDrafts(1)
small.switchConversation(s('A'),'')
small.switchConversation(s('B'),'A')
small.switchConversation(s('C'),'B')
assert.equal(small.switchConversation(s('A'),'C'),'')
console.log('PASS scoped drafts restore only within same workspace/actor/conversation, clear on send and session switch, bounded memory')
