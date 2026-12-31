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
    await login(email.value.trim(), password.value)
    await navigateTo('/')
  } catch (err: any) {
    const status = err?.statusCode ?? err?.response?.status
    errorMessage.value = status === 401 || status === 403 || status === 400 ? l({
      lo: 'ອີເມວ ຫຼື ລະຫັດຜ່ານບໍ່ຖືກຕ້ອງ ກະລຸນາກວດສອບຄືນ',
      th: 'อีเมลหรือรหัสผ่านไม่ถูกต้อง กรุณาตรวจสอบอีกครั้ง',
      en: 'Check your email and password and try again.'
    }) : l({lo:'ເຂົ້າລະບົບບໍ່ສຳເລັດ. ກວດອິນເຕີເນັດ ແລ້ວລອງໃໝ່.',th:'เข้าสู่ระบบไม่สำเร็จ ตรวจสอบอินเทอร์เน็ตแล้วลองใหม่',en:'Unable to sign in. Check your connection and try again.'})
    emailLoading.value = false
  }
}
</script>


<template>
  <main class="signin-shell">
    <svg class="signin-backdrop" viewBox="0 0 1440 900" preserveAspectRatio="xMidYMid slice" aria-hidden="true" focusable="false">
      <path d="M0 0H866C757 79 685 187 659 302C626 453 685 603 564 727C447 845 245 858 0 818Z" fill="#E6F1FF"/>
      <path d="M0 0H475C365 74 276 166 243 276C210 385 229 500 153 582C108 631 52 653 0 657Z" fill="#DCEBFF"/>
      <path d="M-88 695C187 754 369 579 417 438S508 149 802 90" fill="none" stroke="#C7DFFF" stroke-width="2"/>
      <path d="M-82 744C203 800 421 634 470 465S597 206 900 148" fill="none" stroke="#B7D6FF" stroke-width="2" stroke-dasharray="6 12" stroke-linecap="round"/>
      <circle cx="470" cy="465" r="7" fill="#B4D4FB"/>
      <circle cx="802" cy="90" r="6" fill="#BCD9FC"/>
      <path d="M1157 900V816C1157 743 1196 705 1269 705H1440" fill="none" stroke="#DCEBFF" stroke-width="44" stroke-linecap="round"/>
    </svg>
    <header class="signin-top">
      <div class="signin-brand"><img src="/icons/packdee.svg" width="40" height="40" alt=""/><strong>Packdee</strong></div>
      <label class="signin-language">
        <v-icon icon="mdi-web" size="20" aria-hidden="true"/>
        <select :value="locale" :aria-label="l({lo:'ພາສາ',th:'ภาษา',en:'Language'})"
          @change="setLocale(($event.target as HTMLSelectElement).value as typeof locale)">
          <option value="lo">ລາວ</option><option value="th">ไทย</option><option value="en">English</option>
        </select>
        <v-icon icon="mdi-chevron-down" size="18" aria-hidden="true"/>
      </label>
    </header>
    <div class="signin-content">
      <aside class="signin-intro" aria-labelledby="signin-intro-title">
        <h2 id="signin-intro-title">{{ l({lo:'ທຸກວຽກຂອງຮ້ານ ຢູ່ບ່ອນດຽວ.',th:'ทุกงานของร้าน อยู่ในที่เดียว',en:'Your shop. One workspace.'}) }}</h2>
        <p>{{ l({lo:'ຈັດການການຂາຍຕັ້ງແຕ່ແຊັດຈົນຮອດຂົນສົ່ງ.',th:'จัดการการขายตั้งแต่แชทจนถึงขนส่ง',en:'Manage your sales from the first conversation to delivery.'}) }}</p>
        <ul class="signin-workflow">
          <li><span class="signin-step-icon"><v-icon icon="mdi-forum-outline" size="24"/></span><span>{{l({lo:'ຕອບລູກຄ້າ',th:'ตอบลูกค้า',en:'Reply to customers'})}}</span></li>
          <li><span class="signin-step-icon"><v-icon icon="mdi-receipt-text-outline" size="24"/></span><span>{{l({lo:'ສ້າງອໍເດີ ແລະຈັດການສິນຄ້າ',th:'สร้างออเดอร์และจัดการสินค้า',en:'Create orders and manage stock'})}}</span></li>
          <li><span class="signin-step-icon"><v-icon icon="mdi-truck-outline" size="24"/></span><span>{{l({lo:'ຕິດຕາມພັດສະດຸ',th:'ติดตามพัสดุ',en:'Track shipments'})}}</span></li>
        </ul>
      </aside>
      <section class="signin-panel" aria-labelledby="signin-title">
        <h1 id="signin-title">{{ l({lo:'ເຂົ້າສູ່ລະບົບ',th:'เข้าสู่ระบบ',en:'Sign in'}) }}</h1>
        <p class="signin-subtitle">{{ l({lo:'ເຂົ້າສູ່ຮ້ານຄ້າ Packdee ຂອງເຈົ້າ',th:'เข้าสู่ร้านค้า Packdee ของคุณ',en:'Access your Packdee workspace.'}) }}</p>
        <div v-if="errorMessage" class="signin-error" role="alert"><v-icon icon="mdi-alert-circle-outline" size="20"/><span>{{ errorMessage }}</span></div>
        <form class="signin-form" @submit.prevent="loginWithEmail">
          <label for="signin-email">{{l({lo:'ອີເມວ',th:'อีเมล',en:'Email'})}}</label>
          <input id="signin-email" v-model="email" type="email" name="email" autocomplete="username" inputmode="email" autocapitalize="none" spellcheck="false" required placeholder="name@example.com" :disabled="emailLoading || facebookLoading"/>
          <label for="signin-password">{{l({lo:'ລະຫັດຜ່ານ',th:'รหัสผ่าน',en:'Password'})}}</label>
          <div class="signin-password">
            <input id="signin-password" v-model="password" :type="showPassword ? 'text' : 'password'" name="password" autocomplete="current-password" required :disabled="emailLoading || facebookLoading"/>
            <button class="signin-eye" type="button" :aria-pressed="showPassword" :aria-label="showPassword ? l({lo:'ເຊື່ອງລະຫັດ',th:'ซ่อนรหัสผ่าน',en:'Hide password'}) : l({lo:'ສະແດງລະຫັດ',th:'แสดงรหัสผ่าน',en:'Show password'})" @click="showPassword = !showPassword"><v-icon :icon="showPassword ? 'mdi-eye-off-outline' : 'mdi-eye-outline'" size="22"/></button>
          </div>
          <v-btn class="signin-submit" block type="submit" variant="flat" color="primary" :loading="emailLoading" :disabled="facebookLoading">{{ l({lo:'ເຂົ້າສູ່ລະບົບ',th:'เข้าสู่ระบบ',en:'Sign in'}) }}</v-btn>
        </form>
        <div class="signin-separator"><span>{{ l({lo:'ຫຼື',th:'หรือ',en:'or'}) }}</span></div>
        <v-btn class="signin-facebook" block variant="outlined" :loading="facebookLoading" :disabled="emailLoading" @click="loginWithFacebook"><v-icon icon="mdi-facebook" size="22" class="mr-2" color="primary"/>{{ l({lo:'ສືບຕໍ່ດ້ວຍ Facebook',th:'ดำเนินการต่อด้วย Facebook',en:'Continue with Facebook'}) }}</v-btn>
      </section>
    </div>
    <footer class="signin-foot">{{ l({lo:'Packdee · ລະບົບຈັດການຮ້ານຄ້າ',th:'Packdee · ระบบจัดการร้านค้า',en:'Packdee · Commerce workspace'}) }}</footer>
  </main>
