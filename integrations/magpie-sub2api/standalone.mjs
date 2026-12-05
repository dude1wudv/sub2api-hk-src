import { HKSub2api } from "./index.mjs"

export function Sub2apiHK(context) {
  return HKSub2api(context, { site_url: __HK_MAGPIE_SITE_URL__ })
}
