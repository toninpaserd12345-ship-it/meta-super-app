import { getAuthContext, requireClaim } from '~/server/utils/access'
import { getSessionToken, getUpstreamUrl } from '~/server/utils/upstream'

// Carrier selection and credentials live in Go, never in browser input.
export default defineEventHandler(async event => {
  setHeader(event,'Cache-Control','private, no-store')
  const id = getRouterParam(event,'id') || ''
  if(!/^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i.test(id)) throw createError({statusCode:404})
  const auth = await getAuthContext(event)
  const workspace=auth.activeAccount.id
  if(getHeader(event,'x-packdee-workspace')!==workspace)throw createError({statusCode:403})
  requireClaim(auth,'orders:update')
  if(getHeader(event,'content-type')?.split(';')[0]!=='application/json')throw createError({statusCode:400})
  const input=await readBody(event)
  if(!input||input.workspace!==workspace)throw createError({statusCode:403})
  if(input.confirm!==true)throw createError({statusCode:400})
  const fail=(statusCode:number,code:string)=>{
    setResponseStatus(event,statusCode)
    return {statusCode,code,message:'Check the order shipment status before retrying.'}
  }
  const controller=new AbortController()
  const timeout=setTimeout(()=>controller.abort(),30000)
  try{
    const response=await fetch(getUpstreamUrl(event,'api/v1/orders/'+id+'/shipment/book'),{
      method:'POST',redirect:'manual',signal:controller.signal,
      headers:{Authorization:'Bearer '+getSessionToken(event),'X-Account-ID':workspace,'Content-Type':'application/json'},
      body:JSON.stringify({workspace,confirm:true,checkOnly:input.checkOnly===true})
    })
    const data=await response.json().catch(()=>null) as any
    if(!response.ok){
      const safe=['shipment_draft','carrier_cod','carrier_unsupported','conflict','reconnect','carrier_limit']
      const code=data?.error?.code
      if(response.status===429){
        const wait=response.headers.get('retry-after')
        if(wait&&/^\d+$/.test(wait))setHeader(event,'Retry-After',Number(wait))
      }
      return fail([400,401,403,404,409,422,429,504].includes(response.status)?response.status:503,safe.includes(code)?code:'packdee_upstream')
    }
    if(!data||!['submitting','ambiguous','accepted','synced'].includes(data.state))return fail(502,'packdee_response')
    return {state:data.state,parcelId:typeof data.parcelId==='string'?data.parcelId:undefined,trackingId:typeof data.trackingId==='string'?data.trackingId:undefined}
  }catch{
    return fail(controller.signal.aborted?504:503,'packdee_transport')
  }finally{clearTimeout(timeout)}
})
