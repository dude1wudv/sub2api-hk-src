import { Sub2apiSite1 } from "magpie-sub2api"
import { usageFromResponse } from "./usage.mjs"

export async function HKSub2api(context, options) {
  if (!options?.site_url) return {}
  const hooks = await Sub2apiSite1(context, {
    sites: [{ id: "sub2api-hk", name: "Sub2API HK", url: options.site_url }],
  })
  if (!hooks.auth) return hooks

  return {
    ...hooks,
    auth: {
      ...hooks.auth,
      async usage(getAuth) {
        const { baseURL, apiKey } = await hooks.auth.loader(getAuth)
        if (!baseURL || !apiKey) return { error: "Sign in to Sub2API HK to check usage" }

        try {
          const response = await fetch(`${baseURL}/usage`, {
            headers: { Authorization: `Bearer ${apiKey}`, Accept: "application/json" },
            redirect: "error",
            signal: AbortSignal.timeout(15_000),
          })
          if (response.status === 401) return { error: "Sub2API HK refused this key (401)", signIn: "expired" }
          if (!response.ok) return { error: `Sub2API HK usage request failed (${response.status})` }
          return usageFromResponse(await response.json())
        } catch (error) {
          return { error: `Sub2API HK usage request failed: ${error.message}` }
        }
      },
    },
  }
}
