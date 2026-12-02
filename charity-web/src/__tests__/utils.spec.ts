import { describe, expect, it } from 'vitest'
import {
  buildIntegrationSnippet,
  computePercent,
  formatCountdown,
  formatPricePerMillion,
  formatQuota,
  maskAPIKey
} from '../utils'

describe('charity-web utils', () => {
  it('formats shared quota units without a currency symbol', () => {
    expect(formatQuota(100)).toBe('100 单位')
    expect(formatQuota(12.345)).toBe('12.35 单位')
    expect(formatQuota(0.0025)).toBe('0.0025 单位')
    expect(formatQuota(null)).toBe('0 单位')
  })

  it('formats countdowns into HH:MM:SS', () => {
    expect(formatCountdown(0)).toBe('00:00:00')
    expect(formatCountdown(3661)).toBe('01:01:01')
    expect(formatCountdown(-10)).toBe('00:00:00')
  })

  it('computes bounded usage percentages and handles unlimited caps', () => {
    expect(computePercent(25, 100)).toBe(25)
    expect(computePercent(120, 100)).toBe(100)
    expect(computePercent(10, null)).toBe(0)
    expect(computePercent(10, 0)).toBe(0)
  })

  it('masks public API keys safely', () => {
    expect(maskAPIKey('')).toBe('暂未开放')
    expect(maskAPIKey('sk-free-example')).toBe('••••••••')
    expect(maskAPIKey('sk-free-123456789012')).toBe('••••••••')
    const key = ['sk-free', '123456', 'example', '567890'].join('-')
    expect(maskAPIKey(key)).toBe('sk-free-123456••••••••567890')
  })

  it('formats per-million prices and builds client snippets', () => {
    expect(formatPricePerMillion(2, 'CNY')).toBe('¥2')
    expect(formatPricePerMillion(8, 'CNY')).toBe('¥8')
    expect(formatPricePerMillion(0.04, 'CNY')).toBe('¥0.04')
    expect(formatPricePerMillion(0.0001, 'USD')).toBe('$0.0001')
    expect(formatPricePerMillion(null, 'CNY')).toBe('—')

    const claudeSnippet = buildIntegrationSnippet('claude_code', 'https://free.xjtu.shop/', 'sk-free-abc', 'claude-sonnet-4-6')
    expect(claudeSnippet).toContain('ANTHROPIC_BASE_URL="https://free.xjtu.shop"')
    expect(claudeSnippet).toContain('ANTHROPIC_AUTH_TOKEN="sk-free-abc"')

    const codexSnippet = buildIntegrationSnippet('codex', 'https://free.xjtu.shop', 'sk-free-xyz', 'gpt-5.4')
    expect(codexSnippet).toContain('OPENAI_BASE_URL="https://free.xjtu.shop/v1"')
    expect(codexSnippet).toContain('OPENAI_API_KEY="sk-free-xyz"')
  })

  it('uses placeholder credentials and a model placeholder for an unconfirmed guide', () => {
    const snippet = buildIntegrationSnippet('curl', 'https://charity.example/', '', '', true)
    expect(snippet).toContain('Authorization: Bearer YOUR_PERSONAL_KEY')
    expect(snippet).toContain('"model":"YOUR_MODEL_ID"')
  })

  it('generates Responses requests and keeps Chat Completions as the default', () => {
    const origin = 'https://charity.example/'
    const key = 'sk-free-example'
    const model = 'test-model'
    const curl = buildIntegrationSnippet('curl', origin, key, model, true)
    expect(curl).toContain('https://charity.example/v1/responses')
    expect(curl).toContain('Authorization: Bearer sk-free-example')
    expect(curl).toContain('{"model":"test-model","input":"你好"}')
    expect(curl).not.toContain('"messages"')

    const python = buildIntegrationSnippet('python', origin, key, model, true)
    expect(python).toContain('base_url="https://charity.example/v1"')
    expect(python).toContain('client.responses.create(')
    expect(python).toContain('input="你好"')
    expect(python).toContain('print(response.output_text)')
    expect(buildIntegrationSnippet('python', origin, key, model)).toContain('client.chat.completions.create(')
    expect(buildIntegrationSnippet('curl', origin, key, model, false)).toContain('/v1/chat/completions')
  })

  it('configures Responses clients without offering an Anthropic endpoint', () => {
    const origin = 'https://charity.example'
    const key = 'sk-free-example'
    const model = 'test-model'
    const codex = buildIntegrationSnippet('codex', origin, key, model, true)
    expect(codex).toContain("export CHARITY_API_KEY='sk-free-example'")
    expect(codex).toContain("codex --model 'test-model'")
    expect(codex).not.toContain('model_context_window')
    expect(codex).not.toContain('model_auto_compact_token_limit')
    expect(codex).toContain('model_provider="charity"')
    expect(codex).toContain('model_providers.charity.base_url="https://charity.example/v1"')
    expect(codex).toContain('model_providers.charity.env_key="CHARITY_API_KEY"')
    expect(codex).toContain('model_providers.charity.wire_api="responses"')
    expect(codex).toContain('model_providers.charity.requires_openai_auth=false')
    expect(codex.endsWith("-c 'model_providers.charity.supports_websockets=false'")).toBe(true)
    expect(codex).not.toContain('remote_compaction')

    const cherry = buildIntegrationSnippet('cherry', origin, key, model, true)
    expect(cherry).toContain('POST /v1/responses')
    expect(cherry).not.toContain('Anthropic')
    expect(buildIntegrationSnippet('claude_code', origin, key, model, true)).not.toContain(key)
  })
})
