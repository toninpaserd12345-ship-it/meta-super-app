import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/chat-unread.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {unreadCount,latestInboundSeq}=exports
const incoming={platform:'facebook',inbound:true,type:'text'}
const rows=[{...incoming,seq_id:4,mid:'a'},{...incoming,seq_id:5,mid:'b'},{...incoming,seq_id:5,mid:'b'},{...incoming,seq_id:6,inbound:false},{...incoming,seq_id:7,platform:'system'},{...incoming,mid:'new',type:'image'}]
assert.equal(unreadCount(rows,0),3)
assert.equal(unreadCount(rows,4),2)
assert.equal(unreadCount(rows,5),1)
assert.equal(latestInboundSeq(rows),5)
assert.equal(unreadCount([{...incoming,inbound:undefined}],0),0)
const source=readFileSync(new URL('../pages/live-chat.vue',import.meta.url),'utf8')
assert.match(source,/seq_id:Math.max\(prior\?\.seq_id\|\|0,item.seq_id\|\|0\)/)
assert.match(source,/document.visibilityState!=='visible'\|\|!document.hasFocus\(\)/)
assert.match(source,/actor!==user.value\?\.id/)
assert.match(source,/readFilter.value==='unread'/)
console.log('PASS unread counts use actual inbound messages, dedup, persistent sequence and visible read guard')
