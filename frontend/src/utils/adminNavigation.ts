import type Icon from '@/components/icons/Icon.vue'
import { isBranchSite } from '@/hk/branchSite'
import type { RegisteredFeatureFlag } from '@/utils/featureFlags'

export type AdminIcon = InstanceType<typeof Icon>['$props']['name']
export interface AdminNavEntry {
  path: string
  key: string
  icon: AdminIcon
  standardOnly?: boolean
  simpleOnly?: boolean
  flag?: RegisteredFeatureFlag | 'ops' | 'adminPayment' | 'supportTickets'
}
export interface AdminNavGroup {
  id: string
  zh: string
  en: string
  items: AdminNavEntry[]
}

// Keep feature/simple-mode predicates identical to the established administration menu.
export const adminNavigation: AdminNavGroup[] = [
  { id: 'overview', zh: '运营概览', en: 'Overview', items: [
    { path: '/admin/dashboard', key: 'nav.dashboard', icon: 'chart' }
  ] },
  { id: 'resources', zh: '上游与渠道', en: 'Upstreams & channels', items: [
    { path: '/admin/accounts', key: 'nav.accounts', icon: 'server' },
    { path: '/admin/groups', key: 'nav.groups', icon: 'grid' },
    ...(isBranchSite ? [] : [{ path: '/admin/charity', key: 'nav.charityPool', icon: 'gift' } as const]),
    { path: '/admin/channels/pricing', key: 'nav.channelPricing', icon: 'dollar', standardOnly: true },
    { path: '/admin/proxies', key: 'nav.proxies', icon: 'globe' }
  ] },
  { id: 'billing', zh: '用户与计费', en: 'Users & billing', items: [
    { path: '/admin/users', key: 'nav.users', icon: 'users', standardOnly: true },
    { path: '/admin/subscriptions', key: 'nav.subscriptions', icon: 'creditCard', standardOnly: true, flag: 'subscription' },
    { path: '/admin/redeem', key: 'nav.redeemCodes', icon: 'gift', standardOnly: true },
    { path: '/admin/promo-codes', key: 'nav.promoCodes', icon: 'gift', standardOnly: true },
    { path: '/admin/orders/dashboard', key: 'nav.paymentDashboard', icon: 'chart', standardOnly: true, flag: 'adminPayment' },
    { path: '/admin/orders', key: 'nav.orderManagement', icon: 'document', standardOnly: true, flag: 'adminPayment' },
    { path: '/admin/orders/plans', key: 'nav.paymentPlans', icon: 'cube', standardOnly: true, flag: 'adminPayment' },
    { path: '/admin/affiliates/invites', key: 'nav.affiliateInviteRecords', icon: 'userPlus', standardOnly: true, flag: 'affiliate' },
    { path: '/admin/affiliates/rebates', key: 'nav.affiliateRebateRecords', icon: 'dollar', standardOnly: true, flag: 'affiliate' },
    { path: '/admin/affiliates/transfers', key: 'nav.affiliateTransferRecords', icon: 'swap', standardOnly: true, flag: 'affiliate' }
  ] },
  { id: 'security', zh: '监控与诊断', en: 'Monitoring & diagnostics', items: [
    { path: '/admin/diagnostics', key: 'nav.diagnostics', icon: 'chart', flag: 'ops' },
    { path: '/admin/ops', key: 'nav.ops', icon: 'bolt', flag: 'ops' },
    { path: '/admin/channels/monitor', key: 'nav.channelMonitor', icon: 'bolt', flag: 'channelMonitor' },
    { path: '/available-channels', key: 'nav.availableChannels', icon: 'server', simpleOnly: true, flag: 'availableChannels' },
    { path: '/monitor', key: 'nav.channelStatus', icon: 'bolt', simpleOnly: true, flag: 'channelMonitor' },
    { path: '/admin/group-cache-tests', key: 'nav.groupCacheTests', icon: 'bolt' },
    { path: '/admin/risk-control', key: 'nav.contentModeration', icon: 'shield', flag: 'riskControl' },
    { path: '/admin/prompt-audit', key: 'nav.promptAudit', icon: 'document', flag: 'riskControl' },
    { path: '/admin/security-penalties', key: 'nav.securityPenalties', icon: 'shield', flag: 'riskControl' },
    { path: '/admin/traffic', key: 'nav.traffic', icon: 'chart' },
    { path: '/admin/usage', key: 'nav.usage', icon: 'chartBar' },
    { path: '/admin/audit-logs', key: 'nav.auditLogs', icon: 'clipboard', standardOnly: true }
  ] },
  { id: 'system', zh: '支持与系统', en: 'Support & system', items: [
    { path: '/admin/tickets', key: 'nav.tickets', icon: 'chat', flag: 'supportTickets' },
    { path: '/admin/announcements', key: 'nav.announcements', icon: 'bell' },
    { path: '/admin/plugins', key: 'nav.plugins', icon: 'cube', flag: 'pluginManagement' },
    { path: '/admin/settings', key: 'nav.settings', icon: 'cog' }
  ] }
]

export function visibleAdminNavigation(simpleMode: boolean, enabled: (flag: NonNullable<AdminNavEntry['flag']>) => boolean) {
  return adminNavigation.map(group => ({ ...group, items: group.items.filter(item =>
    (simpleMode ? !item.standardOnly : !item.simpleOnly) && (!item.flag || enabled(item.flag))
  ) })).filter(group => group.items.length > 0)
}
