<script setup lang="ts">
definePageMeta({middleware:'auth'})
const {activeAccount,can}=useAuth()
const {l}=useLocale()
const endpoint='/api/proxy/api/v1/anousith'
type Connection={state:'disconnected'|'connected'|'reconnect';expires?:string}
const connection=ref<Connection>()
const password=ref<HTMLInputElement>()
const username=ref('')
const busy=ref(false)
const error=ref('')
const disconnecting=ref(false)
const expires=computed(()=>connection.value?.expires ? new Date(connection.value.expires).toLocaleString() : '')
let timer:ReturnType<typeof setTimeout>|undefined
async function request(method:'GET'|'POST'|'DELETE'){
  if(busy.value || !activeAccount.value) return
  busy.value=true
  error.value=''
  try {
    const workspace=activeAccount.value.id
    const body=method==='POST'?{workspace,username:username.value,password:password.value?.value}:undefined
    if(password.value)password.value.value=''
    const result=await $fetch<Connection>(endpoint,{method,body,headers:{'X-Packdee-Workspace':workspace},retry:0})
    if(workspace!==activeAccount.value?.id)return
    connection.value=result
    username.value=''
    clearTimeout(timer)
    if(result.expires)timer=setTimeout(()=>request('GET'),Math.max(1000,Date.parse(result.expires)-Date.now()+500))
  } catch(e:any){
    error.value=e.statusCode===422?'Login failed. Check your merchant details.':e.statusCode===409?'A different merchant is connected. Disconnect it first.':e.statusCode===403?'Workspace access denied.':'Could not reach Anousith. Try again later.'
  } finally { busy.value=false;disconnecting.value=false }
}
onMounted(()=>request('GET'))
onBeforeUnmount(()=>clearTimeout(timer))
</script>
<template>
 <div class="merchant">
  <h2>Anousith Express</h2>
  <p>{{ activeAccount?.name }}</p>
  <div v-if="connection" class="state">
   <strong>{{ connection.state==='connected'?'Connected':connection.state==='reconnect'?'Reconnect required':'Disconnected' }}</strong>
   <span v-if="expires">Local session ends {{ expires }}</span>
  </div>
  <p role="alert" v-if="error">{{ error }}</p>
  <v-btn v-if="!connection && !busy" @click="request('GET')">Retry</v-btn>
  <form v-if="connection && can('settings:update')" method="post" @submit.prevent="request('POST')">
   <label>{{ l({lo:'ຊື່ຜູ້ໃຊ້ ຫຼື ເບີໂທ',th:'ชื่อผู้ใช้หรือเบอร์โทร',en:'Merchant username or phone'}) }}
    <input v-model.trim="username" autocomplete="username" maxlength="160" required>
   </label>
   <label>{{ l({lo:'ລະຫັດຜ່ານ',th:'รหัสผ่าน',en:'Password'}) }}
    <input ref="password" type="password" autocomplete="current-password" maxlength="512" required>
   </label>
   <p>Packdee keeps an encrypted session token for up to 24 hours. Your password is used only for this sign-in.</p>
   <v-btn color="primary" type="submit" :loading="busy">{{ connection.state==='disconnected'?'Connect merchant':'Reconnect merchant' }}</v-btn>
   <template v-if="connection.state!=='disconnected'">
    <v-btn v-if="!disconnecting" variant="text" :disabled="busy" @click="disconnecting=true">Disconnect</v-btn>
    <div v-else>
     <p>Remove this workspace’s saved token? Existing shipments will stay on their orders.</p>
     <v-btn color="error" :disabled="busy" @click="request('DELETE')">Remove token</v-btn>
     <v-btn variant="text" @click="disconnecting=false">Cancel</v-btn>
    </div>
   </template>
  </form>
  <p>Book with Anousith first. From Orders, enter the issued tracking number to verify a bill received in the last 30 days. Record COD settlement manually.</p>
  <NuxtLink to="/orders">Open orders →</NuxtLink>
 </div>
</template>
<style scoped>
.merchant,form,.state{display:grid;gap:14px;min-width:0}
.merchant{max-width:500px;margin-inline:auto;padding:16px;color:var(--color-text)}
.state{gap:4px;background:var(--color-info-soft,#eaf1fc);padding:14px;border-radius:12px}
input{display:block;margin-top:6px;width:100%;font-size:16px;border:1px solid var(--color-border);border-radius:10px;padding:12px}
p{font-size:14px;line-height:1.55}
[role=alert]{color:var(--color-error)}
</style>
