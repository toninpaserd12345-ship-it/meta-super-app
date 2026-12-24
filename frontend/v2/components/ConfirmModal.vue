<script setup lang="ts">
defineProps<{ title: string }>()
const open = defineModel<boolean>({ required: true })
defineEmits<{ confirm: [] }>()
const dialog = ref<HTMLDialogElement>()
watchEffect(() => {
  if (open.value && dialog.value && !dialog.value.open) dialog.value.showModal()
  if (!open.value && dialog.value?.open) dialog.value.close()
})
</script>
<template>
  <dialog ref="dialog" class="card" aria-labelledby="confirmation-title" @close="open = false">
    <div class="stack">
      <h2 id="confirmation-title">{{ title }}</h2>
      <slot />
      <div class="row">
        <ActionButton @click="open = false">ຍົກເລີກ</ActionButton>
        <ActionButton primary @click="open = false; $emit('confirm')">ຢືນຢັນ</ActionButton>
      </div>
    </div>
  </dialog>
</template>
