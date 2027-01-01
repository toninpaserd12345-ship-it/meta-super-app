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
