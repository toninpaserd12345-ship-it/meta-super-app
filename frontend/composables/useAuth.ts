import {homeDestination} from '~/config/navigation'
import type { Account, AuthResponse, Permission, User } from '~/types/auth'

export function useAuth() {
  const user = useState<User | null>('auth.user', () => null)
  const activeAccount = useState<Account | null>('auth.account', () => null)
  const switchingAccount = useState('auth.switchingAccount', () => false)
  const accountTransition=useState('auth.accountTransition',()=>false)
  const workspaceHistoryFloor=useState<number|null>('auth.workspaceHistoryFloor',()=>null)
  const requestFetch = useRequestFetch()
  const router=useRouter()

  async function login(email: string, password: string) {
    const result = await $fetch<AuthResponse>('/api/auth/login', {
      method: 'POST',
      body: { email, password },
    })
    clearApiCache()
    workspaceHistoryFloor.value=null
    user.value = result.user
    activeAccount.value = result.activeAccount
    return result.user
  }

  async function fetchUser() {
    try {
      // Forward the incoming session cookie during SSR. Plain $fetch creates a
      // new server-side request without the browser cookies and caused the
      // auth middleware to redirect successful Facebook logins back to /login.
      const result = await requestFetch<AuthResponse>('/api/auth/me')
      user.value = result.user
      activeAccount.value = result.activeAccount
    } catch {
      user.value = null
      activeAccount.value = null
    }
    return user.value
  }

  async function switchAccount(accountId: string) {
    if (!accountId || accountId === activeAccount.value?.id || switchingAccount.value) return
    switchingAccount.value = true
    try {
      const result = await $fetch<AuthResponse>('/api/auth/account', { method: 'POST', body: { accountId } })
      if(result.activeAccount?.id!==accountId||!result.user.accounts.some(m=>m.account.id===accountId))throw new Error('Workspace switch not verified')
      // Unmount the previous workspace's view BEFORE applying the new identity;
      // an owner-only page must never remount on the employee workspace.
      accountTransition.value=true
      await nextTick()
      clearApiCache()
      const position=router.options.history.state.position
      workspaceHistoryFloor.value=typeof position==='number'?position:null
      user.value = result.user
      activeAccount.value = result.activeAccount
      const destination=homeDestination(can)||'/'
      // A new workspace starts at its role-appropriate home, with no old order,
      // customer, channel or warehouse query parameters in the new route.
      try{
        const failure=await router.replace(destination)
        if(failure&&router.currentRoute.value.path!==destination)throw new Error('Workspace route failed')
      }catch(e){
        if(import.meta.client){window.location.replace(destination);return}
        throw e
      }
      await nextTick()
    } finally {
      accountTransition.value=false
      switchingAccount.value = false
    }
  }

  function can(claim: Permission) {
    const membership = user.value?.accounts?.find(item => item.account.id === activeAccount.value?.id)
    return Boolean(membership?.claims.includes('*') || membership?.claims.includes(claim))
  }

  async function logout() {
    if(import.meta.client&&'serviceWorker' in navigator){
      try{const registration=await navigator.serviceWorker.getRegistration('/');const subscription=await registration?.pushManager?.getSubscription();if(subscription){try{await $fetch('/api/proxy/api/v1/order-notifications',{method:'DELETE',headers:{'X-Packdee-Workspace':activeAccount.value?.id||''},body:{endpoint:subscription.endpoint},timeout:2000,retry:0})}catch{};await subscription.unsubscribe()}localStorage.removeItem('packdee:push-binding')}catch{}
    }
    await $fetch('/api/auth/logout', { method: 'POST' })
    user.value = null
    activeAccount.value = null
    workspaceHistoryFloor.value=null
    clearApiCache()
    await navigateTo('/login')
  }

  return { user, activeAccount, switchingAccount, accountTransition, workspaceHistoryFloor, login, fetchUser, switchAccount, can, logout }
}
