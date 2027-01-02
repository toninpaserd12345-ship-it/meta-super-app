import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/comment-diagnostic.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {commentIssue,commentNeedsReview,commentIssues}=exports
for(const issue of Object.keys(commentIssues)){
 const label=commentIssue('unknown',{issue})
 assert.ok(label.lo&&label.th&&label.en)
}
assert.match(commentIssue('unknown',{issue:'permission_denied',metaCode:10}).en,/Meta denied/)
assert.match(commentIssue('unknown',undefined).en,/No saved diagnostic/)
assert.equal(commentIssue('sent',{issue:'permission_denied'}),null)
assert.equal(commentIssue('pending',undefined),null)
assert.match(commentIssue('unknown',{issue:'constructor'}).en,/No saved diagnostic/)
assert.equal(commentNeedsReview({publicState:'sent',privateState:'unknown'}),true)
assert.equal(commentNeedsReview({publicState:'sent',privateState:'pending',privateDiagnostic:{issue:'missing_product_text'}}),true)
assert.equal(commentNeedsReview({publicState:'sent',privateState:'sent'}),false)
const source=readFileSync(new URL('../components/CommentInbox.vue',import.meta.url),'utf8')
assert.match(source,/pageId:x.pageId,commentId:x.commentId/)
assert.match(source,/await refreshSelected\(x,true\)/)
assert.match(source,/current\[stateKey\]='unknown'/)
assert.match(source,/privateState==='pending'&&eligiblePrivate.value/)
console.log('PASS safe localized diagnostics, review filter, exact readback and no blind retry')

const {privateCommentWindow,commentWorkLane,commentDisplayState}=exports
const now=Date.parse('2027-01-02T05:00:00Z')
const row={publicState:'sent',privateState:'pending',commentAt:'2027-01-02T04:00:00Z'}
assert.equal(privateCommentWindow(row.commentAt,now),'open')
assert.equal(privateCommentWindow('2026-12-26T05:00:00Z',now),'expired')
for(const value of [null,'invalid','2027-01-02T05:00:01Z','2027-01-02T04:00:00'])assert.equal(privateCommentWindow(value,now),'unverified')
assert.equal(commentWorkLane(row,now),'pending')
assert.equal(commentWorkLane({...row,commentAt:'2026-12-24T05:00:00Z'},now),'sent')
assert.equal(commentWorkLane({...row,commentAt:'2026-12-24T05:00:00Z',privateDiagnostic:{issue:'window_closed'}},now),'sent')
assert.equal(commentWorkLane({...row,commentAt:'2027-01-03T05:00:00Z'},now),'review')
assert.equal(commentWorkLane({...row,publicState:'unknown'},now),'review')
assert.equal(commentWorkLane({...row,privateState:'sent'},now),'sent')
assert.equal(commentDisplayState('pending','private','2026-12-24T05:00:00Z',now),'expired')
assert.equal(commentDisplayState('sent','private','2026-12-24T05:00:00Z',now),'sent')
assert.equal(commentDisplayState('pending','public','2026-12-24T05:00:00Z',now),'pending')
assert.match(source,/privateCommentWindow\(x.commentAt\)!=='open'/)
console.log('PASS private comment window and mutually exclusive action queues')
