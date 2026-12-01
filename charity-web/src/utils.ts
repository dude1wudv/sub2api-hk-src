import type { PriceCurrency } from './api'

export function formatQuota(value: number | null | undefined, digits = 2): string {
  if (value === null || value === undefined || !Number.isFinite(value)) {
    return '0 单位'
  }
  if (value > 0 && value < 0.01) {
    return `${value.toFixed(6).replace(/0+$/, '')} 单位`
  }
  return `${Number(value.toFixed(digits))} 单位`
}

export function formatPricePerMillion(value: number | null | undefined, currency: PriceCurrency): string {
  if (value === null || value === undefined || !Number.isFinite(value)) {
    return '—'
  }
  return `${currency === 'CNY' ? '¥' : '$'}${value}`
}

export function formatCountdown(totalSeconds: number): string {
  const safe = Math.max(0, Math.floor(totalSeconds))
  const hours = Math.floor(safe / 3600)
  const minutes = Math.floor((safe % 3600) / 60)
  const seconds = safe % 60
  return [hours, minutes, seconds].map((n) => String(n).padStart(2, '0')).join(':')
}

export function maskAPIKey(key: string): string {
  if (!key) return '暂未开放'
  if (key.length <= 20) return '••••••••'
  return `${key.slice(0, 14)}••••••••${key.slice(-6)}`
}

export function computePercent(used: number, limit: number | null | undefined): number {
  if (!limit || limit <= 0 || !Number.isFinite(used)) return 0
  return Math.min(100, Math.max(0, (used / limit) * 100))
}

export type IntegrationClient = 'claude_code' | 'codex' | 'python' | 'curl' | 'cherry'
export const personalKeyPlaceholder = 'YOUR_PERSONAL_KEY'

function shellQuote(value: string): string {
  return `'${value.replaceAll("'", "'\\''")}'`
}

export function buildIntegrationSnippet(
  client: IntegrationClient,
  origin: string,
  apiKey: string,
  sampleModel: string,
  responsesOnly = false
): string {
  const base = origin.replace(/\/+$/, '')
  const key = apiKey || personalKeyPlaceholder
  const model = sampleModel || 'YOUR_MODEL_ID'
  const input = '你好'

  switch (client) {
    case 'claude_code':
      if (responsesOnly) return '此分组需要支持 Responses API 的客户端，例如 Codex。'
      return [
        `export ANTHROPIC_BASE_URL="${base}"`,
        `export ANTHROPIC_AUTH_TOKEN="${key}"`,
        'claude'
      ].join('\n')
    case 'codex':
      if (responsesOnly) {
        return [
          `export CHARITY_API_KEY=${shellQuote(key)}`,
          `codex --model ${shellQuote(model)} \\`,
          `  -c 'model_context_window=272000' \\`,
          `  -c 'model_auto_compact_token_limit=240000' \\`,
          `  -c 'model_provider="charity"' \\`,
          `  -c 'model_providers.charity.name="Charity API"' \\`,
          `  -c ${shellQuote(`model_providers.charity.base_url=${JSON.stringify(`${base}/v1`)}`)} \\`,
          `  -c 'model_providers.charity.env_key="CHARITY_API_KEY"' \\`,
          `  -c 'model_providers.charity.wire_api="responses"' \\`,
          `  -c 'model_providers.charity.requires_openai_auth=false' \\`,
          `  -c 'model_providers.charity.supports_websockets=false' \\`,
          `  -c 'model_providers.charity.capabilities.remote_compaction="v2"'`
        ].join('\n')
      }
      return [
        `export OPENAI_BASE_URL="${base}/v1"`,
        `export OPENAI_API_KEY="${key}"`,
        'codex'
      ].join('\n')
    case 'python':
      if (responsesOnly) {
        return [
          'from openai import OpenAI',
          '',
          `client = OpenAI(base_url=${JSON.stringify(`${base}/v1`)}, api_key=${JSON.stringify(key)})`,
          'response = client.responses.create(',
          `    model=${JSON.stringify(model)},`,
          `    input=${JSON.stringify(input)},`,
          ')',
          'print(response.output_text)'
        ].join('\n')
      }
      return [
        'from openai import OpenAI',
        '',
        'client = OpenAI(',
        `    base_url="${base}/v1",`,
        `    api_key="${key}",`,
        ')',
        '',
        'resp = client.chat.completions.create(',
        `    model="${model}",`,
        '    messages=[{"role": "user", "content": "Hello from XJTU!"}],',
        ')',
        'print(resp.choices[0].message.content)'
      ].join('\n')
    case 'curl':
      if (responsesOnly) {
        return [
          `curl ${shellQuote(`${base}/v1/responses`)} \\`,
          '  -H "Content-Type: application/json" \\',
          `  -H ${shellQuote(`Authorization: Bearer ${key}`)} \\`,
          `  -d ${shellQuote(JSON.stringify({ model, input }))}`
        ].join('\n')
      }
      return [
        `curl ${base}/v1/chat/completions \\`,
        '  -H "Content-Type: application/json" \\',
        `  -H "Authorization: Bearer ${key}" \\`,
        `  -d '{"model":"${model}","messages":[{"role":"user","content":"你好"}]}'`
      ].join('\n')
    case 'cherry':
      if (responsesOnly) {
        return [
          `API 地址 (Base URL)：${base}/v1`,
          `API 密钥 (Key)：${key}`,
          `模型 ID：${model}`,
          '接口协议：OpenAI Responses（POST /v1/responses）',
          '请选用支持 OpenAI Responses 协议的客户端或供应商配置。',
          '如果当前版本只有 Chat Completions 选项，请改用 Codex、Python 或 cURL。'
        ].join('\n')
      }
      return [
        `API 地址 (Base URL)：${base}/v1`,
        `Anthropic 协议地址：${base}`,
        `API 密钥 (Key)：${key}`,
        `示例模型：${model}`,
        '提示：请妥善保管专属 Key。收到 401 时，可回公益首页检查本组 Key 的状态。'
      ].join('\n')
  }
}
