import { vi } from 'vitest'

// The defaults panel and account dialogs use the shared HTTP client directly.
// Keep the real components mounted, with a fresh response for each read.
export const accountSettingsClient = {
  get: vi.fn(async (path: string) => {
    switch (path) {
      case '/admin/accounts/create-defaults':
        return { data: {
          pool_mode_enabled: false,
          pool_mode_retry_count: 3,
          upstream_billing_probe_enabled: null,
          upstream_billing_rate_sync_enabled: false
        } }
      case '/admin/accounts/model-whitelist-auto-sync/settings':
        return { data: { enabled: false, default_enabled: false, default_interval_hours: 24 } }
      case '/admin/accounts/upstream-billing-probe/settings':
        return { data: { enabled: true, interval_minutes: 30, balance_interval_minutes: 0 } }
      default:
        throw new Error('Unexpected account settings request ' + path)
    }
  }),
  put: vi.fn(async (_path: string, data: unknown) => ({ data })),
  post: vi.fn(async () => ({ data: { affected: 0 } }))
}
