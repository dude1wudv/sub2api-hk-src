import axios, { AxiosError } from 'axios'
import { getAPIBaseURL } from './url'

const TOKEN_STORAGE_PREFIX = 'downstream_portal_token:'
const unsavedTokens = new Map<string, string>()

export function getDownstreamToken(slug: string): string {
  const unsavedToken = unsavedTokens.get(slug)
  if (unsavedToken !== undefined) return unsavedToken
  try {
    return localStorage.getItem(`${TOKEN_STORAGE_PREFIX}${slug}`) || ''
  } catch {
    return ''
  }
}

export function setDownstreamToken(slug: string, token: string): void {
  try {
    if (token) localStorage.setItem(`${TOKEN_STORAGE_PREFIX}${slug}`, token)
    else localStorage.removeItem(`${TOKEN_STORAGE_PREFIX}${slug}`)
    unsavedTokens.delete(slug)
  } catch {
    unsavedTokens.set(slug, token)
  }
}

export function clearDownstreamToken(slug: string): void {
  setDownstreamToken(slug, '')
}

export class DownstreamApiError extends Error {
  status: number
  code: string
  retryAfterSeconds?: number

  constructor(message: string, status = 500, code = 'UNKNOWN_ERROR', retryAfterSeconds?: number) {
    super(message)
    this.name = 'DownstreamApiError'
    this.status = status
    this.code = code
    this.retryAfterSeconds = retryAfterSeconds
  }
}

export interface DownstreamPortalMeta {
  available: boolean
  title: string
}

export interface DownstreamLoginResponse {
  token: string
  expires_in: number
  title: string
}

export interface DownstreamQuotaInfo {
  unlimited: boolean
  limit: number
  used: number
  remaining: number
  unit: string
}

export interface DownstreamRateLimitWindow {
  window: '5h' | '1d' | '7d' | string
  limit: number
  used: number
  remaining: number
  reset_at?: string | null
}

export interface DownstreamPeriodSummary {
  requests: number
  input_tokens: number
  output_tokens: number
  cache_creation_tokens: number
  cache_read_tokens: number
  total_tokens: number
  cost: number
}

export interface DownstreamSummaryResponse {
  title: string
  key_hint: string
  status: 'active' | 'quota_exhausted' | string
  expires_at?: string | null
  downstream_since?: string | null
  concurrency_limit: number
  current_concurrency: number
  quota: DownstreamQuotaInfo
  rate_limits: DownstreamRateLimitWindow[]
  today: DownstreamPeriodSummary
  total: DownstreamPeriodSummary
  rpm: number
  tpm: number
  average_duration_ms: number
}

export interface DownstreamRangeSummary extends DownstreamPeriodSummary {
  average_duration_ms: number
}

export interface DownstreamTrendPoint extends DownstreamPeriodSummary {
  date: string
}

export interface DownstreamModelStat extends DownstreamPeriodSummary {
  model: string
}

export interface DownstreamEndpointStat {
  endpoint: string
  requests: number
  total_tokens: number
  cost: number
}

export interface DownstreamAnalyticsResponse {
  downstream_since?: string | null
  range_summary: DownstreamRangeSummary
  trend: DownstreamTrendPoint[]
  models: DownstreamModelStat[]
  endpoints: DownstreamEndpointStat[]
}

export interface DownstreamUsageLog {
  id: number
  request_id: string
  created_at: string
  model: string
  inbound_endpoint?: string | null
  request_type: string
  stream: boolean
  openai_ws_mode: boolean
  native_compaction_v2: boolean
  reasoning_effort?: string | null
  service_tier?: string | null
  billing_mode?: string | null
  input_tokens: number
  output_tokens: number
  cache_creation_tokens: number
  cache_read_tokens: number
  cache_creation_5m_tokens: number
  cache_creation_1h_tokens: number
  image_input_tokens: number
  image_output_tokens: number
  input_tokens_estimated: boolean
  output_tokens_estimated: boolean
  cache_read_tokens_estimated: boolean
  usage_estimation_reason?: string
  cache_ttl_overridden: boolean
  image_count: number
  image_size?: string | null
  image_input_size?: string | null
  image_output_size?: string | null
  image_size_source?: string | null
  image_size_breakdown?: Record<string, number>
  video_count: number
  video_resolution?: string | null
  video_duration_seconds?: number | null
  long_context_billing_applied: boolean
  cost: number
  input_cost: number
  output_cost: number
  cache_creation_cost: number
  cache_read_cost: number
  image_input_cost: number
  image_output_cost: number
  duration_ms?: number | null
  first_token_ms?: number | null
  upstream_first_byte_ms?: number | null
  downstream_write_ms?: number | null
  ip_address?: string | null
  user_agent?: string | null
}

