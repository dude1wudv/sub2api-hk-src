<template>
  <MagpieImportButton v-bind="$attrs" :api-key="apiKey" :secret="secret" :primary="primary" @click="startAttempt" />
  <span v-if="showHelp" role="status" class="basis-full text-xs leading-6 text-[var(--atelier-ink-secondary)]">
    {{ zh ? 'Magpie 没有打开？再次点击导入重试，或选择手动配置。' : 'Magpie didn’t open? Click Add to Magpie to retry or configure manually.' }}
    <a
      v-if="!primary"
      :href="manualUrl"
      target="_blank"
      rel="noopener noreferrer"
      class="atelier-btn atelier-btn-secondary min-h-9 px-3"
    >{{ zh ? '手动配置' : 'Configure manually' }}</a>
  </span>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import MagpieImportButton from '@/components/keys/MagpieImportButton.vue'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import { useAppStore } from '@/stores/app'
import type { ApiKey } from '@/types'
import { magpieImportParams } from '@/utils/magpieImport'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ apiKey: ApiKey; secret: string; primary?: boolean }>()
const app = useAppStore()
const { apiRoot } = usePatrickApiBase()
const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const showHelp = ref(false)
const manualUrl = computed(() => {
  const params = magpieImportParams(apiRoot.value, app.siteName || 'Sub2API', props.apiKey.group?.platform || 'openai')
  return `https://usemagpie.ai/import#${params.toString()}`
})
let timer: number | undefined

function reset() {
  window.clearTimeout(timer)
  window.removeEventListener('blur', reset)
  document.removeEventListener('visibilitychange', reset)
  showHelp.value = false
}

function startAttempt() {
  reset()
  window.addEventListener('blur', reset)
  document.addEventListener('visibilitychange', reset)
  timer = window.setTimeout(() => {
    reset()
    showHelp.value = !document.hidden
  }, 3000)
}

watch(() => props.apiKey.id, reset)
onBeforeUnmount(reset)
</script>
