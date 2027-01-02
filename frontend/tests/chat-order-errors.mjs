import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/chat-order-recovery.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {chatOrderRejectionReason,chatOrderRejectionLabels}=exports
assert.equal(chatOrderRejectionReason({data:{data:{reason:'stock'}}}),'stock')
assert.equal(chatOrderRejectionReason({data:{reason:'delivery'}}),'delivery')
assert.equal(chatOrderRejectionReason({data:{reason:'private SQL'}}),'unknown')
assert.match(chatOrderRejectionLabels.stock.en,/Stock/)
const source=readFileSync(new URL('../pages/live-chat.vue',import.meta.url),'utf8')
assert.match(source,/canReply.value&&can\('orders:create'\)/)
assert.match(source,/can\('pages:connect'\)\|\|can\('chat:send'\)/)
assert.match(source,/if\(resumeRejectedQuick.value\)\{if\(!orderReview.value\|\|orderReview.value.scope!==orderReviewScope.value\)orderReview.value=snapshotChatOrderReview\([^\n]+;quickStep.value=1;return\}/)
assert.match(source,/if\(!wasPending&&activeSender.value===key\)/)
assert.match(source,/requestKey=crypto.randomUUID\(\)[\s\S]*?resumeRejectedQuick.value=true[\s\S]*?quickOrderDialog.value=true/)
console.log('PASS safe correction reason, preserved draft and both existing claims')
