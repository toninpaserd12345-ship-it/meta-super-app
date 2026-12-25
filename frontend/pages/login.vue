<script setup lang="ts">
definePageMeta({ layout: 'auth' })

const { user, fetchUser, login } = useAuth()
const { locale, setLocale, l } = useLocale()

if (!user.value) await fetchUser()
if (user.value) await navigateTo('/')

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
    await login(email.value.trim(), password.value)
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
  <main class="signin-shell">
    <section class="signin-panel">
      <header class="signin-brand">
        <span class="signin-mark">P</span>
        <strong>Packdee</strong>
        <select :value="locale" :aria-label="l({lo:'ພາສາ',th:'ภาษา',en:'Language'})"
          @change="setLocale(($event.target as HTMLSelectElement).value as typeof locale)">
          <option value="lo">ລາວ</option><option value="th">ไทย</option><option value="en">English</option>
        </select>
      </header>
      <h1>{{ l({lo:'ເຂົ້າສູ່ຮ້ານຂອງເຈົ້າ',th:'เข้าสู่ร้านของคุณ',en:'Sign in to your shop'}) }}</h1>
      <v-alert v-if="errorMessage" type="error" variant="tonal" class="mb-4" role="alert">{{ errorMessage }}</v-alert>
      <v-btn block color="primary" variant="flat" prepend-icon="mdi-facebook" :loading="facebookLoading" :disabled="emailLoading" @click="loginWithFacebook">
        {{ l({lo:'ເຂົ້າດ້ວຍ Facebook',th:'เข้าสู่ระบบด้วย Facebook',en:'Continue with Facebook'}) }}
      </v-btn>
      <p class="signin-separator">{{ l({lo:'ຫຼື ໃຊ້ອີເມວ',th:'หรือใช้อีเมล',en:'Or use email'}) }}</p>
      <form class="signin-form" @submit.prevent="loginWithEmail">
        <v-text-field v-model="email" type="email" autocomplete="email" required hide-details :label="l({lo:'ອີເມວ',th:'อีเมล',en:'Email'})"/>
        <v-text-field v-model="password" :type="showPassword ? 'text' : 'password'" autocomplete="current-password" required hide-details
          :label="l({lo:'ລະຫັດຜ່ານ',th:'รหัสผ่าน',en:'Password'})">
          <template #append-inner>
            <v-btn type="button" variant="text" :icon="showPassword ? 'mdi-eye-off-outline' : 'mdi-eye-outline'"
              :aria-label="showPassword ? l({lo:'ເຊື່ອງລະຫັດ',th:'ซ่อนรหัสผ่าน',en:'Hide password'}) : l({lo:'ສະແດງລະຫັດ',th:'แสดงรหัสผ่าน',en:'Show password'})"
              @click="showPassword = !showPassword"/>
          </template>
        </v-text-field>
        <v-btn block type="submit" variant="outlined" color="primary" :loading="emailLoading" :disabled="facebookLoading">
          {{ l({lo:'ເຂົ້າສູ່ລະບົບ',th:'เข้าสู่ระบบ',en:'Sign in'}) }}
        </v-btn>
      </form>
    </section>
  </main>
</template>

<style scoped>
.signin-shell { min-height:100dvh; display:grid; place-items:center; padding:24px 16px; background:linear-gradient(155deg,#eaf2ff,#f8f9fc 48%); }
.signin-panel { width:min(100%,440px); padding:clamp(20px,5vw,32px); background:var(--color-surface); border:1px solid var(--color-border-subtle); border-radius:24px; }
.signin-brand { display:flex; align-items:center; gap:10px; }
.signin-brand select { margin-inline-start:auto; padding-inline:8px; min-height:44px; }
.signin-mark { display:grid; place-items:center; width:40px; height:40px; border-radius:12px; background:var(--color-primary-soft); color:var(--color-primary); font-size:21px; font-weight:700; }
.signin-panel h1 { margin:24px 0 16px; font-size:clamp(22px,5vw,28px); }
.signin-separator { margin:16px 0; text-align:center; color:var(--color-text-secondary); font-size:13px; }
.signin-form { display:grid; gap:12px; }
.signin-form :deep(input.v-field__input) { border:0; background:transparent; }
</style>
