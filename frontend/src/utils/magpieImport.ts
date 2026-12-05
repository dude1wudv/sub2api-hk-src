import type { GroupPlatform } from '@/types'

export const MAGPIE_DOWNLOAD_URL = 'https://usemagpie.ai/'

export function magpieImportParams(apiRoot: string, name: string, platform: GroupPlatform): URLSearchParams {
  const root = apiRoot.replace(/\/+$/, '')
  const params = new URLSearchParams({ name: `${name} · ${platform}`.slice(0, 80) })

  switch (platform) {
    case 'anthropic':
      params.set('anthropic', root)
      break
    case 'antigravity':
      params.set('anthropic', `${root}/antigravity`)
      params.set('gemini', `${root}/antigravity/v1beta`)
      break
    case 'gemini':
      params.set('gemini', `${root}/v1beta`)
      break
    case 'openai':
      params.set('responses', `${root}/v1`)
      params.set('chat', `${root}/v1`)
      break
    case 'composite':
      params.set('responses', `${root}/v1`)
      params.set('chat', `${root}/v1`)
      params.set('anthropic', root)
      break
    default:
      params.set('chat', `${root}/v1`)
  }

  return params
}

export function openMagpie(params: URLSearchParams, secret?: string): void {
  const localParams = new URLSearchParams(params)
  if (secret) localParams.set('key', secret)
  window.location.assign(`magpie://import?${localParams.toString()}`)
}
