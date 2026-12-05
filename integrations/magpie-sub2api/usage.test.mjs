import assert from "node:assert/strict"
import test from "node:test"
import { usageFromResponse } from "./usage.mjs"

const reset = "2030-01-02T03:00:00+08:00"
const expiry = "2030-02-01T00:00:00+08:00"
const subscription = {
  plan_name: "Synthetic subscription",
  daily_usage_usd: 10,
  daily_limit_usd: 40,
  daily_reset_at: reset,
  weekly_usage_usd: 80,
  weekly_limit_usd: 100,
  weekly_window_start: "2030-01-01T03:00:00+08:00",
  weekly_reset_at: null,
  monthly_usage_usd: 0,
  monthly_limit_usd: null,
  expires_at: expiry,
}
const key = {
  mode: "quota_limited",
  status: "active",
  isValid: true,
  quota: { limit: 25, used: 10 },
  rate_limits: [{ window: "5h", limit: 5, used: 1, reset_at: reset }],
}

test("wallet reports a numeric USD balance, including zero", () => {
  for (const balance of [12.5, 0]) {
    const result = usageFromResponse({ mode: "unrestricted", planName: "Wallet", balance })
    assert.deepEqual(result.windows, [{ name: "Wallet", unit: "USD", balance }])
  }
})

test("subscription uses server resets and leaves the last window without a reset", () => {
  const result = usageFromResponse({ mode: "unrestricted", subscription })
  assert.equal(result.until, expiry)
  assert.deepEqual(result.windows.map(({ name, used, resetsAt }) => [name, used, resetsAt]), [
    ["Subscription daily", 25, reset],
    ["Subscription weekly", 80, undefined],
  ])
})

test("key quota and mixed modes retain independent gating windows", () => {
  const keyOnly = usageFromResponse(key)
  const keyExpiry = "2030-01-03T00:00:00+08:00"
  const mixed = usageFromResponse({ ...key, subscription, expires_at: keyExpiry })
  assert.equal(mixed.until, keyExpiry)
  assert.equal(mixed.plan, subscription.plan_name)
  assert.deepEqual(keyOnly.windows.map(({ name, used, resetsAt }) => [name, used, resetsAt]), [
    ["Key quota", 40, undefined],
    ["Key 5h", 20, reset],
  ])
  assert.deepEqual(mixed.windows.slice(0, 2), keyOnly.windows)
  assert.deepEqual(mixed.windows.slice(2).map(({ used }) => used), [25, 80])
})

test("exhausted quota keeps all windows and reports the key status", () => {
  const result = usageFromResponse({
    ...key, status: "quota_exhausted", isValid: false, quota: { limit: 25, used: 25 }, subscription,
  })
  assert.equal(result.windows[0].used, 100)
  assert.equal(result.windows.length, 4)
  assert.match(result.error, /quota is used up/)
  assert.match(usageFromResponse({ ...key, subscription: null }).error, /No active subscription/)
})
