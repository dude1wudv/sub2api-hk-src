import { describe, expect, it, vi } from 'vitest'
import { apiClient } from '@/api/client'
import { loadModelManifest } from './diagnostics'

vi.mock('@/api/client', () => ({ apiClient: { get: vi.fn() } }))

describe('operations model manifest', () => {
  it('keeps platform-specific differences, automatic discovery, and unidentified observations distinct', async () => {
    vi.mocked(apiClient.get).mockResolvedValue({
      data: {
        platforms: [
          { platform: 'openai', models: ['configured-only', 'shared-model'] },
          { platform: 'gemini', models: null },
        ],
        observed: [
          { platform: 'openai', value: 'observed-only', request_count: 2 },
          { platform: 'openai', value: 'shared-model', request_count: 8 },
          { platform: 'gemini', value: 'shared-model', request_count: 3 },
          { platform: 'gemini', value: '__other__', request_count: 1 },
        ],
      },
    })
    const { signal } = new AbortController()

    await expect(loadModelManifest('24h', signal)).resolves.toEqual([
      {
        platform: 'openai',
        automatic: false,
        unidentified: 0,
        models: [
          { name: 'configured-only', configured: true, requests: 0 },
          { name: 'observed-only', configured: false, requests: 2 },
          { name: 'shared-model', configured: true, requests: 8 },
        ],
      },
      {
        platform: 'gemini',
        automatic: true,
        unidentified: 1,
        models: [{ name: 'shared-model', configured: false, requests: 3 }],
      },
    ])
    expect(apiClient.get).toHaveBeenCalledWith('/admin/channel-monitor-v2/model-manifest', {
      params: { range: '24h' },
      signal,
    })
  })
})
