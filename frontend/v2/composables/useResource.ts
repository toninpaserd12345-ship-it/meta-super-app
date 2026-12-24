export function apiPath(path: string) {
  return '/api/proxy/api/v1/' + path
}

export function errorText(error: unknown) {
  const failure = error as { data?: { error?: string | { message?: string }; message?: string; statusMessage?: string }; message?: string } | null
  const detail = failure?.data?.error
  return (typeof detail === 'string' ? detail : detail?.message) || failure?.data?.message || failure?.data?.statusMessage || failure?.message || 'ມີບັນຫາ ກະລຸນາລອງໃໝ່'
}

export function useResource<T>(path: string) {
  const { account } = useSession()
  return useFetch<T>(apiPath(path), {
    key: 'v2:' + account.value?.id + ':' + path,
    server: false,
    headers: { 'Cache-Control': 'no-cache' },
    getCachedData: () => undefined,
  })
}

export async function uploadMedia(file: File) {
  const body = new FormData()
  body.append('file', file)
  return (await $fetch<{ url: string }>(apiPath('storage/upload'), { method: 'POST', body })).url
}
