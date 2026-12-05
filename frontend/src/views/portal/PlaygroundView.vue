<template>
  <div class="pg-workbench">
    <header class="pg-page-header pg-row">
      <div>
        <h1>{{ zh ? 'API 调试台' : 'API Playground' }}</h1>
        <p>{{ zh ? '向网关发送请求，查看响应与用量。' : 'Send a gateway request and inspect the response and usage.' }}</p>
      </div>
      <RouterLink to="/keys" class="pg-link">
        <Icon name="key" size="sm" aria-hidden="true" />
        {{ zh ? '管理密钥' : 'Manage keys' }}
      </RouterLink>
    </header>

    <UiSegmented v-model="mobilePane" :options="paneOptions" :aria-label="zh ? '调试工作区' : 'Playground workspace'"
      class="pg-mobile-nav [&>button]:flex-1" />

    <div class="pg-grid" :data-pane="mobilePane">
      <section class="pg-panel pg-request" aria-labelledby="pg-request-title">
        <header class="pg-panel-header pg-row">
          <h2 id="pg-request-title">{{ zh ? '请求' : 'Request' }}</h2>
          <code class="pg-endpoint">POST {{ endpoint }}</code>
        </header>

        <form class="pg-editor" @submit.prevent="runRequest">
          <div class="pg-fields">
            <div class="pg-field">
              <span>{{ zh ? 'API 密钥' : 'API key' }}</span>
              <KeySelect v-model="selectedKeyId" :options="keyOptions" :searchable="keyOptions.length > 5"
                :placeholder="zh ? '选择密钥' : 'Select a key'" :aria-label="zh ? '选择 API 密钥' : 'Select API key'" />
            </div>
            <div class="pg-field">
              <label for="pg-model-choice">{{ zh ? '模型' : 'Model' }}</label>
              <UiSelect id="pg-model-choice" :model-value="customModel ? null : model" :options="modelOptions"
                @update:model-value="chooseModel" />
            </div>
          </div>

          <label v-if="customModel" class="pg-field">
            <span>{{ zh ? '模型 ID' : 'Model ID' }}</span>
            <input v-model="model" type="text" class="atelier-input pg-mono" spellcheck="false" autocomplete="off" />
          </label>

          <label v-if="selectedKeyId === '__custom__'" class="pg-field">
            <span>{{ zh ? '临时 API 密钥' : 'Temporary API key' }}</span>
            <input v-model="customKey" type="password" class="atelier-input pg-mono" autocomplete="off"
              :placeholder="zh ? '粘贴密钥（仅保留在当前页面）' : 'Paste a key (kept in this page only)'" />
          </label>

          <label class="pg-field">
            <span>{{ zh ? '提示词' : 'Prompt' }}</span>
            <textarea v-model="userPrompt" rows="5" class="atelier-input pg-prompt"
              :placeholder="zh ? '输入要测试的问题或指令…' : 'Enter a prompt to test…'"
              @keydown.ctrl.enter.prevent="runRequest" @keydown.meta.enter.prevent="runRequest" />
          </label>

          <div class="pg-row pg-actions">
            <UiButton :variant="running ? 'danger' : 'primary'" size="md" :type="running ? 'button' : 'submit'"
              :class="{ 'pg-send': !running }" :disabled="!running && !canRun" @click="running && stopRequest()">
              <Icon :name="running ? 'x' : 'play'" size="sm" aria-hidden="true" />
              {{ running ? (zh ? '停止' : 'Stop') : (zh ? '发送请求' : 'Send request') }}
            </UiButton>
            <kbd class="pg-shortcut">Ctrl / ⌘ + Enter</kbd>
            <span class="pg-billing-note">{{ zh ? '请求按密钥计费' : 'Requests are billed to the key' }}</span>
          </div>

          <details class="pg-advanced">
            <summary>{{ zh ? '协议与高级参数' : 'Protocol & advanced options' }}</summary>
            <div class="pg-settings">
              <div class="pg-field">
                <span>{{ zh ? '协议' : 'Protocol' }}</span>
                <UiSegmented v-model="protocol" :options="protocolOptions" size="sm" :aria-label="zh ? '协议' : 'Protocol'" />
              </div>
              <div class="pg-field">
                <span>{{ zh ? '提示词模板' : 'Prompt presets' }}</span>
                <div class="pg-row" role="group" :aria-label="zh ? '提示词模板' : 'Prompt presets'">
                  <button v-for="preset in promptPresets" :key="preset.id" type="button" class="pg-preset"
                    :aria-pressed="userPrompt === preset.user && systemPrompt === preset.system" @click="applyPreset(preset)">
                    {{ preset.label }}
                  </button>
                </div>
              </div>
              <label class="pg-field">
                <span>{{ zh ? '系统提示词（可选）' : 'System prompt (optional)' }}</span>
                <textarea v-model="systemPrompt" rows="2" class="atelier-input pg-prompt"
                  :placeholder="zh ? '设定角色、语气或输出格式…' : 'Define role, style, or output format…'" />
              </label>
              <div class="pg-fields">
                <UiSlider v-model="temperature" :min="0" :max="2" :step="0.1" :label="zh ? '随机度' : 'Temperature'">
                  <template #value>{{ temperature.toFixed(1) }}</template>
                </UiSlider>
                <UiSlider v-model="maxTokens" :min="64" :max="4096" :step="64" :label="zh ? '最大输出 Token' : 'Max tokens'">
                  <template #value>{{ maxTokens }}</template>
                </UiSlider>
              </div>
              <div class="pg-row pg-stream">
                <span>{{ zh ? '流式响应（SSE）' : 'Stream response (SSE)' }}</span>
                <UiSwitch v-model="stream" :aria-label="zh ? '流式响应（SSE）' : 'Stream response (SSE)'" />
              </div>
            </div>
          </details>

          <dl v-if="billingInfo" class="pg-billing">
            <div :data-peak="peakActive">
              <dt>{{ zh ? '生效倍率' : 'Effective rate' }}</dt>
              <dd>{{ formatMultiplier(billingInfo.effective_rate_multiplier) }}</dd>
              <span v-if="peakActive">{{ zh ? '高峰期' : 'Peak' }}</span>
            </div>
            <div>
              <dt>{{ zh ? '分组' : 'Group' }}</dt>
              <dd>{{ formatMultiplier(billingInfo.group_rate_multiplier) }}</dd>
            </div>
            <div v-if="billingInfo.user_rate_multiplier != null">
              <dt>{{ zh ? '个人覆盖' : 'Personal' }}</dt>
              <dd>{{ formatMultiplier(billingInfo.user_rate_multiplier) }}</dd>
            </div>
            <div v-if="billingInfo.peak_rate_enabled && billingInfo.peak_start && billingInfo.peak_end">
              <dt>{{ zh ? '高峰时段' : 'Peak window' }}</dt>
              <dd>{{ billingInfo.peak_start }}–{{ billingInfo.peak_end }}</dd>
            </div>
          </dl>
        </form>
      </section>

      <section class="pg-panel pg-inspector" aria-labelledby="pg-response-title" :data-phase="phase">
        <header class="pg-panel-header pg-row">
          <div class="pg-row">
            <h2 id="pg-response-title" ref="responseTitle" tabindex="-1">{{ zh ? '响应' : 'Response' }}</h2>
            <span v-if="phase !== 'idle'" class="pg-status" :data-phase="phase" role="status" aria-atomic="true">
              {{ statusLabel }}<template v-if="httpStatus !== null"> ({{ httpStatus }})</template>
            </span>
          </div>
          <UiButton v-if="running" variant="danger" size="sm" type="button" @click="stopRequest">
            {{ zh ? '停止' : 'Stop' }}
          </UiButton>
          <UiButton v-else-if="phase !== 'idle'" variant="ghost" size="sm" type="button" @click="clearOutput">
            {{ zh ? '清空' : 'Clear' }}
          </UiButton>
        </header>

        <dl v-if="metrics.length" class="pg-metrics">
          <div v-for="metric in metrics" :key="metric.label">
            <dt>{{ metric.label }}</dt>
            <dd>{{ metric.value }}</dd>
          </div>
        </dl>

        <UiTabs v-model="outputTab" :tabs="outputTabs" :aria-label="zh ? '响应视图' : 'Output views'" class="pg-views">
          <TabsContent value="response" class="pg-tab-panel pg-result" tabindex="0">
            <div v-if="errorMessage" class="pg-error" role="alert">
              <Icon name="exclamationCircle" size="sm" aria-hidden="true" />
              <p>{{ errorMessage }}</p>
            </div>
            <template v-if="outputText">
              <div class="pg-view-toolbar">
                <UiButton variant="ghost" size="sm" type="button" @click="copyText(outputText)">
                  <Icon name="copy" size="xs" aria-hidden="true" />
                  {{ zh ? '复制文本' : 'Copy output' }}
                </UiButton>
              </div>
              <pre class="pg-output">{{ outputText }}</pre>
            </template>
            <div v-else-if="!errorMessage" class="pg-empty">
              <Icon name="terminal" size="md" aria-hidden="true" />
              <p>{{ emptyMessage }}</p>
            </div>
          </TabsContent>

          <TabsContent value="json" class="pg-tab-panel" tabindex="0">
            <div class="pg-code-header pg-row">
              <h3>{{ sentRequestJson ? (zh ? '已发送的请求体' : 'Sent request body') : (zh ? '请求体预览' : 'Request body preview') }}</h3>
              <UiButton variant="ghost" size="sm" type="button" @click="copyText(inspectedRequestJson)">{{ zh ? '复制' : 'Copy' }}</UiButton>
            </div>
            <pre class="pg-code" tabindex="0">{{ inspectedRequestJson }}</pre>
            <div class="pg-code-header pg-row">
              <h3>{{ zh ? '响应数据' : 'Response payload' }}</h3>
              <UiButton v-if="formattedResponseJson" variant="ghost" size="sm" type="button" @click="copyText(formattedResponseJson)">
                {{ zh ? '复制' : 'Copy' }}
              </UiButton>
            </div>
            <pre v-if="formattedResponseJson" class="pg-code" tabindex="0">{{ formattedResponseJson }}</pre>
            <p v-else class="pg-json-empty">{{ zh ? '暂无响应数据。' : 'No response payload available.' }}</p>
          </TabsContent>

          <TabsContent value="snippet" class="pg-tab-panel" tabindex="0">
            <div class="pg-code-header pg-row">
              <UiSegmented v-model="snippetLang" :options="snippetOptions" size="sm" :aria-label="zh ? '代码语言' : 'Snippet language'" />
              <UiButton variant="ghost" size="sm" type="button" @click="copyText(activeSnippet)">
                <Icon name="copy" size="xs" aria-hidden="true" />
                {{ zh ? '复制代码' : 'Copy code' }}
              </UiButton>
            </div>
            <pre class="pg-code" tabindex="0">{{ activeSnippet }}</pre>
          </TabsContent>
        </UiTabs>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { TabsContent } from 'reka-ui'
