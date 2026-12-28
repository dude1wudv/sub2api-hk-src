import { readdirSync, readFileSync, statSync } from 'node:fs'
import { relative, resolve } from 'node:path'
import { describe, expect, it } from 'vitest'

const stylesheet = readFileSync(resolve(process.cwd(), 'src/styles/atelier/tokens.css'), 'utf8')
const surfaces = readFileSync(resolve(process.cwd(), 'src/styles/atelier/surfaces.css'), 'utf8')
const homeView = readFileSync(resolve(process.cwd(), 'src/views/HomeView.vue'), 'utf8')
const dashboardView = readFileSync(resolve(process.cwd(), 'src/views/user/DashboardView.vue'), 'utf8')
const apiView = readFileSync(resolve(process.cwd(), 'src/views/portal/ApiView.vue'), 'utf8')
const usageView = readFileSync(resolve(process.cwd(), 'src/views/portal/UsageView.vue'), 'utf8')
const usageAnalytics = readFileSync(resolve(process.cwd(), 'src/components/portal/PortalUsageAnalytics.vue'), 'utf8')
const apiModels = readFileSync(resolve(process.cwd(), 'src/components/portal/PortalApiModels.vue'), 'utf8')
const keyForm = readFileSync(resolve(process.cwd(), 'src/components/portal/PortalKeyForm.vue'), 'utf8')
const userTokenRanking = readFileSync(resolve(process.cwd(), 'src/components/admin/usage/UserTokenRanking.vue'), 'utf8')
const userBreakdownSubTable = readFileSync(resolve(process.cwd(), 'src/components/charts/UserBreakdownSubTable.vue'), 'utf8')
const distributionChartLayout = readFileSync(resolve(process.cwd(), 'src/components/charts/DistributionChartLayout.vue'), 'utf8')
const dataTable = readFileSync(resolve(process.cwd(), 'src/components/common/DataTable.vue'), 'utf8')
const portalUsageTable = readFileSync(resolve(process.cwd(), 'src/components/portal/PortalUsageTable.vue'), 'utf8')
const portalUsageErrorTable = readFileSync(resolve(process.cwd(), 'src/components/portal/PortalUsageErrorTable.vue'), 'utf8')
const userTokenRankingSource = readFileSync(resolve(process.cwd(), 'src/components/admin/usage/UserTokenRanking.vue'), 'utf8')
const opsAlertRulesSource = readFileSync(resolve(process.cwd(), 'src/views/admin/ops/components/OpsAlertRulesCard.vue'), 'utf8')
const opsTokenStatsSource = readFileSync(resolve(process.cwd(), 'src/views/admin/ops/components/OpsOpenAITokenStatsCard.vue'), 'utf8')
const opsAlertEventsSource = readFileSync(resolve(process.cwd(), 'src/views/admin/ops/components/OpsAlertEventsCard.vue'), 'utf8')
const mcpViewSource = readFileSync(resolve(process.cwd(), 'src/views/user/MCPView.vue'), 'utf8')
const groupCacheTestSource = readFileSync(resolve(process.cwd(), 'src/views/admin/GroupCacheTestView.vue'), 'utf8')
const teamsViewSource = readFileSync(resolve(process.cwd(), 'src/views/admin/TeamsView.vue'), 'utf8')
const paymentDashboardSource = readFileSync(resolve(process.cwd(), 'src/views/admin/orders/AdminPaymentDashboardView.vue'), 'utf8')
const opsRequestDetailsSource = readFileSync(resolve(process.cwd(), 'src/views/admin/ops/components/OpsRequestDetailsModal.vue'), 'utf8')
const opsSystemLogSource = readFileSync(resolve(process.cwd(), 'src/views/admin/ops/components/OpsSystemLogTable.vue'), 'utf8')
const batchImageGuideSource = readFileSync(resolve(process.cwd(), 'src/views/user/BatchImageGuideView.vue'), 'utf8')
const affiliateViewSource = readFileSync(resolve(process.cwd(), 'src/views/user/AffiliateView.vue'), 'utf8')
const channelStatusV2Source = readFileSync(resolve(process.cwd(), 'src/views/user/ChannelStatusV2View.vue'), 'utf8')
const subscriptionsViewSource = readFileSync(resolve(process.cwd(), 'src/views/portal/SubscriptionsView.vue'), 'utf8')
const accountViewSource = readFileSync(resolve(process.cwd(), 'src/views/portal/AccountView.vue'), 'utf8')
const billingViewSource = readFileSync(resolve(process.cwd(), 'src/views/portal/BillingView.vue'), 'utf8')
const chatModelsViewSource = readFileSync(resolve(process.cwd(), 'src/views/portal/ChatModelsView.vue'), 'utf8')
const userDashboardSource = readFileSync(resolve(process.cwd(), 'src/views/user/DashboardView.vue'), 'utf8')
const adminDashboardSource = readFileSync(resolve(process.cwd(), 'src/views/admin/DashboardView.vue'), 'utf8')
const securityRecordsSource = readFileSync(resolve(process.cwd(), 'src/views/user/SecurityRecordsView.vue'), 'utf8')
const securityPenaltiesSource = readFileSync(resolve(process.cwd(), 'src/views/admin/SecurityPenaltiesView.vue'), 'utf8')
const proxiesViewSource = readFileSync(resolve(process.cwd(), 'src/views/admin/ProxiesView.vue'), 'utf8')
const teamUsagePanelSource = readFileSync(resolve(process.cwd(), 'src/components/portal/teams/TeamUsagePanel.vue'), 'utf8')
const teamLedgerSource = readFileSync(resolve(process.cwd(), 'src/components/portal/teams/TeamLedger.vue'), 'utf8')
const teamRecordsStyles = readFileSync(resolve(process.cwd(), 'src/components/portal/teams/team-records.css'), 'utf8')
const responsiveSource = readFileSync(resolve(process.cwd(), 'src/utils/responsive.ts'), 'utf8')
const monitorFormSource = readFileSync(resolve(process.cwd(), 'src/components/admin/monitor/MonitorFormDialog.vue'), 'utf8')
const monitorAdvancedSource = readFileSync(resolve(process.cwd(), 'src/components/admin/monitor/MonitorAdvancedRequestConfig.vue'), 'utf8')
const monitorTemplateManagerSource = readFileSync(resolve(process.cwd(), 'src/components/admin/monitor/MonitorTemplateManagerDialog.vue'), 'utf8')
const monitorRunResultSource = readFileSync(resolve(process.cwd(), 'src/components/admin/monitor/MonitorRunResultDialog.vue'), 'utf8')
const monitorApplyPickerSource = readFileSync(resolve(process.cwd(), 'src/components/admin/monitor/MonitorTemplateApplyPickerDialog.vue'), 'utf8')
const paymentProviderDialogSource = readFileSync(resolve(process.cwd(), 'src/components/payment/PaymentProviderDialog.vue'), 'utf8')
const affiliateWithdrawSource = readFileSync(resolve(process.cwd(), 'src/views/admin/affiliates/AffiliateOfflineWithdrawDialog.vue'), 'utf8')
const affiliateRecordsSource = readFileSync(resolve(process.cwd(), 'src/views/admin/affiliates/AdminAffiliateRecordsTable.vue'), 'utf8')
const teamWorkspaceSource = readFileSync(resolve(process.cwd(), 'src/views/portal/TeamWorkspaceView.vue'), 'utf8')
function tokens(selector: string): Record<string, string> {
  const block = stylesheet.slice(stylesheet.indexOf(`${selector} {`)).split('}')[0]
  return Object.fromEntries([...block.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map(([, key, value]) => [key, value.trim()]))
}
const light = tokens(':root')
const dark = { ...light, ...tokens(':root.dark') }
function luminance(name: string, palette: Record<string, string>): number {
  const value = palette[name].replace(/var\((--[\w-]+)\)/g, (_, key: string) => palette[key])
  const channels = value.split(/\s+/).map(Number).map(channel => {
    const v = channel / 255
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
  })
  return channels.reduce((sum, channel, index) => sum + channel * [0.2126, 0.7152, 0.0722][index], 0)
}
function contrast(foreground: string, background: string, palette: Record<string, string>): number {
  const a = luminance(foreground, palette)
  const b = luminance(background, palette)
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
}

describe.each([['light', light], ['dark', dark]] as const)('%s semantic text contrast', (_, palette) => {
  it.each(['--canvas', '--surface', '--surface-2', '--surface-elevated'])('keeps normal and supporting text readable on %s', background => {
    for (const foreground of ['--ink', '--ink-2', '--ink-3']) {
      expect(contrast(foreground, background, palette)).toBeGreaterThanOrEqual(4.5)
    }
  })
  it('keeps primary actions and status labels readable', () => {
    expect(contrast('--action-text', '--action-bg', palette)).toBeGreaterThanOrEqual(4.5)
    for (const status of ['ok', 'warn', 'err', 'link']) {
      expect(contrast(`--text-${status}`, `--status-${status}-bg`, palette)).toBeGreaterThanOrEqual(4.5)
    }
  })
})

describe('theme surfaces', () => {
  function hexLuminance(hex: string): number {
    const channels = [0, 2, 4].map(offset => Number.parseInt(hex.slice(offset + 1, offset + 3), 16)).map(channel => {
      const value = channel / 255
      return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4
    })
    return channels.reduce((sum, channel, index) => sum + channel * [0.2126, 0.7152, 0.0722][index], 0)
  }
  function hexContrast(foreground: string, background: string): number {
    const a = hexLuminance(foreground)
    const b = hexLuminance(background)
    return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05)
  }

  it('uses crisp chart tooltip surfaces and keeps both modes readable', () => {
    expect(light['--chart-tooltip-bg']).toBe(light['--atelier-surface'])
    expect(light['--chart-tooltip-text']).toBe(light['--atelier-ink'])
    expect(hexContrast(light['--chart-tooltip-text'], light['--chart-tooltip-bg'])).toBeGreaterThanOrEqual(4.5)
    expect(hexContrast(dark['--chart-tooltip-text'], dark['--chart-tooltip-bg'])).toBeGreaterThanOrEqual(4.5)
  })
})

