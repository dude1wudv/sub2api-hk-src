/**
 * Official Model Vendor Status Board API
 */

import { apiClient } from './client'

export type VendorStatusCategory = 'overseas' | 'domestic' | 'gateway'
export type VendorStatusProbeMode = 'statuspage_v2' | 'google_incidents' | 'link_only'
export type VendorHealthStatus = 'operational' | 'degraded' | 'outage' | 'maintenance' | 'unknown'

export interface VendorStatusItem {
  id: string
  name_zh: string
  name_en: string
  category: VendorStatusCategory
  url: string
  description_zh: string
  description_en: string
  platforms: string[]
  probe_mode: VendorStatusProbeMode
  status: VendorHealthStatus
  status_description?: string
  incident_title?: string
  incident_url?: string
  checked_at?: string
  stale?: boolean
}

export interface VendorStatusSnapshot {
  updated_at: string
  stale: boolean
  refreshing: boolean
  active_incident_count: number
  vendors: VendorStatusItem[]
}

export const vendorStatusAPI = {
  async getSnapshot(refresh = false): Promise<VendorStatusSnapshot> {
    const { data } = await apiClient.get<VendorStatusSnapshot>('/vendor-status', {
      params: refresh ? { refresh: '1' } : undefined,
    })
    return data
  },
}

export default vendorStatusAPI
