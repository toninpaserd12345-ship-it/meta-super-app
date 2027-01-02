<script setup lang="ts">
const props=defineProps<{fallback?:string;label?:string}>()
const {back}=useAppNavigation()
const {l}=useLocale()
</script>
<template>
 <v-btn type="button" class="packdee-back-button" variant="text" prepend-icon="mdi-arrow-left" :aria-label="label||l({lo:'ກັບຄືນ',th:'กลับ',en:'Back'})" @click="back(props.fallback)">{{label||l({lo:'ກັບຄືນ',th:'กลับ',en:'Back'})}}</v-btn>
</template>
