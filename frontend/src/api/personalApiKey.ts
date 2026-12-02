/**
 * User Personal API Key (uak_) API
 */

import { apiClient } from './client'

export interface PersonalAPIKeyStatus {
  exists: boolean
  key_prefix?: string
  allow_api_key_write: boolean
  created_at?: string | null
  updated_at?: string | null
  last_used_at?: string | null
  last_used_ip?: string | null
}

export interface PersonalAPIKeyVerification {
  password?: string
  totp_code?: string
}

export interface CreatePersonalAPIKeyPayload {
  allow_api_key_write?: boolean
  verification?: PersonalAPIKeyVerification
}

export interface CreatePersonalAPIKeyResponse {
  key: string
  regenerated: boolean
  status: PersonalAPIKeyStatus
}

export interface UpdatePersonalAPIKeyPermissionsPayload {
  allow_api_key_write: boolean
  verification?: PersonalAPIKeyVerification
}

export const personalApiKeyAPI = {
  async getStatus(): Promise<PersonalAPIKeyStatus> {
    const { data } = await apiClient.get<PersonalAPIKeyStatus>('/user/personal-api-key')
    return data
  },

  async createOrRegenerate(payload: CreatePersonalAPIKeyPayload = {}): Promise<CreatePersonalAPIKeyResponse> {
    const { data } = await apiClient.post<CreatePersonalAPIKeyResponse>('/user/personal-api-key', payload)
    return data
  },

  async updatePermissions(payload: UpdatePersonalAPIKeyPermissionsPayload): Promise<PersonalAPIKeyStatus> {
    const { data } = await apiClient.put<PersonalAPIKeyStatus>('/user/personal-api-key', payload)
    return data
  },

  async revoke(): Promise<{ deleted: boolean; message: string }> {
    const { data } = await apiClient.delete<{ deleted: boolean; message: string }>('/user/personal-api-key')
    return data
  },
}

export default personalApiKeyAPI
