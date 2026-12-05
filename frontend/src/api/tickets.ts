import { apiClient } from './client'

export type TicketStatus = 'open' | 'closed'

export interface SupportTicket {
  id: number
  user_id: number
  subject: string
  status: TicketStatus
  unread: boolean
  latest_event: number
  updated_at: string
}

export interface TicketMessage {
  id: number
  staff: boolean
  kind: 'message' | 'closed' | 'reopened'
  body: string
  has_image: boolean
  created_at: string
}

export interface TicketDraft {
  subject?: string
  userId?: string
  body: string
  image?: File
}

export interface TicketDetail {
  ticket: SupportTicket
  messages: TicketMessage[]
  next_before?: number
}

interface TicketPage {
  items: SupportTicket[]
  has_more: boolean
}

export const TICKET_UNREAD_CHANGED = 'support-ticket-unread-changed'
export const TICKET_MAX_IMAGE_BYTES = 3 * 1024 * 1024

function draftForm(draft: TicketDraft): FormData {
  const form = new FormData()
  if (draft.subject !== undefined) form.set('subject', draft.subject)
  if (draft.userId !== undefined) form.set('user_id', draft.userId)
  form.set('body', draft.body)
  if (draft.image) form.set('image', draft.image)
  return form
}

export function ticketApi(admin = false) {
  const path = admin ? '/admin/tickets' : '/tickets'
  return {
    async list(status: TicketStatus | '', page: number, signal?: AbortSignal) {
      const { data } = await apiClient.get<TicketPage>(path, { params: { status, page }, signal })
      return data
    },
    async count(signal?: AbortSignal) {
      const { data } = await apiClient.get<{ count: number }>(`${path}/unread-count`, { signal })
      return data.count
    },
    async detail(id: number, before?: number, signal?: AbortSignal) {
      const { data } = await apiClient.get<TicketDetail>(`${path}/${id}`, { params: { before }, signal })
      return data
    },
    async create(draft: TicketDraft) {
      const { data } = await apiClient.postForm<{ id: number }>(path, draftForm(draft))
      return data.id
    },
    async reply(id: number, draft: TicketDraft) {
      await apiClient.postForm(`${path}/${id}/replies`, draftForm(draft))
    },
    async setStatus(id: number, status: TicketStatus) {
      await apiClient.patch(`${path}/${id}`, { status })
    },
    async markRead(id: number, eventId: number) {
      await apiClient.post(`${path}/${id}/read`, { event_id: eventId })
    },
    async image(ticketId: number, messageId: number, signal?: AbortSignal) {
      const { data } = await apiClient.get<Blob>(`${path}/${ticketId}/attachments/${messageId}`, {
        responseType: 'blob',
        signal,
      })
      return data
    },
  }
}

export function getTicketUnreadCount(admin = false, signal?: AbortSignal): Promise<number> {
  return ticketApi(admin).count(signal)
}
