export default defineNuxtConfig({
  compatibilityDate: '2026-09-11',
  ssr: false,
  app: {
    head: {
      title: 'Packdee',
      htmlAttrs: { lang: 'lo' },
      meta: [{ name: 'viewport', content: 'width=device-width, initial-scale=1, viewport-fit=cover' }],
    },
  },
  css: ['@fontsource/noto-sans-lao/400.css', '@fontsource/noto-sans-lao/600.css', '~/assets/v2.css'],
  runtimeConfig: {
    apiBaseUrl: 'http://127.0.0.1:8080',
    apiLoginPath: '/auth/login',
    apiMePath: '/auth/me',
    sessionCookieName: 'app_session',
    accountCookieName: 'active_account',
    sessionMaxAge: 60 * 60 * 8,
  },
  typescript: { strict: true },
})
