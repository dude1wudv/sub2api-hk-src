const hour = 3600
const day = 24 * hour
const keySpans = { "5h": 5 * hour, "1d": day, "7d": 7 * day }
const subscriptionSpans = { daily: day, weekly: 7 * day, monthly: 30 * day }

const date = (value) => typeof value === "string" && Number.isFinite(Date.parse(value)) ? value : undefined
const dollars = (value) => `$${value.toFixed(2)}`

function addWindow(windows, name, amount, limit, span, resetAt) {
  if (!Number.isFinite(limit) || limit <= 0 || !Number.isFinite(amount) || amount < 0) return
  windows.push({
    name,
    used: 100 * amount / limit,
    amount,
    limit,
    unit: "USD",
    display: `${dollars(amount)} / ${dollars(limit)}`,
    span,
    resetsAt: date(resetAt),
  })
}

export function usageFromResponse(usage, now = Date.now()) {
  if (usage?.mode !== "quota_limited" && usage?.mode !== "unrestricted") {
    return { error: "Unrecognized Sub2API HK usage response" }
  }
  const subscription = usage.subscription
  const keyLimited = usage.mode === "quota_limited"
  const plan = subscription?.plan_name || usage.planName
  const result = { plan: plan || (keyLimited ? "API key limits" : undefined), windows: [] }

  if (keyLimited) {
    addWindow(result.windows, "Key quota", usage.quota?.used, usage.quota?.limit)
    for (const rate of Array.isArray(usage.rate_limits) ? usage.rate_limits : []) {
      if (!rate || !Object.hasOwn(keySpans, rate.window)) continue
      addWindow(result.windows, `Key ${rate.window}`, rate.used, rate.limit, keySpans[rate.window], rate.reset_at)
    }
  }
  if (subscription) {
    for (const [period, span] of Object.entries(subscriptionSpans)) {
      addWindow(result.windows, `Subscription ${period}`, subscription[`${period}_usage_usd`],
        subscription[`${period}_limit_usd`], span, subscription[`${period}_reset_at`])
    }
    if (!keyLimited && !result.windows.length && (subscription.remaining ?? usage.remaining) === -1) {
      result.balance = "Unlimited"
    }
  }
  if (Number.isFinite(usage.balance)) {
    result.windows.push({ name: "Wallet", balance: Math.max(0, usage.balance), unit: "USD" })
  }

  const ends = [date(usage.expires_at), date(subscription?.expires_at)].filter(Boolean)
  if (ends.length) result.until = ends.reduce((first, next) => Date.parse(first) <= Date.parse(next) ? first : next)
  if (usage.status === "quota_exhausted") result.error = "The key's quota is used up"
  else if (usage.status === "expired" || (result.until && Date.parse(result.until) <= now)) result.error = "The key or subscription has expired"
  else if (usage.isValid === false) result.error = "The key is unavailable"
  else if (subscription === null || (!keyLimited && !subscription && !Number.isFinite(usage.balance))) {
    result.error = "No active subscription for this key's group"
  }
  return result
}
