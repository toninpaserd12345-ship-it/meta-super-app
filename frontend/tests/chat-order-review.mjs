import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const src=ts.transpile(readFileSync(new URL('../utils/chat-order-review.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022})
const exports={};new Function('exports',src)(exports)
const {snapshotChatOrderReview,newChatOrderMessages,reviewedInboundSequence}=exports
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

const oldPersisted=m('old-persisted','old',{timestamp:String(now-3*3600000),seq_id:7})
const newUnpersisted=m('new-live','new',{mid:'new-live'})
let seqReview=snapshotChatOrderReview('scope-A',[oldPersisted,newUnpersisted],now)
assert.equal(reviewedInboundSequence(seqReview,'scope-A',[oldPersisted,newUnpersisted]),7)
const persisted={...newUnpersisted,seq_id:9}
assert.equal(reviewedInboundSequence(seqReview,'scope-A',[oldPersisted,persisted]),9)
assert.equal(reviewedInboundSequence(seqReview,'scope-B',[oldPersisted,persisted]),0)
const delayedPersisted=m('late-old','change',{timestamp:String(now-3*3600000),seq_id:10})
assert.equal(newChatOrderMessages(seqReview,'scope-A',[oldPersisted,persisted,delayedPersisted]).length,1)
assert.equal(reviewedInboundSequence(seqReview,'scope-A',[oldPersisted,persisted,delayedPersisted]),9)
console.log('PASS durable sequence watermark follows reviewed echoes only and detects late persisted messages')

const replayed={...persisted,review_seq:12}
assert.equal(reviewedInboundSequence(seqReview,'scope-A',[oldPersisted,replayed]),12)
assert.equal(newChatOrderMessages(seqReview,'scope-A',[oldPersisted,replayed]).length,0)
console.log('PASS legacy API duplicate receipts retain newest review sequence without changing read cursor')
const contactPage=readFileSync(new URL('../pages/live-chat.vue',import.meta.url),'utf8')
assert.match(contactPage,/data-testid="apply-new-draft-contact"/)
assert.match(contactPage,/quickOrderForm\.branchId='';preferredDestinationName\.value='';chatDraftBranch\.value=d\.branch/)
assert.match(contactPage,/Keep the unread review gate/)
console.log('PASS latest contact is applied only by staff without consuming unread order review')
