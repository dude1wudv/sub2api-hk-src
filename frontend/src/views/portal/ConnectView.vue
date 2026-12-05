<template>
  <div class="mx-auto w-full max-w-5xl space-y-5">
    <PortalPageHeader :title="text('客户端接入', 'Connect clients')" />
    <nav class="flex flex-wrap gap-1 border-b border-[var(--atelier-border)] pb-2" :aria-label="text('客户端', 'Clients')">
      <RouterLink
        v-for="client in clients"
        :key="client.id"
        :to="`/connect/${client.id}`"
        class="atelier-btn atelier-btn-ghost min-w-0 px-3 text-sm"
        active-class="!bg-[var(--atelier-subtle)] !font-semibold"
      >
        {{ client.label }}
      </RouterLink>
    </nav>

    <section v-if="active.id === 'magpie'" class="space-y-5 rounded-xl border border-[var(--atelier-border)] bg-[var(--atelier-surface)] p-4 sm:p-6">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <div class="space-y-1">
          <h2 class="text-lg font-semibold">Magpie</h2>
          <p class="text-sm text-[var(--atelier-ink-secondary)]">
            {{ text('把 HK 的模型加到 Magpie，再给每个 Agent 选模型。', 'Add HK models to Magpie and choose a model for each agent.') }}
          </p>
        </div>
        <MdButton :href="MAGPIE_DOWNLOAD_URL" target="_blank" variant="outlined" size="sm">{{ text('下载 Magpie', 'Download Magpie') }}</MdButton>
      </div>
      <div class="max-w-lg">
        <p v-if="loading" role="status" class="text-sm">{{ text('正在读取密钥…', 'Loading API keys…') }}</p>
        <p v-else-if="loadFailed" role="alert" class="text-sm">
          {{ text('读取密钥失败。', 'Could not load API keys.') }}
          <button type="button" class="underline" @click="loadKeys">{{ text('重试', 'Retry') }}</button>
        </p>
        <MdSelect
          v-else-if="keyOptions.length"
          :model-value="selectedId"
          :options="keyOptions"
          :label="text('选择已启用的个人密钥', 'Select an active personal API key')"
          block
          @update:model-value="selectedId = Number($event)"
        />
        <p v-else class="text-sm text-[var(--atelier-ink-secondary)]">{{ text('先创建一把已分组的密钥，或在 Magpie 里填写配置。', 'Create a key assigned to a group, or fill in the configuration in Magpie.') }}</p>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <MagpieImportButton v-if="selected && hasPlaintextApiKey(selected.key)" :api-key="selected" :secret="selected.key" />
        <RouterLink
          v-else-if="selected?.has_sealed_secret"
          :to="{ path: '/keys', query: { revealKey: selected.id } }"
          class="atelier-btn atelier-btn-primary"
        >
          {{ text('解锁密钥并导入', 'Unlock key to import') }}
        </RouterLink>
        <RouterLink v-else to="/keys" class="atelier-btn atelier-btn-primary">{{ text('管理密钥', 'Manage API keys') }}</RouterLink>
        <MdButton :href="magpieSetupUrl" target="_blank" variant="text" size="sm">{{ text('在 Magpie 里手动填密钥', 'Paste a key in Magpie') }}</MdButton>
      </div>
      <details class="border-t border-[var(--atelier-border)] pt-4 text-sm text-[var(--atelier-ink-secondary)]">
        <summary class="cursor-pointer font-medium text-[var(--atelier-ink)]">{{ text('余额、套餐与额度', 'Balance, plans, and quota') }}</summary>
        <p class="mt-3">{{ text('下载 HK 额度插件并保存到固定位置。把命令中的文件名换成下载路径，运行后按提示输入同一把 API 密钥。', 'Download the HK quota plugin to a permanent location. Replace the filename in the command with the saved path, then enter the same API key when prompted.') }}</p>
        <pre class="mt-2 overflow-x-auto rounded-lg bg-[var(--atelier-subtle)] p-3 text-xs"><code>{{ pluginCommands }}</code></pre>
        <div class="mt-2 flex flex-wrap gap-2">
          <a href="/assets/magpie-sub2api-hk.mjs" download class="atelier-btn atelier-btn-secondary">{{ text('下载 HK 额度插件', 'Download the HK quota plugin') }}</a>
          <MdButton variant="text" size="sm" @click="copy(pluginCommands)">{{ text('复制命令', 'Copy commands') }}</MdButton>
        </div>
      </details>
    </section>

    <section v-else class="space-y-4 rounded-xl border border-[var(--atelier-border)] bg-[var(--atelier-surface)] p-4 sm:p-6">
      <div class="flex flex-wrap items-start justify-between gap-3">
        <h2 class="text-lg font-semibold">{{ active.label }}</h2>
        <MdButton v-if="active.docs" :href="active.docs" target="_blank" variant="outlined" size="sm">{{ text('官方安装文档', 'Official setup guide') }}</MdButton>
      </div>
      <p class="text-sm text-[var(--atelier-ink-secondary)]">{{ instructions }}</p>
      <div v-if="active.id !== 'cc-switch'" class="rounded-lg border border-[var(--atelier-border)] bg-[var(--atelier-subtle)] p-3">
        <code class="block whitespace-pre-wrap break-all text-xs">{{ example }}</code>
      </div>
      <div class="flex flex-wrap gap-2">
        <RouterLink :to="active.id === 'cc-switch' ? '/keys' : '/keys?quickstart=1'" class="atelier-btn atelier-btn-primary">
          {{ active.id === 'cc-switch' ? text('选择密钥导入', 'Choose a key to import') : text('打开密钥配置', 'Open API key setup') }}
        </RouterLink>
        <MdButton v-if="active.id !== 'cc-switch'" variant="text" size="sm" @click="copy(example)">{{ text('复制示例', 'Copy example') }}</MdButton>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { keysAPI } from '@/api'
