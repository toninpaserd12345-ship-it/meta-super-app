<script setup lang="ts">
import type { ReplyItem } from '../types/automation'
defineProps<{ items: ReplyItem[] }>()
</script>
<template>
  <div class="stack">
    <template v-for="(item, index) in items" :key="index">
      <p v-if="item.type === 'text'" style="white-space: pre-wrap">{{ item.content }}</p>
      <img v-else-if="item.type === 'image'" :src="item.content" alt="ຮູບຂໍ້ຄວາມ" loading="lazy" />
      <video v-else-if="item.type === 'video'" :src="item.content" controls preload="none" />
      <audio v-else :src="item.content" controls preload="none" />
    </template>
  </div>
</template>
