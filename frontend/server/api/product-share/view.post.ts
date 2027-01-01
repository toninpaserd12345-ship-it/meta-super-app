import { getUpstreamUrl } from '~/server/utils/upstream'
import { ofetch } from 'ofetch'
export default defineEventHandler(async event => {
  setHeader(event,'Cache-Control','no-store')
  setHeader(event,'Referrer-Policy','no-referrer')
  setHeader(event,'X-Robots-Tag','noindex, nofollow')
  const body = await readBody<{ token?: string }>(event)
  if (!body || typeof body.token !== 'string' || !/^[a-f0-9]{64}$/.test(body.token)) throw createError({ statusCode:404 })
  try {
    return await ofetch(getUpstreamUrl(event,'product-share/view'),{method:'POST',body:{token:body.token},retry:0,timeout:10000,redirect:'error'})
  } catch(e) {
    throw createError({statusCode:(e as {response?:{status?:number}}).response?.status===404?404:503,statusMessage:'Product link unavailable'})
  }
})
