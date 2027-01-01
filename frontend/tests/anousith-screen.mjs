// Test the real SSR route and Nitro proxy against a loopback-only Packdee fixture.
import {createServer} from 'node:http'
import {spawn} from 'node:child_process'
import {setTimeout as delay} from 'node:timers/promises'
import assert from 'node:assert/strict'
let mode='disconnected',reads=0,writes=0,newReplyReads=0
const mock=createServer(async(req,res)=>{
 res.setHeader('content-type','application/json')
 const send=(code,data={})=>{res.statusCode=code;res.end(JSON.stringify(data))}
 if(req.headers.authorization!=='Bearer fixture')return send(401)
 if(req.url==='/auth/me')return send(200,{id:'test',accounts:[{account:{id:'shop',name:'Test shop'},claims:mode==='staff'?['orders:read']:['*']}]})
 if(req.url==='/api/v1/anousith'&&req.method==='GET'){
   reads++
   if(mode==='timeout')return
   if(typeof mode==='number')return send(mode)
   return send(200,mode==='connected'?{state:mode,maskedAccount:'••••71'}:{state:mode==='staff'?'disconnected':mode})
 }
 if(req.url.startsWith('/api/v1/anousith/inbox?')&&req.method==='GET'){
   const q=new URL(req.url,'http://fixture').searchParams
   assert.equal(q.get('from'),'2026-12-30');assert.equal(q.get('through'),'2026-12-30');assert.equal(q.get('refresh'),'1')
   assert.equal(req.headers['x-account-id'],'shop')
   if(mode==='inbox-html'){res.writeHead(502,{'content-type':'text/html'});return res.end('<html>private gateway</html>')}
   if(mode==='inbox-limited'){res.setHeader('retry-after','60');return send(429,{error:{code:'carrier_limit',message:'do-not-reflect'}})}
   if(mode==='inbox-unknown')return send(502,{error:{code:'unknown secret',message:'do-not-reflect'}})
   return send(424,{error:{code:mode,message:'do-not-reflect'}})
 }
 if(req.url.startsWith('/api/v1/anousith'))writes++
 if(req.url==='/api/v1/anousith' && req.method==='POST'){
   let raw=''
   for await(const chunk of req)raw+=chunk
   assert.deepEqual(JSON.parse(raw),payload)
   assert.equal(req.headers['x-account-id'],'shop')
   assert.match(req.headers['content-type'],/application\/json/)
   if(typeof mode==='string' && mode.startsWith('login_'))return send(503,{error:{code:mode,message:'do-not-reflect'}})
   if(mode==='reset')return req.socket.destroy()
   if(mode==='slow')return
   if(mode==='html'){res.writeHead(502,{'Content-Type':'text/html'});return res.end('<html>gateway</html>')}
   if(mode===429)res.setHeader('retry-after','60')
   if(mode===200)return send(200,{state:'connected'})
   return send(mode,{error:{message:'do-not-reflect',code:'unavailable'}})
 }
 if(req.url==='/api/v1/orders')return send(200,{items:[false,true].map((draft,index)=>({
  id:'order'+index,orderNumber:'Q-'+index,customerName:'Synthetic '+index,items:[],currency:'LAK',totalAmount:12000,
  fulfillmentStatus:'confirmed',paymentStatus:'unpaid',deliveryCourier:'Anousith Express',shipmentDraft:draft?{recipient:'Synthetic 1'}:undefined
 }))})
 if(req.method==='GET'&&req.url==='/api/v1/replies/new'){newReplyReads++;return send(404)}
 if(req.method==='GET'&&['/api/v1/replies','/api/v1/team'].includes(req.url))return send(200,[])
 if(req.method==='GET'&&req.url.startsWith('/api/v1/'))return send(200,{items:[]})
 send(404)
})
await new Promise(resolve=>mock.listen(0,'127.0.0.1',resolve))
const app=spawn(process.execPath,['.output/server/index.mjs'],{env:{PATH:process.env.PATH,HOST:'127.0.0.1',PORT:'41957',NUXT_API_BASE_URL:'http://127.0.0.1:'+mock.address().port},stdio:'ignore'})
const payload={workspace:'shop',username:'02000000000',password:'fixture-only'}
const base='http://127.0.0.1:41957'
const headers={cookie:'app_session=fixture; active_account=shop','x-packdee-workspace':'shop'}
try{
 for(let i=0;i<60;i++){try{await fetch(base+'/api/auth/me');break}catch{await delay(100)}}
 const url=base+'/settings/anousith'
 assert.equal((await fetch(url,{redirect:'manual'})).headers.get('location'),'/login')
 for(mode of ['disconnected','connected','reconnect',502,401,403,'staff','timeout']){
  reads=0
  const r=await fetch(url,{headers:{cookie:headers.cookie},redirect:'manual',signal:AbortSignal.timeout(15000)})
  assert.equal(r.status,200)
  const html=(await r.text()).split('<script type="application/json"')[0]
  const unknown=mode===502||mode==='timeout'
  const form=unknown||mode==='disconnected'||mode==='reconnect'
  const has=x=>html.includes(x)
  console.log(mode,reads,has('id="merchant-phone"'),has('data-testid="open-anousith-login"'))
  assert.equal(has('id="merchant-phone"')&&has('id="merchant-password"'),form)
  assert.equal(has('data-testid="open-anousith-login"'),unknown)
  if(unknown)assert.ok(has('data-status="unavailable"') && has('<details'))
  if(mode===401)assert.ok(has('data-status="signed-out"'))
  if(mode===403)assert.ok(has('data-status="forbidden"'))
  if(mode==='connected')assert.ok(has('••••71')&&has('data-testid="shipping-origin-settings"'))
  if(mode==='staff')assert.ok(!has('data-testid="shipping-origin-settings"'))
  if(mode==='staff')assert.equal((await fetch(base+'/api/anousith/session',{method:'POST',headers})).status,403)
  assert.equal(reads,1)
  assert.equal(writes,0)
 }
 mode='connected'
 const home=await fetch(base+'/',{headers,redirect:'manual'})
 assert.equal(home.headers.get('location'),'/orders/owner-overview')
 const explicitSetup=await fetch(base+'/?view=setup',{headers,redirect:'manual'})
 assert.equal(explicitSetup.status,200)
 mode='staff'
 const staffHome=await fetch(base+'/',{headers,redirect:'manual'})
 assert.equal(staffHome.headers.get('location'),'/orders')
 mode='connected'
 console.log('PASS permission-based owner/admin and staff landing; explicit setup retained')
 const hub=await fetch(base+'/settings/shipping',{headers,redirect:'manual'})
 assert.equal(hub.status,200)
 const hubHTML=(await hub.text()).split('<script type="application/json"')[0]
 assert.ok(hubHTML.includes('href="/settings/anousith"') && hubHTML.includes('Anousith Express') && hubHTML.includes('HAL Logistics'))
 const queue=await fetch(base+'/orders',{headers,redirect:'manual'})
 assert.equal(queue.status,200)
 assert.match(queue.headers.get("cache-control")||"",/no-store/)
 const rows=(await queue.text()).split('<script type="application/json"')[0]
 for(const name of ['carrier-connection','order-queue','prepare-shipment','edit-shipment-draft']){
  assert.ok(rows.includes('data-testid="'+name+'"'),name)
 }
 assert.ok(rows.includes('href="/settings/shipping?from=orders"'))
 assert.ok(rows.includes('data-packdee-icon="mdi-receipt-text-outline"'));assert.ok(rows.includes('stroke="currentColor"'))
 const contextual=await fetch(base+'/settings/shipping?from=orders',{headers,redirect:'manual'})
 assert.equal(contextual.status,200)
 assert.ok((await contextual.text()).includes('href="/settings/anousith?from=orders"'))
 assert.equal(writes,0)
 console.log('Orders SSR and shipment actions passed')
 // A selected conversation in a cold SSR request must not access an uninitialized
 // computed (the canonical route alone could never reproduce this failure).
 for(const query of ['', '?' + new URLSearchParams({c:JSON.stringify(['fixture-page','fixture-sender'])})]){
   const chat=await fetch(base+'/live-chat'+query,{headers,redirect:'manual'})
   assert.equal(chat.status,200,'Chat SSR '+query)
   assert.doesNotMatch(await chat.text(),/Cannot access .* before initialization/)
 }
 console.log('PASS chat deep-link SSR')
 const newReply=await fetch(base+'/replies/new',{headers,redirect:'manual'})
 assert.equal(newReply.status,200)
 const newHTML=(await newReply.text()).split('<script type="application/json"')[0]
 assert.ok(newHTML.includes('data-testid="reply-editor"') && newHTML.includes('data-mode="new"') && newHTML.includes('id="reply-item-1"'), 'one-page blank text composer')
 assert.equal(newReplyReads,0,'never fetch /api/v1/replies/new')
 assert.equal(writes,0)
 mode='staff'
 assert.equal((await fetch(base+'/replies/new',{headers,redirect:'manual'})).status,403)
 mode='connected'
 console.log('PASS new reply editor SSR, no empty record fetch or write, staff denied')

 // Ads navigation is rendered only with loopback data, never with live Meta.
 for (const path of ['/ads','/ads-intelligence','/ads-battle','/ads-playbook']) {
   const screen=await fetch(base+path,{headers,redirect:'manual'})
   assert.equal(screen.status,200,path+' SSR')
   const markup=(await screen.text()).split('<script type="application/json"')[0]
   for(const href of ['/ads','/ads-intelligence','/ads-battle','/ads-playbook'])assert.ok(markup.includes('href="'+href+'"'),path+' link '+href)
   assert.match(markup,new RegExp('href="'+path+'"[^>]*aria-current="page"|aria-current="page"[^>]*href="'+path+'"'))
 }
 assert.equal(writes,0)
 console.log('PASS Ads workspace navigation across all four isolated SSR routes')


 for(const [scenario,expected] of [[200,200],[422,422],[429,429],[503,503],[404,503],...['login_session','login_transport','login_http','login_graphql','login_response','login_do-not-reflect'].map(k=>[k,503]),['html',503],['reset',503],['slow',504]]){
  mode=scenario
  writes=0
  const res=await fetch(base+'/api/anousith/session',{method:'POST',headers:{...headers,'content-type':'application/json'},body:JSON.stringify(payload),signal:AbortSignal.timeout(35000)})
  const body=await res.text()
  console.log(scenario,res.status,writes)
  assert.equal(writes,1)
  assert.equal(res.status,expected)
  assert.doesNotMatch(body,/do-not-reflect|fixture-only|02000000000|<html>/)
  assert.match(res.headers.get('content-type'),/json/)
  if(expected===503)assert.equal(JSON.parse(body).code,scenario==='reset'?'packdee_transport':scenario===404?'packdee_route':String(scenario).startsWith('login_')&&scenario!=='login_do-not-reflect'?scenario:'packdee_upstream')
  if(scenario===422)assert.equal(JSON.parse(body).message,'Check the Anousith phone number and password.')
  if(scenario===429)assert.equal(res.headers.get('retry-after'),'60')
 }
 for(const [scenario,status,code] of [
  ['inbox_requested_graphql',424,'inbox_requested_graphql'],
  ['inbox_accepted_timeout',424,'inbox_accepted_timeout'],
  ['inbox_cooldown_write_validation',424,'inbox_cooldown_write_validation'],
  ['inbox-html',502,'packdee_gateway_response'],
  ['inbox-unknown',502,'packdee_carrier_dependency'],
  ['inbox-limited',429,'carrier_limit']
 ]){
  mode=scenario
  const res=await fetch(base+'/api/anousith/inbox?from=2026-12-30&through=2026-12-30&refresh=1',{headers})
  const body=await res.text()
  assert.equal(res.status,status,scenario)
  assert.equal(JSON.parse(body).code,code,scenario)
  assert.doesNotMatch(body,/do-not-reflect|private gateway|unknown secret/)
  if(status===429)assert.equal(res.headers.get('retry-after'),'60')
 }
 console.log('PASS inbox stage and rate-limit diagnostics survive gateway without exposing carrier details')
 console.log('PASS Anousith screen and permission checks')
}finally{app.kill();mock.closeAllConnections();mock.close()}
