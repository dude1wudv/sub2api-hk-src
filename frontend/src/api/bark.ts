/**
 * User Bark Push Notification API
 */

import { apiClient } from './client'

export interface BarkSettingsStatus {
  configured: boolean
  enabled: boolean
}

export interface UpdateBarkSettingsPayload {
  device_key?: string
  enabled: boolean
}

export const barkAPI = {
  async getSettings(): Promise<BarkSettingsStatus> {
    const { data } = await apiClient.get<BarkSettingsStatus>('/user/bark')
    return data
  },

  async updateSettings(payload: UpdateBarkSettingsPayload): Promise<{ saved: boolean }> {
    const { data } = await apiClient.put<{ saved: boolean }>('/user/bark', payload)
    return data
  },

  async testPush(): Promise<{ sent: boolean }> {
    const { data } = await apiClient.post<{ sent: boolean }>('/user/bark/test')
    return data
  },
}

export default barkAPI
