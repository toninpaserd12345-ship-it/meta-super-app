<script setup lang="ts">
defineProps<{ title: string; subtitle?: string; image?: string; icon: string; to?: string }>()
defineEmits<{ open: []; imageError: [] }>()
</script>

<template>
  <article class="packdee-record" :class="{ 'packdee-record-card': $slots.facts }">
    <span class="packdee-record-icon">
      <img v-if="image" :src="image" alt="" loading="lazy" referrerpolicy="no-referrer" @error="$emit('imageError')"/>
      <v-icon v-else :icon="icon" size="21" aria-hidden="true"/>
    </span>
    <NuxtLink v-if="to" :to="to" class="packdee-record-copy"><strong>{{ title }}</strong><small v-if="subtitle">{{ subtitle }}</small></NuxtLink>
    <button v-else type="button" class="packdee-record-copy" @click="$emit('open')"><strong>{{ title }}</strong><small v-if="subtitle">{{ subtitle }}</small></button>
    <div class="packdee-record-actions"><slot/></div>
    <div v-if="$slots.facts" class="packdee-record-facts"><slot name="facts"/></div>
  </article>
</template>
