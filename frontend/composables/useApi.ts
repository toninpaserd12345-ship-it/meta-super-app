import type { UseFetchOptions } from 'nuxt/app'

type ApiOptions<T> = UseFetchOptions<T> & { clientCacheTtl?: number }
const inflightRequests = new Map<string, Promise<unknown>>()
const pageCache = new Map<string, { data: unknown; expiresAt: number }>()
let cacheRevision = 0

// Cache only read-only catalog data. Use milliseconds and keep the cache in
// the browser's memory so reload, logout and tenant switches start clean.
const catalogTtl = new Map([
  ['/proxy/api/v1/meta/pages?source=saved', 30_000],
  ['/proxy/api/v1/products', 15_000],
  ['/proxy/api/v1/replies', 15_000],
  ['/proxy/api/v1/automations', 10_000],
  ['/proxy/api/v1/warehouses', 15_000],
])

export function clearApiCache(prefix = '') {
  cacheRevision++
  for (const key of pageCache.keys()) {
    if (!prefix || key.endsWith(':' + prefix)) pageCache.delete(key)
  }
}

export function useApiClient() {
  const account = useState<{ id?: string } | null>('auth.account', () => null)
  async function cachedFetch<T>(url: string, ttl = 0, force = false): Promise<T> {
    void ttl
    const key = `client:${account.value?.id || 'none'}:${url}`
    const pending = !force ? inflightRequests.get(key) : undefined
    if (pending) return pending as Promise<T>

    // Dynamic workspace data must always be read from the API. We only collapse
    // identical requests that are in flight at the same time; nothing is stored.
    const request = $fetch<T>(url, {
      headers: { 'Cache-Control': 'no-cache' },
    }).finally(() => {
      if (inflightRequests.get(key) === request) inflightRequests.delete(key)
    })
    inflightRequests.set(key, request)
    return request
  }

  return { cachedFetch, clear: clearApiCache }
}

export function useApi<T>(url: string | (() => string), options: ApiOptions<T> = {}) {
  const account = useState<{ id?: string } | null>('auth.account', () => null)
  const user = useState<{ id?: string } | null>('auth.user', () => null)
  const { clientCacheTtl, ...fetchOptions } = options
  const resolvedUrl = computed(() => typeof url === 'function' ? url() : url)
  const cacheKey = computed(() => `api:${user.value?.id || 'none'}:${account.value?.id || 'none'}:${resolvedUrl.value}`)
  const method = String(toValue(fetchOptions.method) || 'GET').toUpperCase()
  const ttl = typeof url === 'string' && method === 'GET' && !fetchOptions.query && !fetchOptions.params && !fetchOptions.transform && !fetchOptions.pick
    ? clientCacheTtl ?? catalogTtl.get(url) ?? 0 : 0
  const initialKey = cacheKey.value
  const initialRevision = cacheRevision
  const remember = (data: unknown) => {
    if (!import.meta.client || ttl <= 0 || !user.value?.id || !account.value?.id ||
        initialKey !== cacheKey.value || initialRevision !== cacheRevision || data == null) return
    try {
      pageCache.set(initialKey, { data: structuredClone(toRaw(data)), expiresAt: Date.now() + ttl })
    } catch {
      // An unsupported payload should never turn a successful read into a failed one.
      return
    }
    if (pageCache.size > 100) {
      const oldest = pageCache.keys().next().value
      if (oldest) pageCache.delete(oldest)
    }
  }

  return useFetch(url, {
    ...fetchOptions,
    key: cacheKey,
    baseURL: '/api',
    credentials: 'same-origin',
    headers: { Accept: 'application/json', 'Cache-Control': 'no-cache', ...fetchOptions.headers },
    dedupe: 'defer',
    onResponse: [
      ...[fetchOptions.onResponse].flat().filter(Boolean),
      ({ response }) => { if (response.ok) remember(response._data) },
    ] as UseFetchOptions<T>['onResponse'],
    getCachedData: (key, app, context) => {
      if (app.isHydrating && context.cause === 'initial') {
        const data = app.payload.data[key]
        remember(data)
        return data
      }
      if (!import.meta.client || ttl <= 0 || context.cause !== 'initial') return undefined
      const entry = pageCache.get(key)
      if (!entry) return undefined
      if (entry.expiresAt <= Date.now()) {
        pageCache.delete(key)
        return undefined
      }
      return structuredClone(entry.data)
    },
  })
}
