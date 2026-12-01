/**
 * Admin Charity Pool API endpoints.
 */

import { apiClient } from '../client'

export interface CharityPoolSettings {
  enabled: boolean
  daily_budget_usd: number
  max_concurrency: number
  per_ip_daily_limit_usd: number
  per_ip_max_concurrency: number
  per_ip_rpm_limit: number
  per_account_daily_limit_usd: number
  per_account_max_concurrency: number
  per_account_rpm_limit: number
  min_github_account_age_days: number
  rotation_timezone: string
  site_title: string
  site_notice: string
  host_allowlist: string[]
  system_user_id?: number | null
  created_at?: string
  updated_at?: string
}

export interface CharityAdminGroup {
  id: number
  group_id: number
  display_name: string
  description: string
  enabled: boolean
  daily_limit_usd: number | null
  max_concurrency: number
  sort_order: number
  group_name: string
  group_platform: string
  group_status: string
  account_count: number
  active_account_count: number
  issued_key_count: number
  used_today_usd: number
  request_count_today: number
  total_tokens_today: number
  current_concurrency: number
}

export interface CharityDailyTrendPoint {
  usage_date: string
  total_cost_usd: number
  request_count: number
  total_tokens: number
}

export interface CharityAdminOverview {
  github_oauth_ready: boolean
  total_accounts: number
  active_accounts_today: number
  banned_accounts: number
  settings: CharityPoolSettings
  usage_date: string
  next_reset_at: string
  used_today_usd: number
  remaining_today_usd: number | null
  request_count_today: number
  total_tokens_today: number
  current_concurrency: number
  groups: CharityAdminGroup[]
  trend: CharityDailyTrendPoint[]
}

export interface UpdateCharitySettingsPayload {
  enabled: boolean
  daily_budget_usd: number
  max_concurrency: number
  per_ip_daily_limit_usd: number
  per_ip_max_concurrency: number
  per_ip_rpm_limit: number
  per_account_daily_limit_usd: number
  per_account_max_concurrency: number
  per_account_rpm_limit: number
  min_github_account_age_days: number
  rotation_timezone: string
  site_title: string
  site_notice: string
  host_allowlist: string[]
}

export interface CreateCharityGroupPayload {
  group_id?: number | null
  create_group_name?: string
  create_group_platform?: string
  create_group_description?: string
  display_name: string
  description: string
  enabled: boolean
  daily_limit_usd: number | null
  max_concurrency: number
  sort_order: number
}

export interface UpdateCharityGroupPayload {
  display_name: string
  description: string
  enabled: boolean
  daily_limit_usd: number | null
  max_concurrency: number
  sort_order: number
}

export type CharityAccountStatus = 'active' | 'banned'

interface CharityAccount {
  id: number
  github_user_id: number
  github_login: string
  github_name: string
  github_avatar_url: string
  github_email: string
  github_created_at: string
  status: CharityAccountStatus
  ban_reason: string
  notes: string
  bypass_age_check: boolean
  daily_limit_usd_override: number | null
  max_concurrency_override: number | null
  rpm_limit_override: number | null
  last_login_at: string | null
}

export interface CharityAdminAccount extends CharityAccount {
  used_today_usd: number
  request_count_today: number
  current_concurrency: number
  daily_limit_usd: number
  max_concurrency: number
  rpm_limit: number
  issued_key_count: number
}

export interface CharityAdminAccountList {
  items: CharityAdminAccount[]
  total: number
  page: number
  page_size: number
}

export interface UpdateCharityAccountPayload {
  status: CharityAccountStatus
  ban_reason: string
  notes: string
  bypass_age_check: boolean
  daily_limit_usd_override: number | null
  max_concurrency_override: number | null
  rpm_limit_override: number | null
}

export async function getOverview(): Promise<CharityAdminOverview> {
  const { data } = await apiClient.get<CharityAdminOverview>('/admin/charity/overview')
  return data
}

export async function updateSettings(payload: UpdateCharitySettingsPayload): Promise<CharityPoolSettings> {
  const { data } = await apiClient.put<CharityPoolSettings>('/admin/charity/settings', payload)
  return data
}

export async function addGroup(payload: CreateCharityGroupPayload): Promise<CharityAdminGroup> {
  const { data } = await apiClient.post<CharityAdminGroup>('/admin/charity/groups', payload)
  return data
}

export async function updateGroup(id: number, payload: UpdateCharityGroupPayload): Promise<CharityAdminGroup> {
  const { data } = await apiClient.put<CharityAdminGroup>(`/admin/charity/groups/${id}`, payload)
  return data
}

export async function removeGroup(id: number): Promise<void> {
  await apiClient.delete(`/admin/charity/groups/${id}`)
}

export async function listAccounts(
  params: {
    search?: string
    status?: CharityAccountStatus
    page?: number
    page_size?: number
  } = {}
): Promise<CharityAdminAccountList> {
  const { data } = await apiClient.get<CharityAdminAccountList>('/admin/charity/accounts', { params })
  return data
}

export async function updateAccount(id: number, payload: UpdateCharityAccountPayload): Promise<CharityAccount> {
  const { data } = await apiClient.put<CharityAccount>(`/admin/charity/accounts/${id}`, payload)
  return data
}

export async function revokeAccountKeys(id: number): Promise<void> {
  await apiClient.post(`/admin/charity/accounts/${id}/revoke-keys`)
}

export const adminCharityAPI = {
  getOverview,
  updateSettings,
  addGroup,
  updateGroup,
  removeGroup,
  listAccounts,
  updateAccount,
  revokeAccountKeys
}

export default adminCharityAPI
