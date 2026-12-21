import { describe, expect, it } from 'vitest'
import { adminNavigation, visibleAdminNavigation } from '../adminNavigation'

describe('admin navigation preservation', () => {
  it('preserves built-in routes and adds cache tests, traffic, and charity pool without duplicates', () => {
    const paths = adminNavigation.flatMap(group => group.items.map(item => item.path))
    expect(paths).toContain('/admin/diagnostics')
    expect(paths).toContain('/admin/charity')
    expect(paths).toContain('/admin/group-cache-tests')
    expect(paths).toContain('/admin/traffic')
    expect(new Set(paths).size).toBe(paths.length)
    expect(paths).toContain('/admin/orders')
    expect(paths).toContain('/admin/prompt-audit')
    expect(paths).toContain('/admin/security-penalties')
    expect(paths).not.toContain('/admin/model-comparison')
  })
  it('retains the existing simple-mode exclusions', () => {
    const paths = visibleAdminNavigation(true, () => true).flatMap(group => group.items.map(item => item.path))
    expect(paths).toContain('/admin/accounts')
    expect(paths).toContain('/admin/groups')
    expect(paths).toContain('/admin/usage')
    expect(paths).not.toContain('/admin/users')
    expect(paths).not.toContain('/admin/orders/plans')
    expect(paths).not.toContain('/admin/channels/pricing')
    const channels = ['/admin/channels/monitor', '/available-channels', '/monitor']
    expect(paths).toEqual(expect.arrayContaining(channels))
    const hidden = visibleAdminNavigation(true, flag => !['availableChannels', 'channelMonitor'].includes(flag))
    expect(hidden.flatMap(g => g.items).some(i => channels.includes(i.path))).toBe(false)
  })
  it('applies parent-equivalent flags to every child route', () => {
    const paths = visibleAdminNavigation(false, flag => !['riskControl', 'adminPayment', 'ops', 'supportTickets'].includes(flag)).flatMap(g => g.items.map(i => i.path))
    expect(paths.some(path => path.startsWith('/admin/orders'))).toBe(false)
    expect(paths).not.toContain('/admin/prompt-audit')
    expect(paths).not.toContain('/admin/security-penalties')
    expect(paths).not.toContain('/admin/risk-control')
    expect(paths).not.toContain('/admin/ops')
    expect(paths).not.toContain('/admin/diagnostics')
    expect(paths).not.toContain('/admin/tickets')
    expect(paths).toContain('/admin/usage')
  })
})
