import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import vm from 'node:vm'
const listeners={},notifications=[],opened=[]
const self={addEventListener:(name,fn)=>listeners[name]=fn,skipWaiting:async()=>{},registration:{showNotification:async(title,opts)=>notifications.push({title,opts})},location:{origin:'https://packdee.invalid'},clients:{claim:async()=>{},matchAll:async()=>[],openWindow:async url=>opened.push(url)}}
vm.runInNewContext(readFileSync(new URL('../public/order-push-sw.js',import.meta.url),'utf8'),{self,URL});let result
listeners.push({data:{json:()=>({title:'private',body:'customer address',url:'https://attacker.invalid',tag:'order-11111111-1111-1111-1111-111111111111'})},waitUntil:p=>{result=p}});await result
assert.equal(notifications.length,1);assert.equal(notifications[0].opts.data.url,'/orders');assert.ok(!JSON.stringify(notifications[0]).includes('customer address'));assert.equal(notifications[0].opts.tag,'order-11111111-1111-1111-1111-111111111111');assert.equal(listeners.fetch,undefined)
let closed=false;listeners.notificationclick({notification:{close:()=>{closed=true}},waitUntil:p=>{result=p}});await result;assert.ok(closed);assert.equal(opened[0],'https://packdee.invalid/orders')
console.log('PASS Web Push service worker generic data, same-origin Orders deep link, no app caching')
