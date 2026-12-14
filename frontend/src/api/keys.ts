/**
 * API Keys management endpoints
 * Handles CRUD operations for user API keys
 */

import { apiClient } from './client'
import { keyRoute } from '@/utils/smartRouting'
import type {
  ApiKey,
  ApiKeyCreateVerificationMode,
  ApiKeyPasskeyVerificationBegin,
  ApiKeyPasskeyVerificationTicket,
  ApiKeyRevealGrant,
  ApiKeySecretSeal,
  ApiKeyVerificationFactors,
  ApiKeyVerificationPayload,
  CreateApiKeyRequest,
  UpdateApiKeyRequest,
  PaginatedResponse
} from '@/types'

/**
 * List all API keys for current user
 * @param page - Page number (default: 1)
 * @param pageSize - Items per page (default: 10)
 * @param filters - Optional filter parameters
 * @param options - Optional request options
 * @returns Paginated list of API keys
 */
export async function list(
  page: number = 1,
  pageSize: number = 10,
  filters?: {
    search?: string
    status?: string
    group_id?: number | string
    key_scope?: 'all' | 'downstream' | 'self'
    sort_by?: string
    sort_order?: 'asc' | 'desc'
  },
  options?: {
    signal?: AbortSignal
  }
): Promise<PaginatedResponse<ApiKey>> {
  const { data } = await apiClient.get<PaginatedResponse<ApiKey>>('/keys', {
    params: { page, page_size: pageSize, ...filters },
    signal: options?.signal
  })
  return data
}

/**
 * Get API key by ID
 * @param id - API key ID
 * @returns API key details
 */
export async function getById(id: number): Promise<ApiKey> {
  const { data } = await apiClient.get<ApiKey>(`/keys/${id}`)
  return data
}

function routingPayload(ids: number[]) {
  const { ids: ordered, smart } = keyRoute({ routing_group_ids: ids })
  return {
    ...(ordered.length ? { group_id: ordered[0] } : {}),
    routing_group_ids: smart ? ordered : [],
  }
}

/**
 * Create new API key
 * @param name - Key name
 * @param groupId - Optional group ID
 * @param customKey - Optional custom key value
 * @param ipWhitelist - Optional IP whitelist
 * @param ipBlacklist - Optional IP blacklist
 * @param quota - Optional quota limit in USD (0 = unlimited)
 * @param expiresInDays - Optional days until expiry (undefined = never expires)
 * @param rateLimitData - Optional rate limit fields
 * @param routingGroupIds - Optional smart routing group IDs
 * @param concurrencyLimit - Optional concurrency limit
 * @param anthropicCacheTtlMode - Optional Anthropic cache TTL override
 * @param verification - Optional 3-factor verification payload
 * @returns Created API key
 */
export async function create(
  name: string,
  groupId?: number | null,
  customKey?: string,
  ipWhitelist?: string[],
  ipBlacklist?: string[],
  quota?: number,
  expiresInDays?: number,
  rateLimitData?: { rate_limit_5h?: number; rate_limit_1d?: number; rate_limit_7d?: number },
  routingGroupIds?: number[],
  concurrencyLimit?: number,
  anthropicCacheTtlMode?: CreateApiKeyRequest['anthropic_cache_ttl_mode'],
  verification?: ApiKeyVerificationPayload
): Promise<ApiKey> {
  const payload: CreateApiKeyRequest = { name }
  if (anthropicCacheTtlMode && anthropicCacheTtlMode !== 'inherit') payload.anthropic_cache_ttl_mode = anthropicCacheTtlMode
  if (concurrencyLimit !== undefined) payload.concurrency_limit = concurrencyLimit
  if (groupId !== undefined) {
    payload.group_id = groupId
  }
  if (routingGroupIds !== undefined) Object.assign(payload, routingPayload(routingGroupIds))
  if (customKey) {
    payload.custom_key = customKey
  }
  if (ipWhitelist && ipWhitelist.length > 0) {
    payload.ip_whitelist = ipWhitelist
  }
  if (ipBlacklist && ipBlacklist.length > 0) {
    payload.ip_blacklist = ipBlacklist
  }
  if (quota !== undefined && quota > 0) {
    payload.quota = quota
  }
  if (expiresInDays !== undefined && expiresInDays > 0) {
    payload.expires_in_days = expiresInDays
  }
  if (rateLimitData?.rate_limit_5h && rateLimitData.rate_limit_5h > 0) {
    payload.rate_limit_5h = rateLimitData.rate_limit_5h
  }
  if (rateLimitData?.rate_limit_1d && rateLimitData.rate_limit_1d > 0) {
    payload.rate_limit_1d = rateLimitData.rate_limit_1d
  }
  if (rateLimitData?.rate_limit_7d && rateLimitData.rate_limit_7d > 0) {
    payload.rate_limit_7d = rateLimitData.rate_limit_7d
  }
  if (verification) {
    payload.verification = verification
  }

  const { data } = await apiClient.post<ApiKey>('/keys', payload)
  return data
}

/**
 * Update API key
 * @param id - API key ID
 * @param updates - Fields to update
 * @returns Updated API key
 */
export async function update(id: number, updates: UpdateApiKeyRequest): Promise<ApiKey> {
  const payload = updates.routing_group_ids
    ? { ...updates, ...routingPayload(updates.routing_group_ids) }
    : updates
  const { data } = await apiClient.put<ApiKey>(`/keys/${id}`, payload)
  return data
}

