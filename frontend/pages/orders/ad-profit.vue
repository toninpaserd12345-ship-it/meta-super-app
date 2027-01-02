<script setup lang="ts">
definePageMeta({middleware:'auth'})
const {can}=useAuth()
if(!can('analytics:read')||!can('settings:update'))throw createError({statusCode:403})
</script>
<template><AppAdProfitReport/></template>
