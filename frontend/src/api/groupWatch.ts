/**
 * Group Watch Subscriptions & In-App Notifications API
 */

import { apiClient } from './client'

export type GroupWatchEventType = 'price_changed' | 'status_black' | 'status_green'

export interface GroupWatchNotification {
  id: number
  group_id: number
  event_type: GroupWatchEventType | string
  title: string
  content: string
  metadata?: Record<string, string>
  read_at?: string | null
  created_at: string
}

export interface GroupWatchNotificationSummary {
  total: number
  unread: number
}

export const groupWatchAPI = {
  async listSubscriptions(): Promise<number[]> {
    const { data } = await apiClient.get<{ group_ids: number[] }>('/group-watch/subscriptions')
    return Array.isArray(data?.group_ids) ? data.group_ids : []
  },

  async subscribe(groupId: number): Promise<{ group_id: number; subscribed: boolean }> {
    const { data } = await apiClient.put<{ group_id: number; subscribed: boolean }>(
      `/group-watch/subscriptions/${groupId}`,
    )
    return data
  },

  async unsubscribe(groupId: number): Promise<{ group_id: number; subscribed: boolean }> {
    const { data } = await apiClient.delete<{ group_id: number; subscribed: boolean }>(
      `/group-watch/subscriptions/${groupId}`,
    )
    return data
  },

  async getNotificationSummary(): Promise<GroupWatchNotificationSummary> {
    const { data } = await apiClient.get<GroupWatchNotificationSummary>(
      '/group-watch/notifications/summary',
    )
    return {
      total: Number(data?.total ?? 0),
      unread: Number(data?.unread ?? 0),
    }
  },

  async listNotifications(options: { unreadOnly?: boolean; limit?: number } = {}): Promise<GroupWatchNotification[]> {
    const params: Record<string, string | number> = {}
    if (options.unreadOnly) params.unread_only = '1'
    if (options.limit) params.limit = options.limit
    const { data } = await apiClient.get<GroupWatchNotification[]>('/group-watch/notifications', { params })
    return Array.isArray(data) ? data : []
  },

  async markNotificationRead(id: number): Promise<void> {
    await apiClient.post(`/group-watch/notifications/${id}/read`)
  },

  async markAllNotificationsRead(): Promise<void> {
    await apiClient.post('/group-watch/notifications/read-all')
  },
}

export default groupWatchAPI
