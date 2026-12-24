<script setup lang="ts">
defineProps<{ icon: string; image?: string; title: string; subtitle?: string; to?: string }>()
defineEmits<{ open: []; imageError: [] }>()
</script>

<template>
  <article class="studio-record">
    <span class="studio-record-thumb">
      <img v-if="image" :src="image" alt="" loading="lazy" referrerpolicy="no-referrer" @error="$emit('imageError')"/>
      <v-icon v-else :icon="icon" size="22" aria-hidden="true"/>
    </span>
    <NuxtLink v-if="to" class="studio-record-label" :to="to"><strong>{{ title }}</strong><small v-if="subtitle">{{ subtitle }}</small></NuxtLink>
    <button v-else type="button" class="studio-record-label" @click="$emit('open')"><strong>{{ title }}</strong><small v-if="subtitle">{{ subtitle }}</small></button>
    <slot/>
  </article>
</template>
