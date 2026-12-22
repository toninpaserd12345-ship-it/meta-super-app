<script setup lang="ts">
definePageMeta({ layout: 'auth' })

const { user, fetchUser } = useAuth()
const { locale, setLocale, l } = useLocale()
if (!user.value) await fetchUser()
if (user.value) await navigateTo('/')

const route = useRoute()
const errorMessage = ref('')
const facebookLoading = ref(false)
const emailLoading = ref(false)
const email = ref('')
const password = ref('')
const showPassword = ref(false)

if (route.query.facebook === 'error') errorMessage.value = l({ lo: 'ການເຂົ້າລະບົບ Facebook ບໍ່ສຳເລັດ. ກະລຸນາລອງໃໝ່.', th: 'เข้าสู่ระบบ Facebook ไม่สำเร็จ กรุณาลองใหม่', en: 'Facebook sign-in could not be completed. Try again.' })
if (route.query.facebook === 'expired') errorMessage.value = l({ lo: 'ເວລາເຊື່ອມຕໍ່ໝົດແລ້ວ. ກະລຸນາເລີ່ມໃໝ່.', th: 'การเชื่อมต่อหมดเวลา กรุณาเริ่มใหม่', en: 'The connection expired. Please start again.' })

async function loginWithFacebook() {
  facebookLoading.value = true
  errorMessage.value = ''
  try {
    const result = await $fetch<{ authorizationUrl: string }>('/api/auth/facebook/start', { method: 'POST' })
    window.location.assign(result.authorizationUrl)
  } catch {
    errorMessage.value = l({ lo: 'ຕອນນີ້ເຊື່ອມຕໍ່ Facebook ບໍ່ໄດ້. ກະລຸນາລອງໃໝ່.', th: 'ขณะนี้เชื่อมต่อ Facebook ไม่ได้ กรุณาลองใหม่', en: 'Facebook is unavailable right now. Please try again.' })
    facebookLoading.value = false
  }
}

async function loginWithEmail() {
  if (!email.value.trim() || !password.value) {
    errorMessage.value = l({ lo: 'ກະລຸນາປ້ອນອີເມວ ແລະລະຫັດຜ່ານ.', th: 'กรุณากรอกอีเมลและรหัสผ่าน', en: 'Enter your email and password.' })
    return
  }
  emailLoading.value = true
  errorMessage.value = ''
  try {
    await $fetch('/api/auth/login', { method: 'POST', body: { email: email.value.trim(), password: password.value } })
    await fetchUser()
    await navigateTo('/')
  } catch (error: any) {
    errorMessage.value = error?.data?.message || l({ lo: 'ອີເມວ ຫຼືລະຫັດຜ່ານບໍ່ຖືກຕ້ອງ.', th: 'อีเมลหรือรหัสผ่านไม่ถูกต้อง', en: 'The email or password is incorrect.' })
    emailLoading.value = false
  }
}
</script>

