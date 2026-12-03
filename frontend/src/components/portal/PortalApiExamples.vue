<template>
  <section id="portal-api-examples" class="portal-section portal-api-examples" aria-labelledby="portal-api-examples-title">
    <div class="portal-section-heading flex flex-wrap items-center justify-between gap-3">
      <h2 id="portal-api-examples-title">{{ text('调用示例', 'Request examples') }}</h2>
      <div ref="protocolTabs" class="portal-api-protocols" role="group" :aria-label="text('请求示例类型', 'Request example type')">
        <ActiveIndicator :container="protocolTabs" :active-key="protocol" />
        <button type="button" data-active-indicator-item="openai" :aria-pressed="protocol === 'openai'" @click="protocol = 'openai'">OpenAI</button>
        <button type="button" data-active-indicator-item="anthropic" :aria-pressed="protocol === 'anthropic'" @click="protocol = 'anthropic'">Anthropic</button>
        <button type="button" data-active-indicator-item="account" :aria-pressed="protocol === 'account'" @click="protocol = 'account'">{{ text('余额查询', 'Balance lookup') }}</button>
      </div>
    </div>
    <div v-if="showEndpoint !== false" class="portal-api-endpoint">
      <span>{{ endpointLabel }}</span><code>{{ baseURL }}</code><button type="button" class="portal-inline-button" :aria-label="text('复制接口地址', 'Copy base URL')" @click="copyToClipboard(baseURL)"><Icon name="copy" size="sm" aria-hidden="true" /></button>
    </div>
    <label v-if="protocol !== 'account'" class="portal-api-example-model"><span>{{ text('模型', 'Model') }}</span><input :value="model" :placeholder="text('填写当前分组支持的模型', 'A model supported by this group')" @input="$emit('update:model', ($event.target as HTMLInputElement).value)" /></label>
    <p class="portal-api-example-note">
      {{
        protocol === 'account'
          ? text('用有效的 API 密钥查询余额、订阅额度和今日用量。用 timezone 参数指定时区。', 'Use an active API key to check your balance, subscription quotas, and usage today. Set the time zone with the timezone parameter.')
          : text('以下为文本消息示例。请使用所选分组支持的协议与模型；Python 和 Node.js 从 API_KEY 环境变量读取密钥。', 'Text-message examples. Use a protocol and model supported by your group. Python and Node.js read the API_KEY environment variable.')
      }}
    </p>
    <div class="portal-api-code">
      <div class="portal-api-code-toolbar"><div role="group" :aria-label="text('示例语言', 'Example language')"><button v-for="item in languages" :key="item.value" type="button" :aria-pressed="language === item.value" @click="language = item.value">{{ item.label }}</button></div><button type="button" class="portal-inline-button" @click="copyToClipboard(code)"><Icon name="copy" size="sm" aria-hidden="true" />{{ text('复制', 'Copy') }}</button></div>
      <pre><code>{{ code }}</code></pre>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ActiveIndicator from '@/components/common/ActiveIndicator.vue'
