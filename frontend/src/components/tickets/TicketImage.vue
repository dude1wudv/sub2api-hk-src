<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useIntersectionObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { ticketApi } from '@/api/tickets'
import PortalDialog from '@/components/portal/PortalDialog.vue'
import { UiButton } from '@/ui'

const props = defineProps<{ admin: boolean; ticketId: number; messageId: number }>()
const { locale } = useI18n()
const copy = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const source = ref('')
const filename = ref('')
const previewOpen = ref(false)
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
    if (controller.signal.aborted) return
    filename.value = `ticket-${props.ticketId}-${props.messageId}.${image.type === 'image/jpeg' ? 'jpg' : 'png'}`
    source.value = URL.createObjectURL(image)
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
  previewOpen.value = false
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
    <button
      v-if="source" type="button" aria-haspopup="dialog"
      :aria-label="copy('预览图片', 'Preview image')"
      class="inline-flex max-w-full cursor-zoom-in rounded-[var(--radius-control)] focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--atelier-focus)]"
      @click="previewOpen = true"
    >
      <img
        :src="source" :alt="copy('工单图片附件', 'Ticket image attachment')"
        class="block max-h-80 max-w-full rounded-[var(--radius-control)] border border-[var(--atelier-border)] object-contain"
        @error="handleImageError"
      >
    </button>
    <UiButton v-else size="lg" variant="secondary" :loading="loading" @click="openImage">
      {{ loading ? copy('正在加载图片…', 'Loading image…') : failed ? copy('重试加载图片', 'Retry image') : copy('查看图片', 'View image') }}
    </UiButton>
    <p v-if="failed" role="alert" class="mt-2 text-sm text-[var(--atelier-err)]">
      {{ copy('图片加载失败。', 'Could not load the image.') }}
    </p>
    <PortalDialog
      v-if="previewOpen" :open="previewOpen" wide
      :title="copy('图片预览', 'Image preview')" @close="previewOpen = false"
    >
      <img
        :src="source" :alt="copy('工单图片附件', 'Ticket image attachment')"
        class="mx-auto max-h-[calc(100dvh-13rem)] max-w-full object-contain" @error="handleImageError"
      >
      <template #footer>
        <a :href="source" :download="filename" class="atelier-btn atelier-btn-secondary min-h-10 px-4">
          {{ copy('下载原图', 'Download image') }}
        </a>
      </template>
    </PortalDialog>
  </div>
</template>
