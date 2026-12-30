import type { User } from '~/types/auth'
import { getUpstreamUrl } from '~/server/utils/upstream'

interface LoginResult { access_token?: string; user?: User; accountId?: string; isConnect?: boolean }

export default defineEventHandler(async (event) => {
  setHeader(event,'Cache-Control','no-store')
  setHeader(event,'Referrer-Policy','no-referrer')
  const config = useRuntimeConfig(event)
  const query = getQuery(event)
  const ticket = query.ticket
  if (query.meta === 'error') {
    const reason = typeof query.reason === 'string' ? query.reason : 'Facebook authorization failed.'
    if (!getCookie(event,config.sessionCookieName)) {
      return sendRedirect(event,reason.includes('session expired') ? '/login?facebook=expired' : '/login?facebook=error')
    }
    // Preserve the active application session and show the actual safe OAuth
    // stage failure on the Meta Pages screen. Sending an already signed-in
    // user to /login immediately bounced them to / and hid the real problem.
    return sendRedirect(event, `/meta-pages?meta=error&reason=${encodeURIComponent(reason)}`)
  }
  if (typeof ticket !== 'string' || !ticket) return sendRedirect(event, '/login?facebook=error')
  try {
    const result = await $fetch<LoginResult>(getUpstreamUrl(event, '/auth/facebook/exchange'), {
      method: 'POST', body: { ticket }, timeout: 10_000,
    })
    // Keep the workspace that initiated reconnect. Falling back to the first
    // membership made a successful OAuth callback appear expired whenever a
    // user belonged to more than one workspace.
    const membership = result.accountId
      ? result.user?.accounts?.find(item => item.account.id === result.accountId)
      : result.isConnect ? undefined : result.user?.accounts?.[0]
    if (!result.access_token || !membership) throw createError({ statusCode: 502 })
    // OAuth returns through a cross-site top-level redirect (Facebook ->
    // callback gateway -> this app). Lax allows the newly issued session to be
    // sent on the immediate redirect to /meta-pages; Strict can cause a false
    // unauthenticated redirect to /login during that same navigation chain.
    const cookie = { httpOnly: true, secure: !import.meta.dev, sameSite: 'lax' as const, path: '/', maxAge: Number(config.sessionMaxAge) }
    setCookie(event, config.sessionCookieName, result.access_token, cookie)
    setCookie(event, config.accountCookieName, membership.account.id, cookie)

    const isConnect = result.isConnect ?? (query.meta === 'connected')
    if (isConnect) {
      return sendRedirect(event, '/meta-pages?meta=connected')
    }
    return sendRedirect(event, '/')
  } catch (error:any) {
    if(error?.response?.status===401)return sendRedirect(event,'/login?facebook=expired')
    return sendRedirect(event, '/login?facebook=error')
  }
})