describe('glass navigation surface', () => {
  it('adds depth through the background layer without dimming navigation text', () => {
    const block = surfaces.slice(surfaces.indexOf('.atelier-nav-surface {'), surfaces.indexOf('.user-mobile-bottom-nav {'))
    expect(block).toContain('background-color: rgb(var(--atelier-glass-tint) / 0.84)')
    expect(block).toContain('radial-gradient(circle at 12% -20%, var(--atelier-ambient-lime), transparent 20rem)')
    expect(block).toContain('background-clip: padding-box')
    expect(block).toContain('box-shadow: inset 0 1px 0 var(--atelier-glass-highlight)')
    expect(block).not.toContain('opacity:')
    expect(surfaces).toContain('.user-sidebar.atelier-nav-surface')
    expect(surfaces).toContain('radial-gradient(circle at 18% 72%, var(--atelier-ambient-sun), transparent 28rem)')
  })

  it('keeps the supported glass fill translucent and gives the sidebar a quieter tint', () => {
    const block = surfaces.slice(surfaces.indexOf('@supports (backdrop-filter: blur(12px))'), surfaces.indexOf('@media (prefers-reduced-transparency: reduce)'))
    expect(block).toContain('background-color: rgb(var(--atelier-glass-tint) / 0.68)')
    expect(block).toContain('backdrop-filter: blur(18px) saturate(120%)')
    expect(block).toContain('background-color: rgb(var(--atelier-glass-tint) / 0.64)')
  })

  it('removes decorative glass effects for reduced transparency and high contrast', () => {
    const block = surfaces.slice(surfaces.indexOf('@media (prefers-reduced-transparency: reduce)'), surfaces.indexOf('/* Restrained Dot-Matrix Motif */'))
    expect(block).toContain('background-image: none')
    expect(block).toContain('backdrop-filter: none')
  })
})

