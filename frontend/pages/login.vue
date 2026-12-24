<script setup lang="ts">
definePageMeta({ layout: false })

const { user, fetchUser } = useAuth()
const { locale, setLocale, l } = useLocale()

if (!user.value) await fetchUser()
if (user.value) await navigateTo('/')

const languages = [{ code: 'lo', label: 'ລາວ' }, { code: 'th', label: 'ไทย' }, { code: 'en', label: 'English' }] as const

const errorMessage = ref('')
const facebookLoading = ref(false)
const emailLoading = ref(false)
const email = ref('')
const password = ref('')
const showPassword = ref(false)

const route = useRoute()
const facebookResult = route.query.facebook
if (facebookResult === 'error') {
  errorMessage.value = l({
    lo: 'ບໍ່ສາມາດເຂົ້າສູ່ລະບົບດ້ວຍ Facebook ໄດ້ ກະລຸນາລອງໃໝ່ອີກຄັ້ງ',
    th: 'ไม่สามารถเข้าสู่ระบบด้วย Facebook ได้ กรุณาลองใหม่อีกครั้ง',
    en: 'Facebook sign-in could not be completed. Please try again.'
  })
}
if (facebookResult === 'expired') {
  errorMessage.value = l({
    lo: 'ການເຊື່ອມຕໍ່ໝົດເວລາ ກະລຸນາກົດປຸ່ມເຂົ້າສູ່ລະບົບໃໝ່',
    th: 'การเชื่อมต่อหมดอายุ กรุณากดปุ่มเข้าสู่ระบบใหม่อีกครั้ง',
    en: 'This session expired. Please click Continue with Facebook again.'
  })
}

async function loginWithFacebook() {
  if (facebookLoading.value || emailLoading.value) return
  facebookLoading.value = true
  errorMessage.value = ''
  try {
    const result = await $fetch<{ authorizationUrl: string }>('/api/auth/facebook/start', { method: 'POST' })
    window.location.assign(result.authorizationUrl)
  } catch {
    errorMessage.value = l({
      lo: 'ບໍ່ສາມາດເຊື່ອມຕໍ່ Facebook ໄດ້ໃນເວລານີ້ ກະລຸນາລອງໃໝ່',
      th: 'ไม่สามารถเชื่อมต่อ Facebook ได้ในขณะนี้ กรุณาลองใหม่อีกครั้ง',
      en: 'Unable to connect to Facebook. Please try again.'
    })
    facebookLoading.value = false
  }
}

async function loginWithEmail() {
  if (emailLoading.value || facebookLoading.value) return
  if (!email.value.trim() || !password.value) {
    errorMessage.value = l({
      lo: 'ກະລຸນາປ້ອນອີເມວ ແລະ ລະຫັດຜ່ານໃຫ້ຄົບຖ້ວນ',
      th: 'กรุณากรอกอีเมลและรหัสผ่านให้ครบถ้วน',
      en: 'Email and password are required.'
    })
    return
  }
  emailLoading.value = true
  errorMessage.value = ''
  try {
    await $fetch('/api/auth/login', {
      method: 'POST',
      body: { email: email.value.trim(), password: password.value }
    })
    await fetchUser()
    await navigateTo('/')
  } catch (err: any) {
    errorMessage.value = err?.statusMessage || err?.data?.message || err?.message || l({
      lo: 'ອີເມວ ຫຼື ລະຫັດຜ່ານບໍ່ຖືກຕ້ອງ ກະລຸນາກວດສອບຄືນ',
      th: 'อีเมลหรือรหัสผ่านไม่ถูกต้อง กรุณาตรวจสอบอีกครั้ง',
      en: 'Invalid email or password. Please try again.'
    })
    emailLoading.value = false
  }
}
</script>

