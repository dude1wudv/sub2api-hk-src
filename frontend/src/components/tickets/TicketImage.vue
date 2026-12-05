<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useIntersectionObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { ticketApi } from '@/api/tickets'
import { UiButton } from '@/ui'

const props = defineProps<{ admin: boolean; ticketId: number; messageId: number }>()
const { locale } = useI18n()
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const source = ref('')
const loading = ref(false)
const failed = ref(false)
const attachment = ref<HTMLElement>()
const controller = new AbortController()

async function openImage() {
  if (loading.value || source.value) return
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

const { stop } = useIntersectionObserver(attachment, ([entry]) => {
  if (!entry?.isIntersecting) return
  stop()
  void openImage()
})

function handleImageError() {
  URL.revokeObjectURL(source.value)
  source.value = ''
  failed.value = true
}

onBeforeUnmount(() => {
  controller.abort()
  if (source.value) URL.revokeObjectURL(source.value)
})
</script>

<template>
  <div ref="attachment" class="mt-3 min-w-0">
    <a
      v-if="source" :href="source" target="_blank" rel="noopener noreferrer"
      :aria-label="copy('在新标签页打开原图', 'Open original image in a new tab')"
      class="inline-flex max-w-full rounded-[var(--radius-control)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--atelier-focus)]"
    >
      <img
        :src="source" :alt="copy('工单图片附件', 'Ticket image attachment')"
        class="block max-h-80 max-w-full rounded-[var(--radius-control)] border border-[var(--atelier-border)] object-contain"
        @error="handleImageError"
      >
    </a>
    <UiButton v-else size="lg" variant="secondary" :loading="loading" @click="openImage">
      {{ loading ? copy('正在加载图片…', 'Loading image…') : failed ? copy('重试加载图片', 'Retry image') : copy('查看图片', 'View image') }}
    </UiButton>
    <p v-if="failed" role="alert" class="mt-2 text-sm text-[var(--atelier-err)]">
      {{ copy('图片加载失败。', 'Could not load the image.') }}
    </p>
  </div>
</template>