import KeySelect, { type SelectOption } from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { keysAPI } from '@/api/keys'
import { hasPlaintextApiKey } from '@/utils/maskApiKey'
import { getModelPlaza } from '@/api/modelPlaza'
import { formatMultiplier, getKeyBillingInfo, isPeakRateActive, type KeyBillingInfo } from '@/api/keyBilling'
import { useAppStore } from '@/stores/app'
import { useClipboard } from '@/composables/useClipboard'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import type { ApiKey } from '@/types'
import {
  buildPlaygroundBody,
  buildPlaygroundEndpoint,
  buildPlaygroundHeaders,
  buildSnippet,
  extractNonStreamResult,
  parseSseDataLine,
  type PlaygroundProtocol,
  type PlaygroundUsage
} from '@/utils/playgroundStream'
import { UiButton, UiSegmented, UiSelect, UiSlider, UiSwitch, UiTabs } from '@/ui'

const { locale } = useI18n()
const zh = computed(() => locale.value.startsWith('zh'))
const route = useRoute()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()
const { openAIBase } = usePatrickApiBase()

const apiKeys = ref<ApiKey[]>([])
const selectedKeyId = ref('')
const customKey = ref('')
const protocol = ref<PlaygroundProtocol>('openai')
const defaultModel = 'gpt-4o-mini'
const model = ref(defaultModel)
const customModel = ref(false)
const fallbackModels = [defaultModel, 'gpt-4o', 'claude-sonnet-4-5', 'gemini-2.5-pro']
const quickModels = ref(fallbackModels)
const systemPrompt = ref('')
const userPrompt = ref('')
const temperature = ref(0.7)
const maxTokens = ref(1024)
const stream = ref(true)

