<template>
  <div class="portal-connect mx-auto w-full min-w-0 max-w-5xl space-y-4 pb-8">
    <PortalPageHeader :title="text('客户端接入', 'Connect clients')" />
    <nav class="atelier-tabs-list flex-wrap gap-x-4 gap-y-0" :aria-label="text('客户端', 'Clients')">
      <RouterLink
        v-for="client in clients"
        :key="client.id"
        :to="`/connect/${client.id}`"
        class="atelier-tab-trigger min-h-11 rounded-sm px-1.5 focus-visible:outline focus-visible:outline-2 focus-visible:outline-[var(--atelier-focus)]"
        :data-active="active.id === client.id"
        :aria-current="active.id === client.id ? 'page' : undefined"
      >
        {{ client.label }}
      </RouterLink>
    </nav>

    <div v-if="active.id === 'magpie'" class="grid gap-4 lg:grid-cols-[minmax(0,1.25fr)_minmax(19rem,0.9fr)] lg:items-start">
      <section class="atelier-surface min-w-0 divide-y divide-[var(--atelier-border)] overflow-hidden" aria-labelledby="magpie-connect-title">
        <div class="space-y-3 p-4 sm:px-6">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="atelier-section-kicker">{{ text('1. 确认是否已安装 Magpie', '1. Check Magpie installation') }}</span>
            <div class="atelier-segmented" role="group" :aria-label="text('安装状态', 'Installation status')">
              <button
                type="button"
                class="atelier-segmented-item !px-2.5 !py-1 text-xs"
                :data-active="magpieInstalled"
                :aria-pressed="magpieInstalled"
                @click="magpieInstalled = true"
              >
                {{ text('已安装', 'Installed') }}
              </button>
              <button
                type="button"
                class="atelier-segmented-item !px-2.5 !py-1 text-xs"
                :data-active="!magpieInstalled"
                :aria-pressed="!magpieInstalled"
                @click="magpieInstalled = false"
              >
                {{ text('尚未安装', 'Need to install') }}
              </button>
            </div>
          </div>
          <p v-if="magpieInstalled" class="text-xs text-[var(--atelier-ink-muted)]">
            {{ text('已安装可直接执行第 2 步一键导入；如尚未安装，可切换上方开关获取下载链接。', 'Already installed? Proceed to step 2 to import directly, or toggle above to download.') }}
          </p>
          <div v-else class="atelier-callout">
            <span class="text-xs text-[var(--atelier-ink)]">
              {{ text('请先下载并启动本地 Magpie 客户端，随后返回执行一键导入。', 'Download and open Magpie locally first, then return here to import your key.') }}
            </span>
            <a :href="MAGPIE_DOWNLOAD_URL" target="_blank" rel="noopener noreferrer" class="atelier-btn atelier-btn-secondary min-h-8 px-3 text-xs">
              {{ text('下载 Magpie', 'Download Magpie') }}
            </a>
          </div>
        </div>

        <div class="space-y-4 p-4 sm:px-6">
          <header class="space-y-1">
            <div class="atelier-section-kicker">{{ text('2. 选择密钥并导入', '2. Select key & import') }}</div>
            <h2 id="magpie-connect-title" class="text-base font-semibold">{{ text('导入 API 密钥', 'Import an API key') }}</h2>
            <p class="text-xs leading-relaxed text-[var(--atelier-ink-secondary)]">
              {{ text('选择要在 Magpie 里使用的 HK 密钥。', 'Choose the HK key you want to use in Magpie.') }}
            </p>
          </header>
          <div class="max-w-lg space-y-2">
            <p v-if="loading" role="status" class="text-sm text-[var(--atelier-ink-secondary)]">{{ text('正在读取密钥…', 'Loading API keys…') }}</p>
            <div v-else-if="loadFailed" class="flex flex-wrap items-center gap-3">
              <p role="alert" class="text-sm text-[var(--atelier-err)]">{{ text('读取密钥失败。', 'Could not load API keys.') }}</p>
              <UiButton variant="secondary" size="sm" class="min-h-9" @click="loadKeys">{{ text('重试', 'Retry') }}</UiButton>
            </div>
            <template v-else-if="keyOptions.length">
              <label for="connect-api-key" class="block text-xs font-medium text-[var(--atelier-ink-secondary)]">{{ text('个人 API 密钥', 'Personal API key') }}</label>
              <Select
                id="connect-api-key"
                class="connect-key-select"
                :aria-label="text('个人 API 密钥', 'Personal API key')"
                :model-value="selectedId"
                :options="keyOptions"
                :search-placeholder="text('搜索密钥或分组', 'Search keys or groups')"
                searchable
                match-trigger-width
                @update:model-value="selectedId = Number($event)"
              >
                <template #selected="{ option }">
                  <span v-if="option" class="block truncate font-medium" :title="String(option.label)">{{ option.name }}</span>
                </template>
                <template #option="{ option, selected: isSelected }">
                  <span class="min-w-0 flex-1 space-y-0.5">
                    <span class="block truncate font-medium" :title="String(option.name)">{{ option.name }}</span>
                    <span v-if="option.groupName" class="block truncate text-xs text-[var(--atelier-ink-secondary)]" :title="String(option.groupName)">{{ option.groupName }}</span>
                  </span>
                  <Icon v-if="isSelected" name="check" size="sm" class="shrink-0" />
                </template>
              </Select>
              <p v-if="selected?.group?.name" class="truncate text-xs text-[var(--atelier-ink-muted)]" :title="selected.group.name">
                {{ text('所属分组：', 'Group: ') }}{{ selected.group.name }}
              </p>
              <p v-if="selected && !hasPlaintextApiKey(selected.key) && !selected.has_sealed_secret" class="text-xs leading-relaxed text-[var(--atelier-ink-secondary)]">
                {{ text('打开 Magpie 后，把已保存的完整密钥粘贴进去。', 'Open Magpie and paste the full key you saved earlier.') }}
              </p>
            </template>
            <p v-else class="text-sm leading-relaxed text-[var(--atelier-ink-secondary)]">
              {{ text('创建一把已分组的密钥，即可在这里选择并导入。', 'Create a key assigned to a group to select and import it here.') }}
            </p>
          </div>
          <div class="connect-actions flex flex-wrap items-center gap-2 pt-1">
            <PortalMagpieImport v-if="selected && hasPlaintextApiKey(selected.key)" :api-key="selected" :secret="selected.key" primary />
            <RouterLink
              v-else-if="selected?.has_sealed_secret"
              :to="{ path: '/keys', query: { revealKey: selected.id } }"
              class="atelier-btn atelier-btn-primary min-h-11 px-4 sm:min-h-9"
            >
              {{ text('解锁密钥并导入', 'Unlock key to import') }}
            </RouterLink>
            <a
              v-else-if="selected"
              :href="magpieSetupUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="atelier-btn atelier-btn-primary min-h-11 px-4 sm:min-h-9"
            >
              {{ text('打开 Magpie 手动配置', 'Open Magpie to configure') }}
            </a>
            <RouterLink to="/keys" class="atelier-btn min-h-11 px-3.5 sm:min-h-9" :class="selected || loading || loadFailed ? 'atelier-btn-secondary' : 'atelier-btn-primary'">
              {{ text('管理密钥', 'Manage API keys') }}
            </RouterLink>
            <a
              v-if="selected && (hasPlaintextApiKey(selected.key) || selected.has_sealed_secret)"
              :href="magpieSetupUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="atelier-btn atelier-btn-ghost min-h-11 px-3 sm:min-h-9"
            >
              {{ text('手动配置', 'Configure manually') }}
            </a>
          </div>
        </div>
      </section>

      <section class="atelier-surface min-w-0 overflow-hidden" aria-labelledby="magpie-quota-title">
        <header class="atelier-header-band flex items-center justify-between gap-2 px-4 py-3 sm:px-5">
          <h2 id="magpie-quota-title" class="text-sm font-semibold">{{ text('HK 额度插件', 'HK quota plugin') }}</h2>
          <span class="rounded border border-[var(--atelier-border)] bg-[var(--atelier-surface)] px-2 py-0.5 text-[11px] font-medium text-[var(--atelier-ink-muted)]">{{ text('可选项', 'Optional') }}</span>
        </header>
        <div class="space-y-3 p-4 sm:px-5">
          <p class="text-xs leading-relaxed text-[var(--atelier-ink-secondary)]">
            {{ text('在 Magpie 查看 HK 的余额、套餐与额度重置时间，不影响左侧密钥导入流程。', 'See HK balance, plans, and quota reset times in Magpie without affecting key import.') }}
          </p>
          <div>
            <a href="/assets/magpie-sub2api-hk.mjs" download class="atelier-btn atelier-btn-secondary min-h-9 px-3 text-xs">
              {{ text('下载 HK 额度插件', 'Download the HK quota plugin') }}
            </a>
          </div>
          <div class="overflow-hidden rounded-[var(--radius-control)] border border-[var(--atelier-border)]">
            <div class="atelier-header-band flex items-center justify-between gap-2 px-3 py-1.5 text-xs text-[var(--atelier-ink-muted)]">
              <span>{{ text('安装和查询命令', 'Install and check quota') }}</span>
              <UiButton variant="ghost" size="sm" class="!h-7 !px-2 text-xs" @click="copy(pluginCommands)">
                <Icon name="copy" size="xs" aria-hidden="true" />
                {{ text('复制命令', 'Copy commands') }}
              </UiButton>
            </div>
            <pre class="overflow-x-auto bg-[var(--atelier-subtle)] p-3 font-mono text-xs leading-relaxed" tabindex="0"><code>{{ pluginCommands }}</code></pre>
          </div>
          <p class="text-[11.5px] text-[var(--atelier-ink-muted)]">{{ text('在下载目录执行，按提示输入同一把 API 密钥。', 'Run in the download folder and enter the same API key when prompted.') }}</p>
        </div>
      </section>
    </div>

    <section v-else class="atelier-surface min-w-0 space-y-4 p-4 sm:px-6" aria-labelledby="connect-client-title">
      <header class="flex flex-wrap items-start justify-between gap-3">
        <div class="min-w-0 space-y-1">
          <h2 id="connect-client-title" class="text-lg font-semibold">{{ active.label }}</h2>
          <p class="max-w-prose text-sm leading-relaxed text-[var(--atelier-ink-secondary)]">{{ instructions }}</p>
        </div>
        <a v-if="active.docs" :href="active.docs" target="_blank" rel="noopener noreferrer" class="atelier-btn atelier-btn-ghost min-h-11 px-3">
          {{ text('官方安装文档', 'Official setup guide') }}
        </a>
      </header>
      <div v-if="active.id !== 'cc-switch'">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-sm font-medium">{{ active.id === 'deepseek-harness' ? 'OpenAI Base URL' : text('配置示例', 'Configuration example') }}</h3>
          <UiButton variant="ghost" size="sm" class="min-h-11" @click="copy(example)">
            <Icon name="copy" size="xs" aria-hidden="true" />
            {{ active.id === 'deepseek-harness' ? text('复制地址', 'Copy URL') : text('复制示例', 'Copy example') }}
          </UiButton>
        </div>
        <pre class="overflow-x-auto rounded-md bg-[var(--atelier-subtle)] p-3 text-xs leading-relaxed" tabindex="0"><code>{{ example }}</code></pre>
      </div>
      <RouterLink :to="setupTarget" class="atelier-btn atelier-btn-primary min-h-11 px-4">
        {{ active.id === 'cc-switch' ? text('选择密钥导入', 'Choose a key to import') : text('打开密钥配置', 'Open API key setup') }}
      </RouterLink>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { keysAPI } from '@/api'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import PortalMagpieImport from '@/components/portal/PortalMagpieImport.vue'
import PortalPageHeader from '@/components/portal/PortalPageHeader.vue'
import { useClipboard } from '@/composables/useClipboard'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import { useAppStore } from '@/stores/app'
import type { ApiKey } from '@/types'
import { UiButton } from '@/ui'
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
const setupTarget = computed(() => ({
  path: '/keys',
  query: active.value.id === 'cc-switch' ? undefined : {
    quickstart: '1',
    client: active.value.id === 'codex' ? 'codex' : undefined
  }
}))
const keys = ref<ApiKey[]>([])
const selectedId = ref(0)
const magpieInstalled = ref(true)
const loading = ref(false)
const loadFailed = ref(false)
const selected = computed(() => keys.value.find(key => key.id === selectedId.value))
const keyOptions = computed(() => keys.value.map(key => ({
  label: key.group?.name ? `${key.name} (${key.group.name})` : key.name,
  name: key.name,
  groupName: key.group?.name,
  value: key.id,
})))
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

<style scoped>
.connect-key-select :deep(.select-trigger),
.connect-actions button {
  min-height: 2.75rem;
}

.portal-connect pre:focus-visible {
  outline: 2px solid var(--atelier-focus);
  outline-offset: 2px;
}
</style>
