<script setup lang="ts">
const props = defineProps<{ options: { value: string; label: string; disabled?: boolean }[] }>()
const model = defineModel<string[]>({ required: true })
const query = ref('')
const visible = computed(() => props.options.filter(item => item.label.toLowerCase().includes(query.value.trim().toLowerCase())))
</script>
<template>
  <div class="stack">
    <FieldInput v-model="query" type="search" label="ຄົ້ນຫາ" />
    <div>
      <label v-for="item in visible" :key="item.value" class="check">
        <input v-model="model" type="checkbox" :value="item.value" :disabled="item.disabled" />{{ item.label }}
      </label>
      <p v-if="!visible.length" class="muted">ບໍ່ພົບລາຍການ</p>
    </div>
  </div>
</template>