const mobilePane = ref<'request' | 'response'>('request')
const responseTitle = ref<HTMLElement | null>(null)
const phase = ref<'idle' | 'pending' | 'streaming' | 'complete' | 'stopped' | 'failed'>('idle')
const running = computed(() => phase.value === 'pending' || phase.value === 'streaming')
const httpStatus = ref<number | null>(null)
const outputText = ref('')
const errorMessage = ref('')
const sentRequestJson = ref('')
const rawResponsePayload = ref<unknown>(undefined)
const ttftMs = ref<number | null>(null)
const totalMs = ref<number | null>(null)
const usage = ref<Partial<PlaygroundUsage>>({})
type ReportedUsage = {
  prompt_tokens?: number
  completion_tokens?: number
  input_tokens?: number
  output_tokens?: number
  total_tokens?: number
}
const outputTab = ref('response')
const snippetLang = ref<'curl' | 'python' | 'node'>('curl')
const billingInfo = ref<KeyBillingInfo | null>(null)
let abortController: AbortController | null = null
let billingController: AbortController | null = null
let disposed = false

const protocolOptions = [
  { value: 'openai' as const, label: 'OpenAI' },
  { value: 'anthropic' as const, label: 'Anthropic' }
]
const snippetOptions = [
  { value: 'curl' as const, label: 'cURL' },
  { value: 'python' as const, label: 'Python' },
  { value: 'node' as const, label: 'Node.js' }
]

