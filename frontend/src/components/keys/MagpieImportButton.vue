<template>
  <UiButton v-if="params" :variant="primary ? 'primary' : 'secondary'" :class="{ 'h-10': primary }" @click="openMagpie(params, secret)">
    {{ zh ? '导入到 Magpie' : 'Add to Magpie' }}
  </UiButton>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import { useAppStore } from '@/stores/app'
import type { ApiKey } from '@/types'
import { UiButton } from '@/ui'
import { hasPlaintextApiKey } from '@/utils/maskApiKey'
import { magpieImportParams, openMagpie } from '@/utils/magpieImport'

const props = defineProps<{ apiKey: ApiKey; secret: string; primary?: boolean }>()
const { locale } = useI18n()
const app = useAppStore()
const { apiRoot } = usePatrickApiBase()
const zh = computed(() => locale.value.startsWith('zh'))
const params = computed(() => {
  const key = props.apiKey
  if (!key.group?.platform || key.status !== 'active' || !hasPlaintextApiKey(props.secret)) return undefined
  if (key.expires_at && Date.parse(key.expires_at) <= Date.now()) return undefined
  const description = magpieImportParams(apiRoot.value, app.siteName || 'Sub2API', key.group.platform)
  description.set('name', `${app.siteName || 'Sub2API'} · ${key.name}`.slice(0, 80))
  return description
})
</script>
