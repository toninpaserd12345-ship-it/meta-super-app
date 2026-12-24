export default defineNuxtRouteMiddleware(async (to) => {
  if (to.path === '/login') return
  const { session, restore } = useSession()
  if (session.value) return
  try {
    await restore()
  } catch (error) {
    const failure = error as { statusCode?: number }
    if (failure.statusCode === 401) return navigateTo('/login')
    throw error
  }
})