<template>
  <main class="login-page">
    <section class="login-introduction">
      <div class="brand"><span>P</span><strong>Packdee</strong></div>
      <div class="intro-copy">
        <h1>{{ l({ lo: 'ຮ້ານຄ້າຂອງທ່ານ ຢູ່ໃນບ່ອນດຽວ', th: 'ร้านค้าของคุณ อยู่ในที่เดียว', en: 'Run your shop from one place' }) }}</h1>
        <p>{{ l({ lo: 'ຈັດການແຊັດ, ອໍເດີ, ສິນຄ້າ ແລະການຕອບອັດຕະໂນມັດ ໂດຍແຍກຂໍ້ມູນແຕ່ລະຮ້ານຢ່າງປອດໄພ.', th: 'จัดการแชท ออเดอร์ สินค้า และระบบตอบอัตโนมัติ โดยแยกข้อมูลแต่ละร้านอย่างปลอดภัย', en: 'Manage conversations, orders, inventory and automations with strict workspace separation.' }) }}</p>
      </div>
      <ul>
        <li><v-icon icon="mdi-message-text-outline" />{{ l({ lo: 'ຕອບລູກຄ້າຈາກ Inbox ດຽວ', th: 'ตอบลูกค้าจาก Inbox เดียว', en: 'One inbox for customer conversations' }) }}</li>
        <li><v-icon icon="mdi-receipt-text-outline" />{{ l({ lo: 'ສ້າງອໍເດີໄດ້ຂະນະສົນທະນາ', th: 'สร้างออเดอร์ระหว่างสนทนา', en: 'Create orders while chatting' }) }}</li>
        <li><v-icon icon="mdi-connection" />{{ l({ lo: 'ເຊື່ອມສິນຄ້າກັບຄຳຕອບອັດຕະໂນມັດ', th: 'เชื่อมสินค้ากับข้อความอัตโนมัติ', en: 'Connect products to automated replies' }) }}</li>
      </ul>
    </section>

    <section class="login-panel" aria-labelledby="login-title">
      <div class="language-switch" aria-label="Language">
        <button :class="{ active: locale === 'lo' }" @click="setLocale('lo')">ລາວ</button>
        <button :class="{ active: locale === 'th' }" @click="setLocale('th')">ไทย</button>
        <button :class="{ active: locale === 'en' }" @click="setLocale('en')">EN</button>
      </div>
      <div class="mobile-brand"><span>P</span><strong>Packdee</strong></div>
      <h2 id="login-title">{{ l({ lo: 'ເຂົ້າສູ່ລະບົບ', th: 'เข้าสู่ระบบ', en: 'Sign in' }) }}</h2>
      <p class="login-help">{{ l({ lo: 'ເລືອກວິທີທີ່ໃຊ້ກັບຮ້ານຂອງທ່ານ', th: 'เลือกวิธีที่ใช้กับร้านของคุณ', en: 'Choose how you access your workspace.' }) }}</p>

      <div v-if="errorMessage" class="login-error" role="alert"><v-icon icon="mdi-alert-circle-outline" /> <span>{{ errorMessage }}</span></div>

      <button class="facebook-button" :disabled="facebookLoading" @click="loginWithFacebook">
        <v-progress-circular v-if="facebookLoading" indeterminate size="20" width="2" />
        <v-icon v-else icon="mdi-facebook" size="22" />
        {{ l({ lo: 'ດຳເນີນການຕໍ່ດ້ວຍ Facebook', th: 'ดำเนินการต่อด้วย Facebook', en: 'Continue with Facebook' }) }}
      </button>

      <div class="divider"><span>{{ l({ lo: 'ຫຼື', th: 'หรือ', en: 'or' }) }}</span></div>

      <form @submit.prevent="loginWithEmail">
        <label for="email">{{ l({ lo: 'ອີເມວ', th: 'อีเมล', en: 'Email' }) }}</label>
        <input id="email" v-model="email" type="email" autocomplete="email" inputmode="email" required />
        <label for="password">{{ l({ lo: 'ລະຫັດຜ່ານ', th: 'รหัสผ่าน', en: 'Password' }) }}</label>
        <div class="password-field">
          <input id="password" v-model="password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" required />
          <button type="button" :aria-label="showPassword ? 'Hide password' : 'Show password'" @click="showPassword = !showPassword"><v-icon :icon="showPassword ? 'mdi-eye-off-outline' : 'mdi-eye-outline'" /></button>
        </div>
        <button class="submit-button" :disabled="emailLoading" type="submit">
          <v-progress-circular v-if="emailLoading" indeterminate size="20" width="2" />
          <span v-else>{{ l({ lo: 'ເຂົ້າສູ່ລະບົບ', th: 'เข้าสู่ระบบ', en: 'Sign in' }) }}</span>
        </button>
      </form>
      <p class="security-note"><v-icon icon="mdi-lock-outline" />{{ l({ lo: 'ຂໍ້ມູນຮ້ານແຕ່ລະຮ້ານຖືກແຍກອອກຈາກກັນ', th: 'ข้อมูลของแต่ละร้านแยกออกจากกัน', en: 'Each workspace keeps its data isolated.' }) }}</p>
    </section>
  </main>