export interface UpdateApiKeyDownstreamRequest {
  enabled: boolean
  title?: string
  username?: string
  password?: string
  rate_multiplier?: number
  since_mode?: 'now' | 'all_history' | 'keep' | 'custom'
  since?: string | null
  regenerate_slug?: boolean
  reset_quota_and_windows?: boolean
}

export async function updateDownstream(id: number, payload: UpdateApiKeyDownstreamRequest): Promise<ApiKey> {
  const { data } = await apiClient.put<ApiKey>(`/keys/${id}/downstream`, payload)
  return data
}

export interface BulkUpdateApiKeysResult {
  succeededIds: number[]
  failures: Array<{ id: number; error: unknown }>
}

/** Reuse per-key validation and permissions, with at most five requests in flight. */
export async function bulkUpdate(
  ids: number[],
  updates: UpdateApiKeyRequest
): Promise<BulkUpdateApiKeysResult> {
  const uniqueIds = [...new Set(ids)]
  const result: BulkUpdateApiKeysResult = { succeededIds: [], failures: [] }
  for (let offset = 0; offset < uniqueIds.length; offset += 5) {
    const batch = uniqueIds.slice(offset, offset + 5)
    const responses = await Promise.allSettled(batch.map((id) => update(id, updates)))
    responses.forEach((response, index) => {
      if (response.status === 'fulfilled') {
        result.succeededIds.push(batch[index])
      } else {
        result.failures.push({ id: batch[index], error: response.reason })
      }
    })
  }
  return result
}

/**
 * Delete API key
 * @param id - API key ID
 * @returns Success confirmation
 */
export async function deleteKey(id: number): Promise<{ message: string }> {
  const { data } = await apiClient.delete<{ message: string }>(`/keys/${id}`)
  return data
}

/**
 * Toggle API key status (active/inactive)
 * @param id - API key ID
 * @param status - New status
 * @returns Updated API key
 */
export async function toggleStatus(id: number, status: 'active' | 'inactive'): Promise<ApiKey> {
  return update(id, { status })
}

export interface APIKeyQueueItem { id: number; current_concurrency: number; current_waiting: number }
export interface APIKeyQueueStats {
  queue_policy: { max_waiting: number; timeout_seconds: number }
  items: APIKeyQueueItem[]
}
export async function getConcurrencyQueue(ids: number[], signal?: AbortSignal): Promise<APIKeyQueueStats> {
  const { data } = await apiClient.get<APIKeyQueueStats>('/keys/concurrency', { params: { ids: ids.join(',') }, signal })
  return data
}

export interface PutSecretSealOptions {
  password?: string
  authFactor?: string
}

export async function putSecretSeal(
  id: number,
  seal: ApiKeySecretSeal,
  options?: PutSecretSealOptions
): Promise<void> {
  const body: Record<string, unknown> = { ...seal }
  if (options?.password) body.password = options.password
  if (options?.authFactor) body.auth_factor = options.authFactor
  await apiClient.put(`/user/api-keys/${id}/secret-seal`, body)
}

export async function getSecretSeal(id: number, grant: string): Promise<ApiKeySecretSeal> {
  const { data } = await apiClient.get<ApiKeySecretSeal>(`/user/api-keys/${id}/secret-seal`, {
    headers: { 'X-Reveal-Grant': grant }
  })
  return data
}

export async function deleteSecretSeal(id: number): Promise<void> {
  await apiClient.delete(`/user/api-keys/${id}/secret-seal`)
}

export async function getVerificationFactors(): Promise<ApiKeyVerificationFactors> {
  const { data } = await apiClient.get<ApiKeyVerificationFactors>('/user/security/verification-factors')
  return data
}

export async function setCreateVerificationMode(
  mode: ApiKeyCreateVerificationMode,
  verification?: ApiKeyVerificationPayload
): Promise<ApiKeyVerificationFactors> {
  const body: { mode: ApiKeyCreateVerificationMode; verification?: ApiKeyVerificationPayload } = { mode }
  if (verification) body.verification = verification
  const { data } = await apiClient.put<ApiKeyVerificationFactors>('/user/security/api-key-create-verification', body)
  return data
}

export async function beginKeyPasskeyVerification(): Promise<ApiKeyPasskeyVerificationBegin> {
  const { data } = await apiClient.post<ApiKeyPasskeyVerificationBegin>('/user/security/passkey/verify/begin')
  return data
}

export async function finishKeyPasskeyVerification(
  sessionToken: string,
  credential: Record<string, unknown>
): Promise<ApiKeyPasskeyVerificationTicket> {
  const { data } = await apiClient.post<ApiKeyPasskeyVerificationTicket>(
    '/user/security/passkey/verify/finish',
    { session_token: sessionToken, credential }
  )
  return data
}

export async function authorizeReveal(
  id: number,
  verification: ApiKeyVerificationPayload
): Promise<ApiKeyRevealGrant> {
  const { data } = await apiClient.post<ApiKeyRevealGrant>(
    `/user/api-keys/${id}/reveal-authorize`,
    verification
  )
  return data
}

export const keysAPI = {
  list,
  getById,
  create,
  update,
  updateDownstream,
  bulkUpdate,
  delete: deleteKey,
  toggleStatus,
  getConcurrencyQueue,
  getVerificationFactors,
  setCreateVerificationMode,
  beginKeyPasskeyVerification,
  finishKeyPasskeyVerification,
  authorizeReveal,
  putSecretSeal,
  getSecretSeal,
  deleteSecretSeal
}

export default keysAPI