import MagpieImportButton from '@/components/keys/MagpieImportButton.vue'
import { MdButton, MdSelect } from '@/components/md'
import PortalPageHeader from '@/components/portal/PortalPageHeader.vue'
import { useClipboard } from '@/composables/useClipboard'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import { useAppStore } from '@/stores/app'
import type { ApiKey } from '@/types'
import { hasPlaintextApiKey } from '@/utils/maskApiKey'
import { MAGPIE_DOWNLOAD_URL, magpieImportParams } from '@/utils/magpieImport'

const route = useRoute()
const { locale } = useI18n()
const app = useAppStore()
const { apiRoot, openAIBase } = usePatrickApiBase()
const { copyToClipboard } = useClipboard()
const text = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const pluginCommands = 'magpie plugin add ./magpie-sub2api-hk.mjs\nmagpie plugin login sub2api-hk\nmagpie quota sub2api-hk'

const clients = [
  { id: 'magpie', label: 'Magpie' },
  { id: 'cc-switch', label: 'CC Switch', docs: 'https://github.com/farion1231/cc-switch' },
  { id: 'claude', label: 'Claude Code / Desktop', docs: 'https://code.claude.com/docs/en/overview' },
  { id: 'codex', label: 'Codex', docs: 'https://developers.openai.com/codex/config-reference' },
  { id: 'deepseek-harness', label: 'DeepSeek Harness', docs: 'https://github.com/deepseek-ai/deepseek-harness' },
  { id: 'pi', label: 'Pi', docs: 'https://docs.pi.dev/latest/models-configuration' }
]
const active = computed(() => clients.find(client => client.id === route.params.client) || clients[0])
const keys = ref<ApiKey[]>([])
const selectedId = ref(0)
const loading = ref(false)
const loadFailed = ref(false)
const selected = computed(() => keys.value.find(key => key.id === selectedId.value))
const keyOptions = computed(() => keys.value.map(key => ({ label: key.name, value: key.id, supportingText: key.group?.name })))
const magpieSetupUrl = computed(() => {
  const params = magpieImportParams(apiRoot.value, app.siteName || 'Sub2API', selected.value?.group?.platform || 'openai')
  return `https://usemagpie.ai/import#${params.toString()}`
})

function isUsable(key: ApiKey) {
  return key.status === 'active' && !!key.group?.platform && (!key.expires_at || Date.parse(key.expires_at) > Date.now())
}

let requestNumber = 0
async function loadKeys() {
  const currentRequest = ++requestNumber
  loading.value = true
  loadFailed.value = false
  try {
    const rawId = route.query.keyId
    const requestedId = typeof rawId === 'string' && /^\d+$/.test(rawId) ? Number(rawId) : 0
    const { items } = await keysAPI.list(1, 100, { status: 'active', key_scope: 'self' })
    const available = items.filter(isUsable)
    if (Number.isSafeInteger(requestedId) && requestedId > 0 && !available.some(key => key.id === requestedId)) {
      const requested = await keysAPI.getById(requestedId).catch(() => undefined)
      if (requested && isUsable(requested)) available.unshift(requested)
    }
    if (currentRequest !== requestNumber) return
    keys.value = available
    selectedId.value = available.find(key => key.id === requestedId)?.id ?? available[0]?.id ?? 0
  } catch {
    if (currentRequest === requestNumber) loadFailed.value = true
  } finally {
    if (currentRequest === requestNumber) loading.value = false
  }
}

watch(() => [active.value.id, route.query.keyId], () => {
  if (active.value.id === 'magpie') void loadKeys()
  else {
    requestNumber += 1
    keys.value = []
    selectedId.value = 0
  }
}, { immediate: true })

const instructions = computed(() => {
  switch (active.value.id) {
    case 'cc-switch': return text('在密钥页选择「导入 CC Switch」，在客户端确认。', 'Choose “Import to CC Switch” on the keys page and confirm in the desktop app.')
    case 'claude': return text('Claude Code 使用兼容 Messages 的 HK 分组。桌面版可在 Magpie 的 Agent 设置中连接。', 'Use a Messages-compatible HK group for Claude Code. Connect the desktop app from Magpie’s agent settings.')
    case 'codex': return text('选择支持 Responses 的密钥。密钥配置页可生成 Codex 配置和模型清单。', 'Use a Responses-capable key. The key setup dialog generates Codex configuration and the model catalog.')
    case 'deepseek-harness': return text('在 Settings → Models 添加自定义供应商，选 OpenAI Chat Completions，填入地址、密钥和分组内的模型。', 'In Settings → Models, add a custom provider with OpenAI Chat Completions and enter the base URL, key, and a model from your group.')
    default: return text('把供应商并入 ~/.pi/agent/models.json，将模型 ID 换成分组中可用的模型。', 'Merge the provider into ~/.pi/agent/models.json and use a model ID available to your group.')
  }
})

const example = computed(() => {
  switch (active.value.id) {
    case 'claude': return `ANTHROPIC_BASE_URL=${apiRoot.value}\nANTHROPIC_AUTH_TOKEN=YOUR_HK_API_KEY`
    case 'codex': return `base_url = "${openAIBase.value}"\nwire_api = "responses"\nenv_key = "HK_API_KEY"`
    case 'deepseek-harness': return openAIBase.value
    default: return JSON.stringify({ providers: { hk: { baseUrl: openAIBase.value, api: 'openai-completions', apiKey: 'HK_API_KEY', models: [{ id: 'YOUR_MODEL_ID' }] } } }, null, 2)
  }
})

function copy(value: string) {
  return copyToClipboard(value, text('已复制', 'Copied'))
}
</script>
