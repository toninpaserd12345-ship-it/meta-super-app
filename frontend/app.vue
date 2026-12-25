<script setup lang="ts">
const { activeAccount } = useAuth()
</script>

<template>
  <v-app class="packdee-experience">
    <NuxtLoadingIndicator color="var(--color-primary)" />
    <NuxtLayout>
      <NuxtPage :key="activeAccount?.id" />
    </NuxtLayout>
  </v-app>
</template>
