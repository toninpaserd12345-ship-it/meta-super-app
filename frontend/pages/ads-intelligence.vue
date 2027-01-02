<script setup lang="ts">
definePageMeta({middleware:'auth'})
const {can}=useAuth(),{l}=useLocale()
if(!can('pages:read'))throw createError({statusCode:403})
const allowed=computed(()=>can('analytics:read')&&can('settings:update'))
</script>
<template>
 <AppAdProfitReport v-if="allowed" ads-view/>
 <section v-else class="analysis-access">
  <AppAdsNav/>
  <AppPageHeader :title="l({lo:'ວິເຄາະໂຄສະນາ',th:'วิเคราะห์โฆษณา',en:'Ad analysis'})"/>
  <p>{{l({lo:'ລາຍງານລາຍຮັບ ແລະຕົ້ນທຶນແມ່ນສິດເຈົ້າຂອງຮ້ານ. ເບິ່ງ Data Meta ໄດ້ໃນໜ້າປຽບທຽບ.',th:'รายงานรายได้และต้นทุนจำกัดตามสิทธิ์ร้าน ดูข้อมูล Meta ได้ที่หน้าเปรียบเทียบ',en:'Revenue and cost reports require financial permissions. Use Compare ads for Meta metrics.'})}}</p>
  <NuxtLink to="/ads-battle">{{l({lo:'ປຽບທຽບ Ads',th:'เปรียบเทียบ Ads',en:'Compare ads'})}}</NuxtLink>
 </section>
</template>
<style scoped>.analysis-access{display:grid;gap:12px;max-width:900px;margin:auto}.analysis-access p{background:white;border:1px solid #dce2ea;border-radius:12px;padding:16px}.analysis-access a{color:#1760cb;min-height:44px;display:flex;align-items:center}</style>
