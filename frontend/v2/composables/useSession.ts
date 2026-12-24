import type { AuthResponse, Permission } from '../types/auth'

export function useSession() {
  const session = useState<AuthResponse | null>('v2.session', () => null)
  const account = computed(() => session.value?.activeAccount)
  function can(permission: Permission) {
    const claims = session.value?.user.accounts.find(member => member.account.id === account.value?.id)?.claims
    return Boolean(claims?.includes('*') || claims?.includes(permission))
  }
  async function restore() {
    session.value = await $fetch<AuthResponse>('/api/auth/me', { retry: 0 })
  }
  async function login(email: string, password: string) {
    session.value = await $fetch<AuthResponse>('/api/auth/login', { method: 'POST', body: { email, password } })
    await navigateTo('/')
  }
  async function switchWorkspace(accountId: string) {
    await $fetch('/api/auth/account', { method: 'POST', body: { accountId } })
    window.location.assign('/')
  }
  async function logout() {
    await $fetch('/api/auth/logout', { method: 'POST' })
    session.value = null
    await navigateTo('/login')
  }
  return { session, account, can, restore, login, switchWorkspace, logout }
}
