import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const src=ts.transpile(readFileSync(new URL('../utils/chat-order-review.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022})
const exports={};new Function('exports',src)(exports)
const {snapshotChatOrderReview,newChatOrderMessages}=exports
const now=Date.parse('2027-01-02T11:00:00Z')
const m=(id,message,extra={})=>({id,platform:'facebook',type:'text',inbound:true,message,timestamp:String(now-1000),...extra})
const first=m('1','shirt M')
let review=snapshotChatOrderReview('scope-A',[first],now)
assert.equal(newChatOrderMessages(review,'scope-A',[first]).length,0)
const changed=m('2','change to L',{timestamp:String(now+1000)})
assert.equal(newChatOrderMessages(review,'scope-A',[first,changed,changed]).length,1)
assert.equal(newChatOrderMessages(review,'scope-B',[first,changed]).length,0)
assert.equal(newChatOrderMessages(review,'scope-A',[m('old','old',{timestamp:String(now-3*3600000)}),m('staff','reply',{inbound:false}),m('system','order',{platform:'system'})]).length,0)
const delayed=m('3','cancel',{timestamp:String(now-10000)})
assert.equal(newChatOrderMessages(review,'scope-A',[first,delayed,changed]).length,2)
review=snapshotChatOrderReview('scope-A',[first,changed,delayed],now+1000)
assert.equal(newChatOrderMessages(review,'scope-A',[first,changed,delayed]).length,0)
assert.equal(newChatOrderMessages(review,'scope-A',[first,changed,delayed,m('4','photo',{type:'image',timestamp:String(now+2000)})]).length,1)
assert.equal(review.through,now+1000)
console.log('PASS new inbox messages invalidate a draft until explicit review, replay/old/outgoing/cross-chat excluded')
