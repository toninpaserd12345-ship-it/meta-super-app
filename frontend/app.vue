<script setup lang="ts">
const { activeAccount,user,accountTransition } = useAuth()
const route=useRoute()
const {l}=useLocale()
const {observe}=useAppNavigation()
watch(()=>[activeAccount.value?.id,user.value?.id,route.fullPath],observe,{immediate:true})
</script>

<template>
  <v-app class="packdee-experience">
    <NuxtLoadingIndicator color="var(--color-primary)" />
    <NuxtLayout>
      <div v-if="accountTransition" class="workspace-loading" role="status">{{l({lo:"ກຳລັງສະຫຼັບຮ້ານ…",th:"กำลังสลับร้าน…",en:"Switching workspace…"})}}</div>
      <NuxtPage v-else :key="activeAccount?.id" />
    </NuxtLayout>
  </v-app>
</template>
<style scoped>
.workspace-loading{min-height:40vh;display:grid;place-items:center;color:var(--color-text-secondary);font-size:16px}
</style>