</template>

<style scoped>
.login-page{min-height:100dvh;display:grid;grid-template-columns:minmax(0,1.1fr) minmax(420px,.9fr);background:var(--color-background)}.login-introduction{display:flex;flex-direction:column;justify-content:center;padding:clamp(40px,8vw,120px);background:var(--shell-rail);color:white}.brand,.mobile-brand{display:flex;align-items:center;gap:10px}.brand>span,.mobile-brand>span{width:42px;height:42px;display:grid;place-items:center;border-radius:12px;background:var(--color-primary);font-size:20px;font-weight:800}.brand strong,.mobile-brand strong{font-size:18px}.intro-copy{max-width:620px;margin:clamp(56px,10vh,110px) 0 38px}.intro-copy h1{max-width:12ch;margin-bottom:18px;color:white;font-size:clamp(38px,5vw,68px);line-height:1.08}.intro-copy p{max-width:58ch;margin:0;color:var(--shell-rail-muted);font-size:16px}.login-introduction ul{display:grid;gap:15px;margin:0;padding:0;list-style:none;color:#dbe5f3}.login-introduction li{display:flex;align-items:center;gap:12px;font-weight:600}.login-introduction li .v-icon{color:var(--color-primary-bright)}.login-panel{position:relative;width:min(100%,520px);align-self:center;justify-self:center;padding:40px}.language-switch{position:absolute;top:0;right:40px;display:flex;gap:3px;padding:3px;border:1px solid var(--color-border);border-radius:10px;background:var(--color-surface)}.language-switch button{min-width:42px;height:36px;border:0;border-radius:7px;background:transparent;color:var(--color-text-secondary);font-size:12px;font-weight:700;cursor:pointer}.language-switch button.active{background:var(--color-surface-soft);color:var(--color-text)}.mobile-brand{display:none}.login-panel h2{margin:34px 0 4px;font-size:28px}.login-help{margin:0 0 26px;color:var(--color-text-secondary)}.login-error{display:flex;align-items:flex-start;gap:8px;margin-bottom:16px;padding:12px;border:1px solid var(--color-error-border);border-radius:10px;background:var(--color-error-soft);color:var(--color-error);font-size:13px}.facebook-button,.submit-button{width:100%;min-height:50px;display:flex;align-items:center;justify-content:center;gap:10px;border:0;border-radius:10px;background:var(--color-primary);color:white;font:inherit;font-size:14px;font-weight:700;cursor:pointer}.facebook-button:disabled,.submit-button:disabled{opacity:.6}.divider{display:flex;align-items:center;gap:12px;margin:22px 0;color:var(--color-text-muted);font-size:12px}.divider:before,.divider:after{content:'';height:1px;flex:1;background:var(--color-border)}form{display:grid;gap:8px}form label{margin-top:6px}.login-panel input{width:100%;padding:0 12px}.password-field{position:relative}.password-field input{padding-right:50px}.password-field button{position:absolute;right:3px;top:3px;width:38px;height:38px;border:0;border-radius:8px;background:transparent;color:var(--color-text-secondary);cursor:pointer}.submit-button{margin-top:12px;background:var(--shell-rail)}.security-note{display:flex;align-items:center;justify-content:center;gap:6px;margin:22px 0 0;color:var(--color-text-muted);font-size:12px}.security-note .v-icon{color:var(--color-success)}
@media(max-width:900px){.login-page{grid-template-columns:1fr}.login-introduction{display:none}.login-panel{padding:32px 24px}.mobile-brand{display:flex;margin-bottom:48px}.mobile-brand strong{color:var(--color-text)}.language-switch{top:32px;right:24px}.login-panel h2{margin-top:0}}
@media(max-width:430px){.login-panel{align-self:start;padding:24px 18px calc(32px + env(safe-area-inset-bottom))}.language-switch{top:24px;right:18px}.mobile-brand{margin-bottom:54px}.login-panel h2{font-size:24px}}
</style>