export interface DownstreamPaginatedResponse<T> {
  items: T[]
  total: number
  page: number
  page_size: number
  pages: number
}

export interface DownstreamErrorRequest {
  id: number
  created_at: string
  request_id: string
  model: string
  inbound_endpoint: string
  status_code: number
  category: string
  message: string
  client_ip?: string
  request_type?: number | null
  stream: boolean
  user_agent?: string
}

export interface DownstreamErrorRequestDetail extends DownstreamErrorRequest {
  duration_ms?: number | null
  error_body: string
}

export interface DownstreamAnalyticsParams {
  period?: 'today' | '7d' | 'month'
  start_date?: string
  end_date?: string
  granularity?: 'day' | 'hour'
  timezone?: string
}

export interface DownstreamLogsParams {
  page?: number
  page_size?: number
  model?: string
  request_id?: string
  request_type?: string
  billing_mode?: string
  start_date?: string
  end_date?: string
  timezone?: string
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

export interface DownstreamErrorsParams {
  page?: number
  page_size?: number
  model?: string
  request_id?: string
  category?: string
  status_code?: number
  start_date?: string
  end_date?: string
  timezone?: string
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

// Standalone Axios client for white-label downstream sessions:
// never shares auth_token or triggers main-site /login redirects.
export const downstreamHttp = axios.create({
  baseURL: getAPIBaseURL(),
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
})

function normalizeDownstreamError(error: unknown): DownstreamApiError {
  if (error instanceof DownstreamApiError) return error
  const axiosErr = error as AxiosError<{ code?: number | string; message?: string; reason?: string; error?: { message?: string } }>
  const status = axiosErr?.response?.status ?? 0
  const data = axiosErr?.response?.data
  const rawRetryAfter = axiosErr?.response?.headers?.['retry-after']
  const retryAfter = rawRetryAfter != null && /^\d+$/.test(String(rawRetryAfter).trim())
    ? Number(String(rawRetryAfter).trim())
    : undefined
  const message = data?.message || data?.error?.message || axiosErr?.message || 'Request failed'
  const code = data?.reason || (typeof data?.code === 'string' ? data.code : '') ||
    (status === 401 ? 'DOWNSTREAM_TOKEN_INVALID' : status === 403 ? 'DOWNSTREAM_PORTAL_UNAVAILABLE' : status === 429 ? 'RATE_LIMITED' : 'REQUEST_FAILED')
  return new DownstreamApiError(message, status, code, retryAfter)
}

function unwrapEnvelope<T>(payload: { code?: number; message?: string; reason?: string; data?: T }): T {
  if (payload && typeof payload === 'object' && 'code' in payload) {
    if (payload.code === 0) return payload.data as T
    throw new DownstreamApiError(payload.message || 'Request failed', 400, payload.reason || 'API_ERROR')
  }
  return payload as T
}

function authHeaders(slug: string): Record<string, string> {
  const token = getDownstreamToken(slug)
  return token ? { Authorization: `Bearer ${token}` } : {}
}

function cleanParams<T extends object>(params?: T): Record<string, unknown> | undefined {
  if (!params) return undefined
  const entries = Object.entries(params as Record<string, unknown>).filter(
    ([, value]) => value !== undefined && value !== null && value !== ''
  )
  return entries.length ? Object.fromEntries(entries) : undefined
}

export async function getMeta(slug: string, signal?: AbortSignal): Promise<DownstreamPortalMeta> {
  try {
    const res = await downstreamHttp.get(`/downstream/${encodeURIComponent(slug)}/meta`, { signal })
    return unwrapEnvelope<DownstreamPortalMeta>(res.data)
  } catch (error) {
    throw normalizeDownstreamError(error)
  }
}

export async function login(slug: string, username: string, password: string, signal?: AbortSignal): Promise<DownstreamLoginResponse> {
  try {
    const res = await downstreamHttp.post(`/downstream/${encodeURIComponent(slug)}/login`, { username, password }, { signal })
    return unwrapEnvelope<DownstreamLoginResponse>(res.data)
  } catch (error) {
    throw normalizeDownstreamError(error)
  }
}

export async function getSummary(slug: string, signal?: AbortSignal): Promise<DownstreamSummaryResponse> {
  try {
    const res = await downstreamHttp.get(`/downstream/${encodeURIComponent(slug)}/summary`, {
      headers: authHeaders(slug),
      signal,
    })
    return unwrapEnvelope<DownstreamSummaryResponse>(res.data)
  } catch (error) {
    throw normalizeDownstreamError(error)
  }
}

export async function getAnalytics(
  slug: string,
  params?: DownstreamAnalyticsParams,
  signal?: AbortSignal
): Promise<DownstreamAnalyticsResponse> {
  try {
    const res = await downstreamHttp.get(`/downstream/${encodeURIComponent(slug)}/analytics`, {
      headers: authHeaders(slug),
      params: cleanParams(params),
      signal,
    })
    return unwrapEnvelope<DownstreamAnalyticsResponse>(res.data)
  } catch (error) {
    throw normalizeDownstreamError(error)
  }
}

export async function listLogs(
  slug: string,
  params?: DownstreamLogsParams,
  signal?: AbortSignal
): Promise<DownstreamPaginatedResponse<DownstreamUsageLog>> {
  try {
    const res = await downstreamHttp.get(`/downstream/${encodeURIComponent(slug)}/logs`, {
      headers: authHeaders(slug),
      params: cleanParams(params),
      signal,
    })
    return unwrapEnvelope<DownstreamPaginatedResponse<DownstreamUsageLog>>(res.data)
  } catch (error) {
    throw normalizeDownstreamError(error)
  }
}

export async function getLogDetail(slug: string, id: number, signal?: AbortSignal): Promise<DownstreamUsageLog> {
  try {
    const res = await downstreamHttp.get(`/downstream/${encodeURIComponent(slug)}/logs/${id}`, {
      headers: authHeaders(slug),
      signal,
    })
    return unwrapEnvelope<DownstreamUsageLog>(res.data)
  } catch (error) {
    throw normalizeDownstreamError(error)
  }
}

export async function listErrors(
  slug: string,
  params?: DownstreamErrorsParams,
  signal?: AbortSignal
): Promise<DownstreamPaginatedResponse<DownstreamErrorRequest>> {
  try {
    const res = await downstreamHttp.get(`/downstream/${encodeURIComponent(slug)}/errors`, {
      headers: authHeaders(slug),
      params: cleanParams(params),
      signal,
    })
    return unwrapEnvelope<DownstreamPaginatedResponse<DownstreamErrorRequest>>(res.data)
  } catch (error) {
    throw normalizeDownstreamError(error)
  }
}

export async function getErrorDetail(slug: string, id: number, signal?: AbortSignal): Promise<DownstreamErrorRequestDetail> {
  try {
    const res = await downstreamHttp.get(`/downstream/${encodeURIComponent(slug)}/errors/${id}`, {
      headers: authHeaders(slug),
      signal,
    })
    return unwrapEnvelope<DownstreamErrorRequestDetail>(res.data)
  } catch (error) {
    throw normalizeDownstreamError(error)
  }
}

export const downstreamAPI = {
  getMeta,
  login,
  getSummary,
  getAnalytics,
  listLogs,
  getLogDetail,
  listErrors,
  getErrorDetail,
  getToken: getDownstreamToken,
  setToken: setDownstreamToken,
  clearToken: clearDownstreamToken,
}

export default downstreamAPI