const usableKeys = computed(() => apiKeys.value.filter((key) => key.status === 'active' && hasPlaintextApiKey(key.key)))
const keyOptions = computed<SelectOption[]>(() => [
  ...usableKeys.value.map((key) => ({
    value: String(key.id),
    label: `${key.name} (${key.group?.name || (zh.value ? '默认分组' : 'Default')})`
  })),
  { value: '__custom__', label: zh.value ? '使用临时密钥…' : 'Use a temporary key…' }
])

const activeApiKey = computed(() => selectedKeyId.value === '__custom__'
  ? customKey.value.trim()
  : usableKeys.value.find((key) => String(key.id) === selectedKeyId.value)?.key?.trim() || '')
const peakActive = computed(() => isPeakRateActive(billingInfo.value))
const modelOptions = computed(() => [
  ...Array.from(new Set([...quickModels.value, ...(!customModel.value && model.value ? [model.value] : [])]))
    .map((name) => ({ value: name, label: name })),
  { value: null, label: zh.value ? '输入模型 ID…' : 'Enter a model ID…' }
])

function chooseModel(value: string | number | boolean | null) {
  customModel.value = value === null
  if (typeof value === 'string') model.value = value
}

const promptPresets = computed(() => [
  {
    id: 'ping',
    label: zh.value ? '连通性测速' : 'Latency ping',
    system: '',
    user: zh.value ? '请只回复一行：OK，并说明你当前的模型能力特点（30字以内）。' : 'Reply with OK and a one-sentence capability summary.'
  },
  {
    id: 'json',
    label: zh.value ? 'JSON 结构化' : 'JSON output',
    system: 'Always respond with valid compact JSON without markdown fences.',
    user: zh.value ? '返回包含 status, model_tier, strengths(数组) 的示例 JSON。' : 'Return a sample JSON with status, model_tier, and strengths array.'
  },
  {
    id: 'code',
    label: zh.value ? '代码生成' : 'Code snippet',
    system: 'Be concise and write idiomatic TypeScript.',
    user: zh.value ? '写一个带超时的 TypeScript fetch 封装函数。' : 'Write a concise TypeScript fetch wrapper with AbortController timeout.'
  }
])

const paneOptions = computed(() => [
  { value: 'request' as const, label: zh.value ? '请求' : 'Request' },
  { value: 'response' as const, label: zh.value ? '响应' : 'Response' }
])
const outputTabs = computed(() => [
  { value: 'response', label: zh.value ? '文本' : 'Output' },
  { value: 'json', label: 'JSON' },
  { value: 'snippet', label: zh.value ? '代码片段' : 'Snippets' }
])

const statusLabel = computed(() => ({
  idle: '',
  pending: zh.value ? '等待响应' : 'Waiting',
  streaming: zh.value ? '接收中' : 'Streaming',
  complete: zh.value ? '已完成' : 'Complete',
  stopped: zh.value ? '已停止' : 'Stopped',
  failed: zh.value ? '请求失败' : 'Failed'
})[phase.value])