describe('solid glass content surfaces', () => {
  it('uses an edge highlight while keeping content surfaces opaque', () => {
    const block = surfaces.slice(surfaces.indexOf('.atelier-surface {'), surfaces.indexOf('.atelier-surface-subtle {'))
    expect(block).toContain('background-color: var(--atelier-surface)')
    expect(block).toContain('inset 0 1px 0 var(--atelier-surface-highlight)')
    expect(block).not.toContain('background-color: rgb(')
  })
})

describe('home responsive content', () => {
  it('keeps the preview card within the viewport and wraps model choices on narrow screens', () => {
    expect(homeView).toContain('home-preview-card mx-auto mt-10 min-w-0')
    expect(homeView).toContain('home-preview-models atelier-segmented min-w-0 max-w-full flex-wrap')
    expect(homeView).toContain('max-w-3xl break-words text-3xl')
  })
})

describe('dashboard model density', () => {
  it('keeps model metadata in one responsive row instead of using a magic offset', () => {
    expect(dashboardView).toContain('<div class="model-row-meta">')
    expect(dashboardView).toContain('grid-template-columns: auto minmax(0, 1fr) auto;')
    expect(dashboardView).not.toContain('margin-left: 68px')
  })

  it('lets the dashboard respond to its content width instead of the viewport alone', () => {
    expect(dashboardView).toContain('container: dashboard / inline-size;')
    expect(dashboardView).toContain('@container dashboard (max-width: 840px)')
    expect(dashboardView).not.toContain('@media (max-width: 1023px)')
  })
})

describe('mobile key filters', () => {
  it('gives the search field a full row while keeping filter actions visible', () => {
    expect(apiView).toContain('desk-toolbar portal-api-filter-bar')
    expect(apiView).toContain('grid-template-columns: minmax(0, 1fr) auto;')
    expect(apiView).toContain('grid-column: 1 / -1;')
    expect(apiView).toContain('margin-inline-start: 0;')
  })
})

describe('mobile top bar priority', () => {
  it('keeps the page title readable when the compact search trigger is shown', () => {
    expect(surfaces).toContain('@media (max-width: 479px)')
    expect(surfaces).toContain('.user-portal .user-topbar > :first-child')
    expect(surfaces).toContain('flex: 1 1 auto;')
    expect(surfaces).toContain('.user-portal .user-topbar .workspace-command-trigger > span')
    expect(surfaces).toContain('display: none;')
  })
})

