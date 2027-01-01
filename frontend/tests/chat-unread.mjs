import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/chat-unread.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {unreadCount,latestInboundSeq,normalizeChatTime,mergeChatSeq,isOutgoing}=exports
const incoming={platform:'facebook',inbound:true,type:'text'}
const rows=[{...incoming,seq_id:4,mid:'a'},{...incoming,seq_id:5,mid:'b'},{...incoming,seq_id:5,mid:'b'},{...incoming,seq_id:6,inbound:false},{...incoming,seq_id:7,platform:'system'},{...incoming,mid:'new',type:'image'}]
assert.equal(unreadCount(rows,0),3)
assert.equal(unreadCount(rows,4),2)
assert.equal(unreadCount(rows,5),1)
assert.equal(latestInboundSeq(rows),5)
assert.equal(unreadCount([{...incoming,inbound:undefined}],0),0)
const source=readFileSync(new URL('../pages/live-chat.vue',import.meta.url),'utf8')
assert.match(source,/seq_id:mergeChatSeq\(prior\?\.seq_id,item.seq_id\)/)
assert.equal(normalizeChatTime('1798650000'),1798650000000)
assert.equal(normalizeChatTime('1798650000000'),1798650000000)
assert.equal(mergeChatSeq(5,undefined),5)
assert.equal(mergeChatSeq(5,7),5)
assert.equal(unreadCount([{...incoming,mid:'dup',seq_id:4},{...incoming,mid:'dup',seq_id:9}],4),0)
assert.equal(isOutgoing({platform:'facebook',inbound:false,type:'text'}),false)
assert.equal(isOutgoing({platform:'facebook',inbound:false,mid:'out',type:'text'}),true)
assert.match(source,/document.visibilityState!=='visible'\|\|!document.hasFocus\(\)/)
assert.match(source,/actor!==user.value\?\.id/)
assert.match(source,/readFilter.value==='unread'/)
console.log('PASS unread counts use actual inbound messages, dedup, persistent sequence and visible read guard')

// Internal order notifications are formatted independently of customer text.
const noticeSrc=readFileSync(new URL('../utils/chat-order-notice.ts',import.meta.url),'utf8')
const {displayOrderNotice}=Function(ts.transpile(noticeSrc.replace('export function','function'),{target:ts.ScriptTarget.ES2022})+';return {displayOrderNotice}')()
assert.equal(displayOrderNotice('⚡ ອໍເດີໃໝ່ ORD-20270102-TEST: 100000.00 LAK','order_created','system'),'ອໍເດີໃໝ່ ORD-20270102-TEST: 100,000 LAK')
assert.equal(displayOrderNotice('100000.00 LAK','text','whatsapp'),'100000.00 LAK')