const emptyMessage = computed(() => {
  if (running.value) return zh.value ? '正在等待输出文本…' : 'Waiting for response text…'
  if (phase.value === 'complete') return zh.value ? '响应没有文本，可查看 JSON。' : 'The response has no text. Inspect JSON for the payload.'
  if (phase.value === 'stopped') return zh.value ? '停止前未收到文本。' : 'Stopped before any text arrived.'
  return zh.value ? '发送请求后，响应会显示在这里。' : 'Send a request to see its response here.'
})

const metrics = computed(() => {
  const items: { label: string; value: string }[] = []
  const { inputTokens, outputTokens, totalTokens } = usage.value
  if (totalMs.value !== null) items.push({ label: zh.value ? '耗时' : 'Time', value: `${totalMs.value} ms` })
  if (ttftMs.value !== null) items.push({ label: 'TTFT', value: `${ttftMs.value} ms` })
  if (inputTokens !== undefined) items.push({ label: zh.value ? '输入 Token' : 'Input tokens', value: String(inputTokens) })
  if (outputTokens !== undefined) items.push({ label: zh.value ? '输出 Token' : 'Output tokens', value: String(outputTokens) })
  if (inputTokens === undefined && outputTokens === undefined && totalTokens !== undefined) {
    items.push({ label: zh.value ? '总 Token' : 'Total tokens', value: String(totalTokens) })
  }
  if (phase.value === 'complete' && outputTokens && ttftMs.value !== null && totalMs.value !== null && totalMs.value > ttftMs.value) {
    const rate = outputTokens * 1000 / (totalMs.value - ttftMs.value)
    items.push({ label: zh.value ? '输出速率（估算）' : 'Output rate (est.)', value: `${rate.toFixed(1)} tok/s` })
  }
  return items
})

const canRun = computed(() => Boolean(activeApiKey.value && model.value.trim() && userPrompt.value.trim()))
const endpoint = computed(() => buildPlaygroundEndpoint(protocol.value))
const requestOptions = computed(() => ({
  protocol: protocol.value,
  model: model.value,
  systemPrompt: systemPrompt.value,
  userPrompt: userPrompt.value,
  temperature: temperature.value,
  maxTokens: maxTokens.value,
  stream: stream.value
}))
const inspectedRequestJson = computed(() => sentRequestJson.value || JSON.stringify(buildPlaygroundBody(requestOptions.value), null, 2))
const formattedResponseJson = computed(() => rawResponsePayload.value === undefined ? '' : JSON.stringify(rawResponsePayload.value, null, 2))
const activeSnippet = computed(() => buildSnippet(snippetLang.value, requestOptions.value, openAIBase.value || window.location.origin))

function applyPreset(preset: { system: string; user: string }) {
  systemPrompt.value = preset.system
  userPrompt.value = preset.user
}

async function copyText(text: string) {
  if (await copyToClipboard(text)) appStore.showSuccess(zh.value ? '已复制到剪贴板' : 'Copied to clipboard')
}

function clearOutput() {
  phase.value = 'idle'
  httpStatus.value = null
  outputText.value = ''
  errorMessage.value = ''
  sentRequestJson.value = ''
  rawResponsePayload.value = undefined
  ttftMs.value = null
  totalMs.value = null
  usage.value = {}
}

function stopRequest() {
  abortController?.abort()
}

function recordUsage(reported?: ReportedUsage) {
  const input = reported?.prompt_tokens ?? reported?.input_tokens
  const output = reported?.completion_tokens ?? reported?.output_tokens
  const total = reported?.total_tokens
  if (typeof input === 'number' && Number.isFinite(input)) usage.value.inputTokens = input
  if (typeof output === 'number' && Number.isFinite(output)) usage.value.outputTokens = output
  if (typeof total === 'number' && Number.isFinite(total)) usage.value.totalTokens = total
}

watch(activeApiKey, async (key) => {
  billingController?.abort()
  billingInfo.value = null
  if (!key) return
  const controller = new AbortController()
  billingController = controller
  const result = await getKeyBillingInfo(key, controller.signal)
  if (!controller.signal.aborted) billingInfo.value = result.data
})