describe('dashboard technical text', () => {
  it('keeps the Base URL on one readable scrollable line on narrow cards', () => {
    expect(dashboardView).toContain('.quick-connect code {')
    expect(dashboardView).toContain('overflow-x: auto;')
    expect(dashboardView).toContain('white-space: nowrap;')
    expect(dashboardView).toContain('overflow-wrap: normal;')
  })
})

describe('mobile usage controls', () => {
  it('keeps the first-row controls tappable and moves range metadata below them', () => {
    expect(usageAnalytics).toContain('@container (max-width: 42rem)')
    expect(usageAnalytics).toContain('grid-template-columns: minmax(0, 1fr) auto auto;')
    expect(usageAnalytics).toContain('min-height: 44px;')
    expect(usageAnalytics).toContain(".analysis-tools > :is(.scope, .period, .text-xs)")
    expect(usageAnalytics).toContain('grid-column: 1 / -1;')
    expect(usageView).toContain('class="usage-filter-trigger"')
    expect(usageView).toContain('.usage-page .desk-toolbar .atelier-btn.usage-filter-trigger { min-height: 44px !important; }')
  })
})

describe('glass metadata legibility', () => {
  it('keeps filter counts on the semantic foreground instead of blending them with opacity', () => {
    expect(apiModels).toContain('font-mono text-[11px] text-current')
    expect(keyForm).toContain('font-mono text-[11px] text-current')
    expect(apiModels).not.toContain('font-mono text-[11px] opacity-75')
    expect(keyForm).not.toContain('font-mono text-[11px] opacity-75')
  })
})

describe('model identity visibility', () => {
  it('wraps long model IDs in mobile cards and keeps the desktop trigger discoverable', () => {
    expect(apiModels).toContain('class="min-w-0 flex-1 leading-5 [overflow-wrap:anywhere]"')
    expect(apiModels).toContain(':title="model.name"')
  })
})

describe('mobile record presentation', () => {
  it('restores shared card structure for responsive records and keeps ranking content grouped', () => {
    expect(surfaces).toContain('.mobile-records {')
    expect(surfaces).toContain('.mobile-record-field {')
    expect(surfaces).toContain('grid-template-columns: minmax(5.5rem, 34%) minmax(0, 1fr);')
    expect(userTokenRanking).toContain('token-ranking-record-head')
    expect(userTokenRanking).toContain('token-ranking-metrics')
    expect(userTokenRanking).toContain('rankingMetricColumns')
    expect(userTokenRanking).toContain('token-ranking-table')
    expect(userTokenRanking).toContain('var(--atelier-accent-soft)')
    expect(userBreakdownSubTable).toContain('breakdown-cards')
    expect(userBreakdownSubTable).toContain('breakdown-metrics')
    expect(userBreakdownSubTable).toContain('MOBILE_CONTENT_QUERY')
    expect(distributionChartLayout).toContain('.distribution-stat-table')
    expect(distributionChartLayout).toContain('content: attr(data-label)')
    expect(distributionChartLayout).toContain('var(--atelier-shadow-xs)')
  })
})

