<script setup lang="ts">
defineProps<{ status: string; empty?: boolean }>()
defineEmits<{ retry: [] }>()
</script>
<template>
  <Card v-if="status === 'pending' || status === 'idle'" role="status">ກຳລັງໂຫຼດ…</Card>
  <Card v-else-if="status === 'error'" class="stack" role="alert">
    <p>ໂຫຼດຂໍ້ມູນບໍ່ສຳເລັດ</p>
    <div><ActionButton @click="$emit('retry')">ລອງໃໝ່</ActionButton></div>
  </Card>
  <Card v-else-if="empty">ບໍ່ພົບລາຍການ</Card>
  <slot v-else />
</template>