watch(() => route.query.model, (requestedModel) => {
  if (typeof requestedModel === 'string' && requestedModel.trim()) {
    model.value = requestedModel.trim()
    customModel.value = false
    protocol.value = /claude/i.test(model.value) ? 'anthropic' : 'openai'
  }
}, { immediate: true })

async function runRequest() {
  if (!canRun.value || running.value) return
  clearOutput()
  phase.value = 'pending'
  const moveFocus = mobilePane.value === 'request' && window.matchMedia('(max-width: 899px)').matches
  mobilePane.value = 'response'
  outputTab.value = 'response'
  if (moveFocus) void nextTick(() => responseTitle.value?.focus())

  const controller = new AbortController()
  abortController = controller
  const options = requestOptions.value
  const requestEndpoint = buildPlaygroundEndpoint(options.protocol)
  const headers = buildPlaygroundHeaders(options.protocol, activeApiKey.value)
  const body = buildPlaygroundBody(options)
  sentRequestJson.value = JSON.stringify(body, null, 2)
  const startedAt = performance.now()
  const elapsed = () => Math.round(performance.now() - startedAt)

  try {
    const response = await fetch(requestEndpoint, {
      method: 'POST',
      headers,
      body: JSON.stringify(body),
      signal: controller.signal
    })
    httpStatus.value = response.status

    if (!response.ok) {
      const text = await response.text()
      let message = `HTTP ${response.status}`
      try {
        const payload = JSON.parse(text)
        rawResponsePayload.value = payload
        message = payload?.error?.message || payload?.message || message
      } catch {
        if (text) message += `: ${text.slice(0, 240)}`
      }
      throw new Error(message)
    }

    if (!options.stream || !response.body) {
      const payload = await response.json()
      rawResponsePayload.value = payload
      outputText.value = extractNonStreamResult(options.protocol, payload).text
      recordUsage(payload?.usage)
    } else {
      phase.value = 'streaming'
      const reader = response.body.getReader()
      const decoder = new TextDecoder()
      const events: unknown[] = []
      let buffer = ''

      const readLine = (line: string) => {
        if (!line.startsWith('data:')) return
        const chunk = parseSseDataLine(options.protocol, line.slice(5))
        if (chunk.rawEvent && events.length < 40) events.push(chunk.rawEvent)
        if (chunk.textDelta) {
          ttftMs.value ??= elapsed()
          outputText.value += chunk.textDelta
        }
        if (chunk.usage) {
          if (options.protocol === 'openai') {
            recordUsage((chunk.rawEvent as { usage?: ReportedUsage } | undefined)?.usage)
          } else {
            usage.value = { ...usage.value, ...chunk.usage }
          }
        }
      }

      try {
        while (true) {
          const { value, done } = await reader.read()
          if (done) break
          buffer += decoder.decode(value, { stream: true })
          const lines = buffer.split(/\r?\n/)
          buffer = lines.pop() ?? ''
          for (const line of lines) readLine(line)
        }
        readLine(buffer + decoder.decode())
      } finally {
        reader.releaseLock()
        if (events.length) rawResponsePayload.value = { streamed_events_sample: events, usage: usage.value }
      }
    }
    phase.value = 'complete'
  } catch (err: unknown) {
    phase.value = controller.signal.aborted ? 'stopped' : 'failed'
    if (phase.value === 'failed') errorMessage.value = err instanceof Error ? err.message : String(err)
  } finally {
    totalMs.value = elapsed()
    abortController = null
  }
}

async function loadKeys() {
  const result = await keysAPI.list(1, 50).catch(() => null)
  if (disposed) return
  apiKeys.value = result?.items || []
  if (selectedKeyId.value) return
  const requestedKeyId = route.query.keyId
  const key = typeof requestedKeyId === 'string'
    ? usableKeys.value.find((item) => String(item.id) === requestedKeyId)
    : usableKeys.value[0]
  selectedKeyId.value = key ? String(key.id) : '__custom__'
}

onMounted(() => {
  applyPreset(promptPresets.value[0])
  void loadKeys()
  void getModelPlaza().then((plaza) => {
    if (disposed) return
    const names = (plaza.groups || [])
      .flatMap((group) => group.models || [])
      .map((item) => item.name)
      .filter((name): name is string => typeof name === 'string' && name.length > 0)
    if (names.length) {
      quickModels.value = Array.from(new Set(names)).slice(0, 8)
      if (!route.query.model && !customModel.value && model.value === defaultModel) model.value = quickModels.value[0]
    }
  }).catch(() => {
    quickModels.value = fallbackModels
  })
})

