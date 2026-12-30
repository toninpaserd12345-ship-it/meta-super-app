<script setup lang="ts">
const props=defineProps<{ title: string; subtitle?: string; image?: string; icon: string; to?: string }>()
const emit=defineEmits<{ open: []; imageError: [] }>()
const imageFailed=ref(false)
watch(()=>props.image,()=>{imageFailed.value=false})
function onImageError(){imageFailed.value=true;emit('imageError')}
</script>

<template>
  <article class="packdee-record" :class="{ 'packdee-record-card': $slots.facts }">
    <span class="packdee-record-icon">
      <img v-if="image&&!imageFailed" :src="image" alt="" loading="lazy" referrerpolicy="no-referrer" @error="onImageError"/>
      <v-icon v-else :icon="icon" size="21" aria-hidden="true"/>
    </span>
    <NuxtLink v-if="to" :to="to" class="packdee-record-copy"><strong>{{ title }}</strong><small v-if="subtitle">{{ subtitle }}</small></NuxtLink>
    <button v-else type="button" class="packdee-record-copy" @click="$emit('open')">
      <strong>{{ title }}</strong>
      <slot name="summary"><small v-if="subtitle">{{ subtitle }}</small></slot>
    </button>
    <div class="packdee-record-actions"><slot/></div>
    <div v-if="$slots.facts" class="packdee-record-facts"><slot name="facts"/></div>
  </article>
</template>
