import { getSessionToken, getUpstreamUrl, upstreamError } from '~/server/utils/upstream'
import { claimForRequest, getAuthContext, requireClaim } from '~/server/utils/access'
import { ofetch } from 'ofetch'

export default defineEventHandler(async (event) => {
  const path = getRouterParam(event, 'path') || ''
  if (!path || path.split('/').some((part) => part === '..')) {
    throw createError({ statusCode: 400, statusMessage: 'Invalid API path.' })
  }
  const merchantLogin=path==='api/v1/anousith' && event.method==='POST'
  let forwarding=false
  try {
    const context = await getAuthContext(event)
    const requestedWorkspace=getHeader(event,'x-packdee-workspace')
    if(requestedWorkspace && requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403,statusMessage:'Workspace changed; reopen this screen.'})
    if(/^api\/v1\/products\/[^/]+\/share(?:\/revoke)?$/.test(path)){requireClaim(context,'pages:connect');if(requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    if(path==='api/v1/anousith/history'){requireClaim(context,'settings:update');requireClaim(context,'orders:read');if(requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    if(['api/v1/anousith/cod-evidence','api/v1/anousith/finance-report'].includes(path)){requireClaim(context,'analytics:read');requireClaim(context,'settings:update');if(event.method!=='GET'||requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    if(/^api\/v1\/orders\/[^/]+\/anousith\/leg-costs$/.test(path)){requireClaim(context,'analytics:read');requireClaim(context,'settings:update');if(event.method!=='GET'||requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    const carrier = ['api/v1/anousith/finance-report','api/v1/anousith/cod-evidence','api/v1/anousith/history','api/v1/anousith','api/v1/anousith/branches','api/v1/anousith/verification','api/v1/anousith/requested','api/v1/anousith/inbox'].includes(path) || /^api\/v1\/orders\/[^/]+\/anousith$/.test(path)
    if (carrier) {
      if (getHeader(event,'x-packdee-workspace') !== context.activeAccount.id) throw createError({statusCode:403})
      requireClaim(context, ['api/v1/anousith/verification','api/v1/anousith/inbox','api/v1/anousith/cod-evidence','api/v1/anousith/finance-report'].includes(path) ? 'settings:update' : path.startsWith('api/v1/orders/') ? 'orders:update' : event.method === 'GET' ? 'orders:read' : 'settings:update')
    }
    if(/^api\/v1\/warehouses\/[^/]+\/anousith-origin$/.test(path)){requireClaim(context,'settings:update');if(requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    if(/^api\/v1\/orders\/[^/]+\/(packing|recipient|items)$/.test(path)){requireClaim(context,'orders:update');if(requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    if(/^api\/v1\/orders\/[^/]+\/cancel$/.test(path)){requireClaim(context,'orders:delete');if(requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    if(/^api\/v1\/orders\/[^/]+\/anousith\/(selected-tracking|route-sync)$/.test(path)){requireClaim(context,'orders:update');requireClaim(context,'settings:update');if(requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    if(path==='api/v1/chat/read')requireClaim(context,'pages:read','chat:read')
    if(path==='api/v1/anousith/inbox'||path==='api/v1/orders/customer-history')requireClaim(context,'orders:read')
    if(['api/v1/orders/cod-advances','api/v1/orders/cod-remittances','api/v1/orders/cash-overview','api/v1/orders/cash-events','api/v1/orders/owner-overview','api/v1/orders/ad-profit','api/v1/orders/cash-closes','api/v1/orders/cash-export','api/v1/orders/carrier-performance','api/v1/orders/stock-insights','api/v1/orders/profit-statement','api/v1/orders/customer-insights'].includes(path)){requireClaim(context,'analytics:read');requireClaim(context,'settings:update')}
    if(path==='api/v1/orders/return-inspections')requireClaim(context,'orders:read')
    if(/^api\/v1\/orders\/[^/]+\/return-inspections$/.test(path))requireClaim(context,'orders:update')
    if(/^api\/v1\/orders\/[^/]+\/anousith\/link-external$/.test(path)){requireClaim(context,'orders:update');requireClaim(context,'settings:update');if(requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    if(path==='api/v1/orders/staff-performance'){requireClaim(context,'analytics:read');requireClaim(context,'users:read')}
    if(path==='api/v1/orders/staff-commission'){requireClaim(context,'settings:update');requireClaim(context,'users:update')}
    if(path.startsWith('api/v1/procurement/'))requireClaim(context,'settings:update')
    if(path==='api/v1/orders/finance-ad-preferences'){requireClaim(context,'analytics:read');requireClaim(context,'settings:update');if(event.method!=='PUT'||requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    if(path==='api/v1/orders/finance-ad-spend'){requireClaim(context,'analytics:read');requireClaim(context,'settings:update');if(event.method!=='GET'||requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    if(path==='api/v1/orders/owner-overview')requireClaim(context,'orders:read')
    if(path==='api/v1/orders/customer-overview'){requireClaim(context,'customers:read');requireClaim(context,'orders:read')}
    if(/^api\/v1\/team\/warehouse-scopes(?:\/[^/]+)?$/.test(path)){
      requireClaim(context,'users:read')
      requireClaim(context,'users:update')
      if(requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})
    }
    if(path==='api/v1/stock-transfers')requireClaim(context,'pages:connect')
    if(path==='api/v1/orders/customer-insights')requireClaim(context,'customers:read')
    if(path==='api/v1/anousith/adopt'){requireClaim(context,'orders:create');requireClaim(context,'settings:update');if(requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})}
    const requiredClaim = claimForRequest(path, event.method)
    if (requiredClaim) requireClaim(context, requiredClaim)

    const query=getQuery(event)
    const carrierQuery=path==='api/v1/anousith/finance-report'?{from:query.from,through:query.through}:path==='api/v1/anousith/cod-evidence'?{from:query.from,through:query.through,mode:query.mode,batchId:query.batchId,offset:query.offset}:path==='api/v1/anousith/history'?{page:query.page,search:query.search,filter:query.filter}:path==='api/v1/anousith/requested' ? {date:query.date} :
      path==='api/v1/anousith/branches' ? {refresh:query.refresh} : undefined
    // Disable caching for proxy requests
    setHeader(event, 'Cache-Control', 'no-store, no-cache, must-revalidate, proxy-revalidate')
    setHeader(event, 'Pragma', 'no-cache')
    setHeader(event, 'Expires', '0')

    if(path==='api/v1/chat/whatsapp-attachment'){
      requireClaim(context,'pages:read','chat:read')
      if(event.method!=='GET'||requestedWorkspace!==context.activeAccount.id)throw createError({statusCode:403})
      const qs=new URLSearchParams({pageId:String(query.pageId||''),mid:String(query.mid||'')})
      const response=await fetch(getUpstreamUrl(event,path)+'?'+qs.toString(),{headers:{Authorization:`Bearer ${getSessionToken(event)}`,'X-Account-ID':context.activeAccount.id},redirect:'error',cache:'no-store'})
      if(!response.ok||!response.body)throw createError({statusCode:response.status||424,statusMessage:'WhatsApp attachment unavailable'})
      return new Response(response.body,{headers:{'Content-Type':response.headers.get('Content-Type')||'application/octet-stream','Content-Disposition':response.headers.get('Content-Disposition')||'attachment','Cache-Control':'private, no-store','X-Content-Type-Options':'nosniff'}})
    }

    // EventSource needs the upstream response body to remain a stream. Parsing
    // this endpoint with ofetch buffers the response and leaves Live Chat stuck.
    if (event.method === 'GET' && path === 'api/v1/chat/stream') {
      const response = await fetch(getUpstreamUrl(event, path), {
        headers: {
          Authorization: `Bearer ${getSessionToken(event)}`,
          'X-Account-ID': context.activeAccount.id,
          Accept: 'text/event-stream',
        },
        cache: 'no-store',
      })
      if (!response.ok || !response.body) {
        throw createError({ statusCode: response.status || 502, statusMessage: 'Unable to open the live message stream.' })
      }
      return new Response(response.body, {
        status: response.status,
        headers: {
          'Content-Type': 'text/event-stream; charset=utf-8',
          'Cache-Control': 'no-store, no-cache, must-revalidate',
          'X-Accel-Buffering': 'no',
        },
      })
    }

    const contentType = getHeader(event, 'content-type') || ''
    const requestBody = ['GET', 'HEAD'].includes(event.method)
      ? undefined
      : contentType.startsWith('multipart/form-data')
        ? await readRawBody(event, false)
        : await readBody(event)
    // A standalone client avoids Nitro trying to resolve the dynamic upstream
    // URL against every locally typed server route in development mode.
    forwarding=true
    return await ofetch(getUpstreamUrl(event, path), {
      method: event.method as any,
      ...(carrier ? { redirect:'error' as const, retry:0, query:carrierQuery } : { query }),
      body: requestBody,
      headers: {
        Authorization: `Bearer ${getSessionToken(event)}`,
        'X-Account-ID': context.activeAccount.id,
        Accept: 'application/json',
        ...(contentType ? { 'Content-Type': contentType } : {}),
      },
      timeout: path==='api/v1/anousith' && event.method==='GET' ? 5000 : merchantLogin ? 30_000 : 120_000,
      cache: 'no-store',
    })
  } catch (error) {
    const upstream=(error as {response?:Response}).response
    if(upstream?.status===429){
      const wait=upstream.headers.get('retry-after')
      if(wait && /^\d+$/.test(wait))setHeader(event,'Retry-After',Number(wait))
    }
    if(['api/v1/anousith/cod-evidence','api/v1/anousith/finance-report'].includes(path)){
      const failure=error as {response?:{status?:number},statusCode?:number,data?:{error?:{code?:unknown}}}
      const status=failure.response?.status||failure.statusCode||502
      const knownCode=failure.data?.error?.code
      const code=typeof knownCode==='string'&&/^(?:inbox_(?:cod_list|cod_items|finance_report)(?:_[a-z]+)?_(?:validation|timeout|transport|http|graphql|decode)|carrier_limit|reconnect|unverified)$/.test(knownCode)?knownCode:status===403?'workspace_denied':status===429?'carrier_limit':status===422?'reconnect':'carrier_unavailable'
      throw createError({statusCode:status===502?424:status,statusMessage:'Carrier report unavailable',data:{code}})
    }
    if(path==='api/v1/orders'&&event.method==='POST'){
      const failure=error as {response?:{status?:number};data?:{code?:unknown;reason?:unknown;error?:{code?:unknown}}}
      const status=failure.response?.status
      const code=failure.data?.code||failure.data?.error?.code
      if(status===400&&(code==='order_rejected'||code==='reservation_unavailable'))
        {const known=['phone','stock','price','channel','delivery','validate','unknown'];const reason=typeof failure.data?.reason==='string'&&known.includes(failure.data.reason)?failure.data.reason:'unknown';throw createError({statusCode:400,statusMessage:code==='reservation_unavailable'?'Draft reservation unavailable.':'Order rejected.',data:{code,reason}})}
      if(status===409&&code==='chat_changed')
        throw createError({statusCode:409,statusMessage:'Customer chat changed. Review the latest messages.',data:{code,reason:'chat'}})
      if(status===503&&code==='chat_review_unavailable')
        throw createError({statusCode:503,statusMessage:'Customer chat review unavailable. Retry the same request.',data:{code}})
      if(status===503&&code==='order_outcome_unknown')
        throw createError({statusCode:503,statusMessage:'Order outcome unconfirmed. Retry the same request.',data:{code}})
    }
    if (/^api\/v1\/automations(?:\/|$)/.test(path)) {
      const failure = error as { response?: { status?: number }; data?: { error?: unknown } }
      const statusCode = failure.response?.status
      const detail = failure.data?.error
      if ((statusCode === 400 || statusCode === 409) && typeof detail === 'string') {
        const message = detail.split(':', 1)[0] || ''
        const safeMessage = /^(?:the selected (?:Page|Product|Reply Set) |selected (?:post|ad target) |could not verify (?:Page connection|the selected Product|post ownership|ad account|campaign|ad)$|(?:campaign|ad) overlaps |an enabled Reply Set |replySetId is required$|an active automation already uses this trigger$|automation target )/.test(message)
        if (safeMessage) throw createError({ statusCode, statusMessage: message })
      }
    }
    if(merchantLogin){
      // Only return fixed messages. Upstream response bodies may include credentials.
      const failure=error as {statusCode?:number;cause?:{name?:string}}
      const status=upstream?.status || failure.statusCode
      const timedOut=status===504 || ['TimeoutError','AbortError'].includes(failure.cause?.name || '')
      const statusCode=timedOut ? 504 : status && [400,401,403,409,422,429].includes(status) ? status : 503
      const messages:Record<number,string>={
        400:'Invalid login request.',401:'Sign in to Packdee again.',403:'Workspace access denied.',
        409:'Another merchant is connected.',422:'Check the Anousith phone number and password.',
        429:'Anousith requests are paused.',503:'Login service unavailable. Check connection status before retrying.',
        504:'Login timed out. Check connection status before retrying.'
      }
      setHeader(event,'Cache-Control','no-store')
      setResponseStatus(event,statusCode)
      // Preserve only recognized failure stages. Never reflect upstream text or headers.
      if(statusCode===503){
        const detail=(error as {data?:{error?:{code?:unknown}}}).data?.error?.code
        const known=['login_session','login_transport','login_http','login_graphql','login_response','login_unavailable']
        const code=!forwarding?'packdee_context':!upstream?'packdee_transport':
          status===503 && typeof detail==='string' && known.includes(detail)?detail:
          status===404 || status===405?'packdee_route':'packdee_upstream'
        return {statusCode,code,message:messages[statusCode]}
      }
      return {statusCode,message:messages[statusCode]}
    }
    throw upstreamError(error)
  }
})
