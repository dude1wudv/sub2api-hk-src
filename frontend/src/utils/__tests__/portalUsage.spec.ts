import { describe, expect, it } from 'vitest'
import type { UsageLog } from '@/types'
import {
  aggregateUsageMonths,
  escapeUsageCsv,
  formatUsageRate,
  usageCacheRate,
  usageLogsCsv,
  usageOutputRate,
  usageOutputStageRate,
  usageDisplayStageRate,
  usageEstimates,
  usageEstimationReasonKey,
} from '../portalUsage'

function usage(overrides: Record<string, unknown> = {}) {
  return {
    id: 1,
    billing_mode: 'token',
    input_tokens: 30,
    cache_creation_tokens: 10,
    cache_read_tokens: 60,
    output_tokens: 80,
    duration_ms: 5000,
    first_token_ms: 1000,
    actual_cost: 0.2,
    total_cost: 0.3,
    rate_multiplier: 1,
    ...overrides,
  } as unknown as UsageLog
}

describe('portal usage calculations', () => {
  it('does not label the 95% estimated discount as a measured cache hit', () => {
    const row = usage({ input_tokens: 5, cache_read_tokens: 95, cache_creation_tokens: 0, input_tokens_estimated: true, cache_read_tokens_estimated: true, usage_estimation_reason: 'client_cancelled' })
    expect(usageCacheRate(row)).toBeNull()
    expect(usageEstimates(row).map(item => item.id)).toEqual(['input-tokens-estimated', 'cache-read-tokens-estimated'])
    expect(usageEstimationReasonKey(row)).toBe('usage.estimateReasonClientCancelled')
    expect(usageEstimationReasonKey(usage({ usage_estimation_reason: 'client_cancelled' }))).toBeNull()
    const lines = usageLogsCsv([row], true).split('\r\n').map(line => line.split(','))
    const column = (title: string) => lines[0].indexOf(`"${title}"`)
    expect(lines[1][column('Estimated input')]).toBe('"Yes"')
    expect(lines[1][column('Estimated cache discount')]).toBe('"Yes"')
    expect(lines[1][column('Cache hit rate %')]).toBe('""')
    expect(lines[1][column('Estimation reason')]).toBe('"client_cancelled"')
  })
  it('exports the estimate marker separately from the output count', () => {
    const csv = usageLogsCsv([usage({ output_tokens_estimated: true }), usage()], true)
    const lines = csv.split('\n').map(line => line.trim().split(','))
    const column = lines[0].indexOf('"Estimated output"')
    expect(column).toBeGreaterThan(0)
    expect(lines[1][column]).toBe('"Yes"')
    expect(lines[2][column]).toBe('"No"')
    expect(lines[1][column - 1]).toBe('"80"')
  })
  it('uses all input and cache tokens as the cache-hit-rate denominator', () => {
    expect(usageCacheRate(usage())).toBe(60)
    expect(usageCacheRate(usage({ input_tokens: 0, cache_creation_tokens: 0, cache_read_tokens: 0 }))).toBeNull()
  })

  it('estimates output-stage TPS for either timing field and preserves average TPS', () => {
    for (const fields of [{ upstream_first_byte_ms: 0 }, { downstream_write_ms: 0 }, { upstream_first_byte_ms: 8, downstream_write_ms: 4 }]) {
      const measured = usage(fields)
      expect(usageOutputRate(measured)).toBe(16)
      expect(usageOutputStageRate(measured)).toBe(20)
    }
    expect(usageOutputStageRate(usage({ upstream_first_byte_ms: null, downstream_write_ms: null }))).toBe(20)
  })

  it('exports the timing basis, missing values and measured zero without mixing stage rates', () => {
    const csv = usageLogsCsv([usage(), usage({ upstream_first_byte_ms: 50, downstream_write_ms: 0 })], true)
    const [headers, old, measured] = csv.split('\r\n').map(line => line.split(','))
    const values = (name: string) => {
      const index = headers.indexOf('"' + name + '"')
      return [old[index], measured[index]]
    }
    expect(values('First token ms')).toEqual(['"1000"', '"1000"'])
    expect(values('First token basis')).toEqual(['"Original"', '"Upstream"'])
    expect(values('First upstream response ms')).toEqual(['""', '"50"'])
    expect(values('Gateway write and flush ms')).toEqual(['""', '"0"'])
    expect(values('Output stage estimate (tok/s)')).toEqual(['"20"', '"20"'])
    expect(values('Average output TPS')).toEqual(['"16"', '"16"'])
  })

  it('leaves first token, basis and stage rate empty for uncaptured and rejected timings', () => {
    const rows = [usage({ first_token_ms: null }), usage({ first_token_ms: null, upstream_first_byte_ms: 90, downstream_write_ms: 0 })]
    const [headers, old, measured] = usageLogsCsv(rows).split('\r\n').map(line => line.split(','))
    for (const name of ['首字 ms', '首字口径', '输出阶段估算 tok/s']) {
      expect(old[headers.indexOf('"' + name + '"')]).toBe('""')
      expect(measured[headers.indexOf('"' + name + '"')]).toBe('""')
    }
    expect(measured[headers.indexOf('"平均 TPS"')]).toBe('"16"')
    expect(measured[headers.indexOf('"上游首包 ms"')]).toBe('"90"')
    expect(measured[headers.indexOf('"网关写出与刷新累计 ms"')]).toBe('"0"')
  })

  it('uses total duration for output TPS and post-first-token duration for stage TPS', () => {
    expect(usageOutputStageRate(usage())).toBe(20)
    expect(usageOutputStageRate(usage({ first_token_ms: 0, upstream_first_byte_ms: 0 }))).toBe(16)
    expect(usageOutputRate(usage())).toBe(16)
    expect(usageOutputStageRate(usage({ first_token_ms: 4600, output_tokens: 4 }))).toBe(10)
    expect(usageOutputRate(usage({ duration_ms: 0 }))).toBeNull()
    expect(usageOutputStageRate(usage({ output_tokens: 0 }))).toBeNull()
  })

  it('filters short and rounded-equal samples in the table while keeping the detail estimate', () => {
    expect(usageDisplayStageRate(usage({ output_tokens: 20, first_token_ms: 4800 }))).toBe(100)
    expect(usageDisplayStageRate(usage({ output_tokens: 19 }))).toBeNull()
    expect(usageDisplayStageRate(usage({ first_token_ms: 4801 }))).toBeNull()
    const rounded = usage({ first_token_ms: 60_000, duration_ms: 60_300 })
    expect(usageDisplayStageRate(rounded)).toBeNull()
    expect(usageOutputStageRate(rounded)).toBeCloseTo(266.67)
  })

  it.each([null, -1, NaN, 5000, 5001])('shows total TPS even when first-token timing is invalid or unavailable (%s)', firstToken => {
    const row = usage({ first_token_ms: firstToken })
    expect(usageOutputRate(row)).toBe(16)
    expect(usageOutputStageRate(row)).toBeNull()
    expect(formatUsageRate(null)).toBe('—')
  })

  it.each(['per_request', 'image', 'video'])(
    'shows token-derived metrics as unavailable for %s billing',
    billing_mode => {
      const row = usage({ billing_mode })
      expect(usageCacheRate(row)).toBeNull()
      expect(usageOutputStageRate(row)).toBeNull()
      expect(usageOutputRate(row)).toBeNull()
    },
  )

  it('neutralizes spreadsheet formulas after leading whitespace and quotes delimiters', () => {
    expect(escapeUsageCsv('\t =1+1')).toBe('"\'\t =1+1"')
    expect(escapeUsageCsv('a,"b"')).toBe('"a,""b"""')
    const csv = usageLogsCsv([usage({ request_id: '+SUM(A1:A2)' })], true)
    expect(csv.startsWith('\uFEFF"Time","Request ID"')).toBe(true)
    expect(csv).toContain('"\'+SUM(A1:A2)"')
  })

  it('aggregates trend data only into the requested rolling year', () => {
    const months = aggregateUsageMonths([
      { date: '2025-04-02', actual_cost: 1.5, requests: 2, total_tokens: 100 } as any,
      { date: '2024-01-01', actual_cost: 9, requests: 9, total_tokens: 9 } as any,
    ], new Date(2025, 3, 17))
    expect(months).toHaveLength(12)
    expect(months[11]).toMatchObject({ key: '2025-04', cost: 1.5, requests: 2, tokens: 100 })
    expect(months.slice(0, 11).reduce((total, month) => total + month.cost, 0)).toBe(0)
  })
})
