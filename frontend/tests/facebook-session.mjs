// Run after a Nitro node-server build. Only loopback endpoints are used.
import {createServer} from 'node:http'
import {spawn} from 'node:child_process'
import {setTimeout as delay} from 'node:timers/promises'
import assert from 'node:assert/strict'
const user={accounts:['a','b'].map(id=>({account:{id},claims:['*']}))}
const used=new Set()
let carrierCalls=0
const mock=createServer(async(req,res)=>{
  res.setHeader('content-type','application/json')
  const send=data=>res.end(JSON.stringify(data))
  if(req.url==='/auth/facebook/start'&&req.method==='POST')return send({authorizationUrl:'https://www.facebook.com/v23.0/dialog/oauth?state=mock'})
  if(req.url==='/auth/facebook/exchange'){
    let raw=''
    for await(const chunk of req)raw+=chunk
    const {ticket}=JSON.parse(raw)
    if(used.has(ticket)){res.statusCode=401;return send({})}
    used.add(ticket)
    return send({access_token:'test-session',user,accountId:ticket==='foreign'?'c':'b',isConnect:ticket==='connect'})
  }
  if(req.url==='/auth/me'&&req.headers.authorization==='Bearer test-session')return send(user)
  if(req.url.includes('anousith'))carrierCalls++
  res.statusCode=401
  send({})
})
await new Promise(resolve=>mock.listen(0,'127.0.0.1',resolve))
const url='http://127.0.0.1:41956'
const app=spawn(process.execPath,['.output/server/index.mjs'],{env:{PATH:process.env.PATH,HOST:'127.0.0.1',PORT:'41956',NUXT_API_BASE_URL:'http://127.0.0.1:'+mock.address().port},stdio:'ignore'})
const call=(path,options={})=>fetch(url+path,{redirect:'manual',...options})
try{
  for(let i=0;i<50;i++){try{await call('/api/auth/me');break}catch{await delay(100)}}
  assert.equal(app.exitCode,null)
  const html=await (await call('/login')).text()
  assert.match(html,/Facebook/i)
  assert.doesNotMatch(html,/merchant-phone|merchant-password|CustomerLogin/)
  assert.equal((await call('/settings/anousith')).headers.get('location'),'/login')
  assert.equal((await call('/api/proxy/api/v1/anousith')).status,401)
  const start=await (await call('/api/auth/facebook/start',{method:'POST'})).json()
  assert.equal(new URL(start.authorizationUrl).hostname,'www.facebook.com')
  const cb='/api/auth/facebook/callback?'
  for(const [q,location] of [['meta=error','/login?facebook=error'],['meta=error&reason=session%20expired','/login?facebook=expired'],['ticket=foreign','/login?facebook=error']]){
    const failed=await call(cb+q)
    assert.equal(failed.headers.get('location'),location)
    assert.equal(failed.headers.get('set-cookie'),null)
  }
  const result=await call(cb+'ticket=primary')
  assert.equal(result.headers.get('location'),'/')
  const cookies=result.headers.getSetCookie()
  assert.equal(cookies.length,2)
  for(const c of cookies)for(const flag of ['HttpOnly','Secure','SameSite=Lax'])assert.ok(c.includes(flag))
  const cookie=cookies.map(c=>c.split(';')[0]).join('; ')
  assert.equal((await (await call('/api/auth/me',{headers:{cookie}})).json()).activeAccount.id,'b')
  assert.equal((await call(cb+'ticket=primary')).headers.get('location'),'/login?facebook=expired')
  assert.equal((await call(cb+'ticket=connect',{headers:{cookie}})).headers.get('location'),'/meta-pages?meta=connected')
  assert.equal(carrierCalls,0)
  console.log('PASS Facebook entry, guards, exchange, cookies, replay, membership and carrier isolation')
}finally{app.kill();mock.close()}
