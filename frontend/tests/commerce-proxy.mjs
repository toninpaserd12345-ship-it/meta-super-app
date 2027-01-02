// Run from an isolated copy of the Nuxt source. No app credentials or live upstream.
import {createServer} from 'node:http'
import {spawn} from 'node:child_process'
import assert from 'node:assert/strict'
import {setTimeout as delay} from 'node:timers/promises'
import {randomUUID} from 'node:crypto'
const token=randomUUID()
const mock=createServer(async(req,res)=>{
  res.setHeader('Content-Type','application/json')
  const send=data=>res.end(JSON.stringify(data))
  if(req.url==='/auth/me' && req.headers.authorization==='Bearer test-session') return send({accounts:[{account:{id:'local'},claims:['*']}]})
  if(req.url==='/auth/me' && req.headers.authorization==='Bearer read-session') return send({accounts:[{account:{id:'local'},claims:['orders:read']}]})
  if(req.url==='/auth/me' && req.headers.authorization==='Bearer staff-session') return send({accounts:[{account:{id:'local'},claims:['orders:read','orders:update']}]})
  if(req.url==='/checkout/'+token && !req.headers.authorization) return send(req.method==='POST'?{status:token}:{name:'Synthetic'})
  if(req.url==='/status/'+token && !req.headers.authorization){res.setHeader('Content-Type','text/plain');return res.end('shipping')}
  if(req.headers['x-account-id']==='local'){
    if(req.url==='/api/v1/anousith/requested?date=2030-12-31')return send([])
    if(req.url==='/api/v1/anousith/finance-report?from=2027-01-01&through=2027-01-01'&&req.method==='GET')return send({report:{completed:18}})
    if(req.url==='/api/v1/anousith/cod-evidence?from=2027-01-01&through=2027-01-01&mode=all&offset=0' && req.method==='GET')return send({batches:{total:1,rows:[]}})
    if(req.url==='/api/v1/anousith/verification')return send({verified:true})
    if(req.url==='/api/v1/anousith/branches?refresh=1')return send({branches:[]})
    if(req.url==='/api/v1/orders/'+token+'/items'&&req.method==='PUT')return send({id:token,totalAmount:200000})
    if(req.url==='/api/v1/orders/'+token+'/recipient'&&req.method==='PUT')return send({id:token,customerName:'Updated'})
    if(req.url==='/api/v1/orders/'+token+'/cancel' && req.method==='PUT')return send({id:token,fulfillmentStatus:'cancelled'})
    if(req.url==='/api/v1/orders/'+token+'/status' && req.method==='PUT'){
      let raw=''
      for await(const chunk of req)raw+=chunk
      const {shipmentDraft,branchId}=JSON.parse(raw)
      return send({origin:shipmentDraft.originBranchId,destination:branchId})
    }
    if(req.url==='/api/v1/anousith'){
      if(req.method==='GET')return send({state:'connected'})
      let body=''
      for await(const chunk of req)body+=chunk
      const login=JSON.parse(body)
      if(login.workspace==='local' && login.username==='02000000000' && login.password==='synthetic-password')return send({state:'connected'})
      res.statusCode=400
      return send({})
    }
    if(req.url==='/api/v1/orders/'+token+'/shipment/book' && req.method==='POST'){
      let raw=''
      for await(const chunk of req)raw+=chunk
      const input=JSON.parse(raw)
      if(input.workspace!=='local'||input.confirm!==true){res.statusCode=400;return send({})}
      return send({state:input.checkOnly?'synced':'accepted',parcelId:'fixture-id',...(input.checkOnly?{trackingId:'FX123'}:{})})
    }
    if(req.url==='/api/v1/orders/'+token+'/anousith')return send({status:'COMPLETED',fulfillment:'delivered'})
    if(req.url==='/api/v1/orders/bound/test')return send({productId:'synthetic'})
    if(req.url==='/api/v1/orders/profit')return send([{Spend:6}])
    if(req.url==='/api/v1/orders'&&req.method==='POST'){
      let body=''
      for await(const chunk of req)body+=chunk
      const payload=JSON.parse(body)
      if(payload.qaCode==='reservation_unavailable'||payload.qaCode==='order_rejected'){res.statusCode=400;return send({error:'fixture',code:payload.qaCode})}
      if(payload.qaCode==='chat_changed'){res.statusCode=409;return send({error:'fixture',code:payload.qaCode,reason:'chat'})}
      if(payload.qaCode==='chat_review_unavailable'){res.statusCode=503;return send({error:{code:payload.qaCode,message:'fixture'}})}
      if(payload.qaCode==='order_outcome_unknown'){res.statusCode=503;return send({error:{code:payload.qaCode,message:'fixture'}})}
      return send({confirmed:payload.confirmed})
    }
  }
  res.statusCode=403;send({})
})
await new Promise(resolve=>mock.listen(0,'127.0.0.1',resolve))
const port=Number(process.env.TEST_PORT||41981)
const origin='http://127.0.0.1:'+port
const app=spawn('node_modules/.bin/nuxt',['dev','--no-fork','--host','127.0.0.1','--port',String(port)],{stdio:'inherit',env:{...process.env,NUXT_TELEMETRY_DISABLED:'1',NUXT_API_BASE_URL:'http://127.0.0.1:'+mock.address().port}})
try{
  const call=(path,body,workspace='local')=>fetch(origin+path,{headers:{'x-packdee-workspace':workspace,cookie:'app_session=test-session; active_account=local','content-type':'application/json'},method:body?'POST':'GET',body:body?JSON.stringify(body):undefined,signal:AbortSignal.timeout(10000)})
  let ready=false
  for(let i=0;i<50 && app.exitCode===null;i++){
    await delay(500)
    try { if((await call('/api/auth/me')).ok){ready=true;break} }catch{}
  }
  assert.ok(ready)
  for(const suffix of ['requested?date=2030-12-31','verification','branches?refresh=1']){
    const path='/api/anousith/'+suffix
    assert.equal((await call(path,undefined,'foreign')).status,403)
    assert.equal((await call(path)).status,200)
  }
  const codPath='/api/anousith/cod-evidence?from=2027-01-01&through=2027-01-01&mode=all&offset=0&merchant=foreign'
  const codCall=(session,workspace,method='GET')=>fetch(origin+codPath,{method,headers:{cookie:'app_session='+session+'; active_account=local',...(workspace?{'x-packdee-workspace':workspace}:{})}})
  assert.equal((await codCall('staff-session','local')).status,403)
  assert.equal((await codCall('test-session','foreign')).status,403)
  assert.equal((await codCall('test-session','')).status,403)
  assert.equal((await codCall('test-session','local','POST')).status,405)
  assert.equal((await codCall('test-session','local')).status,200)
  const financePath='/api/anousith/finance-report?from=2027-01-01&through=2027-01-01&merchant=foreign'
  const financeCall=(session,workspace,method='GET')=>fetch(origin+financePath,{method,headers:{cookie:'app_session='+session+'; active_account=local',...(workspace?{'x-packdee-workspace':workspace}:{})}})
  assert.equal((await financeCall('staff-session','local')).status,403)
  assert.equal((await financeCall('test-session','foreign')).status,403)
  assert.equal((await financeCall('test-session','local','POST')).status,405)
  assert.equal((await financeCall('test-session','local')).status,200)

  assert.equal((await (await call('/api/anousith/session')).json()).state,'connected')
  const draft=await fetch(origin+'/api/proxy/api/v1/orders/'+token+'/status',{method:'PUT',headers:{cookie:'app_session=test-session; active_account=local','content-type':'application/json','x-packdee-workspace':'local'},body:JSON.stringify({branchId:'2',shipmentDraft:{originBranchId:'1'}})})
  assert.deepEqual(await draft.json(),{origin:'1',destination:'2'})
  const cancellation=(session,workspace)=>fetch(origin+'/api/proxy/api/v1/orders/'+token+'/cancel',{method:'PUT',headers:{cookie:'app_session='+session+'; active_account=local','content-type':'application/json',...(workspace?{'x-packdee-workspace':workspace}:{})},body:'{}'})
  assert.equal((await cancellation('staff-session','local')).status,403)
  assert.equal((await cancellation('test-session','foreign')).status,403)
  assert.equal((await cancellation('test-session','')).status,403)
  assert.deepEqual(await (await cancellation('test-session','local')).json(),{id:token,fulfillmentStatus:'cancelled'})
  const recipient=(session,workspace)=>fetch(origin+'/api/proxy/api/v1/orders/'+token+'/recipient',{method:'PUT',headers:{cookie:'app_session='+session+'; active_account=local','content-type':'application/json',...(workspace?{'x-packdee-workspace':workspace}:{})},body:'{}'})
  assert.equal((await recipient('staff-session','foreign')).status,403)
  assert.equal((await recipient('test-session','')).status,403)
  assert.deepEqual(await (await recipient('staff-session','local')).json(),{id:token,customerName:'Updated'})
  const amend=(session,workspace)=>fetch(origin+'/api/proxy/api/v1/orders/'+token+'/items',{method:'PUT',headers:{cookie:'app_session='+session+'; active_account=local','content-type':'application/json',...(workspace?{'x-packdee-workspace':workspace}:{})},body:'{}'})
  assert.equal((await amend('staff-session','foreign')).status,403)
  assert.equal((await amend('test-session','')).status,403)
  assert.equal((await amend('read-session','local')).status,403)
  assert.deepEqual(await (await amend('staff-session','local')).json(),{id:token,totalAmount:200000})
  const login={workspace:'local',username:'02000000000',password:'synthetic-password'}
  assert.equal((await call('/api/anousith/session',login,'foreign')).status,403)
  assert.deepEqual(await (await call('/api/anousith/session',login)).json(),{state:'connected'})
  assert.equal((await (await call('/api/anousith/tracking/'+token,{workspace:'local',tracking:'FX001'})).json()).fulfillment,'delivered')
  assert.equal((await call('/api/shipping/'+token,{workspace:'local',confirm:true},'foreign')).status,403)
  assert.equal((await call('/api/shipping/'+token,{workspace:'local',confirm:false})).status,400)
  assert.equal((await (await call('/api/shipping/'+token,{workspace:'local',confirm:true})).json()).state,'accepted')
  assert.equal((await (await call('/api/shipping/'+token,{workspace:'local',confirm:true,checkOnly:true})).json()).trackingId,'FX123')
  assert.equal((await call('/api/auth/account',{accountId:'foreign'})).status,403)
  assert.equal((await (await call('/api/proxy/api/v1/orders/bound/test')).json()).productId,'synthetic')
  assert.equal((await (await call('/api/proxy/api/v1/orders',{confirmed:true})).json()).confirmed,true)
  for(const [code,status] of [['reservation_unavailable',400],['order_rejected',400],['order_outcome_unknown',503],['chat_changed',409],['chat_review_unavailable',503]]){
    const r=await call('/api/proxy/api/v1/orders',{qaCode:code})
    assert.equal(r.status,status)
    const failure=await r.json();assert.equal(failure.data.code,code);if(code==='chat_changed')assert.equal(failure.data.reason,'chat')
  }
  assert.equal((await (await call('/api/proxy/api/v1/orders/profit')).json())[0].Spend,6)
  assert.equal((await (await call('/api/checkout/'+token)).json()).name,'Synthetic')
  assert.equal((await (await call('/api/checkout/'+token,{confirmed:true})).json()).status,token)
  assert.equal(await (await call('/api/status/'+token)).text(),'shipping')
  console.log('PASS Nitro commerce HTTP and membership rejection')
} finally {
  app.kill('SIGTERM')
  mock.close()
}
