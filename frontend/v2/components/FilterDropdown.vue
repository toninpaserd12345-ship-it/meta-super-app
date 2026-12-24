<script setup lang="ts">
const props = defineProps<{ label: string; options: { value: string; label: string }[] }>()
const model = defineModel<string>({ required: true })
const menu = ref<HTMLDetailsElement>()
const label = computed(() => props.options.find(item => item.value === model.value)?.label)
function close() { if (menu.value) menu.value.open = false }
function choose(value: string) {
  model.value = value
  close()
  menu.value?.querySelector('summary')?.focus()
}
</script>
<template>
  <details ref="menu" class="dropdown" @keydown.esc.stop="close" @focusout="event => { if (!menu?.contains(event.relatedTarget as Node | null)) close() }">
    <summary>{{ props.label }} · {{ label }}</summary>
    <div class="options">
      <button v-for="option in options" :key="option.value" class="button" type="button" :aria-pressed="model === option.value" @click="choose(option.value)">
        {{ option.label }}
      </button>
    </div>
  </details>
</template>
