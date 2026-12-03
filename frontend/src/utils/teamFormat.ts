import { formatDateTime } from '@/utils/format'

export function formatTeamUsd(value: number | null | undefined, digits = 2): string {
  const num = Number(value ?? 0)
  if (!Number.isFinite(num)) return `$${(0).toFixed(digits)}`
  const sign = num < 0 ? '-' : ''
  const abs = Math.abs(num)
  const resolvedDigits = abs > 0 && abs < 0.01 && digits < 4 ? 4 : digits
  return `${sign}$${abs.toFixed(resolvedDigits)}`
}

export function formatTeamDateTime(value: string | null | undefined): string {
  if (!value) return '—'
  const formatted = formatDateTime(value)
  return formatted || '—'
}

export function extractTeamErrorMessage(err: unknown, fallback: string): string {
  if (!err || typeof err !== 'object') return fallback
  const e = err as { message?: unknown; detail?: unknown }
  if (typeof e.message === 'string' && e.message.trim()) return e.message.trim()
  if (typeof e.detail === 'string' && e.detail.trim()) return e.detail.trim()
  return fallback
}