<template>
  <main class="packdee-signin">
    <header class="signin-header">
      <div class="signin-brand">
        <span class="signin-mark"><v-icon icon="mdi-package-variant-closed" size="23" aria-hidden="true" /></span>
        Packdee
      </div>
      <div class="signin-language" role="group" aria-label="Language">
        <button v-for="language in languages" :key="language.code" type="button"
          :aria-pressed="locale === language.code" @click="setLocale(language.code)">{{ language.label }}</button>
      </div>
    </header>

    <section class="signin-panel" aria-labelledby="signin-title">
      <h1 id="signin-title">{{ l({ lo: 'ເຂົ້າສູ່ Packdee', th: 'เข้าสู่ Packdee', en: 'Sign in to Packdee' }) }}</h1>
      <p class="signin-intro">{{ l({ lo: 'ເຂົ້າສູ່ລະບົບເພື່ອຈັດການຮ້ານຄ້າຂອງທ່ານ', th: 'เข้าสู่ระบบเพื่อจัดการร้านค้าของคุณ', en: 'Sign in to manage your store.' }) }}</p>

      <button class="signin-button signin-facebook" type="button" :disabled="facebookLoading || emailLoading"
        :aria-busy="facebookLoading" @click="loginWithFacebook">
        <v-icon icon="mdi-facebook" size="23" aria-hidden="true" />
        {{ facebookLoading ? l({ lo: 'ກຳລັງເຊື່ອມຕໍ່…', th: 'กำลังเชื่อมต่อ…', en: 'Connecting…' }) : l({ lo: 'ເຂົ້າດ້ວຍ Facebook', th: 'เข้าสู่ระบบด้วย Facebook', en: 'Continue with Facebook' }) }}
      </button>

      <div class="signin-divider">{{ l({ lo: 'ຫຼື ໃຊ້ອີເມວ', th: 'หรือใช้อีเมล', en: 'or use email' }) }}</div>

      <form class="signin-form" @submit.prevent="loginWithEmail">
        <label for="signin-email">{{ l({ lo: 'ອີເມວ', th: 'อีเมล', en: 'Email' }) }}</label>
        <input id="signin-email" v-model="email" name="email" type="email" autocomplete="username" autocapitalize="none" required />

        <label for="signin-password">{{ l({ lo: 'ລະຫັດຜ່ານ', th: 'รหัสผ่าน', en: 'Password' }) }}</label>
        <div class="signin-password">
          <input id="signin-password" v-model="password" name="password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" required />
          <button type="button" :aria-label="showPassword ? l({ lo: 'ເຊື່ອງລະຫັດຜ່ານ', th: 'ซ่อนรหัสผ่าน', en: 'Hide password' }) : l({ lo: 'ສະແດງລະຫັດຜ່ານ', th: 'แสดงรหัสผ่าน', en: 'Show password' })" @click="showPassword = !showPassword">
            <v-icon :icon="showPassword ? 'mdi-eye-off-outline' : 'mdi-eye-outline'" size="21" aria-hidden="true" />
          </button>
        </div>

        <p v-if="errorMessage" class="signin-error" role="alert">{{ errorMessage }}</p>
        <button class="signin-button signin-submit" type="submit" :disabled="emailLoading || facebookLoading" :aria-busy="emailLoading">
          {{ emailLoading ? l({ lo: 'ກຳລັງເຂົ້າສູ່ລະບົບ…', th: 'กำลังเข้าสู่ระบบ…', en: 'Signing in…' }) : l({ lo: 'ເຂົ້າສູ່ລະບົບ', th: 'เข้าสู่ระบบ', en: 'Sign in' }) }}
        </button>
      </form>
    </section>
  </main>
</template>

<style scoped>
.packdee-signin {
  --signin-text: #182a3f;
  --signin-muted: #56677a;
  --signin-border: #ccd7e4;
  --signin-blue: #245aa2;
  min-height: 100dvh;
  padding: max(16px, env(safe-area-inset-top)) max(16px, env(safe-area-inset-right)) max(24px, env(safe-area-inset-bottom)) max(16px, env(safe-area-inset-left));
  background: #f3f6fa;
  color: var(--signin-text);
}
.signin-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 16px;
  max-width: 1120px;
  margin: auto;
}
.signin-brand { display: flex; align-items: center; gap: 8px; font-size: 19px; font-weight: 700; }
.signin-mark { display: grid; place-items: center; width: 40px; height: 40px; border-radius: 10px; background: #dceaff; color: #1a508f; }
.signin-language { display: flex; gap: 2px; }
.signin-language button { padding: 0 8px; min-width: 44px; min-height: 44px; color: var(--signin-muted); font-size: 13px; border-radius: 8px; }
.signin-language button[aria-pressed="true"] { background: #e0ebfb; color: #204e89; font-weight: 700; }
.signin-panel {
  width: min(100%, 440px);
  margin: clamp(28px, 8vh, 88px) auto 0;
  padding: 28px;
  background: white;
  border: 1px solid #dce5ee;
  border-radius: 20px;
  box-shadow: 0 12px 38px #203b5610;
}
.signin-panel h1 { font-size: clamp(24px, 4vw, 30px); line-height: 1.35; margin: 0; }
.signin-intro { color: var(--signin-muted); margin: 8px 0 24px; }
.signin-button { display: flex; justify-content: center; align-items: center; gap: 8px; width: 100%; min-height: 48px; padding: 8px 12px; border: 1px solid var(--signin-border); border-radius: 10px; font-weight: 700; }
.signin-facebook { color: var(--signin-blue); background: #fff; }
.signin-divider { display: flex; align-items: center; gap: 12px; margin: 20px 0; color: var(--signin-muted); font-size: 13px; }
.signin-divider::before, .signin-divider::after { content: ''; flex: 1; height: 1px; background: #dce5ee; }
.signin-form { display: grid; gap: 8px; }
.signin-form label { font-size: 14px; font-weight: 600; }
.signin-form input { width: 100%; min-height: 48px; border: 1px solid var(--signin-border); border-radius: 10px; padding: 8px 12px; background: white; font: inherit; font-size: 16px; }
.signin-form > label:not(:first-child) { margin-top: 8px; }
.signin-password { position: relative; }
.signin-password input { padding-inline-end: 48px; }
.signin-password button { position: absolute; inset: 2px 2px 2px auto; width: 44px; display: grid; place-items: center; color: var(--signin-muted); border-radius: 8px; }
.signin-submit { margin-top: 8px; background: var(--signin-blue); color: white; border-color: var(--signin-blue); }
.signin-button:disabled { opacity: .65; cursor: wait; }
.signin-error { margin: 4px 0 0; color: #9b2536; font-size: 14px; overflow-wrap: anywhere; }
.packdee-signin :is(button, input):focus-visible { outline: 2px solid var(--signin-blue); outline-offset: 2px; }
@media (max-width: 480px) { .signin-panel { padding: 20px; } }
</style>
