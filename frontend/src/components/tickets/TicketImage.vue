<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ticketApi } from '@/api/tickets'
import { UiButton } from '@/ui'

const props = defineProps<{ admin: boolean; ticketId: number; messageId: number }>()
const { locale } = useI18n()
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const source = ref('')
const loading = ref(false)
const failed = ref(false)
const controller = new AbortController()

async function openImage() {
  loading.value = true
  failed.value = false
  try {
    const image = await ticketApi(props.admin).image(props.ticketId, props.messageId, controller.signal)
    if (!controller.signal.aborted) source.value = URL.createObjectURL(image)
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    loading.value = false
  }
}

onBeforeUnmount(() => {
  controller.abort()
  if (source.value) URL.revokeObjectURL(source.value)
})
</script>

<template>
  <div class="mt-2">
    <img v-if="source" :src="source" :alt="copy('工单图片附件', 'Ticket image attachment')" class="max-h-80 max-w-full rounded-md object-contain">
    <UiButton v-else size="sm" variant="secondary" :loading="loading" @click="openImage">
      {{ failed ? copy('重试加载图片', 'Retry image') : copy('查看图片', 'View image') }}
    </UiButton>
    <p v-if="failed" role="alert" class="mt-1 text-sm text-red-600 dark:text-red-400">
      {{ copy('图片加载失败。', 'Could not load the image.') }}
    </p>
  </div>
</template>
