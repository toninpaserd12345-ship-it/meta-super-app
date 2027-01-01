import vuetify, { transformAssetUrls } from 'vite-plugin-vuetify'

export default defineNuxtConfig({
  compatibilityDate: '2026-09-11',
  devtools: { enabled: true },
  app: {
    head: {
      title: 'Packdee — E-Commerce & Ads Intelligence',
      link: [{rel:'manifest',href:'/manifest.webmanifest?v=4'},{rel:'apple-touch-icon',sizes:'180x180',href:'/apple-touch-icon.png?v=4'},{rel:'icon',type:'image/svg+xml',href:'/icons/packdee.svg?v=4'},{rel:'icon',type:'image/png',sizes:'32x32',href:'/icons/packdee-32.png?v=4'}],
      meta: [
        { name: 'viewport', content: 'width=device-width, initial-scale=1, viewport-fit=cover, interactive-widget=resizes-content' },
        { name: 'description', content: 'Packdee - ລະບົບຈັດການຮ້ານຄ້າ, ອໍເດີ, ແຊັດ ແລະ ໂຄສະນາ ຄົບຈົບໃນບ່ອນດຽວ' },
        { name: 'theme-color', content: '#F5F6F8' },
        { name: 'apple-mobile-web-app-title', content: 'Packdee' },
        { name: 'application-name', content: 'Packdee' },
      ],
    },
  },
  css: [
    'vuetify/styles',
    '@mdi/font/css/materialdesignicons.css',
    '@fontsource/noto-sans-lao/lao-400.css',
    '@fontsource/noto-sans-lao/lao-500.css',
    '@fontsource/noto-sans-lao/lao-600.css',
    '@fontsource/noto-sans-lao/lao-700.css',
    '@fontsource/noto-sans-thai/thai-400.css',
    '@fontsource/noto-sans-thai/thai-500.css',
    '@fontsource/noto-sans-thai/thai-600.css',
    '@fontsource/noto-sans-thai/thai-700.css',
    '~/assets/tokens.css',
    '~/assets/main.css',
    '~/assets/packdee-app.css',
  ],
  build: { transpile: ['vuetify'] },
  modules: [
    (_options, nuxt) => {
      nuxt.hooks.hook('vite:extendConfig', (config) => {
        config.plugins?.push(vuetify({ autoImport: true }))
      })
    },
  ],
  vite: {
    vue: { template: { transformAssetUrls } },
    ssr: { noExternal: ['vuetify'] },
  },
  runtimeConfig: {
    apiBaseUrl: 'https://api2.157.230.245.52.nip.io',
    apiLoginPath: '/auth/login',
    apiMePath: '/auth/me',
    sessionCookieName: 'app_session',
    accountCookieName: 'active_account',
    sessionMaxAge: 60 * 60 * 8,
    public: { appName: 'Packdee' },
  },
  routeRules: {
    // The authenticated editor has no public SSR content. Mount it client-side
    // so the saved draft and live workspace data share a single initial render.
    '/auto-replies': { ssr: false },
    '/product-info': {headers:{'Cache-Control':'no-store','X-Robots-Tag':'noindex, nofollow','Referrer-Policy':'no-referrer'}},
    '/**': {
      headers: {
        'Content-Security-Policy': "default-src 'self'; img-src 'self' data: https: blob:; font-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline' blob: https://connect.facebook.net https://static.cloudflareinsights.com; worker-src 'self' blob:; connect-src 'self' https: blob: data: https://www.facebook.com https://web.facebook.com https://graph.facebook.com https://connect.facebook.net; media-src 'self' https: blob: data:; frame-src https://www.facebook.com https://web.facebook.com; frame-ancestors 'none'; base-uri 'self'; form-action 'self'",
        'Referrer-Policy': 'strict-origin-when-cross-origin',
        'Permissions-Policy': 'camera=(), microphone=(self), geolocation=()',
        'X-Content-Type-Options': 'nosniff',
        'X-Frame-Options': 'DENY',
      },
    },
  },
  typescript: { typeCheck: true, strict: true },
})
