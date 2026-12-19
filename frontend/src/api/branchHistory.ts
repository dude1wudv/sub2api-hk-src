import type { BasePaginationResponse } from '@/types'
import { apiClient } from './client'

export type BranchHistoryKind = 'billing' | 'usage' | 'redemption' | 'order'

export interface BranchHistoryItem {
  source_id: string
  occurred_at: string
  amount: string
  kind: BranchHistoryKind
  label: string
  status: string
  tokens?: number
  currency?: string
}

export async function getBranchHistory(kind: BranchHistoryKind, page: number, signal: AbortSignal) {
  const { data } = await apiClient.get<BasePaginationResponse<BranchHistoryItem>>('/branch-history', {
    params: { kind, page, page_size: 20 },
    signal,
  })
  return data
}