onBeforeUnmount(() => {
  disposed = true
  abortController?.abort()
  billingController?.abort()
})
</script>

<style scoped>
.pg-workbench { max-width: 88rem; margin-inline: auto; padding-block-end: 2rem; color: var(--atelier-ink); }
.pg-row { display: flex; min-width: 0; flex-wrap: wrap; align-items: center; gap: 0.5rem 0.75rem; }
.pg-page-header, .pg-panel-header, .pg-code-header { justify-content: space-between; }
.pg-page-header { margin-block-end: 1rem; }
.pg-page-header h1 { font-size: 1.5rem; font-weight: 650; overflow-wrap: anywhere; }
.pg-page-header p { margin-block-start: 0.2rem; font-size: 0.875rem; color: var(--atelier-ink-secondary); }
.pg-link { display: inline-flex; align-items: center; gap: 0.4rem; min-height: 2.25rem; font-size: 0.8125rem; color: rgb(var(--text-accent)); }
.pg-link:hover { text-decoration: underline; }
.pg-mobile-nav { display: flex; margin-block-end: 0.75rem; }
.pg-grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; align-items: start; }
.pg-panel { min-width: 0; border: 1px solid var(--atelier-border); border-radius: var(--radius-card); background: var(--atelier-surface); }
.pg-panel-header { padding: 0.7rem 1rem; border-bottom: 1px solid var(--atelier-border); }
.pg-panel-header h2 { font-size: 0.9375rem; font-weight: 650; }
.pg-grid[data-pane='request'] .pg-inspector,
.pg-grid[data-pane='response'] .pg-request { display: none; }

.pg-editor, .pg-settings { display: grid; min-width: 0; gap: 0.9rem; }
.pg-editor { padding: 1rem; }
.pg-fields { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0.75rem; }
.pg-field { display: grid; min-width: 0; align-content: start; gap: 0.35rem; font-size: 0.8125rem; font-weight: 550; }
.pg-field :is(input, textarea) { width: 100%; min-width: 0; font-size: 0.875rem; font-weight: 400; }
.pg-prompt { resize: vertical; min-height: 3.25rem; line-height: 1.6; }
.pg-send:not(:disabled) { background: rgb(var(--color-accent-600)); color: rgb(var(--color-accent-50)); }
.pg-send:not(:disabled):hover { background: rgb(var(--color-accent-700)); }
.pg-shortcut, .pg-billing-note { color: var(--atelier-ink-muted); font-size: 0.75rem; }
.pg-billing-note { margin-inline-start: auto; }
.pg-advanced { border-block-start: 1px solid var(--atelier-border); }
.pg-advanced summary { cursor: pointer; padding: 0.75rem 0 0.1rem; font-size: 0.8125rem; font-weight: 550; }
.pg-settings { padding-block-start: 0.9rem; }
.pg-settings :deep(.atelier-segmented) { justify-self: start; }
.pg-preset { padding: 0.3rem 0.5rem; border: 1px solid var(--atelier-border); border-radius: var(--radius-control); color: var(--atelier-ink-secondary); font-size: 0.75rem; }
.pg-preset:hover { background: var(--atelier-hover); }
.pg-preset[aria-pressed='true'] { border-color: var(--atelier-border-strong); color: rgb(var(--text-accent)); background: var(--atelier-subtle); }
.pg-stream { justify-content: space-between; font-size: 0.8125rem; }
.pg-billing, .pg-metrics { display: flex; flex-wrap: wrap; gap: 0.45rem 1rem; font-size: 0.75rem; color: var(--atelier-ink-secondary); }
.pg-billing { padding-block-start: 0.75rem; border-block-start: 1px solid var(--atelier-border); }
.pg-billing div, .pg-metrics div { display: inline-flex; flex-wrap: wrap; align-items: baseline; gap: 0.35rem; }
.pg-billing dd, .pg-metrics dd { margin: 0; font-weight: 600; color: var(--atelier-ink); }
.pg-billing [data-peak='true'] { color: var(--atelier-warn); }
.pg-mono, .pg-shortcut, .pg-billing dd, .pg-metrics dd, .pg-endpoint, .pg-code { font-family: var(--font-mono); }
.pg-endpoint { font-size: 0.75rem; color: rgb(var(--text-accent)); overflow-wrap: anywhere; }

