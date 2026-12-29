import { getUpstreamUrl } from '~/server/utils/upstream'
export default defineEventHandler(async event => {
  const token = getRouterParam(event,'token') || ''
  if (!/^[a-f0-9-]{36}$/.test(token)) throw createError({statusCode:404})
  setHeader(event,'Cache-Control','no-store')
  setHeader(event,'Referrer-Policy','no-referrer')
  setHeader(event,'Content-Type','text/plain')
  return $fetch<string>(getUpstreamUrl(event,'status/'+token)).catch(() => { throw createError({statusCode:404}) })
})
