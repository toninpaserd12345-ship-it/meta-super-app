import { getAuthContext, requireClaim } from '~/server/utils/access'
import { getSessionToken, getUpstreamUrl } from '~/server/utils/upstream'

// Only the Packdee server can read the HttpOnly session. Never accept a target
// URL, merchant token or account identity from the caller.
export default defineEventHandler(async event => {
  setHeader(event,'Cache-Control','private, no-store')
  const action=getRouterParam(event,'action') || ''
  const method=event.method
  const session=action==='session'
  const tracking=/^tracking\/[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(action)
  const history=action==='history'
  const codConfirm=/^cod-confirm\/[1-9][0-9]{0,15}$/.test(action)
  const report=codConfirm||['cod-evidence','finance-report'].includes(action)
  const lookup=report||['branches','requested','verification','inbox','history'].includes(action)
  if(!session && !tracking && !lookup) throw createError({statusCode:404})
  if(!(session?['GET','POST','DELETE'].includes(method):tracking||codConfirm?method==='POST':history?['GET','POST'].includes(method):method==='GET'))
    throw createError({statusCode:405})
  const auth=await getAuthContext(event)
  const workspace=auth.activeAccount.id
  if(getHeader(event,'x-packdee-workspace')!==workspace) throw createError({statusCode:403})
  if(report){requireClaim(auth,'analytics:read');requireClaim(auth,'settings:update');if(codConfirm)requireClaim(auth,'orders:update')}
  else requireClaim(auth,tracking?'orders:update':method!=='GET'||['verification','inbox','history'].includes(action)?'settings:update':'orders:read')
  if(action==='inbox'||history)requireClaim(auth,'orders:read')
  const path=tracking?'api/v1/orders/'+action.slice(9)+'/anousith':'api/v1/anousith'+(session?'':'/'+action)
  const url=new URL(getUpstreamUrl(event,path))
  const query=getQuery(event)
  if(report&&!codConfirm)for(const k of (action==='cod-evidence'?['from','through','mode','batchId','offset']:['from','through','summaryOnly']))if(query[k]!==undefined)url.searchParams.set(k,String(query[k]))
  if(action==='inbox')for(const k of ['from','through','refresh'])url.searchParams.set(k,String(query[k]??''))
  if(history&&method==='GET')for(const k of ['page','search','filter','register'])if(query[k]!==undefined)url.searchParams.set(k,String(query[k]))
  if(action==='requested')url.searchParams.set('date',String(query.date??''))
  if(action==='branches' && query.refresh!==undefined)url.searchParams.set('refresh',String(query.refresh))
  let body:string|undefined
  if(method==='POST'){
    if(getHeader(event,'content-type')?.split(';')[0]!=='application/json') throw createError({statusCode:400})
    const input=await readBody(event)
    if(!input || input.workspace!==workspace)throw createError({statusCode:403})
    if(session && (typeof input.username!=='string'||typeof input.password!=='string')) throw createError({statusCode:400})
    if(codConfirm&&(!input.confirm||typeof input.from!=='string'||typeof input.through!=='string'||!input.statement||typeof input.statement.reference!=='string'))throw createError({statusCode:400})
    if(history&&(typeof input.scanId!=='string'||input.scanId.length>64||!Number.isInteger(input.offset)||input.offset<0||input.offset>20000||typeof input.restart!=='boolean'))throw createError({statusCode:400})
    body=JSON.stringify(codConfirm?{workspace,from:input.from,through:input.through,confirm:input.confirm===true,statement:input.statement}:session?{workspace,username:input.username,password:input.password}:history?{workspace,scanId:input.scanId,offset:input.offset,restart:input.restart}:
      {workspace,tracking:input.tracking,branchId:input.branchId,carrierCategoryId:input.carrierCategoryId})
    if(new TextEncoder().encode(body).length>4096)throw createError({statusCode:400})
  }
  const headers:Record<string,string>={Authorization:'Bearer '+getSessionToken(event),'X-Account-ID':workspace}
  if(body)headers['Content-Type']='application/json'
  const fail=(statusCode:number,code:string)=>{
    setResponseStatus(event,statusCode)
    const message=statusCode===422?'Check the Anousith phone number and password.':
      statusCode===429?'Anousith requests are paused.':'Check the workspace connection before retrying.'
    return {statusCode,code,message}
  }
  const abort=new AbortController()
  const timer=setTimeout(()=>abort.abort(),session&&method==='GET'?5000:30000)
  let received=false
  try {
    // Use standard Workers fetch options. One attempt, no redirects or fallback.
    const response=await fetch(url.href,{method,headers,body,signal:abort.signal,redirect:'manual'})
    received=true
    const status=response.status
    const data=await response.json().catch(()=>null) as any
    if(abort.signal.aborted)return fail(504,'packdee_timeout')
    if(!response.ok){
      const wait=response.headers.get('retry-after')
      if(status===429 && wait && /^\d+$/.test(wait))setHeader(event,'Retry-After',Number(wait))
      if(status===404||status===405)return fail(tracking?404:503,'packdee_route')
      if(status>=300 && status<400)return fail(503,'packdee_redirect')
      const safe=['login_session','login_transport','login_http','login_graphql','login_response','login_unavailable']
      const code=data?.error?.code
      if(tracking&&code==='carrier_direction_unverified')return fail(422,code)
      if(report){
        if(codConfirm&&['cod_confirmation_conflict','carrier_cod'].includes(code))return fail(status,code)
        if(typeof code==='string'&&/^(?:inbox_(?:cod_list|cod_items|finance_report)(?:_[a-z]+)?_(?:validation|timeout|transport|http|graphql|decode)|carrier_limit|reconnect|unverified)$/.test(code))return fail(status,code)
        return fail([400,401,403,409,422,424,429,502,503,504].includes(status)?status:503,'packdee_report_http_'+status)
      }
      if((action==="inbox"||history) && typeof code==="string" && /^inbox_(?:requested|accepted|session|cooldown_read|cooldown_write|cache_read|cache_encode|cache_write|cache_decode|link_lookup)_(?:validation|transport|http|graphql|decode|timeout)$/.test(code))return fail(424,code)
      if(action==='inbox'||history){
        if(status===429)return fail(429,'carrier_limit')
        if(status===422&&code==='reconnect')return fail(422,'reconnect')
        if(status===502||status===503||status===504)return fail(status,data?'packdee_carrier_dependency':'packdee_gateway_response')
        if(status===424)return fail(424,'packdee_carrier_dependency')
      }
      return fail([400,401,403,409,422,429,504].includes(status)?status:503,
        status===503 && safe.includes(code)?code:'packdee_upstream')
    }
    if(!data)return fail(502,'packdee_response')
    if(!session)return data
    if(!['connected','disconnected','reconnect'].includes(data.state) ||
       method==='POST' && data.state!=='connected' || method==='DELETE' && data.state!=='disconnected')
      return fail(502,'packdee_response')
    return {state:data.state,maskedAccount:typeof data.maskedAccount==='string' && /^•{4}.{0,2}$/u.test(data.maskedAccount)?data.maskedAccount:undefined,
      expires:typeof data.expires==='string' && Number.isFinite(Date.parse(data.expires))?data.expires:undefined}
  } catch {
    return abort.signal.aborted?fail(504,'packdee_timeout'):fail(503,received?'packdee_response':'packdee_transport')
  } finally {clearTimeout(timer)}
})