.pg-inspector { display: flex; flex-direction: column; height: clamp(24rem, 66dvh, 45rem); background: var(--atelier-elevated); }
.pg-inspector > .pg-panel-header { min-height: 3rem; }
.pg-status { border-radius: var(--radius-control); padding: 0.15rem 0.45rem; font-size: 0.75rem; background: var(--atelier-info-bg); color: var(--atelier-info); }
.pg-status[data-phase='complete'] { background: var(--atelier-ok-bg); color: var(--atelier-ok); }
.pg-status[data-phase='failed'] { background: var(--atelier-err-bg); color: var(--atelier-err); }
.pg-status[data-phase='stopped'] { background: var(--atelier-warn-bg); color: var(--atelier-warn); }
.pg-metrics { padding: 0.6rem 1rem; border-block-end: 1px solid var(--atelier-border); }
.pg-views { display: flex; flex: 1; min-height: 0; min-width: 0; flex-direction: column; }
.pg-views :deep(.atelier-tabs-list) { flex: none; padding-inline: 1rem; }
.pg-views :deep([role='tab'][data-state='active']) { color: rgb(var(--text-accent)); border-bottom-color: rgb(var(--text-accent)); }
.pg-tab-panel { flex: 1; min-width: 0; min-height: 0; overflow: auto; overscroll-behavior: contain; border-radius: 0 0 var(--radius-card) var(--radius-card); background: var(--atelier-subtle); }
.pg-tab-panel[hidden] { display: none; }
.pg-result { display: flex; flex-direction: column; }
.pg-empty { flex: 1; display: grid; align-content: center; justify-items: center; gap: 0.65rem; padding: 1rem; text-align: center; color: var(--atelier-ink-muted); font-size: 0.875rem; }
.pg-output { padding: 0.5rem 1rem 1rem; font: inherit; line-height: 1.65; white-space: pre-wrap; overflow-wrap: anywhere; }
.pg-view-toolbar { display: flex; justify-content: flex-end; padding: 0.5rem 1rem 0; }
.pg-error { display: flex; gap: 0.45rem; align-items: flex-start; margin: 0.75rem 1rem; padding: 0.65rem; border-radius: var(--radius-control); background: var(--atelier-err-bg); color: var(--atelier-err); font-size: 0.8125rem; overflow-wrap: anywhere; }
.pg-error svg { flex: none; }
.pg-code-header { padding: 0.55rem 1rem; border-block: 1px solid var(--atelier-border); background: var(--atelier-elevated); }
.pg-code-header:first-child { border-block-start: 0; }
.pg-code-header h3 { font-weight: 600; font-size: 0.8125rem; }
.pg-code { max-width: 100%; padding: 0.75rem 1rem; overflow-x: auto; font-size: 0.75rem; line-height: 1.6; }
.pg-json-empty { padding: 0.75rem 1rem; font-size: 0.8125rem; color: var(--atelier-ink-muted); }
.pg-workbench :deep(:focus-visible) { outline: 2px solid var(--atelier-focus); outline-offset: 2px; }
.pg-views :deep(:focus-visible) { outline-offset: -2px; }

@media (min-width: 900px) {
  .pg-grid { grid-template-columns: minmax(0, 0.95fr) minmax(0, 1.15fr); }
  .pg-mobile-nav { display: none; }
  .pg-grid[data-pane='request'] .pg-inspector { display: flex; }
  .pg-grid[data-pane='response'] .pg-request { display: block; }
  .pg-inspector { position: sticky; inset-block-start: calc(var(--shell-topbar-height) + 1rem); height: clamp(24rem, calc(100dvh - 11rem), 42rem); }
  .pg-inspector[data-phase='idle'] { height: 26rem; }
}

@media (max-width: 480px) {
  .pg-fields { grid-template-columns: minmax(0, 1fr); }
  .pg-field :is(input, textarea) { font-size: 1rem; }
  .pg-shortcut { display: none; }
}

@media (prefers-reduced-motion: reduce) {
  .pg-workbench :deep(*) { animation: none; transition: none; scroll-behavior: auto; }
}
</style>