import { usePatrickApiBase } from '@/composables/usePatrickApiBase'
import { useClipboard } from '@/composables/useClipboard'
type ExampleProtocol = 'openai' | 'anthropic' | 'account'
const props = defineProps<{ model: string; protocol?: ExampleProtocol; showEndpoint?: boolean }>()
const emit = defineEmits<{ 'update:model': [value: string]; 'update:protocol': [value: ExampleProtocol] }>()
const { locale } = useI18n()
const text = (zh: string, en: string) => locale.value.startsWith('zh') ? zh : en
const { apiRoot, openAIBase } = usePatrickApiBase()
const { copyToClipboard } = useClipboard()
const protocolTabs = ref<HTMLElement | null>(null)
const localProtocol = ref<ExampleProtocol>('openai')
const protocol = computed({ get: () => props.protocol ?? localProtocol.value, set: (value: ExampleProtocol) => { localProtocol.value = value; emit('update:protocol', value) } })
const language = ref<'curl' | 'python' | 'nodejs'>('curl')
const languages = [{ value: 'curl', label: 'curl' }, { value: 'python', label: 'Python' }, { value: 'nodejs', label: 'Node.js' }] as const
const accountEndpoint = computed(() => `${apiRoot.value}/v1/sub2api/account`)
const endpointLabel = computed(() => {
  if (protocol.value === 'account') return text('账户摘要端点', 'Account Summary Endpoint')
  return protocol.value === 'openai' ? 'OpenAI Base URL' : 'Anthropic Base URL'
})
const baseURL = computed(() => {
  if (protocol.value === 'account') return accountEndpoint.value
  return protocol.value === 'openai' ? openAIBase.value : apiRoot.value
})
const endpoint = computed(() => {
  if (protocol.value === 'account') return accountEndpoint.value + '?timezone=Asia/Shanghai'
  return protocol.value === 'openai' ? openAIBase.value + '/chat/completions' : apiRoot.value + '/v1/messages'
})
const body = computed(() => ({
  model: props.model.trim() || 'YOUR_MODEL',
  ...(protocol.value === 'anthropic' ? { max_tokens: 512 } : {}),
  messages: [{ role: 'user', content: 'Hello!' }],
}))
function shellQuote(value: string) { return "'" + value.replace(/'/g, "'\\''") + "'" }
const code = computed(() => {
  if (protocol.value === 'account') {
    if (language.value === 'curl') {
      return [
        'API_KEY="YOUR_API_KEY"',
        'curl --request GET ' + shellQuote(endpoint.value) + ' \\',
        '  --header "Authorization: Bearer $API_KEY"',
      ].join('\n')
    }
    if (language.value === 'python') {
      return [
        'import json',
        'import os',
        'import urllib.request',
        '',
        'request = urllib.request.Request(',
        '    ' + JSON.stringify(endpoint.value) + ',',
        '    headers={"Authorization": "Bearer " + os.environ["API_KEY"]},',
        '    method="GET",',
        ')',
        'with urllib.request.urlopen(request) as response:',
        '    print(json.loads(response.read()))',
      ].join('\n')
    }
    return [
      'const apiKey = process.env.API_KEY;',
      'if (!apiKey) throw new Error("Set API_KEY first");',
      '',
      'const response = await fetch(' + JSON.stringify(endpoint.value) + ', {',
      '  headers: { Authorization: "Bearer " + apiKey },',
      '});',
      'if (!response.ok) throw new Error(await response.text());',
      'console.log(await response.json());',
    ].join('\n')
  }
  const json = JSON.stringify(body.value, null, 2)
  if (language.value === 'curl') {
    return [
      'API_KEY="YOUR_API_KEY"',
      'curl --request POST ' + shellQuote(endpoint.value) + ' \\',
      protocol.value === 'openai' ? '  --header "Authorization: Bearer $API_KEY" \\' : '  --header "x-api-key: $API_KEY" \\',
      ...(protocol.value === 'anthropic' ? ['  --header "anthropic-version: 2023-06-01" \\'] : []),
      '  --header "Content-Type: application/json" \\',
      '  --data ' + shellQuote(json),
    ].join('\n')
  }
  if (language.value === 'python') {
    return [
      'import json',
      'import os',
      'import urllib.request',
      '',
      'payload = ' + json,
      'headers = {',
      '    "Content-Type": "application/json",',
      protocol.value === 'openai' ? '    "Authorization": "Bearer " + os.environ["API_KEY"],' : '    "x-api-key": os.environ["API_KEY"],',
      ...(protocol.value === 'anthropic' ? ['    "anthropic-version": "2023-06-01",'] : []),
      '}',
      'request = urllib.request.Request(',
      '    ' + JSON.stringify(endpoint.value) + ',',
      '    data=json.dumps(payload).encode("utf-8"),',
      '    headers=headers,',
      '    method="POST",',
      ')',
      'with urllib.request.urlopen(request) as response:',
      '    print(json.loads(response.read()))',
    ].join('\n')
  }
  return [
    'const apiKey = process.env.API_KEY;',
    'if (!apiKey) throw new Error("Set API_KEY first");',
    '',
    'const response = await fetch(' + JSON.stringify(endpoint.value) + ', {',
    '  method: "POST",',
    '  headers: {',
    '    "Content-Type": "application/json",',
    protocol.value === 'openai' ? '    "Authorization": "Bearer " + apiKey,' : '    "x-api-key": apiKey,',
    ...(protocol.value === 'anthropic' ? ['    "anthropic-version": "2023-06-01",'] : []),
    '  },',
    '  body: JSON.stringify(' + json + '),',
    '});',
    'if (!response.ok) throw new Error(await response.text());',
    'console.log(await response.json());',
  ].join('\n')
})
</script>

<style scoped>
.portal-api-examples { scroll-margin-top:80px; padding:22px 24px; border:1px solid rgb(var(--line)); border-radius:var(--radius-card); background:rgb(var(--surface)); box-shadow:var(--shadow-panel); }
.portal-api-protocols { position:relative; isolation:isolate; display:flex; flex-wrap:wrap; gap:4px; padding:3px; border:1px solid rgb(var(--line)); border-radius:10px; background:rgb(var(--surface-2)); font-size:13px; --active-indicator-fill:rgb(var(--action-bg)); --active-indicator-radius:7px; }
.portal-api-protocols button { position:relative; z-index:1; padding:6px 14px; min-height:34px; border:0; color:rgb(var(--ink-2)); background:none; border-radius:7px; font-weight:550; cursor:pointer; }
.portal-api-protocols button[aria-pressed='true'] { color:rgb(var(--action-text)); }
.portal-api-endpoint { display:inline-flex; flex-wrap:wrap; align-items:center; gap:8px 12px; margin:6px 0 14px; padding:7px 12px; border:1px solid rgb(var(--line)); border-radius:10px; background:rgb(var(--surface-2)); font-size:13px; }
.portal-api-endpoint > span { color:rgb(var(--ink-3)); font-weight:500; }
.portal-api-endpoint code { min-width:0; overflow-wrap:anywhere; font-family:var(--font-mono); font-size:12.5px; color:rgb(var(--ink)); }
.portal-api-example-model { display:flex; align-items:center; gap:14px; font-size:13.5px; }
.portal-api-example-model > span { flex-shrink:0; color:rgb(var(--ink-2)); font-weight:500; }
.portal-api-example-model input { width:min(420px,100%); min-width:0; min-height:38px; padding:7px 12px; border:1px solid rgb(var(--line)); border-radius:var(--radius-control); color:rgb(var(--ink)); background:rgb(var(--surface)); font:inherit; transition:border-color var(--motion-fast) ease, box-shadow var(--motion-fast) ease; }
.portal-api-example-model input:focus { border-color:rgb(var(--focus-ring)); box-shadow:0 0 0 3px rgb(var(--focus-ring) / .14); outline:none; }
.portal-api-example-note { margin:12px 0 16px; font-size:13px; line-height:1.65; color:rgb(var(--ink-3)); }
.portal-api-code { overflow:hidden; border:1px solid rgb(var(--line)); border-radius:12px; background:rgb(var(--canvas)); }
.portal-api-code-toolbar { display:flex; flex-wrap:wrap; align-items:center; justify-content:space-between; gap:12px; padding:8px 14px; border-bottom:1px solid rgb(var(--line)); background:rgb(var(--surface-2)); font-size:13px; }
.portal-api-code-toolbar > div { display:flex; flex-wrap:wrap; gap:6px; }
.portal-api-code-toolbar > div button { padding:5px 10px; border:1px solid transparent; border-radius:7px; color:rgb(var(--ink-2)); background:none; font-weight:500; cursor:pointer; }
.portal-api-code-toolbar > div button[aria-pressed='true'] { color:rgb(var(--ink)); background:rgb(var(--surface)); border-color:rgb(var(--line)); font-weight:600; box-shadow:0 1px 2px rgb(15 23 42 / .05); }
.portal-api-code pre { max-height:440px; overflow:auto; margin:0; padding:18px 20px; color:rgb(var(--ink)); font-family:var(--font-mono); font-size:12.5px; line-height:1.75; tab-size:2; }
@media(max-width:520px) { .portal-api-examples { padding:16px; } .portal-api-code-toolbar { padding-inline:12px; } .portal-api-code-toolbar > div { gap:4px; } .portal-api-code pre { padding:14px; } }
</style>
