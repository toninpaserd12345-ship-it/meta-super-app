import { getUpstreamUrl } from '~/server/utils/upstream'
import { ofetch } from 'ofetch'
export default defineEventHandler(async event => {
  setHeader(event,'Cache-Control','no-store')
  const token = getRouterParam(event,'token') || ''
  if (!/^[a-f0-9-]{36}$/.test(token) || !['GET','POST'].includes(event.method)) throw createError({statusCode:404})
  const body = event.method === 'POST' ? await readBody(event) : undefined
  try {
    return await ofetch(getUpstreamUrl(event,'checkout/'+token), {method:event.method,body,retry:0})
  } catch {
    throw createError({statusCode:409,statusMessage:'Check availability or request a new link'})
  }
})