describe('shared mobile table hierarchy', () => {
  it('gives generic records an identity row, labelled metric rows and a selection-safe header', () => {
    expect(dataTable).toContain("'table-record-field-primary': column.key === mobilePrimaryColumnKey")
    expect(dataTable).toContain("'table-record-field-selection': column.key === 'select'")
    expect(dataTable).toContain('class="table-record-field-selection flex justify-end"')
    expect(dataTable).toContain("find((column) => column.key !== 'select')")
    expect(dataTable).toContain('.table-record-fields > [data-field] {')
    expect(dataTable).toContain('grid-template-columns: minmax(5.5rem, 34%) minmax(0, 1fr);')
    expect(dataTable).toContain('box-shadow: inset 0 1px 0 var(--atelier-surface-highlight), var(--atelier-shadow-xs);')
    expect(dataTable).toContain('.table-record-skeleton,')
    expect(dataTable).toContain('.table-record-empty {')
  })

  it('does not flatten admin usage cards after the shared table is mounted', () => {
    expect(readFileSync(resolve(process.cwd(), 'src/components/admin/usage/UsageTable.vue'), 'utf8')).toContain('border-radius: var(--radius-card)')
    expect(readFileSync(resolve(process.cwd(), 'src/components/admin/usage/UsageTable.vue'), 'utf8')).toContain('box-shadow: inset 0 1px 0 var(--atelier-surface-highlight), var(--atelier-shadow-xs)')
  })

  it('wraps long ranking identities before they can collide with the cost column', () => {
    expect(userTokenRankingSource).toContain('.token-ranking-user > .break-words {')
    expect(userTokenRankingSource).toContain('min-width: 0;')
    expect(userTokenRankingSource).toContain('overflow-wrap: anywhere;')
    expect(userTokenRankingSource).toContain('word-break: break-word;')
  })

  it('keeps portal usage and error records as separated surfaces on narrow screens', () => {
    for (const source of [portalUsageTable, portalUsageErrorTable]) {
      expect(source).toContain('padding:12px')
      expect(source).toContain('border: 1px solid var(--atelier-border)')
      expect(source).toContain('background: var(--atelier-surface)')
      expect(source).toContain('box-shadow: inset 0 1px 0 var(--atelier-surface-highlight), var(--atelier-shadow-xs)')
    }
  })

  it('keeps adjacent operations records as cards with touch-safe actions', () => {
    expect(opsAlertRulesSource).toContain('grid gap-3 bg-[var(--atelier-subtle)] p-3')
    expect(opsAlertRulesSource).toContain('class="atelier-surface space-y-2 p-4"')
    expect(opsAlertRulesSource).toContain('btn btn-sm btn-secondary min-h-11')
    expect(opsTokenStatsSource).toContain('grid gap-3 bg-[var(--atelier-subtle)] p-3')
    expect(opsTokenStatsSource).toContain('class="atelier-surface space-y-2.5 p-3.5"')
    expect(opsTokenStatsSource).toContain('grid-cols-[minmax(0,1fr)_auto]')
  })

  it('keeps clickable alert events as distinct, keyboard-visible cards', () => {
    expect(opsAlertEventsSource).toContain('grid gap-3 bg-[var(--atelier-subtle)] p-3')
    expect(opsAlertEventsSource).toContain('class="atelier-surface cursor-pointer space-y-2 border-l-4')
    expect(opsAlertEventsSource).toContain('focus-visible:ring-2 focus-visible:ring-primary-500/50')
    expect(opsAlertEventsSource).toContain(':aria-label="row.title || \'-\'"')
  })

  it('keeps MCP grants visually grouped on narrow screens', () => {
    expect(mcpViewSource).toContain('grid gap-3 md:block md:divide-y')
    expect(mcpViewSource).toContain('class="atelier-surface flex flex-col items-stretch gap-3 p-4')
    expect(mcpViewSource).toContain('md:bg-transparent md:p-4 md:shadow-none')
  })

  it('keeps cache history items readable when their metadata wraps', () => {
    expect(groupCacheTestSource).toContain('grid gap-3 md:block md:divide-y')
    expect(groupCacheTestSource).toContain('class="atelier-surface md:rounded-none md:border-0')
    expect(groupCacheTestSource).toContain('flex w-full flex-col items-stretch gap-2')
    expect(groupCacheTestSource).toContain('min-w-0 break-all font-mono')
  })

  it('keeps team members grouped with their row action', () => {
    expect(teamsViewSource).toContain('grid gap-3 md:block md:divide-y')
    expect(teamsViewSource).toContain('class="atelier-surface flex flex-col items-stretch gap-3 p-4 text-sm')
    expect(teamsViewSource).toContain('class="shrink-0 sm:ml-auto"')
  })

  it('uses token-driven surfaces to separate payment dashboard records', () => {
    expect(paymentDashboardSource).toContain('grid gap-2 sm:block sm:divide-y')
    expect(paymentDashboardSource).toContain('class="atelier-surface-subtle flex flex-wrap items-center justify-between gap-2 p-3')
    expect(paymentDashboardSource).toContain('class="atelier-surface-subtle flex items-start justify-between gap-3 p-2.5')
  })

  it('keeps operational detail and log records separated on narrow screens', () => {
    for (const source of [opsRequestDetailsSource, opsSystemLogSource]) {
      expect(source).toContain('grid gap-3 bg-[var(--atelier-subtle)] p-3')
      expect(source).toContain('atelier-surface')
    }
    expect(opsRequestDetailsSource).toContain('class="atelier-surface space-y-2 p-4"')
    expect(opsSystemLogSource).toContain('class="atelier-surface space-y-1.5 p-3.5"')
  })

  it('keeps batch prompts readable and gives each destructive action context', () => {
    expect(batchImageGuideSource).toContain('class="grid gap-2"')
    expect(batchImageGuideSource).toContain('class="atelier-surface-subtle space-y-2 p-3')
    expect(batchImageGuideSource).toContain('line-clamp-3 break-words')
    expect(batchImageGuideSource).toContain(':aria-label="`${t(\'common.delete\')}: ${row.custom_id}`"')
  })
  it('keeps affiliate invitee cards as readable surfaces on narrow screens', () => {
    expect(affiliateViewSource).toContain('class="atelier-surface min-w-0 space-y-2 p-3.5 text-xs"')
    expect(affiliateViewSource).toContain('min-w-0 break-words text-right font-medium')
    expect(affiliateViewSource).toContain('min-w-0 break-words text-right text-[var(--atelier-ink-secondary)]')
  })

  it('keeps channel model identity visible inside the mobile record surface', () => {
    expect(channelStatusV2Source).toContain('class="atelier-surface min-w-0 cursor-pointer space-y-2 p-3.5')
    expect(channelStatusV2Source).toContain('<dd class="min-w-0 text-right">')
    expect(channelStatusV2Source).toContain('class="block break-words font-mono font-semibold')
  })

  it('keeps channel user cards grouped and wraps long identities', () => {
    expect(channelStatusV2Source).toContain('class="atelier-surface min-w-0 space-y-2 p-3.5 text-xs"')
    expect(channelStatusV2Source).toContain('min-w-0 break-words text-right font-semibold')
  })

  it('keeps channel detail tables keyboard-scrollable when a tablet shows the wide view', () => {
    expect(channelStatusV2Source).toContain('class="monitor-table-scroll min-w-0 overflow-x-auto"')
    expect(channelStatusV2Source).toContain('tabindex="0"\n            role="region"')
    expect(channelStatusV2Source).toContain('.monitor-table-scroll {\n  overscroll-behavior-inline: contain;')
    expect(channelStatusV2Source).toContain('.monitor-table-scroll:focus-visible')
  })

  it('keeps subscription history records separated on narrow screens', () => {
    expect(subscriptionsViewSource).toContain('class="atelier-surface-subtle min-w-0 space-y-2 p-3.5 text-[13px]"')
    expect(subscriptionsViewSource).toContain('min-w-0 break-words text-right font-medium')
  })

  it('keeps account setting rows readable when actions share a narrow line', () => {
    expect(accountViewSource).toContain('class="flex min-w-0 flex-wrap items-center justify-between gap-4 py-4"')
    expect(accountViewSource).toContain('class="min-w-0 flex items-center gap-3.5"')
    expect(accountViewSource).toContain('class="block break-words text-xs text-[var(--atelier-ink-muted)]"')
    expect(accountViewSource).toContain('class="shrink-0" variant="secondary"')
  })

  it('keeps active billing subscriptions as separated records', () => {
    expect(billingViewSource).toContain('class="mt-3 grid gap-2 border-t border-[var(--atelier-border)] pt-3"')
    expect(billingViewSource).toContain('class="atelier-surface-subtle flex min-w-0 flex-wrap')
    expect(billingViewSource).toContain('min-w-0 break-words font-medium')
  })

  it('keeps model catalog items as grouped cards with contextual actions', () => {
    expect(chatModelsViewSource).toContain('class="grid gap-2"')
    expect(chatModelsViewSource).toContain('class="atelier-surface flex min-w-0 flex-col gap-3 p-4')
    expect(chatModelsViewSource).toContain('class="block break-words text-sm font-semibold')
    expect(chatModelsViewSource).toContain(':aria-label="`${editingId ? text(\'绑定\', \'Bind\')')
  })
  it('keeps recent usage records grouped on narrow dashboards', () => {
    expect(userDashboardSource).toContain('grid gap-2 md:block md:divide-y')
    expect(userDashboardSource).toContain('class="atelier-surface-subtle md:rounded-none md:border-0')
    expect(userDashboardSource).toContain('flex min-w-0 items-center justify-between gap-3 p-3')
    expect(userDashboardSource).toContain('break-words text-sm font-medium')
  })

  it('keeps announcement headline and expanded content in one readable item', () => {
    expect(userDashboardSource).toContain('class="atelier-surface-subtle md:rounded-none md:border-0')
    expect(userDashboardSource).toContain('class="block w-full min-w-0 p-3 text-left')
    expect(userDashboardSource).toContain('class="min-w-0 break-words text-sm text-[var(--atelier-ink)] sm:truncate"')
  })

  it('keeps upstream balance entries separated without losing desktop density', () => {
    expect(adminDashboardSource).toContain('grid max-h-44 gap-2 overflow-y-auto')
    expect(adminDashboardSource).toContain('class="atelier-surface-subtle flex min-w-0 items-center')
    expect(adminDashboardSource).toContain('break-words font-medium lg:truncate')
  })

  it('keeps model usage drill-down rows visually grouped and labelled', () => {
    expect(adminDashboardSource).toContain('class="mt-2.5 grid max-h-56 gap-1.5 overflow-y-auto"')
    expect(adminDashboardSource).toContain('class="atelier-surface-subtle"')
    expect(adminDashboardSource).toContain(':aria-label="`${zh ? \'查看模型用量\' : \'View model usage\'}: ${model.model}`"')
    expect(adminDashboardSource).toContain('break-words font-mono sm:truncate')
  })

  it('keeps security events readable as mobile records and desktop table rows', () => {
    expect(securityRecordsSource).toContain('class="atelier-surface p-5"')
    expect(securityRecordsSource).toContain('class="grid gap-3 md:hidden"')
    expect(securityRecordsSource).toContain('class="atelier-surface-subtle min-w-0 space-y-2 p-3.5 text-xs"')
    expect(securityRecordsSource).toContain('class="hidden overflow-x-auto md:block"')
    expect(securityRecordsSource).toContain('class="atelier-table min-w-[640px] text-left text-sm"')
  })

  it('keeps admin penalty events grouped on mobile and comparable on desktop', () => {
    expect(securityPenaltiesSource).toContain('class="atelier-surface space-y-4 p-6"')
    expect(securityPenaltiesSource).toContain('class="grid gap-3 md:hidden"')
    expect(securityPenaltiesSource).toContain('class="atelier-surface-subtle min-w-0 space-y-2 p-3.5 text-xs"')
    expect(securityPenaltiesSource).toContain('class="hidden overflow-x-auto md:block"')
    expect(securityPenaltiesSource).toContain('class="atelier-table min-w-[760px] text-left text-sm"')
  })

  it('keeps proxy quality records as readable glass surfaces', () => {
    expect(proxiesViewSource).toContain('class="atelier-surface-subtle min-w-0 p-3 sm:p-4"')
    expect(proxiesViewSource).toContain('class="mobile-record-field"><dt>{{ t(\'admin.proxies.qualityTableTarget\') }}</dt><dd class="break-words"')
    expect(proxiesViewSource).toContain('class="mobile-record-field"><dt>{{ t(\'admin.proxies.qualityTableMessage\') }}</dt><dd class="break-words"')
  })

  it('keeps team usage breakdown and activity records grouped on mobile', () => {
    expect(teamUsagePanelSource).toContain('class="grid gap-3 md:hidden"')
    expect(teamUsagePanelSource).toContain('class="atelier-surface-subtle min-w-0 space-y-3 p-3.5"')
    expect(teamUsagePanelSource).toContain('class="hidden overflow-x-auto md:block"')
    expect(teamUsagePanelSource).toContain('const sortedMembers = computed')
    expect(teamUsagePanelSource).toContain('class="break-words font-medium"')
  })

  it('keeps wallet ledger identity and balance readable on mobile', () => {
    expect(teamLedgerSource).toContain('class="grid gap-3 md:hidden"')
    expect(teamLedgerSource).toContain('class="ledger-card min-w-0"')
    expect(teamLedgerSource).toContain('class="ledger-card-details"')
    expect(teamLedgerSource).toContain('class="hidden overflow-x-auto md:block"')
    expect(teamLedgerSource).toContain("t('teams.billing.columns.balanceAfter')")
  })

  it('keeps error records visually grouped and sortable by keyboard', () => {
    expect(portalUsageErrorTable).toContain(':aria-label="`${usageColumnLabel(column.key, !zh)} ${copy(\'排序\', \'Sort\')}`"')
    expect(portalUsageErrorTable).toContain('type="button" class="error-sort"')
    expect(portalUsageErrorTable).toContain('background: var(--atelier-err-bg)')
    expect(portalUsageErrorTable).toContain('type="button" class="error-detail"')
  })

  it('uses icon and text status chips in team member and key records', () => {
    expect(teamRecordsStyles).toContain('.team-status {')
    expect(teamRecordsStyles).toContain('.team-status-active {')
    expect(teamRecordsStyles).toContain('.team-status-warning {')
    expect(teamRecordsStyles).toContain('.team-status-muted {')
    expect(teamRecordsStyles).toContain('white-space: nowrap;')
  })

  it('treats tablet-width workspaces as compact content layouts', () => {
    expect(responsiveSource).toContain("export const MOBILE_CONTENT_QUERY = '(max-width: 1023px)'")
    expect(responsiveSource).toContain('Width is the primary signal')
  })

  it('lets monitor endpoint and key controls stack before they become cramped', () => {
    expect(monitorFormSource).toContain('class="flex flex-col gap-2 sm:flex-row"')
    expect(monitorFormSource).toContain('class="input min-w-0 flex-1"')
    expect(monitorFormSource).toContain('self-start whitespace-nowrap sm:self-auto')
  })

  it('lets advanced monitor headers and body modes collapse on narrow dialogs', () => {
    expect(monitorAdvancedSource).toContain('sm:grid-cols-[minmax(0,13rem)_minmax(0,1fr)_auto]')
    expect(monitorAdvancedSource).toContain('class="input min-w-0 w-full font-mono text-xs"')
    expect(monitorAdvancedSource).toContain('class="grid gap-2 sm:grid-cols-3 sm:gap-3"')
  })

  it('lets monitor template titles and action groups wrap without losing hierarchy', () => {
    expect(monitorTemplateManagerSource).toContain('class="flex min-w-0 flex-col gap-3 sm:flex-row sm:items-start sm:justify-between"')
    expect(monitorTemplateManagerSource).toContain('class="min-w-0 break-words font-medium')
    expect(monitorTemplateManagerSource).toContain('class="flex w-full flex-wrap gap-2 sm:w-auto sm:flex-shrink-0"')
    expect(monitorTemplateManagerSource).toContain('type="button" class="btn btn-secondary btn-sm flex-1 sm:flex-none"')
  })

  it('keeps monitor result text and status metadata independent on narrow dialogs', () => {
    expect(monitorRunResultSource).toContain('class="flex min-w-0 flex-col gap-3')
    expect(monitorRunResultSource).toContain('class="min-w-0 flex-1"')
    expect(monitorRunResultSource).toContain('class="flex shrink-0 flex-wrap items-center gap-2"')
    expect(monitorRunResultSource).toContain('block break-words')
  })

  it('keeps template picker names readable while preserving a usable checkbox target', () => {
    expect(monitorApplyPickerSource).toContain('grid-cols-[auto_minmax(0,1fr)]')
    expect(monitorApplyPickerSource).toContain('class="min-w-0 break-words font-medium')
    expect(monitorApplyPickerSource).toContain(':aria-label="m.name"')
    expect(monitorApplyPickerSource).toContain('class="col-start-2 justify-self-start rounded')
  })

  it('lets payment provider custom methods and limits reflow before inputs become narrow', () => {
    expect(paymentProviderDialogSource).toContain('sm:grid-cols-2 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_auto]')
    expect(paymentProviderDialogSource).toContain('class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3"')
    expect(paymentProviderDialogSource).toContain('class="input mt-0.5 min-w-0"')
    expect(paymentProviderDialogSource).toContain('col-span-full justify-self-start')
  })

  it('keeps affiliate withdrawal amount input usable beside the fill-all action', () => {
    expect(affiliateWithdrawSource).toContain('class="flex flex-col gap-2 sm:flex-row"')
    expect(affiliateWithdrawSource).toContain('class="input min-w-0 flex-1"')
    expect(affiliateWithdrawSource).toContain('self-start sm:self-auto')
  })

  it('keeps affiliate identity fields readable instead of truncating them', () => {
    expect(affiliateRecordsSource).toContain('w-full max-w-56 break-words text-left')
    expect(affiliateRecordsSource).toContain('w-full max-w-56 break-words text-sm text-gray-500')
    expect(affiliateRecordsSource).not.toContain('max-w-56 truncate')
    expect(affiliateRecordsSource).toContain('title: cellProps.email || \'-\'')
  })

  it('keeps payment ranking rows readable when an email wraps', () => {
    expect(paymentDashboardSource).toContain('flex items-start justify-between gap-3')
    expect(paymentDashboardSource).toContain('min-w-0 break-words text-sm leading-relaxed')
    expect(paymentDashboardSource).toContain('shrink-0 text-right font-mono text-sm font-medium')
    expect(paymentDashboardSource).not.toContain('class="truncate text-sm text-[var(--atelier-ink)]"')
  })

  it('keeps team workspace tabs on one scrollable line', () => {
    expect(teamWorkspaceSource).toContain('.workspace-tabs :deep(.atelier-tabs-list) {\n  flex-wrap: nowrap;')
    expect(teamWorkspaceSource).toContain('max-width: 100%;')
    expect(teamWorkspaceSource).not.toContain('flex-wrap: wrap;\n  gap: 0 24px;')
  })
})

describe('light mode surfaces', () => {
  const solidDarkBackground = /(?:[\w-]+:)*!?(?:bg-(?:gray|dark)-(?:700|800|900|950)|bg-black)(?![\w/-])/g
  const allowedVideoSurface = 'components/admin/account/AccountTestModal.vue'

  function vueFiles(dir: string): string[] {
    return readdirSync(dir).flatMap(name => {
      const full = resolve(dir, name)
      return statSync(full).isDirectory() ? vueFiles(full) : name.endsWith('.vue') ? [full] : []
    })
  }

  it('does not use a solid dark background without a dark-mode prefix', () => {
    const root = resolve(process.cwd(), 'src')
    const violations: string[] = []
    for (const file of vueFiles(root)) {
      const rel = relative(root, file).replace(/\\/g, '/')
      readFileSync(file, 'utf8').split('\n').forEach((line, index) => {
        for (const match of line.matchAll(solidDarkBackground)) {
          if (match[0].includes('dark:')) continue
          if (rel === allowedVideoSurface && match[0] === 'bg-black' && line.includes('border-gray-200 bg-black')) continue
          violations.push(`${rel}:${index + 1} ${match[0]}`)
        }
      })
    }
    expect(violations).toEqual([])
  })
})
