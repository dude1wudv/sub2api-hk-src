import { afterEach, describe, expect, it, vi } from 'vitest'
import { magpieImportParams, openMagpie } from '../magpieImport'

afterEach(() => vi.unstubAllGlobals())

describe('Magpie provider import', () => {
  it('uses only the configured protocol and correct base path for a Claude or Gemini key', () => {
    const anthropic = magpieImportParams('https://example.test/', 'Test HK', 'anthropic')
    const gemini = magpieImportParams('https://example.test/', 'Test HK', 'gemini')
    expect(anthropic.get('anthropic')).toBe('https://example.test')
    expect(anthropic.has('responses')).toBe(false)
    expect(gemini.get('gemini')).toBe('https://example.test/v1beta')
    expect(gemini.has('chat')).toBe(false)
  })

  it('uses the key only for the native handoff and leaves public params intact', () => {
    const assign = vi.fn()
    vi.stubGlobal('window', { location: { assign } })
    const params = magpieImportParams('https://example.test', 'Test HK', 'openai')

    openMagpie(params, 'sk-fixture&%')

    const link = new URL(assign.mock.calls[0][0])
    expect(link.protocol).toBe('magpie:')
    expect(link.hostname).toBe('import')
    expect(link.searchParams.get('key')).toBe('sk-fixture&%')
    expect(link.searchParams.get('responses')).toBe('https://example.test/v1')
    expect(params.has('key')).toBe(false)
  })
})
