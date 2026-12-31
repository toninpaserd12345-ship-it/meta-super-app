<script setup lang="ts">
definePageMeta({ middleware: 'auth' })
const { user } = useAuth()
const { l } = useLocale()
</script>

<template>
  <div class="settings-section">
    <h2>{{l({lo:'ຂໍ້ມູນບັນຊີ',th:'การตั้งค่าโปรไฟล์',en:'Profile Settings'})}}</h2>
    <p class="subtitle">{{l({lo:'ກວດສອບຂໍ້ມູນຜູ້ໃຊ້ທີ່ເຂົ້າລະບົບ',th:'ตรวจสอบรายละเอียดบัญชีที่เข้าสู่ระบบ',en:'Review the signed-in account details.'})}}</p>
    
    <div class="profile-card" v-if="user">
      <div class="avatar">
        {{ user.name.charAt(0).toUpperCase() }}
      </div>
      <div class="info">
        <h3>{{ user.name }}</h3>
        <p>{{ user.email }}</p>
 <details class="profile-details"><summary>{{l({lo:'ຂໍ້ມູນ Technical',th:'ข้อมูลทางเทคนิค',en:'Technical details'})}}</summary><dl><div><dt>User ID</dt><dd>{{ user.id }}</dd></div></dl></details>
      </div>
    </div>
    <NuxtLink to="/settings/shipping" class="shipping-setting"><v-icon icon="mdi-truck-outline" size="24"/><span><strong>{{l({lo:'ຈັດການຂົນສົ່ງ',th:'จัดการขนส่ง',en:'Shipping'})}}</strong><small>{{l({lo:'ເຊື່ອມຕໍ່ຂົນສົ່ງ ແລະ Sync ພັດສະດຸ',th:'เชื่อมต่อขนส่งและ Sync พัสดุ',en:'Connect carriers and sync parcels'})}}</small></span><v-icon icon="mdi-chevron-right" size="20"/></NuxtLink>
  </div>
</template>

<style scoped>
.settings-section h2{margin:0 0 5px;font-size:20px}.subtitle{margin:0 0 24px;color:var(--color-text-secondary);font-size:13px}.profile-card{display:grid;grid-template-columns:52px minmax(0,1fr);gap:16px;align-items:start;padding:20px 0;border-top:1px solid var(--color-border);border-bottom:1px solid var(--color-border)}.avatar{display:grid;place-items:center;width:52px;height:52px;border-radius:10px;background:var(--color-primary-soft);color:var(--color-primary);font-size:18px;font-weight:780}.info h3{margin:0 0 3px;font-size:16px}.info p{margin:0 0 16px;color:var(--color-text-secondary);font-size:13px}.info dl{margin:0}.info dl div{display:grid;grid-template-columns:90px minmax(0,1fr);gap:12px;padding-top:12px;border-top:1px solid var(--color-border-subtle)}.info dt{color:var(--color-text-muted);font-size:12px}.info dd{margin:0;overflow-wrap:anywhere;color:var(--color-text);font-family:var(--font-mono);font-size:12px}
.shipping-setting{display:flex;align-items:center;text-decoration:none;gap:12px;color:#285da8;min-height:72px;padding:12px 0;border-bottom:1px solid var(--color-border)}.shipping-setting span{display:grid;flex:1}.shipping-setting small{font-size:12px;color:var(--color-text-secondary)}
.profile-details summary{min-height:44px;padding-block:10px;color:var(--color-text-secondary);cursor:pointer;font-size:13px}
</style>
