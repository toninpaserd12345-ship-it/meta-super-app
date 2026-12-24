<script setup lang="ts">
const { user, activeAccount, switchAccount } = useAuth()
const { t } = useLocale()
</script>

<template>
  <header class="studio-app-bar">
    <NuxtLink to="/" class="studio-brand"><span aria-hidden="true">P</span>Packdee</NuxtLink>
    <div class="studio-workspace">
      <StudioSelect v-if="(user?.accounts?.length || 0) > 1" :model-value="activeAccount?.id"
        :label="t('common.workspace')" :options="user?.accounts?.map(item => ({value:item.account.id,label:item.account.name})) || []"
        @update:model-value="value => { if (value && value !== activeAccount?.id) switchAccount(value) }"/>
      <span v-else>{{ activeAccount?.name }}</span>
    </div>
    <NuxtLink to="/settings" class="studio-button studio-icon-button" :aria-label="t('nav.settings')"><v-icon icon="mdi-cog-outline" size="20"/></NuxtLink>
  </header>
</template>
