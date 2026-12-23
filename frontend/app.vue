<script setup lang="ts">
const { activeAccount } = useAuth()
</script>

<template>
  <v-app>
    <NuxtLoadingIndicator color="#6750a4" />
    <NuxtLayout>
      <NuxtPage :key="activeAccount?.id" />
    </NuxtLayout>
  </v-app>
</template>
