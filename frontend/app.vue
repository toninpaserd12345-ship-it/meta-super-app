<script setup lang="ts">
const { activeAccount,user } = useAuth()
const route=useRoute()
const {observe}=useAppNavigation()
watch(()=>[activeAccount.value?.id,user.value?.id,route.fullPath],observe,{immediate:true})
</script>

<template>
  <v-app class="packdee-experience">
    <NuxtLoadingIndicator color="var(--color-primary)" />
    <NuxtLayout>
      <NuxtPage :key="activeAccount?.id" />
    </NuxtLayout>
  </v-app>
</template>
