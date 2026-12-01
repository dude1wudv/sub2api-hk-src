export type PriceCurrency = 'CNY' | 'USD'

export interface CharityPublicModel {
  name: string
  platform: string
  price_currency: PriceCurrency
  input_price_per_million?: number | null
  output_price_per_million?: number | null
  cache_read_per_million?: number | null
  cache_write_per_million?: number | null
  supports_vision?: boolean
  supports_reasoning?: boolean
}

export interface CharityPublicGroup {
  id: number
  group_id: number
  name: string
  description: string
  platform: string
  responses_only?: boolean
  enabled: boolean
  daily_limit_usd: number | null
  used_today_usd: number
  remaining_today_usd: number | null
  request_count_today: number
  max_concurrency: number
  current_concurrency: number
  user_api_key?: string | null
  user_api_key_created_at?: string | null
  exhausted: boolean
  exhausted_reason?: string
  models: CharityPublicModel[]
}

export interface CharityPublicIPStatus {
  masked_ip: string
  used_today_usd: number
  request_count_today: number
  daily_limit_usd: number
  remaining_today_usd: number | null
  max_concurrency: number
  current_concurrency: number
  rpm_limit: number
}

export interface CharityAccountLimits {
  daily_limit_usd: number
  max_concurrency: number
  rpm_limit: number
}

export interface CharityCurrentAccount extends CharityAccountLimits {
  github_login: string
  github_avatar_url: string
  github_created_at: string
  status: 'active' | 'banned'
  eligible: boolean
  ban_reason?: string | null
  used_today_usd: number
  request_count_today: number
  current_concurrency: number
}

export interface CharityPublicOverview {
  enabled: boolean
  site_title: string
  site_notice: string
  usage_date: string
  timezone: string
  github_oauth_ready: boolean
  min_github_account_age_days: number
  default_account_limits: CharityAccountLimits
  account: CharityCurrentAccount | null
  next_reset_at: string
  seconds_until_reset: number
  daily_budget_usd: number
  used_today_usd: number
  remaining_today_usd: number | null
  request_count_today: number
  max_concurrency: number
  current_concurrency: number
  pool_exhausted: boolean
  groups: CharityPublicGroup[]
  ip_status: CharityPublicIPStatus
}

export interface CharityKeyLookupResult {
  found: boolean
  status: 'active' | 'revoked' | 'banned' | 'disabled' | 'not_found'
  group_id?: number
  group_name?: string
  platform?: string
  usage_date: string
  pool_daily_budget_usd: number
  pool_used_today_usd: number
  pool_remaining_usd: number | null
  group_daily_limit_usd: number | null
  group_used_today_usd: number
  group_remaining_usd: number | null
  account_used_today_usd?: number | null
  account_daily_limit_usd?: number | null
  account_remaining_usd?: number | null
  next_reset_at: string
}

interface CharityGroupKey {
  api_key: string
  created_at: string
}

interface Envelope<T> {
  code: number
  message: string
  data: T
}

async function parseJSON<T>(res: Response): Promise<T> {
  const payload = (await res.json().catch(() => null)) as (Envelope<T> & { error?: { message?: string } }) | null
  if (!payload) throw new Error(`请求失败 (${res.status})`)
  if (!res.ok || (typeof payload.code === 'number' && payload.code !== 0)) {
    throw new Error(payload.message || payload.error?.message || `请求失败 (${res.status})`)
  }
  return payload.data
}

const charityAPI = '/api/v1/charity'
export const charityGitHubLoginURL = `${charityAPI}/auth/github/start`

export async function fetchCharityOverview(): Promise<CharityPublicOverview> {
  const res = await fetch(`${charityAPI}/overview`, {
    headers: { Accept: 'application/json' },
    cache: 'no-store',
    credentials: 'same-origin'
  })
  return parseJSON<CharityPublicOverview>(res)
}

async function postCharity<T>(path: string, data?: Record<string, string | number>): Promise<T> {
  const res = await fetch(`${charityAPI}${path}`, {
    method: 'POST',
    credentials: 'same-origin',
    cache: 'no-store',
    headers: data ? { Accept: 'application/json', 'Content-Type': 'application/json' } : { Accept: 'application/json' },
    body: data ? JSON.stringify(data) : undefined
  })
  if (res.status === 204) return undefined as T
  return parseJSON<T>(res)
}

export function claimCharityGroupKey(groupId: number): Promise<CharityGroupKey> {
  return postCharity('/keys/claim', { group_id: groupId })
}

export function resetCharityGroupKey(groupId: number): Promise<CharityGroupKey> {
  return postCharity(`/keys/${groupId}/reset`)
}

export function logoutCharity(): Promise<void> {
  return postCharity('/auth/logout')
}

export async function lookupCharityKeyStatus(apiKey: string): Promise<CharityKeyLookupResult> {
  return postCharity('/key-status', { api_key: apiKey.trim() })
}