</template>

<style scoped>
.signin-shell { min-height:100dvh; display:flex; flex-direction:column; position:relative; isolation:isolate; overflow:hidden; background:#F4F8FD; padding:0 max(24px,calc((100vw - 1120px)/2)); }
.signin-backdrop { position:absolute; inset:0; width:100%; height:100%; pointer-events:none; z-index:-1; }
.signin-top { min-height:82px; display:flex; align-items:center; justify-content:space-between; gap:12px; }
.signin-brand { display:flex; align-items:center; gap:10px; font-size:21px; font-weight:700; }
.signin-brand img { border-radius:10px; flex:none; }
.signin-language { display:flex; align-items:center; gap:6px; color:var(--color-text-secondary); position:relative; }
.signin-language select { appearance:none; min-height:44px; padding:0 24px 0 4px; border:0; background:transparent; color:var(--color-text); cursor:pointer; font-size:14px; }
.signin-language > .v-icon:last-child { position:absolute; right:0; pointer-events:none; }
.signin-content { display:grid; grid-template-columns:minmax(0,1fr) minmax(0,460px); align-items:center; gap:clamp(36px,6vw,96px); flex:1; padding:32px 0 44px; }
.signin-intro { max-width:580px; color:var(--color-text); padding:24px 0; }
.signin-intro h2 { font-size:clamp(2rem,3.5vw,2.85rem); font-weight:750; letter-spacing:-.025em; margin:0 0 14px; line-height:1.42; text-wrap:balance; }
.signin-intro p { margin:0; max-width:42ch; font-size:16px; color:#405873; line-height:1.7; }
.signin-workflow { list-style:none; margin:34px 0 0; padding:0; display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:10px; }
.signin-workflow li { position:relative; display:flex; align-items:flex-start; flex-direction:column; gap:12px; min-width:0; padding:0 14px 0 0; font-size:14px; font-weight:650; line-height:1.55; color:#263C57; }
.signin-workflow li:not(:last-child)::after { content:''; position:absolute; height:2px; border-radius:2px; background:#ADCFF9; left:60px; right:-4px; top:27px; transform-origin:left; animation:signin-connect .65s cubic-bezier(.16,1,.3,1) both; }
.signin-workflow li:nth-child(2)::after { animation-delay:.12s; }
.signin-step-icon { display:grid; place-items:center; width:56px; height:56px; flex:none; border-radius:15px; background:#fff; color:var(--color-primary); box-shadow:0 9px 22px -10px rgba(31,83,150,.30); }
@keyframes signin-connect { from { transform:scaleX(.1);opacity:.4; } to { transform:scaleX(1);opacity:1; } }
@media(prefers-reduced-motion:reduce) { .signin-workflow li::after { animation:none!important; } }
.signin-panel { width:100%; padding:36px; border-radius:16px; background:var(--color-surface); box-shadow:0 22px 60px -30px rgba(31,65,110,.38); }
.signin-panel ::selection { background:#D7E8FF; }
.signin-panel input { caret-color:var(--color-primary); }
.signin-panel h1 { margin:0 0 6px; font-size:1.75rem; font-weight:700; }
.signin-subtitle { margin:0 0 28px; color:var(--color-text-secondary); font-size:15px; }
.signin-form { display:flex; flex-direction:column; gap:0; }
.signin-form label { margin:0 0 8px; font-size:14px; font-weight:600; }
.signin-form input { width:100%; min-width:0; min-height:52px; padding:12px 14px; border:1px solid var(--color-border-strong); border-radius:10px; color:var(--color-text); background:var(--color-surface); font-size:16px; }
.signin-form input:focus { border-color:var(--color-primary); outline:2px solid var(--color-primary-border); outline-offset:0; }
#signin-email { margin-bottom:20px; }
.signin-password { position:relative; }
.signin-password input { padding-right:58px; }
.signin-eye { position:absolute; right:4px; top:4px; min-width:44px; min-height:44px; display:grid; place-items:center; border:0; border-radius:8px; background:transparent; color:var(--color-text-secondary); cursor:pointer; }
.signin-eye:hover { background:var(--color-surface-soft); }
.signin-panel :deep(.v-btn) { min-height:52px !important; font-size:15px; }
.signin-submit { margin-top:24px; }
.signin-facebook { color:var(--color-text) !important; border-color:var(--color-border-strong) !important; }
.signin-separator { display:flex; align-items:center; gap:14px; margin:22px 0; font-size:13px; color:var(--color-text-secondary); }
.signin-separator:before,.signin-separator:after { content:''; flex:1; height:1px; background:var(--color-border-subtle); }
.signin-foot { padding:20px 0 max(24px,env(safe-area-inset-bottom)); text-align:center; font-size:12px; color:var(--color-text-secondary); }
.signin-error { display:flex; align-items:flex-start; gap:9px; padding:12px; margin-bottom:20px; border:1px solid var(--color-error-border); border-radius:10px; color:var(--color-error); background:var(--color-error-soft); font-size:14px; }
@media(max-width:820px) { .signin-content { grid-template-columns:minmax(0,460px); justify-content:center; align-content:center; padding:30px 0 44px; } .signin-intro { display:none; } .signin-backdrop { width:120%; left:-10%; } }
@media(max-width:480px) { .signin-shell { padding:0 16px; } .signin-top { min-height:76px; padding:env(safe-area-inset-top) 4px 0; } .signin-content { align-content:start; padding:26px 0 20px; } .signin-panel { padding:26px 20px; } .signin-panel h1 { font-size:1.5rem; } .signin-subtitle { margin-bottom:24px; } .signin-foot { padding:14px 0 max(18px,env(safe-area-inset-bottom)); } .signin-backdrop { width:200%; left:-65%; } }
</style>
