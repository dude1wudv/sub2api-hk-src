<template>
  <MdButton v-if="params" variant="outlined" size="sm" @click="openMagpie(params, secret)">
    {{ zh ? '导入到 Magpie' : 'Add to Magpie' }}
  </MdButton>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { MdButton } from '@/components/md'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import { useAppStore } from '@/stores/app'
import type { ApiKey } from '@/types'
import { hasPlaintextApiKey } from '@/utils/maskApiKey'
import { magpieImportParams, openMagpie } from '@/utils/magpieImport'

const props = defineProps<{ apiKey: ApiKey; secret: string }>()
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
