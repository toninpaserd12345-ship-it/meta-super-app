import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const src=ts.transpile(readFileSync(new URL('../utils/chat-intent.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022})
const exports={};new Function('exports',src)(exports)
const {classifyChatIntent}=exports
const now=Date.parse('2027-01-02T11:00:00Z')
const m=(message,extra={})=>({id:'msg',platform:'facebook',type:'text',inbound:true,timestamp:String(now-1000),message,...extra})
const p=[{id:'shirt',name:'Shirt',code:'SH001',status:'active',currency:'LAK',salePrice:110000,colors:'Black,White',sizes:'M,L',variants:JSON.stringify([{color:'Black',size:'M',price:110000},{color:'White',size:'L',price:120000}])},{id:'pants',name:'Pants',code:'P002',status:'active',currency:'LAK',salePrice:80000}]
const c=(s,context='')=>classifyChatIntent([m(s)],p,context,now)
assert.equal(c('SH001 ราคาเท่าไหร่').kind,'price')
assert.equal(c('SH001 ราคาเท่าไหร่').price,undefined)
assert.equal(c('SH001 Black M ราคาเท่าไหร่').price,110000)
assert.equal(c('P002 ราคาเท่าไหร่','shirt').price,80000)
assert.equal(c('ราคาเท่าไหร่','pants').price,80000)
assert.equal(c('SH001 P002 ราคาเท่าไหร่','pants').productId,undefined)
assert.equal(c('P002 ค่าส่งเท่าไหร่').kind,'shipping_fee')
assert.equal(c('SH001 มีไหม').kind,'stock')
assert.equal(c('เอา P002').kind,'purchase')
assert.equal(c('ไม่เอา P002').kind,'cancel')
assert.equal(c('เปลี่ยนที่อยู่').kind,'change')
assert.equal(c('ของอยู่ไหน').kind,'tracking')
assert.equal(c('สลิปโอนแล้ว').kind,'payment')
assert.equal(c('ของเสียหาย').kind,'complaint')
assert.equal(classifyChatIntent([m('photo',{type:'image'})],p,'',now).kind,'attachment')
assert.equal(classifyChatIntent([m('โอนแล้ว',{timestamp:String(now-2000)}),m('photo',{type:'image'})],p,'',now).kind,'payment')
assert.equal(classifyChatIntent([m('P002 ราคา'),m('answered',{inbound:false,timestamp:String(now)})],p,'',now),null)
assert.equal(classifyChatIntent([m('P002 ราคา',{timestamp:String(now-3600000)})],p,'',now),null)
console.log('PASS intent classification, verified variant price, explicit/referral product, unanswered-only, no image payment assertion')
